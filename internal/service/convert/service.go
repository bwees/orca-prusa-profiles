package convert

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/condition"
	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type Service struct{}

func New() *Service { return &Service{} }

func (s *Service) Convert(bundle domain.Bundle, profile domain.Profile, existing domain.Library) (domain.Library, error) {
	names, err := newNamer(profile, existing)
	if err != nil {
		return domain.Library{}, err
	}
	run := &conversion{
		profile:  profile,
		existing: existing,
		names:    names,
		printers: map[string]*machine{},
	}
	if err := run.collectMachines(bundle); err != nil {
		return domain.Library{}, err
	}
	library := domain.Library{Vendor: profile.Vendor}
	if library.Prints, err = run.convert(domain.KindPrint, bundle.Prints, run.printContexts); err != nil {
		return library, err
	}
	run.prints = library.Prints
	if library.Filaments, err = run.convert(domain.KindFilament, bundle.Filaments, run.filamentContexts); err != nil {
		return library, err
	}
	if library.Printers, err = run.convertPrinters(library); err != nil {
		return library, err
	}
	library.Models = run.models(bundle, library.Filaments)
	run.carryOver(&library)
	run.linkOldNames(&library)
	return library, run.override(&library)
}

type machine struct {
	name     string
	model    string
	nozzle   string
	preset   domain.Preset
	values   *source
	filament *source
	print    *source
}

func (m *machine) tools() int { return len(m.values.list("nozzle_diameter")) }

type conversion struct {
	profile  domain.Profile
	existing domain.Library
	names    *namer
	printers map[string]*machine
	order    []string
	prints   []domain.TargetPreset
	problems []error
}

func (c *conversion) collectMachines(bundle domain.Bundle) error {
	prints := byName(bundle.Prints)
	filaments := byName(bundle.Filaments)
	assignments, err := c.names.machines(bundle)
	if err != nil {
		return err
	}
	for _, preset := range bundle.Printers {
		entry := assignments[preset.Name]
		entry.preset = preset
		entry.values = newSource(preset.Values)
		print, found := prints[entry.values.text("default_print_profile")]
		if !found {
			index := slices.IndexFunc(bundle.Prints, func(candidate domain.Preset) bool {
				return slices.Contains(candidate.Printers, preset.Name)
			})
			if index < 0 {
				return fmt.Errorf("printer %q has no print preset", preset.Name)
			}
			print = bundle.Prints[index]
		}
		entry.print = newSource(print.Values)
		entry.filament = newSource(filaments[entry.values.text("default_filament_profile")].Values)
		c.printers[preset.Name] = entry
		c.order = append(c.order, preset.Name)
	}
	return nil
}

func byName(presets []domain.Preset) map[string]domain.Preset {
	index := map[string]domain.Preset{}
	for _, preset := range presets {
		index[preset.Name] = preset
	}
	return index
}

type variant struct {
	settings domain.Settings
	printers []string
}

type contextTranslator func(preset domain.Preset) []variant

func (c *conversion) convert(kind domain.Kind, presets []domain.Preset, translate contextTranslator) ([]domain.TargetPreset, error) {
	var converted []domain.TargetPreset
	for _, preset := range presets {
		variants := merge(translate(preset))
		slices.SortStableFunc(variants, func(a, b variant) int { return len(b.printers) - len(a.printers) })
		for i, variant := range variants {
			target := domain.TargetPreset{
				Name:     c.names.preset(kind, preset.Name),
				Group:    c.names.group(kind, preset.Name),
				Sources:  []string{preset.Name},
				Settings: variant.settings,
				Printers: c.printerNames(variant.printers),
				Prints:   c.targetPrints(preset.Prints),
			}
			if i > 0 {
				target.Name = c.names.variant(target.Name, c.printers[variant.printers[0]].model)
			}
			converted = append(converted, target)
		}
	}
	return converted, errors.Join(append(c.problems, duplicates(converted))...)
}

func duplicates(presets []domain.TargetPreset) error {
	seen := map[string]string{}
	var problems []error
	for _, preset := range presets {
		if other, found := seen[preset.Name]; found {
			problems = append(problems, fmt.Errorf("%q and %q have the same name %q", other, preset.Sources[0], preset.Name))
		}
		seen[preset.Name] = preset.Sources[0]
	}
	return errors.Join(problems...)
}

func merge(variants []variant) []variant {
	var merged []variant
	for _, candidate := range variants {
		index := slices.IndexFunc(merged, func(other variant) bool { return other.settings.Equal(candidate.settings) })
		if index < 0 {
			merged = append(merged, candidate)
			continue
		}
		merged[index].printers = append(merged[index].printers, candidate.printers...)
	}
	return merged
}

func translateByContext[C comparable](printers []string, context func(string) C, translate func(C, string) domain.Settings) []variant {
	var contexts []C
	grouped := map[C][]string{}
	for _, printer := range printers {
		key := context(printer)
		if _, found := grouped[key]; !found {
			contexts = append(contexts, key)
		}
		grouped[key] = append(grouped[key], printer)
	}
	variants := make([]variant, len(contexts))
	for i, key := range contexts {
		variants[i] = variant{settings: translate(key, grouped[key][0]), printers: grouped[key]}
	}
	return variants
}

