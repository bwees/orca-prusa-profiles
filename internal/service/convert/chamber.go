package convert

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	chamberTarget  = "chamber_temperature" + initialToolIndex
	chamberMinimum = "chamber_minimal_temperature" + initialToolIndex
	chamberWait    = "chamber_wait"
	filamentVendor = "filament_vendor" + initialToolIndex

	idleTemperature     = "idle_temperature" + initialToolIndex
	idleTemperatureWait = "100"
)

func setChamberWait(wait domain.ChamberWait, printer string, settings domain.Settings) error {
	if wait.Printers == "" {
		return nil
	}
	matches, err := regexp.MatchString(wait.Printers, printer)
	if err != nil || !matches {
		return err
	}
	code := settings.First("machine_start_gcode")
	if !strings.Contains(code, chamberMinimum) {
		return fmt.Errorf("printer %q: machine_start_gcode does not wait for the chamber", printer)
	}
	local := fmt.Sprintf("{local %s = %s}{if %s==0 and %s>%s and %s!=%q}{%s = %s}{endif}\n",
		chamberWait, chamberMinimum, chamberWait, chamberTarget, wait.Above, filamentVendor, wait.ExceptVendor, chamberWait, chamberTarget)
	settings.Set("machine_start_gcode", local+strings.NewReplacer(
		idleCommand(idleTemperature), idleCommand(withoutMinimum(fmt.Sprintf("(%s==0 ? %s : %s)", idleTemperature, idleTemperatureWait, idleTemperature), idleTemperature)),
		holdCommand(chamberTarget), holdCommand(withoutMinimum(disabled, chamberTarget)),
		chamberMinimum, chamberWait,
	).Replace(code))
	return nil
}

func withoutMinimum(value, otherwise string) string {
	return fmt.Sprintf("(%s==0 ? %s : %s)", chamberMinimum, value, otherwise)
}

func idleCommand(temperature string) string {
	return "M104 S{" + temperature + "}"
}

func holdCommand(temperature string) string {
	return "M141 S{" + temperature + "} ; set nominal chamber temp\nM107"
}
