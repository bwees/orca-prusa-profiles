package compare

import (
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func example() Comparison {
	return New().Compare(Request{
		Bundle: domain.Bundle{Models: []domain.Model{{ID: "ONE", Name: "Original One"}}},
		Before: domain.Library{Filaments: []domain.TargetPreset{
			{Name: "ABS @One", Settings: domain.Settings{"fan_max_speed": {"30"}}},
			{Name: "PLA @One", Printers: []string{"One 0.4 nozzle", "One 0.6 nozzle"}, Settings: domain.Settings{
				"nozzle_temperature": {"210"}, "retract_before_wipe": {"80"}, "fan_max_speed": {"50.0", "50"}, "filament_start_gcode": {"M900\nG1 X1\nG92"},
			}},
		}},
		After: domain.Library{
			Models: []domain.TargetModel{{Name: "One", Source: "ONE", Nozzles: []string{"0.4"}}},
			Filaments: []domain.TargetPreset{
				{Name: "PLA @One", Group: "PLA", Sources: []string{"PLA @ONE"}, Printers: []string{"One 0.4 nozzle"}, Settings: domain.Settings{
					"nozzle_temperature": {"215"}, "retract_before_wipe": {"80%"}, "fan_max_speed": {"50"}, "filament_start_gcode": {"M572\nG1 X1\nG92"}, "filament_cost": {"20"},
				}},
				{Name: "ABS @One", CarriedOver: true, Settings: domain.Settings{"fan_max_speed": {"30"}}},
				{Name: "PETG @One", Sources: []string{"PETG @ONE"}},
			},
		},
	})
}

func TestCompareFindsTheChangedValues(t *testing.T) {
	filaments := example().Kinds[2]
	assert.Equal(t, map[Status]int{StatusUpdated: 1, StatusKept: 1, StatusNew: 1}, filaments.Counts)
	updated := filaments.Presets[2]
	require.Equal(t, "PLA @One", updated.Name)
	assert.Equal(t, []domain.Change{
		{Setting: "filament_start_gcode", Before: "M900\nG1 X1\nG92", After: "M572\nG1 X1\nG92"},
		{Setting: "nozzle_temperature", Before: "210", After: "215"},
	}, updated.Changes)
	assert.Equal(t, []domain.Change{{Setting: "filament_cost", Before: unset, After: "20"}}, updated.NewlySet)
	assert.Equal(t, []string{"One 0.6 nozzle"}, updated.LostPrinters)
}

func TestMarkdownShowsTheMappingAndTheChanges(t *testing.T) {
	files, err := example().Markdown()
	require.NoError(t, err)
	assert.Contains(t, files["summary.md"], "| One | Original One | 0.4 | New |")
	assert.Contains(t, files["filaments.md"], "| `nozzle_temperature` | `210` | `215` | all |")
	assert.Contains(t, files["filaments.md"], "````diff\n-M900\n+M572\n````")
}
