package convert

import (
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type printerContext struct {
	travelSpeed float64
	filament    domain.Values
}

func translatePrinter(in *source, context printerContext, gcode gcodeTranslator) domain.Settings {
	out := in.apply(domain.KindPrinter, gcode)
	extruders := len(in.list("nozzle_diameter"))
	out.Set("printer_notes", in.text("printer_notes"))
	out.Set("printable_area", in.list("bed_shape")...)
	out.Set("thumbnails", strings.ReplaceAll(in.text("thumbnails"), " ", ""))
	out.Set("disable_m73", toggle(!in.flag("remaining_times")))
	out.Set("emit_machine_limits_to_gcode", toggle(in.text("machine_limits_usage") == "emit_to_gcode"))
	out.Set("extruder_clearance_height_to_rod", in.text("extruder_clearance_height"))
	lift := printerLift(in)
	hop, hopType := lift.straight, straightLift
	if lift.ramping {
		hop, hopType = lift.maximum, rampingLift
	}
	out.Set("z_hop", hop)
	out.Set("z_hop_types", hopType)
	out.Set("wipe_distance", printerRetraction(in, context.travelSpeed).wipeDistance())
	setToolChange(in, context, extruders, gcode, out)
	for _, key := range []string{"nozzle_high_flow", "multimaterial_purging", "printer_model", "default_print_profile", "default_filament_profile"} {
		in.raw(key)
	}
	return out
}

func setToolChange(in *source, context printerContext, extruders int, gcode gcodeTranslator, out domain.Settings) {
	shared := in.flag("single_extruder_multi_material")
	colorChange := in.text("color_change_gcode")
	if extruders == 1 {
		out.Set("change_filament_gcode", gcode.translate(colorChange))
	} else {
		out.Set("change_filament_gcode", gcode.translate(in.text("toolchange_gcode")))
	}
	out.Set("single_extruder_multi_material", toggle(shared || extruders == 1))
	load, unload := disabled, disabled
	if extruders > 1 {
		filament := newSource(context.filament)
		load, unload = filament.text("filament_load_time"), filament.text("filament_unload_time")
	}
	out.Set("machine_load_filament_time", load)
	out.Set("machine_unload_filament_time", unload)
	tools := extruders
	if shared {
		tools = 1
	}
	for _, key := range perExtruderOptions {
		if values := out[key]; len(values) > 0 && len(values) != tools {
			out[key] = slices.Repeat(values[:1], tools)
		}
	}
}

var perExtruderOptions = []string{
	"deretraction_speed", "extruder_colour", "extruder_offset", "max_layer_height", "min_layer_height", "nozzle_diameter",
	"nozzle_type", "retract_before_wipe", "retract_length_toolchange", "retract_lift_above", "retract_lift_below",
	"retract_restart_extra", "retract_restart_extra_toolchange", "retract_when_changing_layer", "retraction_length",
	"retraction_minimum_travel", "retraction_speed", "travel_slope", "wipe", "wipe_distance", "z_hop", "z_hop_types",
}

func printerLift(in *source) liftSettings {
	return liftSettings{
		ramping:  in.flag("travel_ramping_lift"),
		maximum:  in.text("travel_max_lift"),
		straight: in.text("retract_lift"),
	}
}

func printerRetraction(in *source, travelSpeed float64) retraction {
	return retraction{
		length:      in.number("retract_length"),
		speed:       in.number("retract_speed"),
		beforeWipe:  in.number("retract_before_wipe"),
		travelSpeed: travelSpeed,
	}
}

func purgeVolume(printer, filament *source) float64 {
	if !printer.flag("single_extruder_multi_material") {
		return filament.number("filament_minimal_purge_on_wipe_tower")
	}
	return printer.number("multimaterial_purging") * filament.number("filament_purge_multiplier") / fullPercent
}
