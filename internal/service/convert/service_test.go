package convert

import (
	"maps"
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	standard = "Example One 0.4"
	highFlow = "Example One HF0.4"
)

func exampleProfile() domain.Profile {
	return domain.Profile{
		Vendor:        "Example",
		Models:        map[string]string{"ONE": "Example One"},
		PrintNames:    []domain.Rewrite{{Pattern: "@ONE", Replace: "@One"}},
		FilamentNames: []domain.Rewrite{{Pattern: "@ONE", Replace: "@One"}},
	}
}

func exampleBundle() domain.Bundle {
	printer := func(name, variant, wipeSpeed string) domain.Preset {
		return domain.Preset{Kind: domain.KindPrinter, Name: name, Values: domain.Values{
			"printer_model": "ONE", "printer_variant": variant, "nozzle_diameter": "0.4", "retract_length": "0.8", "retract_speed": wipeSpeed,
			"default_print_profile": "0.20mm @ONE", "default_filament_profile": `"PLA @ONE"`,
		}}
	}
	both := []string{standard, highFlow}
	return domain.Bundle{
		Models:   []domain.Model{{ID: "ONE", DefaultMaterials: []string{"PLA @ONE"}}},
		Printers: []domain.Preset{printer(standard, "0.4", "35"), printer(highFlow, "HF0.4", "70")},
		Prints: []domain.Preset{{
			Kind: domain.KindPrint, Name: "0.20mm @ONE", Printers: both, Values: domain.Values{"layer_height": "0.2", "travel_speed": "300"},
		}},
		Filaments: []domain.Preset{{
			Kind: domain.KindFilament, Name: "PLA @ONE", Printers: both, Values: domain.Values{"temperature": "215"},
		}},
	}
}

func convertExample(t *testing.T, bundle domain.Bundle, profile domain.Profile, existing domain.Library) domain.Library {
	t.Helper()
	library, err := New().Convert(bundle, profile, existing)
	require.NoError(t, err)
	return library
}

func names(presets []domain.TargetPreset) []string {
	var result []string
	for _, preset := range presets {
		result = append(result, preset.Name)
	}
	return result
}

func TestHighFlowNozzleOfTheSameSizeGetsItsOwnModel(t *testing.T) {
	library := convertExample(t, exampleBundle(), exampleProfile(), domain.Library{})
	assert.Equal(t, []string{"Example One 0.4 nozzle", "Example One HF 0.4 nozzle"}, names(library.Printers))
	require.Len(t, library.Models, 2)
	assert.Equal(t, "Example One HF", library.Models[1].Name)
	assert.Equal(t, []string{"PLA @One"}, library.Models[1].DefaultMaterials)
	assert.Equal(t, []string{"PLA @One"}, library.Printers[1].Settings["default_filament_profile"])
}

func TestFilamentNamesTheNozzleFlowsOfItsPrinters(t *testing.T) {
	bundle := exampleBundle()
	bundle.Printers[1].Values["nozzle_high_flow"] = "1"
	exclusive := bundle.Filaments[0]
	exclusive.Name, exclusive.Printers = "PETG @ONE", []string{highFlow}
	bundle.Filaments = append(bundle.Filaments, exclusive)
	library := convertExample(t, bundle, exampleProfile(), domain.Library{})
	assert.Equal(t, []string{"Direct Drive Standard", "Direct Drive High Flow"}, library.Filaments[0].Settings["filament_extruder_variant"])
	assert.Equal(t, []string{"215", "215"}, library.Filaments[0].Settings["nozzle_temperature"])
	assert.Equal(t, []string{"Direct Drive High Flow"}, library.Filaments[1].Settings["filament_extruder_variant"])
}

func TestUnknownSettingStopsTheConversion(t *testing.T) {
	bundle := exampleBundle()
	bundle.Filaments[0].Values["filament_new_option"] = "1"
	_, err := New().Convert(bundle, exampleProfile(), domain.Library{})
	assert.EqualError(t, err, `filament "PLA @ONE": no rule for filament_new_option = 1`)
}