func (c *conversion) printContexts(preset domain.Preset) []variant {
	sharedPurge := 0.0
	for _, name := range preset.Printers {
		if printer := c.printers[name]; printer.tools() > 1 {
			sharedPurge = purgeVolume(printer.values, printer.filament)
			break
		}
	}
	return translateByContext(preset.Printers, func(name string) printContext {
		printer := c.printers[name]
		context := printContext{purgeVolume: sharedPurge, crossingInfillSpeed: printer.filament.number("filament_infill_max_crossing_speed")}
		if printer.tools() > 1 {
			context.purgeVolume = purgeVolume(printer.values, printer.filament)
		}
		return context
	}, func(context printContext, name string) domain.Settings {
		return c.translated(domain.KindPrint, preset, func(in *source) domain.Settings {
			return translatePrint(in, context, c.translator(name))
		})
	})
}

func (c *conversion) filamentContexts(preset domain.Preset) []variant {
	return translateByContext(preset.Printers, func(name string) filamentContext {
		printer := c.printers[name]
		return filamentContext{
			lift:       printerLift(printer.values),
			retraction: printerRetraction(printer.values, printer.print.number("travel_speed")),
		}
	}, func(context filamentContext, name string) domain.Settings {
		return c.translated(domain.KindFilament, preset, func(in *source) domain.Settings {
			return translateFilament(in, context, c.translator(name))
		})
	})
}

func (c *conversion) translated(kind domain.Kind, preset domain.Preset, translate func(*source) domain.Settings) domain.Settings {
	in := newSource(preset.Values)
	settings := translate(in)
	if keys := in.unhandled(kind); len(keys) > 0 {
		slices.Sort(keys)
		c.problems = append(c.problems, fmt.Errorf("%s %q: no rule for %s", kind, preset.Name, strings.Join(keys, ", ")))
	}
	return settings
}

func (c *conversion) translator(printerName string) gcodeTranslator {
	printer := c.printers[printerName]
	return gcodeTranslator{
		printerModel: printer.values.text("printer_model"),
		highFlow:     printer.values.list("nozzle_high_flow"),
		matchingPrints: func(pattern string) []string {
			var names []string
			for _, print := range c.prints {
				matches, err := condition.MatchPattern(pattern, print.Sources[0])
				if err != nil {
					c.problems = append(c.problems, err)
				}
				if matches && slices.Contains(print.Printers, printer.name) {
					names = append(names, print.Name)
				}
			}
			return names
		},
	}
}

func (c *conversion) printerNames(sources []string) []string {
	names := make([]string, len(sources))
	for i, name := range sources {
		names[i] = c.printers[name].name
	}
	return names
}

func (c *conversion) targetPrints(sources []string) []string {
	var names []string
	for _, print := range c.prints {
		if slices.Contains(sources, print.Sources[0]) {
			names = append(names, print.Name)
		}
	}
	return names
}

func (c *conversion) convertPrinters(library domain.Library) ([]domain.TargetPreset, error) {
	var presets []domain.TargetPreset
	for _, sourceName := range c.order {
		printer := c.printers[sourceName]
		context := printerContext{travelSpeed: printer.print.number("travel_speed"), filament: printer.filament.values}
		settings := c.translated(domain.KindPrinter, printer.preset, func(in *source) domain.Settings {
			return translatePrinter(in, context, c.translator(sourceName))
		})
		settings.Set("printer_model", printer.model)
		settings.Set("printer_variant", printer.nozzle)
		settings.Set("default_print_profile", defaultFor(library.Prints, printer.values.text("default_print_profile"), printer.name))
		settings.Set("default_filament_profile", defaultFor(library.Filaments, printer.values.text("default_filament_profile"), printer.name))
		if err := c.patch(printer, settings); err != nil {
			return nil, err
		}
		presets = append(presets, domain.TargetPreset{
			Name: printer.name, Group: printer.model, Sources: []string{sourceName}, Settings: settings,
		})
	}
	return presets, errors.Join(append(c.problems, duplicates(presets))...)
}

func defaultFor(presets []domain.TargetPreset, sourceName, printer string) string {
	fallback := ""
	for _, preset := range presets {
		if !slices.Contains(preset.Printers, printer) {
			continue
		}
		if slices.Contains(preset.Sources, sourceName) {
			return preset.Name
		}
		if fallback == "" {
			fallback = preset.Name
		}
	}
	return fallback
}

func (c *conversion) patch(printer *machine, settings domain.Settings) error {
	for _, patch := range c.profile.Patches {
		matches, err := regexp.MatchString(patch.Printers, printer.name)
		if err != nil {
			return err
		}
		if !matches {
			continue
		}
		if !strings.Contains(settings.First(patch.Setting), patch.Find) {
			return fmt.Errorf("printer %q: %s does not contain the patch text %q", printer.name, patch.Setting, patch.Find)
		}
		settings.Set(patch.Setting, strings.ReplaceAll(settings.First(patch.Setting), patch.Find, patch.Replace))
	}
	return nil
}

func (c *conversion) override(library *domain.Library) error {
	for _, override := range c.profile.Overrides {
		pattern, err := regexp.Compile(override.Names)
		if err != nil {
			return err
		}
		for _, preset := range library.Presets(override.Kind) {
			if preset.CarriedOver || !pattern.MatchString(preset.Name) {
				continue
			}
			for key, value := range override.Settings {
				preset.Settings.Set(key, value)
			}
		}
	}
	return nil
}
