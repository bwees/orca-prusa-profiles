package convert

import (
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
)

func assertSettings(t *testing.T, expected map[string]string, actual domain.Settings) {
	t.Helper()
	for key, value := range expected {
		assert.Equal(t, value, actual.First(key), key)
	}
}

func TestTranslatePrint(t *testing.T) {
	in := newSource(domain.Values{
		"layer_height": "0.2", "perimeter_speed": "200", "external_perimeter_speed": "50%", "infill_speed": "300", "solid_infill_speed": "0",
		"max_print_speed": "150", "fill_pattern": "grid", "gap_fill_enabled": "0", "gap_fill_speed": "40", "extrusion_width": "200%",
		"perimeter_acceleration": "800", "external_perimeter_acceleration": "0", "infill_acceleration": "1000", "solid_infill_acceleration": "0",
		"top_solid_infill_acceleration": "0", "bridge_acceleration": "0", "travel_acceleration": "0", "default_acceleration": "900",
		"support_material_style": "organic", "support_material": "1", "support_material_auto": "0", "xy_size_compensation": "-0.1",
		"infill_overlap": "0.09", "perimeter_extrusion_width": "0.45", "infill_extruder": "2", "gcode_label_objects": "firmware",
	})
	out := translatePrint(in, printContext{purgeVolume: 80, travelAcceleration: 2500}, gcodeTranslator{})
	assertSettings(t, map[string]string{
		"inner_wall_speed": "200", "outer_wall_speed": "100", "sparse_infill_speed": "300", "internal_solid_infill_speed": "150",
		"gap_infill_speed": "0", "line_width": "0.4", "outer_wall_acceleration": "800", "internal_solid_infill_acceleration": "1000",
		"top_surface_acceleration": "1000", "bridge_acceleration": "1000", "travel_acceleration": "2500",
		"support_type": "tree(manual)", "xy_contour_compensation": "-0.1", "xy_hole_compensation": "0.1", "infill_wall_overlap": "20%",
		"sparse_infill_filament_id": "2", "outer_wall_filament_id": "0", "exclude_object": "1", "prime_volume": "80",
	}, out)
}

func TestTranslateFilament(t *testing.T) {
	context := filamentContext{
		lift:       liftSettings{ramping: true, ramped: "0.2", straight: "0.2"},
		retraction: retraction{length: 0.8, speed: 35, travelSpeed: 300},
	}
	for name, example := range map[string]struct {
		values   domain.Values
		expected map[string]string
	}{
		"no overrides": {
			domain.Values{"bed_temperature": "60", "cooling": "1", "max_fan_speed": "80", "filament_abrasive": "1", "extrusion_multiplier": "0.5", "filament_max_volumetric_speed": "15"},
			map[string]string{
				"hot_plate_temp": "60", "fan_max_speed": "80", "required_nozzle_HRC": "40", "filament_shrink": "100%", "filament_max_volumetric_speed": "7.5",
				"filament_z_hop": "nil", "filament_z_hop_types": "nil", "filament_wipe_distance": "nil", "filament_wipe": "nil",
			},
		},
		"no cooling": {
			domain.Values{"cooling": "0", "fan_always_on": "1", "min_fan_speed": "30", "max_fan_speed": "80"},
			map[string]string{
				"fan_min_speed": "30", "fan_max_speed": "80", "slow_down_for_layer_cooling": "0", "slow_down_layer_time": "0", "fan_cooling_layer_time": "0",
			},
		},
		"straight lift": {
			domain.Values{"filament_travel_ramping_lift": "0", "filament_retract_length": "1"},
			map[string]string{"filament_z_hop": "0.2", "filament_z_hop_types": straightLift, "filament_retraction_length": "1"},
		},
		"ramping lift": {
			domain.Values{"filament_travel_max_lift": "0.6"},
			map[string]string{"filament_z_hop": "nil", "filament_z_hop_types": "nil"},
		},
		"dynamic fan": {
			domain.Values{
				"enable_dynamic_fan_speeds": "1", "bridge_fan_speed": "100", "min_fan_speed": "20", "overhang_fan_speed_0": "100",
				"overhang_fan_speed_1": "80", "overhang_fan_speed_2": "40", "overhang_fan_speed_3": "20",
			},
			map[string]string{"overhang_fan_threshold": "75%"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assertSettings(t, example.expected, translateFilament(newSource(example.values), context, gcodeTranslator{}))
		})
	}
}

