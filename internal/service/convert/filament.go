package convert

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

const (
	flushVolumeOption  = "filament_flush_volume"
	flushVolumeKeyword = "FLUSH_VOLUME"

	rampingLift        = "Slope Lift"
	straightLift       = "Normal Lift"
	abrasiveHardness   = "40"
	temperatureMargin  = 20
	alwaysFanThreshold = "95%"
	wipeSpeedShare     = 0.8
	wipeTravelMargin   = 0.95
)

var plateTemperatures = []string{
	"hot_plate_temp", "textured_plate_temp", "cool_plate_temp", "textured_cool_plate_temp", "eng_plate_temp", "supertack_plate_temp",
}

var overhangThresholds = []struct {
	name    string
	overlap float64
}{{"10%", 0.9}, {"25%", 0.75}, {"50%", 0.5}, {"75%", 0.25}, {alwaysFanThreshold, 0.05}}

type liftSettings struct {
	ramping  bool
	ramped   string
	straight string

	readByToolChange bool
}

type retraction struct {
	length      float64
	speed       float64
	beforeWipe  float64
	travelSpeed float64
}

func (r retraction) wipeDistance() string {
	if r.speed <= 0 {
		return disabled
	}
	remaining := r.length * (1 - r.beforeWipe/fullPercent)
	return number(remaining * wipeSpeedShare * r.travelSpeed / (wipeTravelMargin * r.speed))
}

type filamentContext struct {
	temperatures temperatureRange
	lift         liftSettings
	retraction   retraction
}

func translateFilament(in *source, context filamentContext, gcode gcodeTranslator) domain.Settings {
	out := in.apply(domain.KindFilament, gcode)
	setTemperatures(in, context.temperatures, out)
	setFans(in, out)
	if volume := in.text(flushVolumeOption); volume != disabled {
		out.Set("filament_notes", strings.TrimSpace(in.text("filament_notes")+"\n"+flushVolumeNote(volume)))
	}
	setRetractionOverrides(in, context, out)
	for key, value := range rules.Types[in.text("filament_type")] {
		out.Set(key, value)
	}
	out.Set("filament_is_support", in.text("filament_soluble"))
	out.Set("filament_max_volumetric_speed", number(in.number("filament_max_volumetric_speed")*in.number("extrusion_multiplier")))
	hardness := disabled
	if in.flag("filament_abrasive") {
		hardness = abrasiveHardness
	}
	out.Set("required_nozzle_HRC", hardness)
	out.Set("filament_shrink", number(fullPercent-in.number("filament_shrinkage_compensation_xy"))+"%")
	out.Set("filament_shrinkage_compensation_z", number(fullPercent-in.number("filament_shrinkage_compensation_z"))+"%")
	return out
}

func flushVolumeNote(volume string) string { return flushVolumeKeyword + "=" + volume + ";" }

func maximumLiftWithoutRamp(filaments []domain.Preset, printer string) string {
	for _, filament := range filaments {
		if filament.Values["filament_travel_ramping_lift"] == disabled && slices.Contains(filament.Printers, printer) {
			return filament.Values["filament_travel_max_lift"]
		}
	}
	return ""
}

func flushVolumes(filaments []domain.Preset) []string {
	var volumes []string
	for _, filament := range filaments {
		volume := newSource(filament.Values).text(flushVolumeOption)
		if volume != disabled && !slices.Contains(volumes, volume) {
			volumes = append(volumes, volume)
		}
	}
	slices.Sort(volumes)
	return volumes
}

type temperatureRange struct{ low, high float64 }

func temperatureRanges(filaments []domain.Preset) map[string]temperatureRange {
	ranges := map[string]temperatureRange{}
	for _, filament := range filaments {
		in := newSource(filament.Values)
		first, other := in.number("first_layer_temperature"), in.number("temperature")
		material := in.text("filament_type")
		known, found := ranges[material]
		if !found {
			known = temperatureRange{low: first, high: first}
		}
		ranges[material] = temperatureRange{low: min(known.low, first, other), high: max(known.high, first, other)}
	}
	return ranges
}

func setTemperatures(in *source, temperatures temperatureRange, out domain.Settings) {
	for _, plate := range plateTemperatures {
		out.Set(plate, in.text("bed_temperature"))
		out.Set(plate+"_initial_layer", in.text("first_layer_bed_temperature"))
	}
	out.Set("nozzle_temperature_range_low", number(temperatures.low-temperatureMargin))
	out.Set("nozzle_temperature_range_high", number(temperatures.high+temperatureMargin))
	idle := disabled
	if !in.isNil("idle_temperature") {
		idle = in.text("idle_temperature")
	}
	out.Set("idle_temperature", idle)
}

