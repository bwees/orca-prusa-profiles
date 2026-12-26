package compare

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

type Status string

const (
	StatusUpdated Status = "Updated"
	StatusKept    Status = "Kept"
	StatusNew     Status = "New"
)

const (
	unset          = "not set"
	valueSeparator = ", "
	percentType    = "Percent"
)

var toggles = map[string]string{"enabled": "1", "disabled": "0"}

type Service struct{}

func New() *Service { return &Service{} }

type Request struct {
	Bundle      domain.Bundle
	Before      domain.Library
	After       domain.Library
	Rules       []domain.SettingRule
	Adjustments []domain.Adjustment
}

type Preset struct {
	Name         string
	Group        string
	Sources      []string
	Status       Status
	Printers     int
	LostPrinters []string
	Changes      []domain.Change
	NewlySet     []domain.Change
}

type SharedChange struct {
	domain.Change
	Presets []string
}

type Group struct {
	Name    string
	Presets int
	Changes []SharedChange
}

type Frequency struct {
	Setting string
	Presets int
	Example domain.Change
}

type Kind struct {
	Kind     domain.Kind
	Before   int
	Counts   map[Status]int
	Narrowed int
	Presets  []Preset
	Groups   []Group
	Changed  []Frequency
	NewlySet []Frequency
}

type Model struct {
	Name    string
	Source  string
	Nozzles []string
	Status  Status
}

type Comparison struct {
	Request
	Models []Model
	Kinds  []Kind
}

func (s *Service) Compare(request Request) Comparison {
	comparison := Comparison{Request: request, Models: models(request)}
	for _, kind := range []domain.Kind{domain.KindPrinter, domain.KindPrint, domain.KindFilament} {
		comparison.Kinds = append(comparison.Kinds, compareKind(kind, request.Before.Presets(kind), request.After.Presets(kind)))
	}
	return comparison
}

func models(request Request) []Model {
	names := map[string]string{}
	for _, model := range request.Bundle.Models {
		names[model.ID] = cmp.Or(model.Name, model.ID)
	}
	existing := map[string]bool{}
	for _, model := range request.Before.Models {
		existing[model.Name] = true
	}
	var result []Model
	for _, model := range request.After.Models {
		entry := Model{Name: model.Name, Source: names[model.Source], Nozzles: model.Nozzles, Status: StatusNew}
		if existing[model.Name] {
			entry.Status = StatusUpdated
		}
		result = append(result, entry)
	}
	return result
}

func compareKind(kind domain.Kind, before, after []domain.TargetPreset) Kind {
	result := Kind{Kind: kind, Before: len(before), Counts: map[Status]int{}}
	existing := map[string]domain.TargetPreset{}
	for _, preset := range before {
		existing[preset.Name] = preset
	}
	for _, preset := range after {
		entry := comparePreset(preset, existing)
		result.Counts[entry.Status]++
		if len(entry.LostPrinters) > 0 {
			result.Narrowed++
		}
		result.Presets = append(result.Presets, entry)
	}
	slices.SortFunc(result.Presets, func(a, b Preset) int { return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Name, b.Name)) })
	result.Groups = groups(result.Presets)
	result.Changed = frequencies(result.Presets, func(preset Preset) []domain.Change { return preset.Changes })
	result.NewlySet = frequencies(result.Presets, func(preset Preset) []domain.Change { return preset.NewlySet })
	return result
}

func comparePreset(preset domain.TargetPreset, existing map[string]domain.TargetPreset) Preset {
	entry := Preset{Name: preset.Name, Group: preset.Group, Sources: preset.Sources, Printers: len(preset.Printers), Status: StatusNew}
	old, found := existing[preset.Name]
	if !found {
		return entry
	}
	entry.Status = StatusUpdated
	if preset.CarriedOver {
		entry.Status = StatusKept
	}
	for _, printer := range old.Printers {
		if !slices.Contains(preset.Printers, printer) {
			entry.LostPrinters = append(entry.LostPrinters, printer)
		}
	}
	keys := maps.Clone(old.Settings)
	maps.Copy(keys, preset.Settings)
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if _, known := schema.OrcaSlicer[key]; !known || isLabel(key) {
			continue
		}
		change := domain.Change{Setting: key, Before: text(old.Settings[key]), After: text(preset.Settings[key])}
		switch {
		case equivalent(key, change.Before, change.After):
		case change.Before == unset:
			entry.NewlySet = append(entry.NewlySet, change)
		default:
			entry.Changes = append(entry.Changes, change)
		}
	}
	return entry
}

func isLabel(key string) bool {
	return strings.HasSuffix(key, "_settings_id") || strings.HasSuffix(key, "_extruder_variant")
}

func equivalent(key, before, after string) bool {
	plain := func(value string) string {
		if strings.HasPrefix(schema.OrcaSlicer[key].Type, percentType) {
			value = strings.ReplaceAll(value, "%", "")
		}
		return cmp.Or(toggles[value], value)
	}
	return plain(before) == plain(after)
}

func text(values []string) string {
	normalized := make([]string, len(values))
	for i, value := range values {
		normalized[i] = normalize(value)
	}
	if len(slices.Compact(slices.Clone(normalized))) == 1 {
		normalized = normalized[:1]
	}
	return cmp.Or(strings.Join(normalized, valueSeparator), unset)
}

func normalize(value string) string {
	if parsed, err := strconv.ParseFloat(value, 64); err == nil {
		return domain.FormatNumber(parsed)
	}
	lines := strings.Split(value, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func groups(presets []Preset) []Group {
	var result []Group
	for _, preset := range presets {
		if len(preset.Changes) == 0 {
			continue
		}
		if len(result) == 0 || result[len(result)-1].Name != preset.Group {
			result = append(result, Group{Name: preset.Group})
		}
		group := &result[len(result)-1]
		group.Presets++
		for _, change := range preset.Changes {
			position := slices.IndexFunc(group.Changes, func(shared SharedChange) bool { return shared.Change == change })
			if position < 0 {
				position = len(group.Changes)
				group.Changes = append(group.Changes, SharedChange{Change: change})
			}
			group.Changes[position].Presets = append(group.Changes[position].Presets, preset.Name)
		}
	}
	for _, group := range result {
		slices.SortStableFunc(group.Changes, func(a, b SharedChange) int { return cmp.Compare(a.Setting, b.Setting) })
	}
	return result
}

func frequencies(presets []Preset, changes func(Preset) []domain.Change) []Frequency {
	examples := map[domain.Change]int{}
	settings := map[string]*Frequency{}
	for _, preset := range presets {
		for _, change := range changes(preset) {
			entry, found := settings[change.Setting]
			if !found {
				entry = &Frequency{Setting: change.Setting}
				settings[change.Setting] = entry
			}
			entry.Presets++
			examples[change]++
			if examples[change] > examples[entry.Example] {
				entry.Example = change
			}
		}
	}
	return slices.SortedFunc(func(yield func(Frequency) bool) {
		for _, entry := range settings {
			if !yield(*entry) {
				return
			}
		}
	}, func(a, b Frequency) int { return cmp.Or(b.Presets-a.Presets, cmp.Compare(a.Setting, b.Setting)) })
}