func TestPrinterValuesForEachTool(t *testing.T) {
	values := domain.Values{
		"nozzle_diameter": "0.4,0.4", "retract_length": "0.8", "machine_max_acceleration_x": "5000,1000", "machine_max_jerk_z": "2",
		"nozzle_high_flow": "1,1",
	}
	independent := translatePrinter(newSource(values), printerContext{}, gcodeTranslator{})
	assert.Equal(t, []string{"0.8", "0.8"}, independent["retraction_length"])
	assert.Equal(t, []string{"5000", "1000", "5000", "1000"}, independent["machine_max_acceleration_x"])
	assert.Equal(t, []string{"2", "2", "2", "2"}, independent["machine_max_jerk_z"])

	assert.Equal(t, []string{"High Flow", "High Flow"}, independent["default_nozzle_volume_type"])
	assert.Equal(t, []string{"1", "2"}, independent["printer_extruder_id"])

	values["single_extruder_multi_material"] = "1"
	shared := translatePrinter(newSource(values), printerContext{}, gcodeTranslator{})
	assert.Equal(t, []string{"0.8"}, shared["retraction_length"])
	assert.Equal(t, []string{"Direct Drive High Flow"}, shared["extruder_variant_list"])
}

func TestColorChangeOfASingleToolIsAManualFilamentChange(t *testing.T) {
	values := domain.Values{"nozzle_diameter": "0.4", "color_change_gcode": "M600", "toolchange_gcode": "T[next_extruder]"}
	assertSettings(t, map[string]string{
		"change_filament_gcode": "M600" + balanceToolChangeRetraction, "manual_filament_change": "1", "single_extruder_multi_material": "1", "enable_filament_ramming": "0",
	}, translatePrinter(newSource(values), printerContext{}, gcodeTranslator{}))
	values["nozzle_diameter"] = "0.4,0.4"
	assertSettings(t, map[string]string{"change_filament_gcode": "T[next_extruder]", "single_extruder_multi_material": "0"}, translatePrinter(newSource(values), printerContext{}, gcodeTranslator{}))
}

func TestGCodeOfASingleToolUsesTheFirstPrintedFilament(t *testing.T) {
	translator := gcodeTranslator{singleTool: true, highFlow: []string{"0"}}
	assert.Equal(t,
		`M104 T{0} S{nozzle_temperature_initial_layer[initial_tool]} {if filament_type[initial_tool]=="PC"}{print_bed_max[0]}{endif}`,
		translator.translate(`M104 T{initial_tool} S{first_layer_temperature[0]} {if filament_type[0]=="PC"}{print_bed_max[0]}{endif}`))
}

func TestTranslateGCode(t *testing.T) {
	translator := gcodeTranslator{
		printerModel: "ONE", highFlow: []string{"1"}, maximumLift: "1.5", maximumLiftWithoutRamp: "0.6", flushVolumes: []string{"14"},
		matchingPrints: func(pattern string) []string { return []string{"0.20mm @One", "0.10mm @One"} },
	}
	for source, expected := range map[string]string{
		`M862.3 P "[printer_model]"`:                             `M862.3 P "ONE"`,
		"M104 S[first_layer_temperature]":                        "M104 S[nozzle_temperature_initial_layer]",
		"M109 S{temperature[next_extruder]}":                     "M109 S{nozzle_temperature[next_extruder]}",
		"{if nozzle_high_flow[0]}1{else}0{endif}":                "{if (1 == 1)}1{else}0{endif}",
		`{if filament_type[0]=="FLEX"}`:                          `{if filament_type[0]=="TPU"}`,
		"{if is_nil(idle_temperature[0])}":                       "{if (idle_temperature[0] == 0)}",
		"{if print_settings_id=~/.*(FINE).*/}":                   `{if print_settings_id =~ /.*(0\.10mm @One|0\.20mm @One).*/}`,
		"{filament_flush_volume[0]}":                             "{(filament_notes[0] =~ /.*FLUSH_VOLUME=14;.*/ ? 14 : 0)}",
		"{travel_max_lift[0]}":                                   "{(is_nil(filament_z_hop[0]) ? 1.5 : (filament_z_hop[0] == 0 ? 0.6 : filament_z_hop[0]))}",
		`G1 X10 ; first_layer_temperature stays outside a macro`: `G1 X10 ; first_layer_temperature stays outside a macro`,
	} {
		assert.Equal(t, expected, translator.translate(source))
	}
}
