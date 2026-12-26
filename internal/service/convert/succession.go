package convert

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const standardNozzle = " 0.4" + nozzleSuffix

var nozzleSize = regexp.MustCompile(`0\.\d+$`)

func (c *conversion) product(kind domain.Kind, preset string) string {
	return compact(productName(c.names.rewrite(kind, productName(preset))))
}

func (c *conversion) keepNames(kind domain.Kind, presets []domain.TargetPreset) []domain.TargetPreset {
	existing, converted := map[string][]string{}, index(presets)
	for _, old := range c.existing.Presets(kind) {
		existing[old.Name] = old.Printers
	}
	moved := map[string][]string{}
	var kept []domain.TargetPreset
	for _, old := range c.existing.Presets(kind) {
		if _, found := converted[old.Name]; found {
			continue
		}
		same := slices.DeleteFunc(slices.Clone(presets), func(candidate domain.TargetPreset) bool {
			return c.product(kind, candidate.Name) != c.product(kind, old.Name)
		})
		best := successor(old, same)
		if best == nil {
			continue
		}
		moved[best.Name] = append(moved[best.Name], old.Printers...)
		printers := slices.DeleteFunc(slices.Clone(old.Printers), func(printer string) bool {
			return !slices.Contains(best.Printers, printer) && slices.ContainsFunc(same, func(other domain.TargetPreset) bool { return slices.Contains(other.Printers, printer) })
		})
		best.Name, best.Printers, best.Settings = old.Name, printers, maps.Clone(best.Settings)
		kept = append(kept, *best)
	}
	for i, preset := range presets {
		presets[i].Printers = slices.DeleteFunc(preset.Printers, func(printer string) bool {
			return slices.Contains(moved[preset.Name], printer) && !slices.Contains(existing[preset.Name], printer)
		})
	}
	return append(withPrinters(presets), kept...)
}

func withPrinters(presets []domain.TargetPreset) []domain.TargetPreset {
	return slices.DeleteFunc(presets, func(preset domain.TargetPreset) bool { return len(preset.Printers) == 0 })
}

func successor(old domain.TargetPreset, candidates []domain.TargetPreset) *domain.TargetPreset {
	nozzle := nozzleSize.FindString(old.Name)
	score := func(candidate domain.TargetPreset) (sameNozzle, standard, shared int) {
		for _, printer := range old.Printers {
			if slices.Contains(candidate.Printers, printer) {
				shared++
				if strings.HasSuffix(printer, standardNozzle) {
					standard = 1
				}
			}
		}
		if nozzle != "" && nozzle == nozzleSize.FindString(candidate.Name) {
			sameNozzle = 1
		}
		return sameNozzle, standard, shared
	}
	candidates = slices.DeleteFunc(candidates, func(candidate domain.TargetPreset) bool {
		_, _, shared := score(candidate)
		return shared == 0
	})
	if len(candidates) == 0 {
		return nil
	}
	best := slices.MaxFunc(candidates, func(a, b domain.TargetPreset) int {
		nozzleA, standardA, sharedA := score(a)
		nozzleB, standardB, sharedB := score(b)
		return cmp.Or(nozzleA-nozzleB, standardA-standardB, sharedA-sharedB)
	})
	return &best
}

type adoption struct {
	printer   domain.TargetPreset
	sibling   *machine
	donor     *machine
	reference *machine
}

func (c *conversion) adoptions() []adoption {
	machines := c.machines(c.order)
	converted := map[string]bool{}
	for _, machine := range machines {
		converted[machine.name] = true
	}
	find := func(matches func(*machine) bool) *machine {
		if i := slices.IndexFunc(machines, matches); i >= 0 {
			return machines[i]
		}
		return nil
	}
	var adoptions []adoption
	for _, printer := range c.existing.Printers {
		if converted[printer.Name] {
			continue
		}
		model, nozzle := printer.Settings.First("printer_model"), printer.Settings.First("nozzle_diameter")
		entry := adoption{printer: printer}
		entry.sibling = find(func(m *machine) bool { return m.model == model })
		entry.donor = find(func(m *machine) bool { return m.diameter() == nozzle && strings.HasPrefix(model, m.model+" ") })
		if entry.sibling != nil && entry.donor != nil {
			entry.reference = find(func(m *machine) bool {
				return m.model == entry.donor.model && m.diameter() == entry.sibling.diameter()
			})
		}
		adoptions = append(adoptions, entry)
	}
	return adoptions
}

