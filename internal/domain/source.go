package domain

import (
	"slices"
	"strings"
)

type Kind string

const (
	KindPrinter  Kind = "printer"
	KindPrint    Kind = "print"
	KindFilament Kind = "filament"
)

type Values map[string]string

type Preset struct {
	Kind        Kind
	Name        string
	Values      Values
	RenamedFrom []string
	Printers    []string
	Prints      []string
}

type Model struct {
	ID               string
	Name             string
	Family           string
	Technology       string
	Variants         []string
	BedModel         string
	BedTexture       string
	Thumbnail        string
	DefaultMaterials []string
}

type Bundle struct {
	Vendor    string
	Version   string
	Models    []Model
	Printers  []Preset
	Prints    []Preset
	Filaments []Preset
}

type Scope struct {
	ExcludePrinterModels []string `yaml:"exclude_printer_models"`
	FilamentVendors      []string `yaml:"filament_vendors"`
}

func (p Preset) Product() string {
	product, _, _ := strings.Cut(p.Name, "@")
	return strings.TrimSpace(product)
}

func (p Preset) usableWith(filament Preset) bool {
	return len(filament.Prints) == 0 || slices.Contains(filament.Prints, p.Name)
}

func (b Bundle) DefaultFilament(printer Preset) (Preset, bool) {
	return defaultPreset(b.Filaments, printer, []string{strings.Join(printer.Values.Texts("default_filament_profile"), "")})
}

func (b Bundle) DefaultPrint(printer, filament Preset) (Preset, bool) {
	names := []string{printer.Values.Text("default_print_profile")}
	for _, other := range b.Printers {
		if other.Values["printer_variant"] == printer.Values["printer_variant"] {
			names = append(names, other.Values.Text("default_print_profile"))
		}
	}
	prints := slices.DeleteFunc(slices.Clone(b.Prints), func(print Preset) bool { return !print.usableWith(filament) })
	return defaultPreset(prints, printer, names)
}

func defaultPreset(presets []Preset, printer Preset, names []string) (Preset, bool) {
	wanted := Preset{Name: names[0]}
	firstWord, _, _ := strings.Cut(names[0], " ")
	matchers := []func(Preset) bool{
		func(preset Preset) bool { return preset.Name == wanted.Name },
		func(preset Preset) bool { return preset.Product() == wanted.Product() },
	}
	for _, name := range names[1:] {
		matchers = append(matchers, func(preset Preset) bool { return preset.Name == name })
	}
	for _, matches := range append(matchers,
		func(preset Preset) bool { return strings.HasPrefix(preset.Name, firstWord+" ") },
		func(Preset) bool { return true },
	) {
		index := slices.IndexFunc(presets, func(preset Preset) bool {
			return slices.Contains(preset.Printers, printer.Name) && matches(preset)
		})
		if index >= 0 {
			return presets[index], true
		}
	}
	return Preset{}, false
}
