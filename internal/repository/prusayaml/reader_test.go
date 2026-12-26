package prusayaml

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	singleNozzle = "Solo 0.4 nozzle"
	singleLarge  = "Solo 0.6HF nozzle"
	doubleNozzle = "Solo 2T 0.4 nozzle"
	doubleLarge  = "Solo 2T 0.6HF nozzle"
	feederNozzle = "Solo MMU 0.4 nozzle"
)

const vendorFixture = `
kind: vendor
name: Test Vendor
version: 1.2.3
features:
  printer:
    supports_large: {default: false}
  tool:
    nozzle_diameter: {default: 0.4}
    nozzle_high_flow: {default: false}
printer_families:
  - {label: Family, base_model: BASE}
---
kind: printer
technology: FFF
name: Solo
id: SOLO
model: {base_model: BASE, model: SOLO}
features:
  supports_large: {default: true}
visual: {bed_model: bed.stl, thumbnail: solo.svg}
---
kind: tool
id: '0.4'
---
kind: tool
id: 0.6HF
condition: printer.supports_large and feeder.single_mode
features:
  nozzle_diameter: {default: 0.6}
  nozzle_high_flow: {default: true}
---
kind: feeder
id: mmu
name: MMU
model: {base_model: MMU3, model: MMU3}
slot_count: 5
---
kind: sheet
id: satin
type: satin
---
kind: printer_config
id: single
printer: SOLO
legacy_printer_model: [SOLO1, SOLO1OLD]
sheet: satin
---
kind: printer_config
id: double
printer: SOLO
legacy_printer_model: [SOLO2]
tool_count: 2
sheet: satin
visual: {thumbnail: double.svg}
---
kind: printer_config
id: feeder
printer: SOLO
feeders:
  - {feeder: mmu, address: [0]}
sheet: satin
`

const printerFixture = `
kind: printer
name: Solo
values: {default_print: 0.20mm, extruder_offset: ['0x0']}
`

const printFixture = `
kind: print
name: 0.20mm @BASE
values: {layer_height: 0.2}
`

const toolPrintFixture = `
kind: tool_print
name: no tool
`

func read(t *testing.T, scope domain.Scope, presets ...string) (domain.Bundle, error) {
	t.Helper()
	directory := t.TempDir()
	path := filepath.Join(directory, "vendor.yaml")
	require.NoError(t, os.WriteFile(path, []byte(vendorFixture), 0o600))
	for i, preset := range presets {
		file := filepath.Join(directory, "preset-"+string(rune('a'+i))+".yaml")
		require.NoError(t, os.WriteFile(file, []byte(preset), 0o600))
	}
	return New().Read(path, scope)
}

func readFilaments(t *testing.T, filaments string) []domain.Preset {
	t.Helper()
	bundle, err := read(t, domain.Scope{}, printerFixture, printFixture, toolPrintFixture, filaments)
	require.NoError(t, err)
	return bundle.Filaments
}

func valuesFor(t *testing.T, presets []domain.Preset, printer string) map[string]domain.Values {
	t.Helper()
	values := map[string]domain.Values{}
	for _, preset := range presets {
		for _, name := range preset.Printers {
			if name == printer {
				require.NotContains(t, values, preset.Name)
				values[preset.Name] = preset.Values
			}
		}
	}
	return values
}

