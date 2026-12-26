package convert

import (
	"math"
	"strconv"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	rampingLift        = "Slope Lift"
	straightLift       = "Normal Lift"
	abrasiveHardness   = "40"
	temperatureMargin  = 20
	dynamicFanMinimum  = 0.5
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
	maximum  string
	straight string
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
	lift       liftSettings
	retraction retraction
}

func translateFilament(in *source, context filamentContext, gcode gcodeTranslator) domain.Settings {
	out := in.apply(domain.KindFilament, gcode)
	setTemperatures(in, out)
	setFans(in, out)
	setRetractionOverrides(in, context, out)
	out.Set("filament_is_support", in.text("filament_soluble"))
	hardness := disabled
	if in.flag("filament_abrasive") {
		hardness = abrasiveHardness
	}
	out.Set("required_nozzle_HRC", hardness)
	out.Set("filament_shrink", number(fullPercent-in.number("filament_shrinkage_compensation_xy"))+"%")
	out.Set("filament_shrinkage_compensation_z", number(fullPercent-in.number("filament_shrinkage_compensation_z"))+"%")
	return out
}

func setTemperatures(in *source, out domain.Settings) {
	for _, plate := range plateTemperatures {
		out.Set(plate, in.text("bed_temperature"))
		out.Set(plate+"_initial_layer", in.text("first_layer_bed_temperature"))
	}
	first, other := in.number("first_layer_temperature"), in.number("temperature")
	out.Set("nozzle_temperature_range_low", number(min(first, other)-temperatureMargin))
	out.Set("nozzle_temperature_range_high", number(max(first, other)+temperatureMargin))
	idle := disabled
	if !in.isNil("idle_temperature") {
		idle = in.text("idle_temperature")
	}
	out.Set("idle_temperature", idle)
}

func setFans(in *source, out domain.Settings) {
	cooling := in.flag("cooling")
	out.Set("slow_down_for_layer_cooling", toggle(cooling))
	maximum := in.text("max_fan_speed")
	if !cooling {
		maximum = disabled
		if in.flag("fan_always_on") {
			maximum = in.text("min_fan_speed")
		}
		out.Set("fan_min_speed", maximum)
	}
	out.Set("fan_max_speed", maximum)
	offLayers := in.text("disable_fan_first_layers")
	if offLayers == disabled && in.number("full_fan_speed_layer") > 0 {
		offLayers = enabled
	}
	out.Set("close_fan_the_first_x_layers", offLayers)
	out.Set("overhang_fan_speed", in.text("bridge_fan_speed"))
	out.Set("overhang_fan_threshold", overhangFanThreshold(in))
}

func overhangFanThreshold(in *source) string {
	if !in.flag("enable_dynamic_fan_speeds") {
		return alwaysFanThreshold
	}
	speeds := []float64{0, 0, 0, 0, in.number("min_fan_speed")}
	for i := range len(speeds) - 1 {
		speeds[i] = in.number("overhang_fan_speed_" + strconv.Itoa(i))
	}
	for _, threshold := range overhangThresholds {
		position := threshold.overlap * float64(len(speeds)-1)
		lower := int(math.Floor(position))
		share := position - float64(lower)
		speed := speeds[lower]*(1-share) + speeds[lower+1]*share
		if speed >= dynamicFanMinimum*in.number("bridge_fan_speed") {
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
	maximum, straight := in.text("filament_travel_max_lift"), in.text("filament_retract_lift")
	hasMaximum, hasStraight := !in.isNil("filament_travel_max_lift"), !in.isNil("filament_retract_lift")
	ramping := printer.ramping
	switchesType := !in.isNil("filament_travel_ramping_lift") && in.flag("filament_travel_ramping_lift") != ramping
	if switchesType {
		ramping = !ramping
	}
	switch {
	case ramping && hasMaximum:
		return maximum, rampingLift
	case ramping && switchesType:
		return printer.maximum, rampingLift
	case !ramping && hasStraight:
		return straight, straightLift
	case !ramping && switchesType:
		return printer.straight, straightLift
	default:
		return domain.Nil, domain.Nil
	}
}
