package convert

import (
	"cmp"
	"math"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	curlLinearShare        = 0.4
	inheritedDistance      = "0"
	organicStyle           = "organic"
	snugStyle              = "snug"
	noIroning              = "no ironing"
	labelObjectsByFirmware = "firmware"
	labelObjectsOff        = "disabled"
	minimumPurgeSpeed      = 90
	minimumPrimeVolume     = 1
)

var (
	straightInterfaces = []string{"auto", "rectilinear"}
	monotonicPatterns  = []string{"monotonic", "monotoniclines"}
)

type printContext struct {
	purgeVolume        float64
	travelAcceleration float64
	singleTool         bool
}

func translatePrint(in *source, context printContext, gcode gcodeTranslator) domain.Settings {
	out := in.apply(domain.KindPrint, gcode)
	if context.singleTool {
		out.Set("ooze_prevention", disabled)
	}
	setLineWidths(in, out)
	setSpeeds(in, out)
	setAccelerations(in, context, out)
	setOverhangSpeeds(in, out)
	setSupports(in, out)
	setShells(in, out)
	setSeamAndIroning(in, out)
	for from, targets := range map[string][]string{
		"perimeter_extruder":    {"outer_wall_filament_id", "inner_wall_filament_id"},
		"infill_extruder":       {"sparse_infill_filament_id"},
		"solid_infill_extruder": {"internal_solid_filament_id", "top_surface_filament_id", "bottom_surface_filament_id"},
	} {
		for _, target := range targets {
			out.Set(target, filamentIndex(in.text(from)))
		}
	}
	labels := in.text("gcode_label_objects")
	out.Set("gcode_label_objects", toggle(labels != labelObjectsOff && labels != disabled))
	out.Set("exclude_object", toggle(labels == labelObjectsByFirmware))
	out.Set("prime_volume", number(max(context.purgeVolume, minimumPrimeVolume)))
	if in.number("skirt_height") > 1 {
		out.Set("skirt_speed", disabled)
	}
	in.raw("max_print_speed")
	in.raw("ironing_type")
	return out
}

func filamentIndex(index string) string {
	if index == enabled {
		return disabled
	}
	return index
}

func setLineWidths(in *source, out domain.Settings) {
	for from, to := range map[string]string{
		"extrusion_width":                    "line_width",
		"external_perimeter_extrusion_width": "outer_wall_line_width",
		"perimeter_extrusion_width":          "inner_wall_line_width",
		"infill_extrusion_width":             "sparse_infill_line_width",
		"solid_infill_extrusion_width":       "internal_solid_infill_line_width",
		"top_infill_extrusion_width":         "top_surface_line_width",
		"support_material_extrusion_width":   "support_line_width",
	} {
		out.Set(to, number(in.relative(from, in.number("layer_height"))))
	}
	firstLayerHeight := in.relative("first_layer_height", in.number("layer_height"))
	out.Set("initial_layer_print_height", number(firstLayerHeight))
	out.Set("initial_layer_line_width", number(in.relative("first_layer_extrusion_width", firstLayerHeight)))
}

func automatic(in *source, speed float64) float64 {
	if speed > 0 {
		return speed
	}
	return in.number("max_print_speed")
}

func setSpeeds(in *source, out domain.Settings) {
	perimeter := automatic(in, in.number("perimeter_speed"))
	infill := automatic(in, in.number("infill_speed"))
	solid := automatic(in, in.relative("solid_infill_speed", infill))
	support := automatic(in, in.number("support_material_speed"))
	gapFill := 0.0
	if in.flag("gap_fill_enabled") && in.number("gap_fill_speed") > 0 {
		gapFill = in.number("gap_fill_speed")
	}
	firstLayer := in.relative("first_layer_speed", perimeter)
	firstLayerInfill := in.relative("first_layer_infill_speed", solid)
	if firstLayerInfill == 0 {
		firstLayerInfill = firstLayer
	}
	for key, speed := range map[string]float64{
		"inner_wall_speed":            perimeter,
		"outer_wall_speed":            automatic(in, in.relative("external_perimeter_speed", perimeter)),
		"small_perimeter_speed":       in.relative("small_perimeter_speed", perimeter),
		"sparse_infill_speed":         infill,
		"internal_solid_infill_speed": solid,
		"top_surface_speed":           automatic(in, in.relative("top_solid_infill_speed", solid)),
		"gap_infill_speed":            gapFill,
		"support_interface_speed":     in.relative("support_material_interface_speed", support),
		"initial_layer_speed":         firstLayer,
		"initial_layer_infill_speed":  firstLayerInfill,
		"skirt_speed":                 firstLayer,
		"wipe_tower_max_purge_speed":  max(infill, perimeter, minimumPurgeSpeed),
	} {
		out.Set(key, number(speed))
	}
}

