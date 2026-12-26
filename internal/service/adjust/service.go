package adjust

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type adjustment struct {
	name        string
	reason      string
	prusaSlicer int
	apply       func(*domain.Library) (int, error)
}

type Service struct{}

func New() *Service { return &Service{} }

func (s *Service) Apply(library *domain.Library, prusaSlicer int) ([]domain.Adjustment, error) {
	if library.Vendor != prusaVendor {
		return nil, nil
	}
	return apply(Prusa{}.adjustments(), library, prusaSlicer)
}

func apply(adjustments []adjustment, library *domain.Library, prusaSlicer int) ([]domain.Adjustment, error) {
	var applied []domain.Adjustment
	var problems []error
	for _, entry := range adjustments {
		if entry.prusaSlicer != 0 && entry.prusaSlicer != prusaSlicer {
			continue
		}
		presets, err := entry.apply(library)
		if err == nil && presets == 0 {
			err = errors.New("no preset matches")
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("adjustment %q: %w", entry.name, err))
		}
		applied = append(applied, domain.Adjustment{Name: entry.name, Reason: entry.reason, Presets: presets})
	}
	return applied, errors.Join(problems...)
}

type edit func(*domain.TargetPreset) error

func change(presets []domain.TargetPreset, names string, edits ...edit) (int, error) {
	pattern := regexp.MustCompile(names)
	count := 0
	for i := range presets {
		if !pattern.MatchString(presets[i].Name) {
			continue
		}
		count++
		for _, apply := range edits {
			if err := apply(&presets[i]); err != nil {
				return count, fmt.Errorf("%s: %w", presets[i].Name, err)
			}
		}
	}
	return count, nil
}

func set(setting, value string) edit {
	return func(preset *domain.TargetPreset) error {
		preset.Settings.Set(setting, value)
		return nil
	}
}

func replace(setting, old, replacement string) edit {
	return func(preset *domain.TargetPreset) error {
		text := preset.Settings.First(setting)
		if !strings.Contains(text, old) {
			return fmt.Errorf("%s does not contain %q", setting, old)
		}
		preset.Settings.Set(setting, strings.ReplaceAll(text, old, replacement))
		return nil
	}
}

func prepend(setting, text string) edit {
	return func(preset *domain.TargetPreset) error {
		preset.Settings.Set(setting, text+preset.Settings.First(setting))
		return nil
	}
}

func hasPrinter(printers []domain.TargetPreset, name string) bool {
	return slices.ContainsFunc(printers, func(printer domain.TargetPreset) bool { return printer.Name == name })
}
