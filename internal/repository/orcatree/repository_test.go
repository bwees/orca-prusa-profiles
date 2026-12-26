package orcatree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func preset(name, group string, settings domain.Settings) domain.TargetPreset {
	return domain.TargetPreset{Name: name, Group: group, Settings: settings, Printers: []string{"One 0.4 nozzle"}}
}

func TestWriteAndReadKeepTheLibrary(t *testing.T) {
	directory := t.TempDir()
	assets := t.TempDir()
	for _, name := range []string{"bed.stl", "bed.svg", "cover.png"} {
		require.NoError(t, os.WriteFile(filepath.Join(assets, name), []byte(name), filePermission))
	}
	library := domain.Library{
		Vendor: "Example", Version: "01.00.00.01",
		Models: []domain.TargetModel{{
			Name: "One", Family: "Example", Nozzles: []string{"0.4", "0.6"}, DefaultMaterials: []string{"PLA @One"},
			BedModel: filepath.Join(assets, "bed.stl"), BedTexture: filepath.Join(assets, "bed.svg"), Cover: filepath.Join(assets, "cover.png"),
		}},
		Printers: []domain.TargetPreset{{
			Name: "One 0.4 nozzle", Group: "One", Settings: domain.Settings{"nozzle_diameter": {"0.4"}, "machine_start_gcode": {"G28 ; <home>\nG1"}},
		}},
		Prints: []domain.TargetPreset{
			preset("0.20mm @One", "One", domain.Settings{"layer_height": {"0.2"}, "wall_loops": {"2"}, "post_process": {}}),
			preset("0.30mm @One", "One", domain.Settings{"layer_height": {"0.3"}, "wall_loops": {"2"}, "post_process": {}}),
		},
		Filaments: []domain.TargetPreset{preset("PLA @One", "PLA", domain.Settings{"nozzle_temperature": {"215"}})},
	}
	library.Prints[1].RenamedFrom = []string{"Draft", "Coarse"}
	require.NoError(t, os.MkdirAll(filepath.Join(directory, "Example", "process"), folderPermission))
	stale := filepath.Join(directory, "Example", "process", "Stale.json")
	require.NoError(t, os.WriteFile(stale, []byte("{}"), filePermission))

	require.NoError(t, New().Write(directory, library))
	assert.NoFileExists(t, stale)
	actual, err := New().Read(directory, "Example")
	require.NoError(t, err)

	library.Models[0].BedModel = filepath.Join(directory, "Example", "bed.stl")
	library.Models[0].BedTexture = filepath.Join(directory, "Example", "bed.svg")
	library.Models[0].Cover = filepath.Join(directory, "Example", "One_cover.png")
	for _, presets := range [][]domain.TargetPreset{library.Printers, library.Prints, library.Filaments} {
		for i := range presets {
			presets[i].Group = ""
		}
	}
	assert.Equal(t, library, actual)
}

func TestReadUsesTheFirstVariantOfSharedFilaments(t *testing.T) {
	directory := t.TempDir()
	for path, content := range map[string]string{
		"OrcaFilamentLibrary.json": `{"filament_list": [{"name": "PLA @System", "sub_path": "PLA.json"}]}`,
		"OrcaFilamentLibrary/PLA.json": `{"name": "PLA @System", "instantiation": "true",
			"filament_extruder_variant": ["Direct Drive Standard", "Direct Drive High Flow"], "filament_flow_ratio": ["0.9", "1"]}`,
		"Example.json":     `{"version": "1", "filament_list": [{"name": "PLA @One", "sub_path": "PLA.json"}]}`,
		"Example/PLA.json": `{"name": "PLA @One", "inherits": "PLA @System", "instantiation": "true", "compatible_printers": ["One"]}`,
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(directory, path)), folderPermission))
		require.NoError(t, os.WriteFile(filepath.Join(directory, path), []byte(content), filePermission))
	}
	library, err := New().Read(directory, "Example")
	require.NoError(t, err)
	assert.Equal(t, []domain.TargetPreset{{
		Name: "PLA @One", Printers: []string{"One"}, Settings: domain.Settings{"filament_flow_ratio": {"0.9"}},
	}}, library.Filaments)
}

func TestNextVersion(t *testing.T) {
	next, err := NextVersion("02.04.00.09")
	require.NoError(t, err)
	assert.Equal(t, "02.04.00.10", next)
}
