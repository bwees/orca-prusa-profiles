package prusayaml

import (
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	optionPressureAdvance = "pressure_advance"
	optionPressureValue   = "pressure_advance_value"
	optionFilamentStart   = "start_filament_gcode"
	optionFlavor          = "gcode_flavor"
	automaticCalibration  = "automatic_calibration"
	legacyFirmware        = "marlin"
)

var printDefaults = domain.Values{
	"brim_width":                  "5",
	"brim_type":                   "no_brim",
	"first_layer_extrusion_width": "150%",
	"first_layer_height":          "0.2",
	"support_material":            enabled,
	"support_material_auto":       disabled,
}

func addPrintDefaults(values domain.Values) {
	for key, value := range printDefaults {
		if _, found := values[key]; !found {
			values[key] = value
		}
	}
}

func writePressureAdvance(values domain.Values, firmware string) {
	mode, advance := values[optionPressureAdvance], values[optionPressureValue]
	delete(values, optionPressureAdvance)
	delete(values, optionPressureValue)
	if mode == "" || mode == disabled || advance == "" {
		return
	}
	var commands []string
	if existing := strings.Join(values.Texts(optionFilamentStart), "\n"); existing != "" {
		commands = append(commands, existing)
	}
	command := "M572 S"
	if firmware == legacyFirmware {
		command = "M900 K"
	}
	commands = append(commands, command+advance+" ; Pressure advance")
	if mode == automaticCalibration && firmware != legacyFirmware {
		commands = append(commands, "M573 R")
	}
	values[optionFilamentStart] = domain.Quote([]string{strings.Join(commands, "\n")})
}
