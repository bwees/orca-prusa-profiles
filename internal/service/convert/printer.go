package convert

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

const (
	limitsInGCode  = "emit_to_gcode"
	standardFlow   = "Standard"
	highFlowNozzle = "High Flow"
	directDrive    = "Direct Drive "
)

var indentedToolCommand = regexp.MustCompile(`(?m)^[ \t]+T`)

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
	out.Set("emit_machine_limits_to_gcode", toggle(in.text("machine_limits_usage") == limitsInGCode))
	out.Set("extruder_clearance_height_to_rod", in.text("extruder_clearance_height"))
	out.Set("extruder_clearance_height_to_lid", in.text("extruder_clearance_height"))
	lift := printerLift(in)
	hop, hopType := lift.straight, straightLift
	if lift.ramping {
		hop, hopType = lift.ramped, rampingLift
	}
	out.Set("z_hop", hop)
	out.Set("z_hop_types", hopType)
	out.Set("wipe_distance", printerRetraction(in, context.travelSpeed).wipeDistance())
	setToolChange(in, context, extruders, gcode, out)
	for _, key := range []string{"multimaterial_purging", "printer_model", "default_print_profile", "default_filament_profile"} {
		in.raw(key)
	}
	return out
}

func setToolChange(in *source, context printerContext, extruders int, gcode gcodeTranslator, out domain.Settings) {
	shared := in.flag("single_extruder_multi_material")
	toolChange, colorChange := gcode.translate(in.text("toolchange_gcode")), gcode.translate(in.text("color_change_gcode"))
	single := extruders == 1
	if single {
		toolChange = colorChange
		if colorChange != "" {
			toolChange += balanceToolChangeRetraction
		}
		out.Set("enable_filament_ramming", disabled)
	}
	out.Set("change_filament_gcode", indentedToolCommand.ReplaceAllString(toolChange, "T"))
	out.Set("manual_filament_change", toggle(single))
	out.Set("single_extruder_multi_material", toggle(shared || single))
	filament := newSource(context.filament)
	load, unload := filament.number("filament_load_time"), filament.number("filament_unload_time")
	if in.text("filament_change_time") != "" {
		load, unload = in.number("filament_change_time"), 0
	}
	change := 0.0
	if !shared {
		load, unload, change = 0, 0, load+unload
	}
	if single {
		change = 0
	}
	out.Set("machine_load_filament_time", number(load))
	out.Set("machine_unload_filament_time", number(unload))
	out.Set("machine_tool_change_time", number(change))
	tools := extruders
	if shared {
		tools = 1
	}
	setNozzleFlow(in.list("nozzle_high_flow"), tools, out)
	for key, values := range out {
		if width := schema.OrcaSlicer[key].ValuesPerExtruder; width > 0 {
			out[key] = perExtruder(values, width, tools)
		}
	}
}

func setNozzleFlow(highFlow []string, tools int, out domain.Settings) {
	if !slices.Contains(highFlow, enabled) {
		return
	}
	for tool := range tools {
		flow := standardFlow
		if highFlow[min(tool, len(highFlow)-1)] == enabled {
			flow = highFlowNozzle
		}
		variant := directDrive + flow
		out["default_nozzle_volume_type"] = append(out["default_nozzle_volume_type"], flow)
		out["extruder_variant_list"] = append(out["extruder_variant_list"], variant)
		out["printer_extruder_variant"] = append(out["printer_extruder_variant"], variant)
		out["printer_extruder_id"] = append(out["printer_extruder_id"], strconv.Itoa(tool+1))
	}
}

func perExtruder(values []string, width, extruders int) []string {
	if len(values) == 0 {
		values = []string{""}
	}
	if len(values) == width*extruders {
		return values
	}
	for len(values) < width {
		values = append(values, values[0])
	}
	return slices.Repeat(values[:width], extruders)
}

func printerLift(in *source) liftSettings {
	straight, maximum := in.text("retract_lift"), in.text("travel_max_lift")
	lift := liftSettings{
		ramping:          in.flag("travel_ramping_lift"),
		ramped:           straight,
		straight:         straight,
		readByToolChange: strings.Contains(in.text("toolchange_gcode"), "travel_max_lift"),
	}
	if lift.readByToolChange {
		lift.ramped = maximum
	}
	return lift
}

func printerRetraction(in *source, travelSpeed float64) retraction {
	return retraction{
		length:      in.number("retract_length"),
		speed:       in.number("retract_speed"),
		beforeWipe:  in.number("retract_before_wipe"),
		travelSpeed: travelSpeed,
	}
}

func purgeVolume(printer *machine) float64 {
	if printer.tools() == 1 || !printer.values.flag("single_extruder_multi_material") {
		return 0
	}
	return printer.values.number("multimaterial_purging")
}

func machineTravelAcceleration(printer *source) float64 {
	if printer.text("gcode_flavor") != "marlin2" || printer.text("machine_limits_usage") != limitsInGCode {
		return 0
	}
	return printer.number("machine_max_acceleration_travel")
}
