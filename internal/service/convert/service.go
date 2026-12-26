package convert

import (
	"cmp"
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
		unknown:  map[string]bool{},
		bundle:   bundle,

		travelSpeeds: map[string]float64{},
		flushVolumes: flushVolumes(bundle.Filaments),
		temperatures: temperatureRanges(bundle.Filaments),
	}
	if err := run.collectMachines(bundle); err != nil {
		return domain.Library{}, err
	}
	run.adopted = run.adoptions()
	library := domain.Library{Vendor: profile.Vendor}
	if library.Prints, err = run.convert(domain.KindPrint, bundle.Prints, run.printContexts); err != nil {
		return library, err
	}
	run.adoptPrints(library.Prints)
	library.Prints = run.keepNames(domain.KindPrint, library.Prints)
	run.prints = library.Prints
	if library.Filaments, err = run.convert(domain.KindFilament, bundle.Filaments, run.filamentContexts); err != nil {
		return library, err
	}
	library.Filaments = run.removeOverlaps(library.Filaments)
	run.adoptFilaments(library.Filaments)
	library.Filaments = run.keepNames(domain.KindFilament, library.Filaments)
	if library.Printers, err = run.convertPrinters(library); err != nil {
		return library, err
	}
	run.carryOver(&library)
	setFilamentVariants(library)
	library.Models = run.models(bundle, library)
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

	maximumLiftWithoutRamp string

	defaultPrint    string
	defaultFilament string
}

func (m *machine) tools() int { return len(m.values.list("nozzle_diameter")) }

func (m *machine) diameter() string { return m.values.list("nozzle_diameter")[0] }

type conversion struct {
	profile  domain.Profile
	existing domain.Library
	names    *namer
	printers map[string]*machine
	order    []string
	prints   []domain.TargetPreset
	problems []error
	unknown  map[string]bool
	bundle   domain.Bundle
	adopted  []adoption

	travelSpeeds map[string]float64
	flushVolumes []string
	temperatures map[string]temperatureRange
}

func (c *conversion) collectMachines(bundle domain.Bundle) error {
	assignments, err := c.names.machines(bundle)
	if err != nil {
		return err
	}
	for _, preset := range bundle.Printers {
		entry := assignments[preset.Name]
		entry.preset = preset
		entry.values = newSource(preset.Values)
		filament, found := bundle.DefaultFilament(preset)
		if !found {
			return fmt.Errorf("printer %q has no filament preset", preset.Name)
		}
		print, found := bundle.DefaultPrint(preset, filament)
		if !found {
			return fmt.Errorf("printer %q has no print preset", preset.Name)
		}
		entry.defaultPrint, entry.defaultFilament = print.Name, filament.Name
		entry.print, entry.filament = newSource(print.Values), newSource(filament.Values)
		entry.maximumLiftWithoutRamp = cmp.Or(maximumLiftWithoutRamp(bundle.Filaments, preset.Name), entry.values.text("travel_max_lift"))
		c.printers[preset.Name] = entry
		c.order = append(c.order, preset.Name)
	}
	return nil
}

type variant struct {
	settings domain.Settings
	printers []string
}

type contextTranslator func(preset domain.Preset) []variant

func (c *conversion) convert(kind domain.Kind, presets []domain.Preset, translate contextTranslator) ([]domain.TargetPreset, error) {
	var converted []domain.TargetPreset
	taken := map[string]bool{}
	for _, preset := range presets {
		taken[c.names.preset(kind, preset.Name)] = true
	}
	claimed := map[string]bool{}
	for _, preset := range presets {
		variants := merge(translate(preset))
		name := c.names.preset(kind, preset.Name)
		slices.SortStableFunc(variants, func(a, b variant) int { return len(b.printers) - len(a.printers) })
		if owner := slices.IndexFunc(variants, func(v variant) bool { return c.names.belongsTo(name, c.machines(v.printers)) }); owner > 0 {
			variants[0], variants[owner] = variants[owner], variants[0]
		}
		for _, variant := range variants {
			target := domain.TargetPreset{
				Name:     name,
				Group:    c.names.group(kind, preset.Name),
				Sources:  []string{preset.Name},
				Settings: variant.settings,
				Printers: c.printerNames(variant.printers),
				Prints:   c.targetPrints(preset),
			}
			if claimed[target.Name] {
				target.Name = c.names.variant(target.Name, c.machines(variant.printers), taken)
				taken[target.Name] = true
			}
			claimed[target.Name] = true
			converted = append(converted, target)
		}
	}
	return converted, errors.Join(c.problems...)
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
	defaultPurge := 0.0
	for _, name := range preset.Printers {
		defaultPurge = max(defaultPurge, purgeVolume(c.printers[name]))
	}
	return translateByContext(preset.Printers, func(name string) printContext {
		printer := c.printers[name]
		context := printContext{purgeVolume: defaultPurge}
		if preset.Values["travel_acceleration"] == "" || preset.Values["travel_acceleration"] == disabled {
			context.travelAcceleration = machineTravelAcceleration(printer.values)
		}
		if printer.tools() > 1 {
			context.purgeVolume = purgeVolume(printer)
		} else if preset.Values["ooze_prevention"] == enabled {
			context.singleTool = true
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
			temperatures: c.temperatures[newSource(preset.Values).text("filament_type")],
			lift:         printerLift(printer.values),
			retraction:   printerRetraction(printer.values, c.travelSpeed(printer, preset)),
		}
	}, func(context filamentContext, name string) domain.Settings {
		return c.translated(domain.KindFilament, preset, func(in *source) domain.Settings {
			return translateFilament(in, context, c.translator(name))
		})
	})
}

