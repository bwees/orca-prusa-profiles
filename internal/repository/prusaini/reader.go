package prusaini

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/condition"
	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
	"gopkg.in/ini.v1"
)

const (
	abstractPrefix     = "*"
	fffTechnology      = "FFF"
	thumbnailSuffix    = "_thumbnail.png"
	conditionSuffix    = "_condition"
	compatiblePrinters = "compatible_printers"
	compatiblePrints   = "compatible_prints"
)

type Reader struct{}

func New() *Reader { return &Reader{} }

func (r *Reader) Extension() string { return ".ini" }

func (r *Reader) Read(path string, scope domain.Scope) (domain.Bundle, error) {
	file, err := ini.LoadSources(ini.LoadOptions{
		IgnoreInlineComment:         true,
		IgnoreContinuation:          true,
		SkipUnrecognizableLines:     true,
		PreserveSurroundedQuote:     true,
		KeyValueDelimiters:          "=",
		SpaceBeforeInlineComment:    true,
		UnescapeValueDoubleQuotes:   false,
		AllowNonUniqueSections:      false,
		UnescapeValueCommentSymbols: false,
	}, path)
	if err != nil {
		return domain.Bundle{}, fmt.Errorf("read %s: %w", path, err)
	}
	document := document{sections: map[string]domain.Values{}, resolved: map[string]domain.Values{}}
	for _, section := range file.Sections() {
		values := domain.Values{}
		for _, key := range section.Keys() {
			values[key.Name()] = key.Value()
		}
		document.sections[section.Name()] = values
		document.names = append(document.names, section.Name())
	}
	bundle := domain.Bundle{
		Vendor:  document.sections["vendor"]["name"],
		Version: document.sections["vendor"]["config_version"],
	}
	excluded := map[string]bool{}
	for _, name := range document.names {
		id, isModel := strings.CutPrefix(name, "printer_model:")
		if !isModel {
			continue
		}
		model := readModel(id, document.sections[name], filepath.Dir(path))
		if model.Technology != fffTechnology || slices.Contains(scope.ExcludePrinterModels, id) {
			excluded[id] = true
			continue
		}
		bundle.Models = append(bundle.Models, model)
	}
	if bundle.Printers, err = document.presets(domain.KindPrinter); err != nil {
		return bundle, err
	}
	if bundle.Prints, err = document.presets(domain.KindPrint); err != nil {
		return bundle, err
	}
	if bundle.Filaments, err = document.presets(domain.KindFilament); err != nil {
		return bundle, err
	}
	bundle.Printers = slices.DeleteFunc(bundle.Printers, func(preset domain.Preset) bool {
		return excluded[preset.Values["printer_model"]] || preset.Values["printer_technology"] != fffTechnology
	})
	bundle.Filaments = slices.DeleteFunc(bundle.Filaments, func(preset domain.Preset) bool {
		return len(scope.FilamentVendors) > 0 && !slices.Contains(scope.FilamentVendors, preset.Values.Text("filament_vendor"))
	})
	if err := linkPresets(&bundle); err != nil {
		return bundle, err
	}
	return bundle, nil
}

func readModel(id string, values domain.Values, directory string) domain.Model {
	asset := func(key string) string {
		if values[key] == "" {
			return ""
		}
		return filepath.Join(directory, values[key])
	}
	thumbnail := asset("thumbnail")
	if thumbnail == "" {
		thumbnail = filepath.Join(directory, id+thumbnailSuffix)
	}
	return domain.Model{
		ID:               id,
		Name:             strings.ReplaceAll(values["name"], "&&", "&"),
		Family:           values["family"],
		Technology:       values["technology"],
		Variants:         values.Texts("variants"),
		BedModel:         asset("bed_model"),
		BedTexture:       asset("bed_texture"),
		Thumbnail:        thumbnail,
		DefaultMaterials: values.Texts("default_materials"),
	}
}

type document struct {
	names    []string
	sections map[string]domain.Values
	resolved map[string]domain.Values
}

func (d *document) resolve(section string) (domain.Values, error) {
	if values, found := d.resolved[section]; found {
		return values, nil
	}
	own, found := d.sections[section]
	if !found {
		return nil, fmt.Errorf("section %q does not exist", section)
	}
	kind, _, _ := strings.Cut(section, ":")
	values := domain.Values{}
	for _, parent := range own.Texts("inherits") {
		inherited, err := d.resolve(kind + ":" + parent)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", section, err)
		}
		maps.Copy(values, inherited)
	}
	delete(values, "renamed_from")
	maps.Copy(values, own)
	delete(values, "inherits")
	d.resolved[section] = values
	return values, nil
}

