package orcatree

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (r *Repository) Read(directory, vendor string) (domain.Library, error) {
	library := domain.Library{Vendor: vendor}
	index, err := readJSON[map[string]any](filepath.Join(directory, vendor+fileExtension))
	if err != nil {
		return library, err
	}
	library.Version = first(index["version"])
	for _, entry := range entries(index[modelList]) {
		model, err := readModel(filepath.Join(directory, vendor), entry.SubPath)
		if err != nil {
			return library, err
		}
		library.Models = append(library.Models, model)
	}
	for _, layout := range layouts {
		presets, err := readPresets(filepath.Join(directory, vendor), entries(index[layout.list]))
		if err != nil {
			return library, err
		}
		switch layout.kind {
		case domain.KindPrinter:
			library.Printers = presets
		case domain.KindPrint:
			library.Prints = presets
		default:
			library.Filaments = presets
		}
	}
	return library, nil
}

func first(value any) string {
	if texts := textList(value); len(texts) > 0 {
		return texts[0]
	}
	return ""
}

func entries(value any) []indexEntry {
	items, _ := value.([]any)
	result := make([]indexEntry, 0, len(items))
	for _, item := range items {
		fields, _ := item.(map[string]any)
		result = append(result, indexEntry{Name: first(fields["name"]), SubPath: first(fields["sub_path"])})
	}
	return result
}

func readModel(directory, path string) (domain.TargetModel, error) {
	content, err := readJSON[map[string]any](filepath.Join(directory, path))
	if err != nil {
		return domain.TargetModel{}, err
	}
	asset := func(key string) string {
		if first(content[key]) == "" {
			return ""
		}
		return filepath.Join(directory, first(content[key]))
	}
	name := first(content[fieldName])
	return domain.TargetModel{
		Name:             name,
		Family:           first(content["family"]),
		Nozzles:          strings.Split(first(content["nozzle_diameter"]), listSeparator),
		BedModel:         asset("bed_model"),
		BedTexture:       asset("bed_texture"),
		Cover:            filepath.Join(directory, name+coverSuffix),
		DefaultMaterials: strings.Split(first(content["default_materials"]), listSeparator),
	}, nil
}

func readPresets(directory string, entries []indexEntry) ([]domain.TargetPreset, error) {
	resolved := map[string]map[string]any{}
	var presets []domain.TargetPreset
	for _, entry := range entries {
		own, err := readJSON[map[string]any](filepath.Join(directory, entry.SubPath))
		if err != nil {
			return nil, err
		}
		values := map[string]any{}
		if parent := first(own[fieldInherits]); parent != "" {
			inherited, found := resolved[parent]
			if !found {
				return nil, fmt.Errorf("%s: parent %q does not exist", entry.Name, parent)
			}
			maps.Copy(values, inherited)
		}
		delete(values, fieldRenamed)
		maps.Copy(values, own)
		resolved[entry.Name] = values
		if first(own[fieldInstance]) != instantiated {
			continue
		}
		settings := domain.Settings{}
		for key, value := range values {
			if _, known := schema.OrcaSlicer[key]; known {
				settings[key] = textList(value)
			}
		}
		delete(settings, fieldPrinters)
		delete(settings, fieldPrints)
		delete(settings, fieldInherits)
		presets = append(presets, domain.TargetPreset{
			Name:        entry.Name,
			Settings:    settings,
			Printers:    textList(values[fieldPrinters]),
			Prints:      textList(values[fieldPrints]),
			RenamedFrom: renamed(own[fieldRenamed]),
		})
	}
	return presets, nil
}

func renamed(value any) []string {
	var names []string
	for _, text := range textList(value) {
		for name := range strings.SplitSeq(text, listSeparator) {
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}
