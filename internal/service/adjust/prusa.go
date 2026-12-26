package adjust

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	prusaVendor   = "Prusa"
	prusaSlicer2  = 2
	prusaSlicer3  = 3
	madeForPrusa  = "Made for Prusa"
	prusaPolymers = "Prusa Polymers"
	coldRamming   = "PRINTER_MODEL_MK4_MMU3"

	coreOneFamily  = `^Prusa (CORE One|Signature Oak)`
	enclosed       = coreOneFamily + ` (L )?(MMU3 )?(H[FT] )?0\.`
	enclosedSmall  = coreOneFamily + ` (MMU3 )?(H[FT] )?0\.`
	enclosedIdle   = coreOneFamily + ` (MMU3 )?(HF )?0\.`
	indx           = `^Prusa CORE One (L )?INDX`
	indxPrints     = `@Prusa CORE One (L )?INDX`
	xl             = `^Prusa XL`
	xlPrints       = `@Prusa XL`
	coreOneASA     = `^Generic ASA @Prusa CORE One( HF)?( 0\.\d)?$`
	nextruderMMU3  = `^Prusa (MK3\.9S?|MK4S?|CORE One( L)?) MMU3 `
	startCode      = "machine_start_gcode"
	toolChangeCode = "change_filament_gcode"
)

const (
	chamberTarget  = "chamber_temperature[initial_tool]"
	chamberMinimum = "chamber_minimal_temperature[initial_tool]"
	idle           = "idle_temperature[initial_tool]"
	waitAbove      = "35"
	plaTarget      = "20"

	setChamber     = "M141 S{" + chamberTarget + "}"
	holdAfterWait  = setChamber + " ; set nominal chamber temp\nM107"
	idleDuringWait = "M104 S{" + idle + "}"

	chamberWait = "{local chamber_wait = " + chamberMinimum + "}{if chamber_wait==0 and " + chamberTarget + ">" + waitAbove +
		` and filament_vendor[initial_tool]!="` + prusaPolymers + `"}{chamber_wait = ` + chamberTarget + "}{endif}\n"
)

type Prusa struct{}

func (p Prusa) adjustments() []adjustment {
	return []adjustment{
		{name: "CORE One clearance", apply: p.coreOneClearance, reason: "PrusaSlicer has no such settings. OrcaSlicer had these values before."},
		{name: "INDX clearance", apply: p.indxClearance, reason: "PrusaSlicer has no such setting. OrcaSlicer had this value before."},
		{name: "XL clearance", apply: p.xlClearance, reason: "PrusaSlicer has no such settings. OrcaSlicer had this height before."},
		{name: "XL preheat", apply: p.xlPreheat, reason: "PrusaSlicer has these fixed values for the XL in GCodeProcessor.cpp."},
		{name: "XL tool change time", apply: p.xlToolChangeTime, prusaSlicer: prusaSlicer2, reason: "PrusaSlicer 2 has this fixed value for the XL in GCodeProcessor.cpp."},
		{name: "MMU3 cold ramming", apply: p.mmu3ColdRamming, reason: "OrcaSlicer starts the cold ramming of the MMU3 only when the notes contain PRINTER_MODEL_MK4 and MMU."},
		{name: "INDX object cancel", apply: p.indxObjectCancel, reason: "OrcaSlicer ends the object after the tool change, so the firmware can skip the purge of a cancelled object. Remove this after https://github.com/OrcaSlicer/OrcaSlicer/pull/18477."},
		{name: "INDX retraction before the tool change", apply: p.indxRetraction, reason: "OrcaSlicer retracts the filament before the tool change G-code. PrusaSlicer does not when the tool change length is 0."},
		{name: "INDX restart length", apply: p.indxRestart, prusaSlicer: prusaSlicer2, reason: "OrcaSlicer deletes e_restart_extra at the next travel."},
		{name: "Vendor of Prusa PLA and PETG", apply: p.madeForPrusaVendor, reason: "The source has two vendors for one product, and OrcaSlicer calculates the filament identity from the vendor."},
		{name: "Type of the carbon fiber filaments", apply: p.carbonFiberTypes, prusaSlicer: prusaSlicer3, reason: "The source has two types for one product, and OrcaSlicer calculates the filament identity from the type."},
		{name: "Generic ASA chamber minimum", apply: p.genericASAMinimum, prusaSlicer: prusaSlicer2, reason: "This preset has no Prusa source. The old start G-code waited for its chamber_temperature, and the Prusa G-code waits for the minimal temperature."},
		{name: "Generic ASA on the CORE One L", apply: p.genericASAOnCoreOneL, prusaSlicer: prusaSlicer2, reason: "The bundle has no Generic ASA for the CORE One L. OrcaSlicer adds these printers in https://github.com/OrcaSlicer/OrcaSlicer/pull/17530."},
		{name: "Chamber wait without a minimum", apply: p.chamberWait, reason: "OrcaSlicer filaments can have a chamber temperature without a minimum. The old start G-code waited for it above 35 °C. Prusa sets the minimum of its own filaments."},
		{name: "Chamber temperature of PLA", apply: p.chamberOfPLA, reason: "PLA without a chamber temperature gets the value of the Prusa PLA."},
	}
}

func (Prusa) coreOneClearance(library *domain.Library) (int, error) {
	return change(library.Printers, coreOneFamily, set("printer_structure", "corexy"), set("extruder_clearance_height_to_lid", "50"))
}

