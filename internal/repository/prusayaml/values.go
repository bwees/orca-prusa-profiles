package prusayaml

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

const (
	filamentOverridePrefix = "filament_"
	percentSign            = "%"
	enabled                = "1"
	disabled               = "0"
	typeString             = "String"
	typeStrings            = "Strings"
	typePercent            = "Percent"
	listSeparator          = ","
	textSeparator          = ";"
	quotedCharacters       = " ;\t\\\"\r\n"
)

var renamedOptions = map[string]string{
	"default_print":                  "default_print_profile",
	"default_material":               "default_filament_profile",
	"first_layer_solid_infill_speed": "first_layer_infill_speed",

	"support_material_first_layer_density":   "raft_first_layer_density",
	"support_material_first_layer_expansion": "raft_first_layer_expansion",
}

var replacedChoices = map[string]map[string]domain.Values{
	"gcode_flavor": {
		"prusabuddy": {"gcode_flavor": "marlin2"},
	},
	"support_material": {
		"none":           {"support_material": disabled},
		"enforcers_only": {"support_material": enabled, "support_material_auto": disabled},
		"everywhere":     {"support_material": enabled, "support_material_auto": enabled},
	},
}

var filamentOverrides = []string{
	"bridge_flow_ratio", "deretract_speed", "internal_bridge_flow_ratio", "retract_before_travel", "retract_before_wipe",
	"retract_layer_change", "retract_length", "retract_length_toolchange", "retract_lift", "retract_lift_above",
	"retract_lift_below", "retract_restart_extra", "retract_restart_extra_toolchange", "retract_speed", "seam_gap_distance",
	"travel_lift_before_obstacle", "travel_max_lift", "travel_ramping_lift", "travel_slope", "wipe",
}

func toLegacy(kind string, values map[string]any) domain.Values {
	legacy := domain.Values{}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		value := values[key]
		choice, _ := value.(string)
		if replacement, found := replacedChoices[key][choice]; found {
			maps.Copy(legacy, replacement)
			continue
		}
		name := cmp.Or(renamedOptions[key], key)
		serialized := serialize(schema.PrusaSlicer[name].Type, value)
		if kind == kindFilament && slices.Contains(filamentOverrides, name) {
			name = filamentOverridePrefix + name
		}
		legacy[name] = serialized
	}
	return legacy
}

func serialize(optionType string, value any) string {
	switch typed := value.(type) {
	case nil:
		return domain.Nil
	case bool:
		if typed {
			return enabled
		}
		return disabled
	case string:
		if optionType == typeStrings && (typed == "" || strings.ContainsAny(typed, quotedCharacters)) {
			return domain.Quote([]string{typed})
		}
		if optionType == typeStrings || optionType == typeString || optionType == "" {
			return domain.Escape(typed)
		}
		return typed
	case []any:
		items := make([]string, len(typed))
		for i, item := range typed {
			items[i] = serialize(optionType, item)
		}
		if optionType == typeStrings {
			return strings.Join(items, textSeparator)
		}
		return strings.Join(items, listSeparator)
	}
	number, _ := toNumber(value)
	text := domain.FormatNumber(number)
	if strings.HasPrefix(optionType, typePercent) {
		return text + percentSign
	}
	return text
}

func toNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int64:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	}
	return 0, false
}
