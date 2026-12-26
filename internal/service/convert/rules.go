package convert

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
	"github.com/goccy/go-yaml"
)

type kindRules struct {
	Rename   map[string]string `yaml:"rename"`
	Constant map[string]string `yaml:"constant"`
	Drop     map[string]string `yaml:"drop"`
}

type ruleSet struct {
	GCodeRename map[string]string            `yaml:"gcode_rename"`
	Printer     kindRules                    `yaml:"printer"`
	Print       kindRules                    `yaml:"print"`
	Filament    kindRules                    `yaml:"filament"`
	Types       map[string]map[string]string `yaml:"filament_types"`
	Values      map[string]map[string]string `yaml:"values"`
}

//go:embed rules.yaml
var rulesYAML []byte

var rules = loadRules()

func loadRules() ruleSet {
	var set ruleSet
	if err := yaml.UnmarshalWithOptions(rulesYAML, &set, yaml.Strict()); err != nil {
		panic(err)
	}
	return set
}

func (r ruleSet) kind(kind domain.Kind) kindRules {
	switch kind {
	case domain.KindPrinter:
		return r.Printer
	case domain.KindPrint:
		return r.Print
	default:
		return r.Filament
	}
}

func SettingRules() []domain.SettingRule {
	var result []domain.SettingRule
	for _, kind := range []domain.Kind{domain.KindPrinter, domain.KindPrint, domain.KindFilament} {
		table := rules.kind(kind)
		for _, name := range slices.Sorted(maps.Keys(table.Rename)) {
			result = append(result, domain.SettingRule{Kind: kind, Source: name, Target: table.Rename[name]})
		}
		for _, name := range slices.Sorted(maps.Keys(table.Drop)) {
			result = append(result, domain.SettingRule{Kind: kind, Source: name, Reason: table.Drop[name]})
		}
		for _, name := range slices.Sorted(maps.Keys(table.Constant)) {
			result = append(result, domain.SettingRule{Kind: kind, Target: name, Value: table.Constant[name]})
		}
	}
	return result
}

type source struct {
	values  domain.Values
	used    map[string]bool
	invalid []error
}

func newSource(values domain.Values) *source {
	return &source{values: values, used: map[string]bool{}}
}

func (s *source) raw(key string) string {
	s.used[key] = true
	if value, found := s.values[key]; found {
		return value
	}
	if option := schema.PrusaSlicer[key]; option.Default != nil {
		return *option.Default
	}
	return ""
}

func (s *source) list(key string) []string {
	raw := s.raw(key)
	option := schema.PrusaSlicer[key]
	values := domain.Values{key: raw}
	switch {
	case option.IsList() && option.IsText():
		return values.Texts(key)
	case option.IsList():
		return values.List(key)
	case option.IsText():
		return []string{values.Text(key)}
	default:
		return []string{strings.TrimSpace(raw)}
	}
}

func (s *source) text(key string) string {
	values := s.list(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (s *source) flag(key string) bool { return s.text(key) == enabled }

func (s *source) isNil(key string) bool { return s.text(key) == domain.Nil || s.text(key) == "" }

func (s *source) number(key string) float64 {
	value, _ := s.quantity(key)
	return value
}

func (s *source) relative(key string, base float64) float64 {
	value, percent := s.quantity(key)
	if percent {
		return base * value / fullPercent
	}
	return value
}

func (s *source) quantity(key string) (float64, bool) {
	value, percent, err := domain.ParseNumber(s.text(key))
	if err != nil {
		s.invalid = append(s.invalid, fmt.Errorf("%s: %w", key, err))
	}
	return value, percent
}

func (s *source) unhandled(kind domain.Kind) []string {
	var keys []string
	for key := range s.values {
		if _, dropped := rules.kind(kind).Drop[key]; !dropped && !s.used[key] {
			keys = append(keys, key)
		}
	}
	return keys
}

func (s *source) apply(kind domain.Kind, gcode gcodeTranslator) domain.Settings {
	settings := domain.Settings{}
	table := rules.kind(kind)
	for from, to := range table.Rename {
		values := s.list(from)
		for i, value := range values {
			if replacement, found := rules.Values[to][value]; found {
				values[i] = replacement
			}
			switch {
			case from == printsConditionOption:
				values[i] = gcode.translateExpression(values[i])
			case isGCode(from):
				values[i] = gcode.translate(values[i])
			}
		}
		if !schema.OrcaSlicer[to].IsList() && len(values) > 1 {
			values = values[:1]
		}
		settings[to] = values
	}
	for key, value := range table.Constant {
		settings.Set(key, value)
	}
	return settings
}

func isGCode(key string) bool {
	return strings.HasSuffix(key, "_gcode") || key == filenameOption
}

const (
	enabled        = "1"
	disabled       = "0"
	fullPercent    = 100
	filenameOption = "output_filename_format"

	printsConditionOption = "compatible_prints_condition"
)

func toggle(value bool) string {
	if value {
		return enabled
	}
	return disabled
}

func number(value float64) string { return domain.FormatNumber(value) }