func TestTemperatureRangeIncludesAllFilamentsOfTheMaterial(t *testing.T) {
	bundle := exampleBundle()
	bundle.Filaments[0].Values["first_layer_temperature"] = "230"
	hot := bundle.Filaments[0]
	hot.Name, hot.Values = "PLA Hot @ONE", domain.Values{"temperature": "240", "first_layer_temperature": "240"}
	bundle.Filaments = append(bundle.Filaments, hot)
	library := convertExample(t, bundle, exampleProfile(), domain.Library{})
	for _, filament := range library.Filaments {
		assert.Equal(t, []string{"195"}, filament.Settings["nozzle_temperature_range_low"])
		assert.Equal(t, []string{"260"}, filament.Settings["nozzle_temperature_range_high"])
	}
}

func TestFilamentSplitsWhenPrintersNeedDifferentValues(t *testing.T) {
	bundle := exampleBundle()
	bundle.Filaments[0].Values["filament_retract_length"] = "1.6"
	library := convertExample(t, bundle, exampleProfile(), domain.Library{})
	assert.Equal(t, []string{"PLA @One", "PLA @One HF 0.4"}, names(library.Filaments))
	assert.NotEqual(t, library.Filaments[0].Settings["filament_wipe_distance"], library.Filaments[1].Settings["filament_wipe_distance"])
}

func TestOozePreventionSplitsAProcessForTheNumberOfTools(t *testing.T) {
	bundle, profile := exampleBundle(), exampleProfile()
	profile.Models["ONE5"] = "Example One 5T"
	tools := domain.Preset{Kind: domain.KindPrinter, Name: "Example One 5T 0.4", Values: maps.Clone(bundle.Printers[0].Values)}
	tools.Values["printer_model"], tools.Values["nozzle_diameter"] = "ONE5", "0.4,0.4,0.4,0.4,0.4"
	bundle.Printers[1] = tools
	bundle.Models = append(bundle.Models, domain.Model{ID: "ONE5"})
	bundle.Prints[0].Name, bundle.Prints[0].Printers = "0.20mm @ONE 0.4", []string{tools.Name, standard}
	bundle.Prints[0].Values["ooze_prevention"] = "1"
	bundle.Filaments[0].Printers = bundle.Prints[0].Printers
	library := convertExample(t, bundle, profile, domain.Library{})
	require.Equal(t, []string{"0.20mm @One 0.4", "0.20mm @One 5T 0.4"}, names(library.Prints))
	assert.Equal(t, "0", library.Prints[0].Settings.First("ooze_prevention"))
	assert.Equal(t, "1", library.Prints[1].Settings.First("ooze_prevention"))
}

func TestExistingPresetsStayAvailable(t *testing.T) {
	existing := domain.Library{
		Models:   []domain.TargetModel{{Name: "Example One", Cover: "kept.png"}},
		Printers: []domain.TargetPreset{{Name: "Example One 0.4 nozzle"}, {Name: "Example Old 0.4 nozzle"}},
		Prints: []domain.TargetPreset{
			{Name: "0.20mm @Example one", Printers: []string{"Example One 0.4 nozzle"}},
			{Name: "0.21mm Old @One", Printers: []string{"Example One 0.4 nozzle"}, RenamedFrom: []string{"Older"}},
		},
		Filaments: []domain.TargetPreset{
			{Name: "PLA @Other", Printers: []string{"Example One 0.4 nozzle"}},
			{Name: "PLA @Partly", Printers: []string{"Example One 0.4 nozzle", "Example Old 0.4 nozzle"}},
			{Name: "ABS @One", Printers: []string{"Example One 0.4 nozzle"}},
		},
	}
	profile := exampleProfile()
	profile.PrintNames = []domain.Rewrite{{Pattern: "@ONE", Replace: "@Example ONE"}}
	library := convertExample(t, exampleBundle(), profile, existing)

	require.Equal(t, []string{"Example One 0.4 nozzle", "Example One HF 0.4 nozzle", "Example Old 0.4 nozzle"}, names(library.Printers))
	assert.Equal(t, "kept.png", library.Models[0].Cover)
	require.Equal(t, []string{"0.20mm @Example one", "0.21mm Old @One"}, names(library.Prints))
	assert.Equal(t, []string{"Older"}, library.Prints[1].RenamedFrom)
	require.Equal(t, []string{"PLA @One", "PLA @Other", "PLA @Partly", "ABS @One"}, names(library.Filaments))
	assert.Equal(t, []string{"Example One HF 0.4 nozzle"}, library.Filaments[0].Printers)
	for _, filament := range library.Filaments[1:3] {
		assert.Equal(t, "215", filament.Settings.First("nozzle_temperature"), filament.Name)
	}
	assert.Equal(t, []string{"Example One 0.4 nozzle", "Example Old 0.4 nozzle"}, library.Filaments[2].Printers)
	assert.Equal(t, existing.Filaments[2].Settings, library.Filaments[3].Settings)
}

