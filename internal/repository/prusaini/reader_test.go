package prusaini

import (
	"testing"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRead(t *testing.T) {
	bundle, err := New().Read("testdata/bundle.ini", domain.Scope{ExcludePrinterModels: []string{"OLD"}, FilamentVendors: []string{"Generic"}})
	require.NoError(t, err)

	assert.Equal(t, "1.2.3", bundle.Version)
	assert.Equal(t, []domain.Model{{
		ID: "ONE", Name: "Example One & One+", Technology: "FFF", Variants: []string{"0.4", "0.6"},
		BedModel: "testdata/one.stl", Thumbnail: "testdata/ONE_thumbnail.png", DefaultMaterials: []string{"PLA", "PETG"},
	}}, bundle.Models)
	assert.Equal(t, []domain.Preset{
		{
			Kind: domain.KindPrint, Name: "0.10mm FINE", Printers: []string{"One 0.4"},
			Values: domain.Values{"perimeters": "2", "layer_height": "0.1"},
		},
		{
			Kind: domain.KindPrint, Name: "0.30mm DRAFT", Printers: []string{"One 0.4", "One 0.6"}, RenamedFrom: []string{"Draft"},
			Values: domain.Values{"perimeters": "2", "layer_height": "0.3"},
		},
	}, bundle.Prints)
	require.Len(t, bundle.Filaments, 1)
	assert.Equal(t, []string{"M900 K0\nM142 S36"}, bundle.Filaments[0].Values.Texts("start_filament_gcode"))
}
