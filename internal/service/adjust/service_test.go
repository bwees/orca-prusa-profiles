package adjust

import (
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func printer(name, code string) domain.TargetPreset {
	return domain.TargetPreset{Name: name, Settings: domain.Settings{startCode: {code}}}
}

func TestChamberOfAFilamentWithoutAllValues(t *testing.T) {
	library := &domain.Library{Printers: []domain.TargetPreset{printer("Prusa CORE One HF 0.4 nozzle", `{if chamber_minimal_temperature[initial_tool]!=0}
M104 S{idle_temperature[initial_tool]}
M191 S{chamber_minimal_temperature[initial_tool]}
M141 S{chamber_temperature[initial_tool]} ; set nominal chamber temp
M107
{else}
M141 S{chamber_temperature[initial_tool]}
{endif}`)}}
	for _, apply := range []func(*domain.Library) (int, error){Prusa{}.chamberWait, Prusa{}.chamberOfPLA} {
		count, err := apply(library)
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	}
	assert.Equal(t, `{local chamber_wait = chamber_minimal_temperature[initial_tool]}{if chamber_wait==0 and chamber_temperature[initial_tool]>35 and filament_vendor[initial_tool]!="Prusa Polymers"}{chamber_wait = chamber_temperature[initial_tool]}{endif}
{if chamber_wait!=0}
M104 S{(chamber_minimal_temperature[initial_tool]==0 ? (idle_temperature[initial_tool]==0 ? 100 : idle_temperature[initial_tool]) : idle_temperature[initial_tool])}
M191 S{chamber_wait}
M141 S{(chamber_minimal_temperature[initial_tool]==0 ? 0 : chamber_temperature[initial_tool])} ; set nominal chamber temp
M107
{else}
M141 S{(chamber_temperature[initial_tool]==0 and filament_type[initial_tool]=="PLA" ? 20 : chamber_temperature[initial_tool])}
{endif}`, library.Printers[0].Settings.First(startCode))
}

func TestGenericASAGetsTheCoreOneLPrinters(t *testing.T) {
	library := &domain.Library{
		Printers:  []domain.TargetPreset{printer("Prusa CORE One HF 0.4 nozzle", ""), printer("Prusa CORE One L HF 0.4 nozzle", "")},
		Filaments: []domain.TargetPreset{{Name: "Generic ASA @Prusa CORE One HF 0.4", Printers: []string{"Prusa CORE One HF 0.4 nozzle"}}},
	}
	_, err := Prusa{}.genericASAOnCoreOneL(library)
	require.NoError(t, err)
	assert.Equal(t, []string{"Prusa CORE One HF 0.4 nozzle", "Prusa CORE One L HF 0.4 nozzle"}, library.Filaments[0].Printers)
}

func TestAnOutdatedAdjustmentIsAnError(t *testing.T) {
	library := &domain.Library{Printers: []domain.TargetPreset{printer("One", "G28")}}
	edit := func(names, text string) func(*domain.Library) (int, error) {
		return func(library *domain.Library) (int, error) {
			return change(library.Printers, names, replace(startCode, text, "G29"))
		}
	}
	_, err := apply([]adjustment{
		{name: "missing preset", apply: edit("Two", "G28")},
		{name: "missing text", apply: edit("One", "G30")},
		{name: "other format", apply: edit("Two", "G28"), prusaSlicer: prusaSlicer3},
	}, library, prusaSlicer2)
	assert.EqualError(t, err, "adjustment \"missing preset\": no preset matches\nadjustment \"missing text\": One: machine_start_gcode does not contain \"G30\"")
}