func setAccelerations(in *source, context printContext, out domain.Settings) {
	perimeter, infill := in.number("perimeter_acceleration"), in.number("infill_acceleration")
	solid := cmp.Or(in.number("solid_infill_acceleration"), infill)
	for key, acceleration := range map[string]float64{
		"outer_wall_acceleration":            cmp.Or(in.number("external_perimeter_acceleration"), perimeter),
		"internal_solid_infill_acceleration": solid,
		"top_surface_acceleration":           cmp.Or(in.number("top_solid_infill_acceleration"), solid),
		"bridge_acceleration":                cmp.Or(in.number("bridge_acceleration"), solid),
		"travel_acceleration":                cmp.Or(in.number("travel_acceleration"), context.travelAcceleration, in.number("default_acceleration")),
	} {
		out.Set(key, number(acceleration))
	}
}

func setOverhangSpeeds(in *source, out domain.Settings) {
	dynamic := toggle(in.flag("enable_dynamic_overhang_speeds"))
	out.Set("enable_overhang_speed", dynamic)
	out.Set("slowdown_for_curled_perimeters", dynamic)
	perimeter := automatic(in, in.number("perimeter_speed"))
	external := automatic(in, in.relative("external_perimeter_speed", perimeter))
	speeds := map[string]string{
		"overhang_4_4_speed": "overhang_speed_0",
		"overhang_3_4_speed": "overhang_speed_1",
		"overhang_2_4_speed": "overhang_speed_2",
		"overhang_1_4_speed": "overhang_speed_3",
	}
	for to, from := range speeds {
		out.Set(to, in.text(from))
	}
	quarter := in.relative("overhang_speed_3", external)
	out.Set("overhang_0_4_speed", number(external-curlLinearShare*(external-quarter)))
}

func setSupports(in *source, out domain.Settings) {
	style := in.text("support_material_style")
	structure := "normal"
	walls := toggle(in.flag("support_material_with_sheath"))
	if style == organicStyle {
		structure, walls = "tree", disabled
	}
	mode := "(manual)"
	if in.flag("support_material_auto") {
		mode = "(auto)"
	}
	out.Set("support_type", structure+mode)
	out.Set("support_style", style)
	out.Set("tree_support_wall_count", walls)
	out.Set("independent_support_layer_height", toggle(!in.flag("support_material_synchronize_layers")))
	bottom := in.text("support_material_bottom_contact_distance")
	if bottom == inheritedDistance {
		bottom = in.text("support_material_contact_distance")
	}
	out.Set("support_bottom_z_distance", bottom)
	externalWidth := in.relative("external_perimeter_extrusion_width", in.number("layer_height"))
	distance := number(in.relative("support_material_xy_spacing", externalWidth))
	out.Set("support_object_xy_distance", distance)
	out.Set("support_object_first_layer_gap", distance)
	spacing := in.text("support_material_interface_spacing")
	out.Set("support_interface_spacing", spacing)
	out.Set("support_bottom_interface_spacing", spacing)
	pattern := in.text("support_material_interface_pattern")
	concentric := pattern == "auto" && in.number("support_material_contact_distance") == 0
	if style == snugStyle && !concentric && slices.Contains(straightInterfaces, pattern) {
		pattern = "rectilinear_interlaced"
	}
	out.Set("support_interface_pattern", pattern)
}

func setShells(in *source, out domain.Settings) {
	out.Set("solid_infill_direction", in.text("fill_angle"))
	out.Set("initial_layer_min_bead_width", in.text("min_bead_width"))
	pattern := "rectilinear"
	if slices.Contains(monotonicPatterns, in.text("top_fill_pattern")) {
		pattern = "monotonic"
	}
	out.Set("internal_solid_infill_pattern", pattern)
	perimeterWidth := in.relative("perimeter_extrusion_width", in.number("layer_height"))
	overlap := in.relative("infill_overlap", perimeterWidth) / perimeterWidth * fullPercent
	out.Set("infill_wall_overlap", number(overlap)+"%")
	out.Set("top_bottom_infill_wall_overlap", number(overlap)+"%")
	out.Set("infill_combination", toggle(in.flag("automatic_infill_combination") || in.number("infill_every_layers") > 1))
	solidLayers := ""
	if in.number("solid_infill_every_layers") > 0 {
		solidLayers = in.text("solid_infill_every_layers")
	}
	out.Set("extra_solid_infills", solidLayers)
	compensation := in.number("xy_size_compensation")
	out.Set("xy_contour_compensation", number(compensation))
	out.Set("xy_hole_compensation", number(0-compensation))
}

func setSeamAndIroning(in *source, out domain.Settings) {
	steps := math.Ceil(in.number("scarf_seam_length") / in.number("scarf_seam_max_segment_length"))
	out.Set("seam_slope_steps", number(steps))
	ironing := noIroning
	if in.flag("ironing") {
		ironing = in.text("ironing_type")
	}
	out.Set("ironing_type", ironing)
}