func TestKeptPrinterUsesConvertedSettings(t *testing.T) {
	bundle, profile := exampleBundle(), exampleProfile()
	profile.Models["MMU"] = "Example One MMU"
	small := domain.Preset{Kind: domain.KindPrinter, Name: "Example One 0.25", Values: maps.Clone(bundle.Printers[0].Values)}
	small.Values["printer_variant"], small.Values["nozzle_diameter"] = "0.25", "0.25"
	mmu := domain.Preset{Kind: domain.KindPrinter, Name: "Example One MMU 0.4", Values: maps.Clone(bundle.Printers[0].Values)}
	mmu.Values["printer_model"], mmu.Values["start_gcode"] = "MMU", "G28"
	bundle.Models = append(bundle.Models, domain.Model{ID: "MMU"})
	bundle.Printers = []domain.Preset{small, bundle.Printers[0], mmu}
	bundle.Prints[0].Printers = []string{small.Name, standard}
	fine := bundle.Prints[0]
	bundle.Prints[0].Name, bundle.Prints[0].Printers = "0.10mm @ONE", []string{mmu.Name}
	bundle.Prints = append(bundle.Prints, fine)
	bundle.Filaments[0].Printers = []string{small.Name, standard, mmu.Name}
	kept := "Example One MMU 0.25 nozzle"
	existing := domain.Library{Printers: []domain.TargetPreset{{Name: kept, Settings: domain.Settings{
		"printer_model": {"Example One MMU"}, "nozzle_diameter": {"0.25"}, "machine_start_gcode": {"old"},
	}}}}
	library := convertExample(t, bundle, profile, existing)

	require.Equal(t, kept, library.Printers[3].Name)
	assert.Equal(t, "G28", library.Printers[3].Settings.First("machine_start_gcode"))
	assert.Equal(t, "0.25", library.Printers[3].Settings.First("nozzle_diameter"))
	assert.NotContains(t, library.Prints[0].Printers, kept)
	assert.Contains(t, library.Prints[1].Printers, kept)
	assert.Contains(t, library.Filaments[0].Printers, kept)

	existing.Prints = []domain.TargetPreset{{Name: "0.20mm @Kept", Printers: []string{kept}}}
	library = convertExample(t, bundle, profile, existing)
	assert.Equal(t, "0.20mm @Kept", library.Printers[3].Settings.First("default_print_profile"))
}

func TestOnePresetOfAProductForEachPrinter(t *testing.T) {
	bundle := exampleBundle()
	specific := bundle.Filaments[0]
	specific.Name = "PLA @ONE 0.4"
	specific.Printers = []string{highFlow}
	bundle.Filaments = append(bundle.Filaments, specific)
	library := convertExample(t, bundle, exampleProfile(), domain.Library{})
	assert.Equal(t, []string{"Example One 0.4 nozzle"}, library.Filaments[0].Printers)
	assert.Equal(t, []string{"Example One HF 0.4 nozzle"}, library.Filaments[1].Printers)
}