func (c *conversion) adoptPrints(prints []domain.TargetPreset) {
	for _, adoption := range c.adopted {
		if adoption.reference == nil {
			continue
		}
		for i, print := range prints {
			if slices.Contains(print.Printers, adoption.donor.name) {
				prints[i].Printers = append(print.Printers, adoption.printer.Name)
				prints[i].Settings.Set("prime_volume", number(purgeVolume(adoption.sibling)))
			}
		}
	}
}

func (c *conversion) adoptFilaments(filaments []domain.TargetPreset) {
	for _, adoption := range c.adopted {
		if adoption.reference == nil {
			continue
		}
		permitted := map[string]bool{}
		for _, filament := range filaments {
			if slices.Contains(filament.Printers, adoption.sibling.name) {
				permitted[c.product(domain.KindFilament, filament.Name)] = true
			}
		}
		for i, filament := range filaments {
			if permitted[c.product(domain.KindFilament, filament.Name)] && slices.Contains(filament.Printers, adoption.donor.name) {
				filaments[i].Printers = append(filament.Printers, adoption.printer.Name)
			}
		}
	}
}

func (c *conversion) carryOver(library *domain.Library) {
	positions := index(library.Printers)
	for _, adoption := range c.adopted {
		printer := adoption.printer
		if adoption.reference != nil {
			settings := func(m *machine) domain.Settings { return library.Printers[positions[m.name]].Settings }
			reference := settings(adoption.reference)
			printer.Settings = maps.Clone(settings(adoption.sibling))
			for key, values := range settings(adoption.donor) {
				if !slices.Equal(values, reference[key]) {
					printer.Settings[key] = values
				}
			}
			setDefaults(printer.Settings, *library, adoption.donor, printer.Name)
		}
		library.Printers = append(library.Printers, carried(printer, printer.Settings.First("printer_model")))
	}
	library.Prints = carryPresets(library.Prints, c.existing.Prints)
	library.Filaments = carryPresets(library.Filaments, c.existing.Filaments)
}

func carryPresets(presets, existing []domain.TargetPreset) []domain.TargetPreset {
	converted := index(presets)
	for _, old := range existing {
		if _, regenerated := converted[old.Name]; !regenerated {
			presets = append(presets, carried(old, productName(old.Name)))
		}
	}
	return presets
}

func carried(preset domain.TargetPreset, group string) domain.TargetPreset {
	preset.CarriedOver = true
	preset.Settings = maps.Clone(preset.Settings)
	preset.Group = group
	return preset
}

func index(presets []domain.TargetPreset) map[string]int {
	positions := map[string]int{}
	for i, preset := range presets {
		positions[preset.Name] = i
	}
	return positions
}

func (c *conversion) linkOldNames(library *domain.Library) {
	for _, kind := range []domain.Kind{domain.KindPrinter, domain.KindPrint, domain.KindFilament} {
		presets := library.Presets(kind)
		owners := map[string]string{}
		for _, preset := range presets {
			owners[withoutMarker(preset.Name)] = preset.Name
		}
		for _, preset := range presets {
			owners[preset.Name] = preset.Name
		}
		claim := func(preset *domain.TargetPreset, name string) {
			owner, found := owners[name]
			if found && (owner != preset.Name || name == preset.Name || slices.Contains(preset.RenamedFrom, name)) {
				return
			}
			owners[name] = preset.Name
			preset.RenamedFrom = append(preset.RenamedFrom, name)
		}
		positions := index(presets)
		for _, old := range c.existing.Presets(kind) {
			preset := &presets[positions[old.Name]]
			preset.RenamedFrom = nil
			for _, name := range old.RenamedFrom {
				claim(preset, name)
			}
		}
	}
}

func withoutMarker(name string) string { return strings.Replace(name, "@", "", 1) }
