package orcatree

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	coverSuffix     = "_cover.png"
	carriedSuffix   = "_carried"
	partialSuffix   = ".partial"
	versionTemplate = "%s.%02d"
)

var separators = regexp.MustCompile(`[^a-z0-9.+]+`)

type node struct {
	name     string
	parent   string
	settings domain.Settings
	preset   *domain.TargetPreset
}

func (r *Repository) Write(directory string, library domain.Library) error {
	final := filepath.Join(directory, library.Vendor)
	target := final + partialSuffix
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	index := document{
		{"name", library.Vendor},
		{"version", library.Version},
		{"force_update", "0"},
		{"description", library.Vendor + " configurations"},
	}
	models, err := writeModels(target, library.Models)
	if err != nil {
		return err
	}
	index = append(index, field{modelList, models})
	for _, layout := range layouts {
		entries, err := writePresets(target, layout, library.Presets(layout.kind))
		if err != nil {
			return err
		}
		index = append(index, field{layout.list, entries})
	}
	if err := os.RemoveAll(final); err != nil {
		return err
	}
	if err := os.Rename(target, final); err != nil {
		return err
	}
	return writeJSON(filepath.Join(directory, library.Vendor+fileExtension), index)
}

func NextVersion(version string) (string, error) {
	position := strings.LastIndex(version, ".")
	build, err := strconv.Atoi(version[position+1:])
	if err != nil {
		return "", fmt.Errorf("version %q: %w", version, err)
	}
	return fmt.Sprintf(versionTemplate, version[:position], build+1), nil
}

func writeModels(directory string, models []domain.TargetModel) ([]indexEntry, error) {
	entries := make([]indexEntry, len(models))
	for i, model := range models {
		bedModel, err := copyAsset(directory, model.BedModel)
		if err != nil {
			return nil, err
		}
		bedTexture, err := copyAsset(directory, model.BedTexture)
		if err != nil {
			return nil, err
		}
		if err := copyFile(model.Cover, filepath.Join(directory, model.Name+coverSuffix)); err != nil {
			return nil, err
		}
		entries[i] = indexEntry{Name: model.Name, SubPath: "machine/" + model.Name + fileExtension}
		content := document{
			{fieldType, modelType},
			{fieldName, model.Name},
			{"nozzle_diameter", strings.Join(model.Nozzles, listSeparator)},
			{"machine_tech", "FFF"},
			{"family", model.Family},
			{"bed_model", bedModel},
			{"bed_texture", bedTexture},
			{"hotend_model", ""},
			{"default_materials", strings.Join(model.DefaultMaterials, listSeparator)},
		}
		if err := os.MkdirAll(filepath.Join(directory, "machine"), folderPermission); err != nil {
			return nil, err
		}
		if err := writeJSON(filepath.Join(directory, entries[i].SubPath), content); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

func copyAsset(directory, asset string) (string, error) {
	if asset == "" {
		return "", nil
	}
	name := filepath.Base(asset)
	return name, copyFile(asset, filepath.Join(directory, name))
}

func writePresets(directory string, layout layout, presets []domain.TargetPreset) ([]indexEntry, error) {
	if err := os.MkdirAll(filepath.Join(directory, layout.folder), folderPermission); err != nil {
		return nil, err
	}
	nodes := buildTree(layout, presets)
	entries := make([]indexEntry, len(nodes))
	for i, node := range nodes {
		entries[i] = indexEntry{Name: node.name, SubPath: layout.folder + "/" + node.name + fileExtension}
		if err := writeJSON(filepath.Join(directory, entries[i].SubPath), node.document(layout)); err != nil {
			return nil, err
		}
	}
	return entries, nil
}

func (n node) document(layout layout) document {
	instance := notInstantiated
	if n.preset != nil {
		instance = instantiated
	}
	content := document{{fieldType, layout.folder}, {fieldName, n.name}}
	if n.preset != nil && len(n.preset.RenamedFrom) > 0 {
		content = append(content, field{fieldRenamed, strings.Join(n.preset.RenamedFrom, listSeparator)})
	}
	if n.parent != "" {
		content = append(content, field{fieldInherits, n.parent})
	}
	content = append(content, field{fieldFrom, systemOrigin}, field{fieldInstance, instance})
	if n.preset != nil {
		if len(n.preset.Printers) > 0 {
			content = append(content, field{fieldPrinters, n.preset.Printers})
		}
		if len(n.preset.Prints) > 0 {
			content = append(content, field{fieldPrints, n.preset.Prints})
		}
	}
	return append(content, settingFields(n.settings)...)
}

func buildTree(layout layout, presets []domain.TargetPreset) []node {
	var nodes []node
	for _, carried := range []bool{false, true} {
		var family []domain.TargetPreset
		for _, preset := range presets {
			if preset.CarriedOver == carried {
				family = append(family, preset)
			}
		}
		if len(family) == 0 {
			continue
		}
		root := layout.root
		if carried {
			root += carriedSuffix
		}
		nodes = append(nodes, familyTree(layout, root, family)...)
	}
	return nodes
}

func familyTree(layout layout, root string, presets []domain.TargetPreset) []node {
	common := majority(presets)
	nodes := []node{{name: root, settings: common}}
	var groups []string
	members := map[string][]domain.TargetPreset{}
	for _, preset := range presets {
		if members[preset.Group] == nil {
			groups = append(groups, preset.Group)
		}
		members[preset.Group] = append(members[preset.Group], preset)
	}
	for _, group := range groups {
		parent, base := root, common
		if len(members[group]) > 1 {
			parent = strings.Replace(root, "common", strings.Trim(separators.ReplaceAllString(strings.ToLower(group), "_"), "_"), 1)
			base = majority(members[group])
			nodes = append(nodes, node{name: parent, parent: root, settings: difference(base, common)})
		}
		for i := range members[group] {
			preset := &members[group][i]
			nodes = append(nodes, node{name: preset.Name, parent: parent, settings: difference(preset.Settings, base), preset: preset})
		}
	}
	return nodes
}

func majority(presets []domain.TargetPreset) domain.Settings {
	common := domain.Settings{}
	for key := range presets[0].Settings {
		votes := map[string]int{}
		var best []string
		present := 0
		for _, preset := range presets {
			values, found := preset.Settings[key]
			if !found {
				break
			}
			present++
			vote := strings.Join(values, "\x00")
			votes[vote]++
			if best == nil || votes[vote] > votes[strings.Join(best, "\x00")] {
				best = values
			}
		}
		if present == len(presets) {
			common[key] = best
		}
	}
	return common
}

func difference(settings, base domain.Settings) domain.Settings {
	changed := domain.Settings{}
	for key, values := range settings {
		if inherited, found := base[key]; !found || !slices.Equal(inherited, values) {
			changed[key] = values
		}
	}
	return changed
}

func (r *Repository) WriteFlat(path string, kind domain.Kind, preset domain.TargetPreset) error {
	index := slices.IndexFunc(layouts, func(layout layout) bool { return layout.kind == kind })
	content := document{{fieldType, layouts[index].folder}, {fieldName, preset.Name}, {fieldFrom, systemOrigin}, {fieldInstance, instantiated}}
	if len(preset.Printers) > 0 {
		content = append(content, field{fieldPrinters, preset.Printers})
	}
	return writeJSON(path, append(content, settingFields(preset.Settings)...))
}