func setFans(in *source, out domain.Settings) {
	cooling := in.flag("cooling")
	out.Set("slow_down_for_layer_cooling", toggle(cooling))
	if !cooling {
		out.Set("slow_down_layer_time", disabled)
		out.Set("fan_cooling_layer_time", disabled)
	}
	offLayers := in.text("disable_fan_first_layers")
	if offLayers == disabled && in.number("full_fan_speed_layer") > 0 {
		offLayers = enabled
	}
	out.Set("close_fan_the_first_x_layers", offLayers)
	out.Set("overhang_fan_speed", in.text("bridge_fan_speed"))
	out.Set("overhang_fan_threshold", overhangFanThreshold(in))
}

func overhangFanThreshold(in *source) string {
	speeds := []float64{0, 0, 0, 0, in.number("min_fan_speed")}
	for i := range len(speeds) - 1 {
		speeds[i] = in.number("overhang_fan_speed_" + strconv.Itoa(i))
	}
	if !in.flag("enable_dynamic_fan_speeds") {
		return alwaysFanThreshold
	}
	for _, threshold := range overhangThresholds {
		position := threshold.overlap * float64(len(speeds)-1)
		lower := int(math.Floor(position))
		share := position - float64(lower)
		speed := speeds[lower]*(1-share) + speeds[lower+1]*share
		if speed >= (in.number("min_fan_speed")+in.number("bridge_fan_speed"))/2 {
			return threshold.name
		}
	}
	return alwaysFanThreshold
}

func setRetractionOverrides(in *source, context filamentContext, out domain.Settings) {
	lift, liftType := filamentLift(in, context.lift)
	out.Set("filament_z_hop", lift)
	out.Set("filament_z_hop_types", liftType)
	own := context.retraction
	overridden := false
	for key, value := range map[string]*float64{
		"filament_retract_length":      &own.length,
		"filament_retract_speed":       &own.speed,
		"filament_retract_before_wipe": &own.beforeWipe,
	} {
		if !in.isNil(key) {
			*value = in.number(key)
			overridden = true
		}
	}
	distance := domain.Nil
	if overridden {
		distance = own.wipeDistance()
	}
	out.Set("filament_wipe_distance", distance)
	for key, values := range out {
		if len(values) == 0 {
			out.Set(key, domain.Nil)
		}
	}
}

func filamentLift(in *source, printer liftSettings) (string, string) {
	ramped, straight := in.text("filament_travel_max_lift"), in.text("filament_retract_lift")
	hasRamped, hasStraight := !in.isNil("filament_travel_max_lift"), !in.isNil("filament_retract_lift")
	if !printer.readByToolChange {
		ramped, hasRamped = straight, hasStraight && in.number("filament_retract_lift") > 0
	}
	ramping := printer.ramping
	switchesType := !in.isNil("filament_travel_ramping_lift") && in.flag("filament_travel_ramping_lift") != ramping
	if switchesType {
		ramping = !ramping
	}
	switch {
	case ramping && hasRamped:
		return ramped, rampingLift
	case ramping && switchesType:
		return printer.ramped, rampingLift
	case !ramping && hasStraight:
		return straight, straightLift
	case !ramping && switchesType:
		return printer.straight, straightLift
	default:
		return domain.Nil, domain.Nil
	}
}

func setFilamentVariants(library domain.Library) {
	highFlow := map[string]bool{}
	for _, printer := range library.Printers {
		highFlow[printer.Name] = slices.Contains(printer.Settings["printer_extruder_variant"], directDrive+highFlowNozzle)
	}
	for _, filament := range library.Filaments {
		isHighFlow := func(printer string) bool { return highFlow[printer] }
		if filament.CarriedOver || !slices.ContainsFunc(filament.Printers, isHighFlow) {
			continue
		}
		var variants []string
		if slices.ContainsFunc(filament.Printers, func(printer string) bool { return !highFlow[printer] }) {
			variants = append(variants, directDrive+standardFlow)
		}
		variants = append(variants, directDrive+highFlowNozzle)
		for key, values := range filament.Settings {
			if width := schema.OrcaSlicer[key].ValuesPerExtruder; width > 0 {
				filament.Settings[key] = perExtruder(values, width, len(variants))
			}
		}
		filament.Settings["filament_extruder_variant"] = variants
	}
}