func TestReadEnumeratesHardware(t *testing.T) {
	bundle, err := read(t, domain.Scope{}, printerFixture, printFixture, toolPrintFixture)
	require.NoError(t, err)

	assert.Equal(t, "Test Vendor", bundle.Vendor)
	assert.Equal(t, "1.2.3", bundle.Version)
	require.Len(t, bundle.Models, 3)
	double := bundle.Models[1]
	assert.Equal(t, "SOLO2", double.ID)
	assert.Equal(t, "Solo 2T", double.Name)
	assert.Equal(t, "Family", double.Family)
	assert.Equal(t, []string{"0.4", "HF0.6"}, double.Variants)
	assert.Equal(t, "bed.stl", filepath.Base(double.BedModel))
	assert.Equal(t, "double.svg", filepath.Base(double.Thumbnail))
	assert.Equal(t, "SOLO", bundle.Models[2].ID)

	printers := map[string]domain.Values{}
	for _, printer := range bundle.Printers {
		printers[printer.Name] = printer.Values
	}
	require.Len(t, printers, 5)
	assert.Equal(t, "0.4,0.4,0.4,0.4,0.4", printers[feederNozzle]["nozzle_diameter"])
	assert.Equal(t, domain.Values{
		"printer_technology":    "FFF",
		"printer_model":         "SOLO2",
		"printer_variant":       "HF0.6",
		"nozzle_diameter":       "0.6,0.6",
		"nozzle_high_flow":      "1,1",
		"extruder_offset":       "0x0,0x0",
		"default_print_profile": "0.20mm @BASE",
	}, printers[doubleLarge])
}

func TestDeriveNameKeepsParentTags(t *testing.T) {
	for _, test := range []struct{ name, parent, expected string }{
		{"X@C", "A@B", "X@C@B"},
		{"X", "A@B", "X@B"},
		{"X", "A", "X"},
		{"", "A", "A"},
		{"A", "", "A"},
		{"X@B", "A@B", "X@B"},
		{"X@B@D", "A@B@C", "X@D@B@C"},
	} {
		assert.Equal(t, test.expected, deriveName(test.name, test.parent))
	}
}

func TestInheritsApplyInOrderAndMultiplyVariants(t *testing.T) {
	filaments := readFilaments(t, `
kind: filament
id: '*first*'
values: {temperature: 200, max_fan_speed: 10, min_fan_speed: 1}
---
kind: filament
id: '*second*'
values: {temperature: 210, max_fan_speed: 20}
variants:
  - {name: '*second*@A', values: {bed_temperature: 60}}
  - {name: '*second*@B', values: {bed_temperature: 70}}
---
kind: filament
name: PLA
inherits: ['*first*', '*second*']
values: {temperature: 220}
`)

	assert.Equal(t, map[string]domain.Values{
		"PLA@A": {"temperature": "220", "max_fan_speed": "20", "min_fan_speed": "1", "bed_temperature": "60"},
		"PLA@B": {"temperature": "220", "max_fan_speed": "20", "min_fan_speed": "1", "bed_temperature": "70"},
	}, valuesFor(t, filaments, singleNozzle))
}

func TestUnconditionalInheritsApplyThePathOfANestedNode(t *testing.T) {
	filaments := readFilaments(t, `
kind: filament
id: '*base*'
values: {temperature: 200, max_fan_speed: 10}
variants:
  - id: hot
    condition: tool.nozzle_diameter == 9
    values: {temperature: 250}
    variants:
      - {id: hotter, values: {temperature: 300}}
---
kind: filament
variants:
  - name: PLA
    unconditional_inherits: [hot]
    values: {max_fan_speed: 30}
`)

	assert.Equal(t, map[string]domain.Values{
		"PLA": {"temperature": "250", "max_fan_speed": "30"},
	}, valuesFor(t, filaments, singleNozzle))
}

func TestMatchModeSelectsVariants(t *testing.T) {
	const variants = `
variants:
  - {condition: tool.nozzle_diameter > 0.3, name: A}
  - {condition: any_tool(tool.nozzle_diameter == 0.4), name: B}
  - {name: C}
`
	for mode, expected := range map[string][]string{"first_match": {"A"}, "all_matches": {"A", "B", "C"}} {
		t.Run(mode, func(t *testing.T) {
			filaments := readFilaments(t, "kind: filament\nid: root\nmatch_mode: "+mode+variants)
			names := []string{}
			for name := range valuesFor(t, filaments, singleNozzle) {
				names = append(names, name)
			}
			assert.ElementsMatch(t, expected, names)
		})
	}
}

