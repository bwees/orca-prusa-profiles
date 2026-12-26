package domain

import "slices"

type Settings map[string][]string

func (s Settings) Set(key string, values ...string) { s[key] = values }

func (s Settings) First(key string) string {
	if len(s[key]) == 0 {
		return ""
	}
	return s[key][0]
}

func (s Settings) Equal(other Settings) bool {
	if len(s) != len(other) {
		return false
	}
	for key, values := range s {
		others, found := other[key]
		if !found || !slices.Equal(values, others) {
			return false
		}
	}
	return true
}

type TargetPreset struct {
	Name        string
	Group       string
	Sources     []string
	Settings    Settings
	RenamedFrom []string
	Printers    []string
	Prints      []string
	CarriedOver bool
}

type TargetModel struct {
	Name             string
	Source           string
	Family           string
	Nozzles          []string
	BedModel         string
	BedTexture       string
	Cover            string
	DefaultMaterials []string
}

type Library struct {
	Vendor    string
	Version   string
	Models    []TargetModel
	Printers  []TargetPreset
	Prints    []TargetPreset
	Filaments []TargetPreset
}

func (l Library) Presets(kind Kind) []TargetPreset {
	switch kind {
	case KindPrinter:
		return l.Printers
	case KindPrint:
		return l.Prints
	default:
		return l.Filaments
	}
}

func (l Library) Links() []Link {
	var links []Link
	for _, kind := range []Kind{KindPrinter, KindPrint, KindFilament} {
		for _, preset := range l.Presets(kind) {
			for _, source := range preset.Sources {
				links = append(links, Link{Kind: kind, Source: source, Target: preset.Name})
			}
		}
	}
	return links
}
