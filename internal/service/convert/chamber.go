package convert

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	startCode = "machine_start_gcode"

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
	code := settings.First(startCode)
	if !strings.Contains(code, chamberMinimum) {
		return fmt.Errorf("printer %q: the start G-code does not wait for the chamber", printer)
	}
	local := fmt.Sprintf("{local %s = %s}{if %s==0 and %s>%s and %s!=%q}{%s = %s}{endif}\n",
		chamberWait, chamberMinimum, chamberWait, chamberTarget, wait.Above, filamentVendor, wait.ExceptVendor, chamberWait, chamberTarget)
	settings.Set(startCode, local+strings.NewReplacer(
		idleCommand(idleTemperature), idleCommand(withoutMinimum(fmt.Sprintf("(%s==0 ? %s : %s)", idleTemperature, idleTemperatureWait, idleTemperature), idleTemperature)),
		holdCommand(chamberTarget), holdCommand(withoutMinimum(disabled, chamberTarget)),
		chamberMinimum, chamberWait,
	).Replace(code))
	return nil
}

func setChamberTargets(targets map[string]string, settings domain.Settings) {
	expression := chamberTarget
	for _, material := range slices.Sorted(maps.Keys(targets)) {
		expression = fmt.Sprintf("(%s==0 and filament_type%s==%q ? %s : %s)", chamberTarget, initialToolIndex, material, targets[material], expression)
	}
	settings.Set(startCode, strings.ReplaceAll(settings.First(startCode), chamberCommand(chamberTarget), chamberCommand(expression)))
}

func withoutMinimum(value, otherwise string) string {
	return fmt.Sprintf("(%s==0 ? %s : %s)", chamberMinimum, value, otherwise)
}

func idleCommand(temperature string) string {
	return "M104 S{" + temperature + "}"
}

func chamberCommand(temperature string) string {
	return "M141 S{" + temperature + "}"
}

func holdCommand(temperature string) string {
	return chamberCommand(temperature) + " ; set nominal chamber temp\nM107"
}