func (Prusa) indxClearance(library *domain.Library) (int, error) {
	return change(library.Printers, indx, set("extruder_clearance_height_to_lid", "33"))
}

func (Prusa) xlClearance(library *domain.Library) (int, error) {
	return change(library.Printers, xl, set("printer_structure", "corexy"), set("extruder_clearance_height_to_lid", "21"))
}

func (Prusa) xlPreheat(library *domain.Library) (int, error) {
	return change(library.Prints, xlPrints, set("preheat_time", "120"), set("preheat_steps", "10"))
}

func (Prusa) xlToolChangeTime(library *domain.Library) (int, error) {
	return change(library.Printers, xl+`\+? [25]T`, set("machine_tool_change_time", "4.5"))
}

func (Prusa) mmu3ColdRamming(library *domain.Library) (int, error) {
	return change(library.Printers, nextruderMMU3, func(printer *domain.TargetPreset) error {
		notes := printer.Settings.First("printer_notes")
		if !strings.Contains(notes, "PRINTER_MODEL_MK4") || !strings.Contains(notes, "MMU") {
			printer.Settings.Set("printer_notes", strings.TrimPrefix(notes+"\n"+coldRamming, "\n"))
		}
		return nil
	})
}

func (Prusa) indxObjectCancel(library *domain.Library) (int, error) {
	return change(library.Prints, indxPrints, set("exclude_object", "0"))
}

func (Prusa) indxRetraction(library *domain.Library) (int, error) {
	return change(library.Printers, indx, replace(toolChangeCode,
		"{if retract_length_toolchange[current_extruder] == 0}\n    G1 E-{retraction_length[current_extruder]} F{retraction_speed[current_extruder] * 60}",
		"{if e_retracted[current_extruder] < retraction_length[current_extruder]}\n    G1 E-{retraction_length[current_extruder] - e_retracted[current_extruder]} F{retraction_speed[current_extruder] * 60}\n    {e_retracted[current_extruder] = retraction_length[current_extruder]}"))
}

func (Prusa) indxRestart(library *domain.Library) (int, error) {
	restart := func(setting, tool string) edit {
		extra := "retract_restart_extra_toolchange[" + tool + "]}"
		retracted := "e_retracted[" + tool + "]"
		return replace(setting, "{e_restart_extra["+tool+"] = "+extra, "{"+retracted+" = "+retracted+" + "+extra)
	}
	return change(library.Printers, indx, restart(toolChangeCode, "next_extruder"), restart(startCode, "initial_tool"))
}

func (Prusa) madeForPrusaVendor(library *domain.Library) (int, error) {
	return change(library.Filaments, `^Prusa (PLA|PETG) @`, set("filament_vendor", madeForPrusa))
}

func (Prusa) carbonFiberTypes(library *domain.Library) (int, error) {
	polycarbonates, err := change(library.Filaments, `^Prusament PC Blend Carbon Fiber @`, set("filament_type", "PC"))
	if err != nil {
		return polycarbonates, err
	}
	polyamides, err := change(library.Filaments, `^Prusament PA11 Carbon Fiber @`, set("filament_type", "PA"))
	return polycarbonates + polyamides, err
}

func (Prusa) genericASAMinimum(library *domain.Library) (int, error) {
	return change(library.Filaments, coreOneASA, set("chamber_minimal_temperature", "40"))
}

func (Prusa) genericASAOnCoreOneL(library *domain.Library) (int, error) {
	coreOne := regexp.MustCompile(`^Prusa CORE One (HF )?(0\.[4568]) nozzle$`)
	return change(library.Filaments, coreOneASA, func(filament *domain.TargetPreset) error {
		for _, printer := range slices.Clone(filament.Printers) {
			name := coreOne.ReplaceAllString(printer, "Prusa CORE One L ${1}$2 nozzle")
			if !hasPrinter(library.Printers, name) {
				return fmt.Errorf("printer %q does not exist", name)
			}
			if !slices.Contains(filament.Printers, name) {
				filament.Printers = append(filament.Printers, name)
			}
		}
		return nil
	})
}

func (Prusa) chamberWait(library *domain.Library) (int, error) {
	count, err := change(library.Printers, enclosed, replace(startCode, chamberMinimum, "chamber_wait"), prepend(startCode, chamberWait))
	if err != nil {
		return count, err
	}
	withoutMinimum := func(value, otherwise string) string {
		return "(" + chamberMinimum + "==0 ? " + value + " : " + otherwise + ")"
	}
	if _, err := change(library.Printers, enclosedIdle, replace(startCode, idleDuringWait,
		"M104 S{"+withoutMinimum("("+idle+"==0 ? 100 : "+idle+")", idle)+"}")); err != nil {
		return count, err
	}
	_, err = change(library.Printers, enclosedSmall, replace(startCode, holdAfterWait,
		strings.Replace(holdAfterWait, chamberTarget, withoutMinimum("0", chamberTarget), 1)))
	return count, err
}

func (Prusa) chamberOfPLA(library *domain.Library) (int, error) {
	return change(library.Printers, coreOneFamily,
		replace(startCode, setChamber, "M141 S{("+chamberTarget+`==0 and filament_type[initial_tool]=="PLA" ? `+plaTarget+" : "+chamberTarget+")}"))
}
