package convert

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const standardNozzle = " 0.4" + nozzleSuffix

var (
	layerHeight = regexp.MustCompile(`^[\d.]+mm`)
	nozzleSize  = regexp.MustCompile(`0\.\d+$`)
)

type score struct {
	product  bool
	nozzle   bool
	same     bool
	standard bool
	printers int
	distance float64
	words    int
	first    int
}

func (s score) better(other score) bool {
	switch {
	case s.product != other.product:
		return s.product
	case s.nozzle != other.nozzle:
		return s.nozzle
	case s.same != other.same:
		return s.same
	case s.standard != other.standard:
		return s.standard
	case s.printers != other.printers:
		return s.printers > other.printers
	case s.distance != other.distance:
		return s.distance < other.distance
	case s.words != other.words:
		return s.words > other.words
	default:
		return s.first < other.first
	}
}

func (c *conversion) product(preset string) string {
	name := productName(c.names.rewrite(domain.KindFilament, productName(preset)))
	return strings.ToLower(strings.TrimSuffix(name, " HF"))
}

func (c *conversion) carryOver(library *domain.Library) {
	converted := index(library.Printers)
	for _, printer := range c.existing.Printers {
		if _, found := converted[printer.Name]; !found {
			library.Printers = append(library.Printers, c.adopt(printer, library))
		}
	}
	products := map[string]map[string]bool{}
	for _, preset := range library.Filaments {
		name := c.product(preset.Name)
		if products[name] == nil {
			products[name] = map[string]bool{}
		}
		for _, printer := range preset.Printers {
			products[name][printer] = true
		}
	}
	served := servedPrinters(library.Prints)
	library.Prints = carryPresets(library.Prints, c.existing.Prints, served, func(domain.TargetPreset) map[string]bool { return served })
	library.Filaments = carryPresets(library.Filaments, c.existing.Filaments, servedPrinters(library.Filaments), func(old domain.TargetPreset) map[string]bool {
		return products[c.product(old.Name)]
	})
}

func servedPrinters(presets []domain.TargetPreset) map[string]bool {
	served := map[string]bool{}
	for _, preset := range presets {
		for _, printer := range preset.Printers {
			served[printer] = true
		}
	}
	return served
}

func (c *conversion) adopt(printer domain.TargetPreset, library *domain.Library) domain.TargetPreset {
	model := printer.Settings.First("printer_model")
	sibling, donor := -1, -1
	for i, candidate := range library.Printers {
		candidateModel := candidate.Settings.First("printer_model")
		if candidateModel == model && sibling < 0 {
			sibling = i
		}
		if candidate.Settings.First("nozzle_diameter") == printer.Settings.First("nozzle_diameter") && strings.HasPrefix(model, candidateModel+" ") {
			donor = i
		}
	}
	if sibling < 0 || donor < 0 {
		return carried(printer, model)
	}
	reference := slices.IndexFunc(library.Printers, func(candidate domain.TargetPreset) bool {
		return candidate.Settings.First("printer_model") == library.Printers[donor].Settings.First("printer_model") &&
			candidate.Settings.First("nozzle_diameter") == library.Printers[sibling].Settings.First("nozzle_diameter")
	})
	if reference < 0 {
		return carried(printer, model)
	}
	settings := maps.Clone(library.Printers[sibling].Settings)
	for key, values := range library.Printers[donor].Settings {
		if !slices.Equal(values, library.Printers[reference].Settings[key]) {
			settings[key] = values
		}
	}
	siblingName, donorName := library.Printers[sibling].Name, library.Printers[donor].Name
	permitted := map[string]bool{}
	for _, filament := range library.Filaments {
		if slices.Contains(filament.Printers, siblingName) {
			permitted[c.product(filament.Name)] = true
		}
	}
	for i, filament := range library.Filaments {
		if permitted[c.product(filament.Name)] && slices.Contains(filament.Printers, donorName) {
			library.Filaments[i].Printers = append(filament.Printers, printer.Name)
		}
	}
	purge := purgeVolume(c.printers[library.Printers[sibling].Sources[0]])
	for i, print := range library.Prints {
		if slices.Contains(print.Printers, donorName) {
			library.Prints[i].Printers = append(print.Printers, printer.Name)
			library.Prints[i].Settings.Set("prime_volume", number(purge))
		}
	}
	printer.Settings = settings
	return carried(printer, model)
}

func carryPresets(presets, existing []domain.TargetPreset, served map[string]bool, replaced func(domain.TargetPreset) map[string]bool) []domain.TargetPreset {
	converted := index(presets)
	for _, old := range existing {
		if _, regenerated := converted[old.Name]; regenerated {
			continue
		}
		replacedOn := replaced(old)
		if slices.ContainsFunc(old.Printers, func(printer string) bool { return replacedOn[printer] }) {
			old.Printers = slices.DeleteFunc(slices.Clone(old.Printers), func(printer string) bool { return served[printer] })
		}
		if len(old.Printers) > 0 {
			presets = append(presets, carried(old, productName(old.Name)))
		}
	}
	return presets
}

func carried(preset domain.TargetPreset, group string) domain.TargetPreset {
	preset.CarriedOver = true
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
		for i := range presets {
			inherited := presets[i].RenamedFrom
			presets[i].RenamedFrom = nil
			for _, name := range inherited {
				claim(&presets[i], name)
			}
		}
		for _, old := range c.existing.Presets(kind) {
			for _, name := range append([]string{old.Name}, old.RenamedFrom...) {
				if best := c.successor(name, old, presets); best >= 0 {
					claim(&presets[best], name)
				}
			}
		}
	}
}

func withoutMarker(name string) string { return strings.Replace(name, "@", "", 1) }

func (c *conversion) successor(name string, old domain.TargetPreset, candidates []domain.TargetPreset) int {
	best, bestScore := -1, score{}
	nozzle := nozzleSize.FindString(name)
	for i, candidate := range candidates {
		shared, first, standard := 0, len(old.Printers), false
		for position, printer := range old.Printers {
			if slices.Contains(candidate.Printers, printer) {
				shared++
				first = min(first, position)
				standard = standard || strings.HasSuffix(printer, standardNozzle)
			}
		}
		if shared == 0 && len(old.Printers) > 0 {
			continue
		}
		current := score{
			product: c.product(old.Name) == c.product(candidate.Name), nozzle: nozzle != "" && nozzle == nozzleSize.FindString(candidate.Name),
			same: candidate.Name == old.Name, standard: standard, printers: shared, first: first, words: sharedWords(productName(old.Name), productName(candidate.Name)),
			distance: layerDistance(old.Name, candidate.Name),
		}
		if best < 0 || current.better(bestScore) {
			best, bestScore = i, current
		}
	}
	return best
}

func layerDistance(a, b string) float64 {
	first, _, firstError := domain.ParseNumber(strings.TrimSuffix(layerHeight.FindString(a), "mm"))
	second, _, secondError := domain.ParseNumber(strings.TrimSuffix(layerHeight.FindString(b), "mm"))
	if firstError != nil || secondError != nil {
		return 0
	}
	return max(first-second, second-first)
}

func sharedWords(a, b string) int {
	words := strings.Fields(strings.ToLower(b))
	count := 0
	for _, word := range strings.Fields(strings.ToLower(a)) {
		if slices.Contains(words, word) {
			count++
		}
	}
	return count
}
