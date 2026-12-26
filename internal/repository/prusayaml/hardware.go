package prusayaml

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/condition"
	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	assetsDirectory = "assets"
	highFlowPrefix  = "HF"
	optionNozzle    = "nozzle_diameter"
	optionHighFlow  = "nozzle_high_flow"
	printerPrefix   = "printer."
	toolPrefix      = "tool."
	feederPrefix    = "feeder."
	sheetPrefix     = "sheet."
	printPrefix     = "print."
)

type features map[string]struct {
	Default any `yaml:"default"`
}

func (f features) defaults() map[string]any {
	values := make(map[string]any, len(f))
	for name, definition := range f {
		values[name] = definition.Default
	}
	return values
}

type identity struct {
	BaseModel string `yaml:"base_model"`
	Model     string `yaml:"model"`
}

type visual struct {
	BedModel   string `yaml:"bed_model"`
	BedTexture string `yaml:"bed_texture"`
	Thumbnail  string `yaml:"thumbnail"`
}

type part struct {
	ID           string   `yaml:"id"`
	Name         string   `yaml:"name"`
	Technology   string   `yaml:"technology"`
	Condition    string   `yaml:"condition"`
	Type         string   `yaml:"type"`
	Model        identity `yaml:"model"`
	LegacyModels []string `yaml:"legacy_printer_model"`
	ToolCount    int      `yaml:"tool_count"`
	SlotCount    int      `yaml:"slot_count"`
	Features     features `yaml:"features"`
	Visual       visual   `yaml:"visual"`
}

type configuration struct {
	ID           string         `yaml:"id"`
	Printer      string         `yaml:"printer"`
	LegacyModels []string       `yaml:"legacy_printer_model"`
	ToolCount    int            `yaml:"tool_count"`
	Features     map[string]any `yaml:"features"`
	Sheet        string         `yaml:"sheet"`
	Visual       visual         `yaml:"visual"`
	Feeders      []struct {
		ID string `yaml:"feeder"`
	} `yaml:"feeders"`
}

type vendorInfo struct {
	Name     string `yaml:"name"`
	Version  string `yaml:"version"`
	Features struct {
		Printer features            `yaml:"printer"`
		Tool    features            `yaml:"tool"`
		Sheet   features            `yaml:"sheet"`
		Presets map[string]features `yaml:"presets"`
	} `yaml:"features"`
	Families []struct {
		Label     string `yaml:"label"`
		BaseModel string `yaml:"base_model"`
	} `yaml:"printer_families"`
}

type vendor struct {
	info           vendorInfo
	parts          map[string][]part
	configurations []configuration
}

type machine struct {
	model     domain.Model
	toolCount int
	slotCount int
	tools     []tool
	scope     variables
}

type tool struct {
	id       string
	variant  string
	features map[string]any
}

func (v *vendor) find(kind, id string) (part, error) {
	index := slices.IndexFunc(v.parts[kind], func(candidate part) bool { return candidate.ID == id })
	if index < 0 {
		return part{}, fmt.Errorf("%s %q does not exist", kind, id)
	}
	return v.parts[kind][index], nil
}

func (v *vendor) machine(config configuration, directory string) (machine, error) {
	printer, err := v.find(kindPrinter, config.Printer)
	if err != nil {
		return machine{}, err
	}
	sheet, err := v.find(kindSheet, config.Sheet)
	if err != nil {
		return machine{}, err
	}
	toolCount := cmp.Or(config.ToolCount, printer.ToolCount, 1)
	result := machine{model: v.model(printer, config, directory), toolCount: toolCount, slotCount: toolCount}
	if toolCount > 1 {
		result.model.Name += fmt.Sprintf(" %dT", toolCount)
	}
	var feeder part
	for _, reference := range config.Feeders {
		if feeder, err = v.find(kindFeeder, reference.ID); err != nil {
			return machine{}, err
		}
		result.model.Name += " " + feeder.Name
		result.slotCount += feeder.SlotCount - 1
	}
	result.scope = variables{}.
		with(printerPrefix, map[string]any{"model": printer.Model.Model, "base_model": printer.Model.BaseModel}).
		with(printerPrefix, v.info.Features.Printer.defaults()).
		with(printerPrefix, printer.Features.defaults()).
		with(printerPrefix, config.Features).
		with(printerPrefix, map[string]any{"tool_count": float64(toolCount)}).
		with(feederPrefix, map[string]any{
			"model":       feeder.Model.Model,
			"base_model":  feeder.Model.BaseModel,
			"single_mode": len(config.Feeders) == 0,
		}).
		with(sheetPrefix, v.info.Features.Sheet.defaults()).
		with(sheetPrefix, sheet.Features.defaults()).
		with(sheetPrefix, map[string]any{"type": sheet.Type})
	if result.tools, err = v.compatibleTools(result.scope); err != nil {
		return machine{}, err
	}
	for _, tool := range result.tools {
		result.model.Variants = append(result.model.Variants, tool.variant)
	}
	return result, nil
}

func (v *vendor) model(printer part, config configuration, directory string) domain.Model {
	asset := func(choices ...string) string {
		file := cmp.Or(choices...)
		if file == "" {
			return ""
		}
		return filepath.Join(directory, assetsDirectory, file)
	}
	model := domain.Model{
		ID:         slices.Concat(config.LegacyModels, printer.LegacyModels, []string{printer.ID})[0],
		Name:       printer.Name,
		Technology: printer.Technology,
		BedModel:   asset(config.Visual.BedModel, printer.Visual.BedModel),
		BedTexture: asset(config.Visual.BedTexture, printer.Visual.BedTexture),
		Thumbnail:  asset(config.Visual.Thumbnail, printer.Visual.Thumbnail),
	}
	for _, family := range v.info.Families {
		if family.BaseModel == printer.Model.BaseModel {
			model.Family = family.Label
		}
	}
	return model
}

func (v *vendor) compatibleTools(scope variables) ([]tool, error) {
	var tools []tool
	for _, candidate := range v.parts[kindTool] {
		fits, err := condition.Evaluate(candidate.Condition, &evaluation{scope: scope, reads: variables{}})
		if err != nil {
			return nil, fmt.Errorf("tool %q: %w", candidate.ID, err)
		}
		if !fits {
			continue
		}
		features := v.info.Features.Tool.defaults()
		maps.Copy(features, candidate.Features.defaults())
		variant := serialize("", features[optionNozzle])
		if features[optionHighFlow] == true {
			variant = highFlowPrefix + variant
		}
		tools = append(tools, tool{id: candidate.ID, variant: variant, features: features})
	}
	return tools, nil
}