func (d *document) presets(kind domain.Kind) ([]domain.Preset, error) {
	var presets []domain.Preset
	for _, section := range d.names {
		name, matches := strings.CutPrefix(section, string(kind)+":")
		if !matches || strings.HasPrefix(name, abstractPrefix) {
			continue
		}
		values, err := d.resolve(section)
		if err != nil {
			return nil, err
		}
		values = maps.Clone(values)
		renamedFrom := values.Texts("renamed_from")
		delete(values, "renamed_from")
		presets = append(presets, domain.Preset{Kind: kind, Name: name, Values: values, RenamedFrom: renamedFrom})
	}
	return presets, nil
}

func linkPresets(bundle *domain.Bundle) error {
	printers := conditionCache{candidates: bundle.Printers, results: map[string][]string{}}
	for i := range bundle.Prints {
		names, err := printers.matching(bundle.Prints[i], compatiblePrinters)
		if err != nil {
			return err
		}
		bundle.Prints[i].Printers = names
	}
	bundle.Prints = withPrinters(bundle.Prints)
	prints := conditionCache{candidates: bundle.Prints, results: map[string][]string{}}
	for i := range bundle.Filaments {
		filament := &bundle.Filaments[i]
		names, err := printers.matching(*filament, compatiblePrinters)
		if err != nil {
			return err
		}
		filament.Printers = names
		if filament.Values.Text(compatiblePrints+conditionSuffix) == "" && len(filament.Values.Texts(compatiblePrints)) == 0 {
			continue
		}
		if filament.Prints, err = prints.matching(*filament, compatiblePrints); err != nil {
			return err
		}
	}
	bundle.Filaments = withPrinters(bundle.Filaments)
	for _, preset := range slices.Concat(bundle.Prints, bundle.Filaments) {
		delete(preset.Values, compatiblePrinters)
		delete(preset.Values, compatiblePrinters+conditionSuffix)
		delete(preset.Values, compatiblePrints)
	}
	return nil
}

func withPrinters(presets []domain.Preset) []domain.Preset {
	return slices.DeleteFunc(presets, func(preset domain.Preset) bool { return len(preset.Printers) == 0 })
}

type conditionCache struct {
	candidates []domain.Preset
	results    map[string][]string
}

func (c *conditionCache) matching(preset domain.Preset, key string) ([]string, error) {
	if names := preset.Values.Texts(key); len(names) > 0 {
		return slices.DeleteFunc(names, func(name string) bool {
			return !slices.ContainsFunc(c.candidates, func(candidate domain.Preset) bool { return candidate.Name == name })
		}), nil
	}
	source := preset.Values.Text(key + conditionSuffix)
	if names, found := c.results[source]; found {
		return names, nil
	}
	names := []string{}
	for _, candidate := range c.candidates {
		compatible, err := condition.Evaluate(source, environment{values: candidate.Values})
		if err != nil {
			return nil, fmt.Errorf("condition of %q for %q: %w", preset.Name, candidate.Name, err)
		}
		if compatible {
			names = append(names, candidate.Name)
		}
	}
	c.results[source] = names
	return names, nil
}

type environment struct{ values domain.Values }

func (e environment) Lookup(name string, index int) (any, error) {
	if name == "num_extruders" {
		return float64(len(e.values.List("nozzle_diameter"))), nil
	}
	option, known := schema.PrusaSlicer[name]
	if !known {
		return nil, fmt.Errorf("unknown variable %q", name)
	}
	raw, found := e.values[name]
	if !found && option.Default != nil {
		raw = *option.Default
	}
	if option.IsText() {
		return domain.Unescape(raw), nil
	}
	if option.IsList() {
		items := domain.Values{name: raw}.List(name)
		if index == condition.NoIndex || index >= len(items) {
			index = 0
		}
		if len(items) == 0 {
			return nil, fmt.Errorf("variable %q is empty", name)
		}
		raw = items[index]
	}
	value, _, err := domain.ParseNumber(raw)
	return value, err
}

func (e environment) Call(function string, _ *condition.Expression) (bool, error) {
	return false, fmt.Errorf("unknown function %q", function)
}