func (c *conversion) travelSpeed(printer *machine, filament domain.Preset) float64 {
	key := printer.preset.Name + "\n" + strings.Join(filament.Prints, "\n")
	speed, found := c.travelSpeeds[key]
	if !found {
		speed = printer.print.number("travel_speed")
		if print, exists := c.bundle.DefaultPrint(printer.preset, filament); exists {
			speed = newSource(print.Values).number("travel_speed")
		}
		c.travelSpeeds[key] = speed
	}
	return speed
}

func (c *conversion) translated(kind domain.Kind, preset domain.Preset, translate func(*source) domain.Settings) domain.Settings {
	in := newSource(preset.Values)
	settings := translate(in)
	for _, err := range in.invalid {
		c.problems = append(c.problems, fmt.Errorf("%s %q: %w", kind, preset.Name, err))
	}
	for _, key := range in.unhandled(kind) {
		if _, ignored := c.profile.Ignored[key]; !ignored && !c.unknown[key] {
			c.unknown[key] = true
			c.problems = append(c.problems, fmt.Errorf("%s %q: no rule for %s = %s", kind, preset.Name, key, preset.Values[key]))
		}
	}
	return settings
}

func (c *conversion) translator(printerName string) gcodeTranslator {
	printer := c.printers[printerName]
	return gcodeTranslator{
		printerModel: printer.values.text("printer_model"),
		singleTool:   printer.tools() == 1,
		highFlow:     printer.values.list("nozzle_high_flow"),
		maximumLift:  printer.values.text("travel_max_lift"),
		flushVolumes: c.flushVolumes,

		maximumLiftWithoutRamp: printer.maximumLiftWithoutRamp,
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

func (c *conversion) machines(sources []string) []*machine {
	machines := make([]*machine, len(sources))
	for i, name := range sources {
		machines[i] = c.printers[name]
	}
	return machines
}

func (c *conversion) printerNames(sources []string) []string {
	names := make([]string, len(sources))
	for i, name := range sources {
		names[i] = c.printers[name].name
	}
	return names
}

func (c *conversion) targetPrints(preset domain.Preset) []string {
	if preset.Values.Text(printsConditionOption) != "" {
		return nil
	}
	sources := preset.Prints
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
		setDefaults(settings, library, printer, printer.name)
		if err := c.patch(printer, settings); err != nil {
			return nil, err
		}
		if err := setChamberWait(c.profile.ChamberWait, printer.name, settings); err != nil {
			return nil, err
		}
		setChamberTargets(c.profile.ChamberTargets, settings)
		presets = append(presets, domain.TargetPreset{
			Name: printer.name, Group: printer.model, Sources: []string{sourceName}, Settings: settings,
		})
	}
	return presets, errors.Join(append(c.problems, duplicates(presets))...)
}

func setDefaults(settings domain.Settings, library domain.Library, source *machine, printer string) {
	settings.Set("default_print_profile", defaultFor(library.Prints, source.defaultPrint, printer))
	settings.Set("default_filament_profile", defaultFor(library.Filaments, source.defaultFilament, printer))
}

func defaultFor(presets []domain.TargetPreset, sourceName, printer string) string {
	index := slices.IndexFunc(presets, func(preset domain.TargetPreset) bool {
		return slices.Contains(preset.Printers, printer) && slices.Contains(preset.Sources, sourceName)
	})
	if index < 0 {
		return ""
	}
	return presets[index].Name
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
	known := index(library.Printers)
	for _, override := range c.profile.Overrides {
		pattern, err := regexp.Compile(override.Names)
		if err != nil {
			return err
		}
		added, err := regexp.Compile(override.AddedPrinters.Pattern)
		if err != nil {
			return err
		}
		presets := library.Presets(override.Kind)
		for i, preset := range presets {
			if !pattern.MatchString(preset.Name) {
				continue
			}
			for key, value := range override.Settings {
				preset.Settings.Set(key, value)
			}
			for _, printer := range preset.Printers {
				name := added.ReplaceAllString(printer, override.AddedPrinters.Replace)
				if slices.Contains(presets[i].Printers, name) {
					continue
				}
				if _, found := known[name]; !found {
					return fmt.Errorf("%s %q: printer %q does not exist", override.Kind, preset.Name, name)
				}
				presets[i].Printers = append(presets[i].Printers, name)
			}
		}
	}
	return nil
}
