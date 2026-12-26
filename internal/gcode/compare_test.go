package gcode

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDistributionSummary(t *testing.T) {
	encoded, err := json.Marshal(Distribution{100: 1, 200.1: 2, 199.9: 1})
	require.NoError(t, err)
	assert.JSONEq(t, `{"mean":175.025,"min":100,"max":200.1,"dominant":[{"value":200,"share":0.75},{"value":100,"share":0.25}]}`, string(encoded))
}

func TestCompareMarksMetricsOutsideTolerance(t *testing.T) {
	reference, candidate := reportWithSpeed(200), reportWithSpeed(210)
	tests := map[string]struct {
		tolerance Tolerance
		outside   []Metric
	}{
		"default":         {Tolerance{Default: 0.1}, nil},
		"exceeded":        {Tolerance{Default: 0.01}, []Metric{MetricSpeed, MetricMaxSpeed, MetricMainSpeed}},
		"metric override": {Tolerance{Default: 0.1, Metrics: map[Metric]float64{MetricMaxSpeed: 0.01}}, []Metric{MetricMaxSpeed}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var metrics []Metric
			for _, difference := range Compare(reference, candidate, test.tolerance).Outside() {
				assert.InDelta(t, 0.05, difference.Relative, tolerance)
				metrics = append(metrics, difference.Metric)
			}
			assert.Equal(t, test.outside, metrics)
		})
	}
}

func TestCompareMarksValuesMissingInReference(t *testing.T) {
	differences := Compare(Report{}, Report{LayerZ: []float64{0.2}}, Tolerance{Default: 0.5}).Outside()
	assert.Equal(t, []Difference{
		{Scope: ScopeTotal, Subject: subjectLayers, Metric: MetricCount, Candidate: 1, Relative: 1, Outside: true},
		{Scope: ScopeTotal, Subject: subjectLayers, Metric: MetricLayerHeights, Candidate: 1, Relative: 1, Outside: true},
	}, differences)
}

func TestDiffLines(t *testing.T) {
	tests := map[string]struct {
		reference, candidate []string
		expected             []DiffLine
	}{
		"equal":    {[]string{"G28"}, []string{"G28"}, []DiffLine{{DiffKeep, "G28"}}},
		"removed":  {[]string{"G28", "G29"}, []string{"G29"}, []DiffLine{{DiffRemove, "G28"}, {DiffKeep, "G29"}}},
		"added":    {nil, []string{"G28"}, []DiffLine{{DiffAdd, "G28"}}},
		"replaced": {[]string{"M83", "S1", "G4"}, []string{"M83", "S2", "G4"}, []DiffLine{{DiffKeep, "M83"}, {DiffRemove, "S1"}, {DiffAdd, "S2"}, {DiffKeep, "G4"}}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.expected, DiffLines(test.reference, test.candidate))
		})
	}
}

func TestCompareShowsEachDistinctToolChangeOnce(t *testing.T) {
	change := func(temperature string) ToolChange {
		return ToolChange{From: 0, To: 1, Lines: []string{"T1", temperature}}
	}
	reference := Report{ToolChanges: []ToolChange{change("M104 S220"), change("M104 S215"), change("M104 S215")}}
	candidate := Report{ToolChanges: []ToolChange{change("M104 S220"), change("M104 S220"), change("M104 S220")}}
	blocks := Compare(reference, candidate, Tolerance{}).Blocks
	assert.Equal(t, []BlockDiff{
		{"tool change 0 to 1", []DiffLine{{DiffKeep, "T1"}, {DiffKeep, "M104 S220"}}},
		{"tool change 0 to 1", []DiffLine{{DiffKeep, "T1"}, {DiffRemove, "M104 S215"}, {DiffAdd, "M104 S220"}}},
	}, blocks[len(blocks)-2:])
}

func TestComparisonText(t *testing.T) {
	text := Comparison{
		Reference: SlicerPrusa, Candidate: SlicerOrca,
		Differences: []Difference{{ScopeTotal, subjectPrint, MetricFilament, 100, 110, 0.1, true}},
		Blocks:      []BlockDiff{{blockStart, []DiffLine{{DiffKeep, "G28"}, {DiffAdd, "G29"}}}},
	}.String()
	assert.Equal(t, `   scope  subject  metric       PrusaSlicer  OrcaSlicer  difference
!  total  print    filament mm  100.000      110.000     +10.0%

start: 1 of 2 lines differ
+ G29
`, text)
}

func reportWithSpeed(speed float64) Report {
	return Report{FirstLayer: Phase{Features: map[Feature]FeatureStats{
		FeatureOuterWall: {PathMM: 10, Speed: Distribution{speed: 10}},
	}}}
}