func TestConditionsAndAbstractNamesHidePresets(t *testing.T) {
	filaments := readFilaments(t, `
kind: filament
id: '*large*'
name: '*large*'
condition: tool.nozzle_high_flow
---
{kind: filament, name: Inherited, inherits: ['*large*']}
---
{kind: filament, name: Replaced, inherits: ['*large*'], condition: feeder.single_mode}
`)

	assert.Equal(t, map[string]domain.Values{"Replaced": {}}, valuesFor(t, filaments, singleNozzle))
	assert.Equal(t, map[string]domain.Values{"Inherited": {}, "Replaced": {}}, valuesFor(t, filaments, singleLarge))
	assert.Empty(t, valuesFor(t, filaments, feederNozzle))
}

func TestUnknownVariableIsAnError(t *testing.T) {
	_, err := read(t, domain.Scope{}, printerFixture, printFixture, toolPrintFixture,
		"{kind: filament, name: PLA, condition: printer.missing}")
	assert.ErrorContains(t, err, `unknown variable "printer.missing"`)
}

func TestToolPrintOverridesPrint(t *testing.T) {
	bundle, err := read(t, domain.Scope{}, printerFixture, `
kind: print
id: root
match_mode: all_matches
values: {default_tool_print: 0.20mm SPEED, perimeters: 2, retract_length: 0.7}
variants:
  - {name: 0.10mm, values: {layer_height: 0.1}}
  - {name: 0.20mm, values: {layer_height: 0.2}}
`, `
kind: tool_print
id: root
match_mode: all_matches
condition: print.layer_height == 0.2 and printer.tool_count > 1
variants:
  - {name: 0.20mm QUALITY, values: {perimeters: 3}}
  - {name: 0.20mm SPEED @2T, values: {retract_length: 0.8}}
`)
	require.NoError(t, err)

	assert.Equal(t, map[string]domain.Values{
		"0.10mm": withDefaults(domain.Values{"layer_height": "0.1", "perimeters": "2"}),
		"0.20mm": withDefaults(domain.Values{"layer_height": "0.2", "perimeters": "2"}),
	}, valuesFor(t, bundle.Prints, singleNozzle))
	assert.Equal(t, map[string]domain.Values{
		"0.20mm QUALITY":   withDefaults(domain.Values{"layer_height": "0.2", "perimeters": "3", "retract_length": "0.7"}),
		"0.20mm SPEED @2T": withDefaults(domain.Values{"layer_height": "0.2", "perimeters": "2"}),
	}, valuesFor(t, bundle.Prints, doubleNozzle))
	for _, printer := range bundle.Printers {
		if printer.Name == doubleNozzle {
			assert.Equal(t, "0.20mm SPEED @2T", printer.Values["default_print_profile"])
			assert.Equal(t, "0.8,0.8", printer.Values["retract_length"])
		}
	}
}

func TestPresetsSplitByDistinctValues(t *testing.T) {
	filaments := readFilaments(t, `
kind: filament
name: PLA
values: {temperature: 200}
variants:
  - {condition: tool.nozzle_high_flow, values: {temperature: 230}}
`)

	require.Len(t, filaments, 2)
	assert.Equal(t, []string{singleNozzle, doubleNozzle, feederNozzle}, filaments[0].Printers)
	assert.Equal(t, []string{singleLarge, doubleLarge}, filaments[1].Printers)
	assert.Empty(t, filaments[0].Prints)
}

func TestFilamentsSplitByPrintWhenTheyReadTheLayerHeight(t *testing.T) {
	bundle, err := read(t, domain.Scope{}, printerFixture, printFixture+"---\n{kind: print, name: 0.10mm, values: {layer_height: 0.1}}\n", toolPrintFixture, `
kind: filament
name: PLA
values: {temperature: 200}
variants:
  - {condition: print.layer_height == 0.20, values: {temperature: 230}}
`)
	require.NoError(t, err)

	prints := map[string][]string{}
	for _, filament := range bundle.Filaments {
		prints[filament.Values["temperature"]] = filament.Prints
	}
	assert.Equal(t, map[string][]string{"200": {"0.10mm"}, "230": {"0.20mm @BASE"}}, prints)
}