func TestOverridesAndPatches(t *testing.T) {
	bundle := exampleBundle()
	bundle.Printers[0].Values["start_gcode"] = "G28"
	profile := exampleProfile()
	profile.Overrides = []domain.Override{{Names: "^PLA", Kind: domain.KindFilament, Settings: map[string]string{"filament_vendor": "Example"}}}
	profile.Patches = []domain.Patch{{Printers: "One 0.4", Setting: "machine_start_gcode", Find: "G28", Replace: "G28 W"}}
	library := convertExample(t, bundle, profile, domain.Library{})
	assert.Equal(t, "Example", library.Filaments[0].Settings.First("filament_vendor"))
	assert.Equal(t, "G28 W", library.Printers[0].Settings.First("machine_start_gcode"))

	profile.Patches[0].Find = "G29"
	_, err := New().Convert(bundle, profile, domain.Library{})
	assert.ErrorContains(t, err, "does not contain the patch text")
}

func TestOverrideAddsPrintersToAKeptPreset(t *testing.T) {
	existing := domain.Library{Filaments: []domain.TargetPreset{{Name: "ABS @One", Printers: []string{"Example One 0.4 nozzle"}}}}
	profile := exampleProfile()
	profile.Overrides = []domain.Override{{
		Names: "^ABS", Kind: domain.KindFilament, AddedPrinters: domain.Rewrite{Pattern: "One 0", Replace: "One HF 0"},
	}}
	library := convertExample(t, exampleBundle(), profile, existing)
	assert.Equal(t, []string{"Example One 0.4 nozzle", "Example One HF 0.4 nozzle"}, library.Filaments[1].Printers)

	profile.Overrides[0].AddedPrinters.Replace = "Two 0"
	_, err := New().Convert(exampleBundle(), profile, existing)
	assert.EqualError(t, err, `filament "ABS @One": printer "Example Two 0.4 nozzle" does not exist`)
}

func TestChamberOfAFilamentWithoutAllChamberValues(t *testing.T) {
	bundle := exampleBundle()
	bundle.Printers[0].Values["start_gcode"] = "{if chamber_minimal_temperature[initial_tool]!=0}\nM104 S{idle_temperature[initial_tool]}\nM191 S{chamber_minimal_temperature[initial_tool]}\nM141 S{chamber_temperature[initial_tool]} ; set nominal chamber temp\nM107\n{else}\nM141 S{chamber_temperature[initial_tool]}\n{endif}"
	bundle.Printers[0].Values["nozzle_diameter"] = "0.4,0.4"
	profile := exampleProfile()
	profile.ChamberWait = domain.ChamberWait{Printers: "One 0.4", Above: "35", ExceptVendor: "Example"}
	profile.ChamberTargets = map[string]string{"PLA": "20"}
	library := convertExample(t, bundle, profile, domain.Library{})
	assert.Equal(t, `{local chamber_wait = chamber_minimal_temperature[initial_tool]}{if chamber_wait==0 and chamber_temperature[initial_tool]>35 and filament_vendor[initial_tool]!="Example"}{chamber_wait = chamber_temperature[initial_tool]}{endif}
{if chamber_wait!=0}
M104 S{(chamber_minimal_temperature[initial_tool]==0 ? (idle_temperature[initial_tool]==0 ? 100 : idle_temperature[initial_tool]) : idle_temperature[initial_tool])}
M191 S{chamber_wait}
M141 S{(chamber_minimal_temperature[initial_tool]==0 ? 0 : chamber_temperature[initial_tool])} ; set nominal chamber temp
M107
{else}
M141 S{(chamber_temperature[initial_tool]==0 and filament_type[initial_tool]=="PLA" ? 20 : chamber_temperature[initial_tool])}
{endif}`, library.Printers[0].Settings.First("machine_start_gcode"))
}
