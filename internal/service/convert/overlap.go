package convert

import (
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type claim struct {
	product   string
	condition string
	printer   string
}

func (c *conversion) removeOverlaps(filaments []domain.TargetPreset) []domain.TargetPreset {
	nozzles := map[string]string{}
	for _, printer := range c.printers {
		nozzles[printer.name] = printer.nozzle
	}
	owners := map[claim]string{}
	for _, exact := range []bool{true, false} {
		for _, filament := range filaments {
			for _, printer := range filament.Printers {
				key := claimOf(filament, printer)
				if _, found := owners[key]; !found && (!exact || strings.HasSuffix(filament.Name, " "+nozzles[printer])) {
					owners[key] = filament.Name
				}
			}
		}
	}
	for i := range filaments {
		filaments[i].Printers = slices.DeleteFunc(filaments[i].Printers, func(printer string) bool {
			return owners[claimOf(filaments[i], printer)] != filaments[i].Name
		})
	}
	return slices.DeleteFunc(filaments, func(filament domain.TargetPreset) bool { return len(filament.Printers) == 0 })
}

func claimOf(filament domain.TargetPreset, printer string) claim {
	return claim{product: productName(filament.Name), condition: filament.Settings.First(printsConditionOption), printer: printer}
}