func TestScopeFiltersModelsAndVendors(t *testing.T) {
	bundle, err := read(t, domain.Scope{ExcludePrinterModels: []string{"SOLO1", "SOLO"}, FilamentVendors: []string{"Prusa"}},
		printerFixture, printFixture, toolPrintFixture, `
{kind: filament, name: PLA, values: {filament_vendor: Prusa}}
---
{kind: filament, name: Other, values: {filament_vendor: Other}}
`)
	require.NoError(t, err)

	require.Len(t, bundle.Models, 1)
	assert.Equal(t, "SOLO2", bundle.Models[0].ID)
	require.Len(t, bundle.Filaments, 1)
	assert.Equal(t, "PLA", bundle.Filaments[0].Name)
	assert.Equal(t, []string{doubleNozzle, doubleLarge}, bundle.Filaments[0].Printers)
}

func TestToLegacyWritesPrusaSlicerSyntax(t *testing.T) {
	assert.Equal(t, domain.Values{
		"support_material":           "1",
		"support_material_auto":      "0",
		"gcode_flavor":               "marlin2",
		"bed_shape":                  "0x0,250x0",
		"thumbnails":                 "16x16/QOI,313x173/QOI",
		"start_gcode":                `G28\nM84`,
		"wipe_tower_extra_spacing":   "150%",
		"infill_overlap":             "15%",
		"ooze_prevention":            "1",
		"machine_max_jerk_z":         "0.2,0.4",
		"default_filament_profile":   `"Prusament PLA"`,
		"first_layer_infill_speed":   "55",
		"retract_length":             "0.8",
		"new_option_in_a_later_beta": "1",
	}, toLegacy(kindPrint, map[string]any{
		"support_material":               "enforcers_only",
		"gcode_flavor":                   "prusabuddy",
		"bed_shape":                      []any{"0x0", "250x0"},
		"thumbnails":                     []any{"16x16/QOI", "313x173/QOI"},
		"start_gcode":                    "G28\nM84",
		"wipe_tower_extra_spacing":       uint64(150),
		"infill_overlap":                 "15%",
		"ooze_prevention":                true,
		"machine_max_jerk_z":             []any{0.2, 0.4},
		"default_material":               "Prusament PLA",
		"first_layer_solid_infill_speed": uint64(55),
		"retract_length":                 0.8,
		"new_option_in_a_later_beta":     true,
	}))
	assert.Equal(t, domain.Values{
		"filament_retract_length": "nil",
		"filament_type":           "PLA",
		"idle_temperature":        "nil",
		"filament_notes":          `""`,
	}, toLegacy(kindFilament, map[string]any{
		"retract_length":   nil,
		"filament_type":    "PLA",
		"idle_temperature": nil,
		"filament_notes":   "",
	}))
}

func withDefaults(values domain.Values) domain.Values {
	addPrintDefaults(values)
	return values
}

func TestPressureAdvanceBecomesFilamentGCode(t *testing.T) {
	for _, example := range []struct {
		mode, firmware, expected string
	}{
		{"automatic_calibration", "marlin2", "M142 S36\nM572 S0.02 ; Pressure advance\nM573 R"},
		{"enabled", "marlin2", "M142 S36\nM572 S0.02 ; Pressure advance"},
		{"automatic_calibration", "marlin", "M142 S36\nM900 K0.02 ; Pressure advance"},
		{"", "marlin2", "M142 S36"},
	} {
		values := domain.Values{"start_filament_gcode": `"M142 S36"`, "pressure_advance": example.mode, "pressure_advance_value": "0.02"}
		writePressureAdvance(values, example.firmware)
		assert.Equal(t, []string{example.expected}, values.Texts("start_filament_gcode"))
		assert.Len(t, values, 1)
	}
}
