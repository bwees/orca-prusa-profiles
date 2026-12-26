package convert

import (
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

var layerHeight = regexp.MustCompile(`^[\d.]+mm`)

type score struct {
	product  int
	printers int
	words    int
	distance float64
}

func (s score) better(other score) bool {
	switch {
	case s.product != other.product:
		return s.product > other.product
	case s.printers != other.printers:
		return s.printers > other.printers
	case s.distance != other.distance:
		return s.distance < other.distance
	default:
		return s.words > other.words
	}
}

func product(preset domain.TargetPreset) string {
	name, _, _ := strings.Cut(preset.Name, "@")
	return strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(name), " HF")))
}

func (c *conversion) carryOver(library *domain.Library) {
	covered := map[string]map[string]bool{}
	for _, preset := range library.Filaments {
		name := product(preset)
		if covered[name] == nil {
			covered[name] = map[string]bool{}
		}
		for _, printer := range preset.Printers {
			covered[name][printer] = true
		}
	}
	names := map[string]bool{}
	for _, preset := range library.Filaments {
		names[preset.Name] = true
	}
	for _, preset := range c.existing.Filaments {
		if names[preset.Name] {
			continue
		}
		preset.Printers = slices.DeleteFunc(slices.Clone(preset.Printers), func(printer string) bool {
			return covered[product(preset)][printer]
		})
		if len(preset.Printers) > 0 {
			preset.CarriedOver = true
			preset.Group = strings.TrimSpace(strings.Split(preset.Name, "@")[0])
			library.Filaments = append(library.Filaments, preset)
		}
	}
}

func (c *conversion) linkOldNames(library *domain.Library) {
	for _, kind := range []domain.Kind{domain.KindPrinter, domain.KindPrint, domain.KindFilament} {
		presets := library.Presets(kind)
		names := map[string]bool{}
		for _, preset := range presets {
			names[preset.Name] = true
		}
		for _, old := range c.existing.Presets(kind) {
			for _, name := range append([]string{old.Name}, old.RenamedFrom...) {
				if names[name] {
					continue
				}
				if best := successor(old, presets); best >= 0 {
					presets[best].RenamedFrom = append(presets[best].RenamedFrom, name)
					names[name] = true
				}
			}
		}
	}
}

func successor(old domain.TargetPreset, candidates []domain.TargetPreset) int {
	best, bestScore := -1, score{}
	for i, candidate := range candidates {
		shared := 0
		for _, printer := range old.Printers {
			if slices.Contains(candidate.Printers, printer) {
				shared++
			}
		}
		if shared == 0 {
			continue
		}
		current := score{printers: shared, words: sharedWords(old.Name, candidate.Name), distance: layerDistance(old.Name, candidate.Name)}
		if product(old) == product(candidate) {
			current.product = 1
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
