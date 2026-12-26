package verify

import (
	"fmt"
	"io"
	"math"
	"slices"
	"text/tabwriter"

	"github.com/bwees/orca-prusa-profiles/internal/gcode"
)

type summaryKey struct {
	scope   gcode.Scope
	subject string
	metric  gcode.Metric
}

const (
	middle         = 0.5
	high           = 0.95
	percent        = 100
	columnPadding  = 2
	summaryHeading = "scope\tsubject\tmetric\tcases\tmedian |d|\t95% |d|\tmax |d|\tworst case\n"
	summaryRow     = "%s\t%s\t%s\t%d\t%.1f%%\t%.1f%%\t%.1f%%\t%s\n"
)

type sample struct {
	difference float64
	name       string
}

func WriteSummary(w io.Writer, results []Result) error {
	samples := map[summaryKey][]sample{}
	var order []summaryKey
	failures := 0
	for _, result := range results {
		if result.Comparison == nil {
			failures++
			fmt.Fprintf(w, "failed: %s: %s\n", result.Name, result.Error)
			continue
		}
		for _, difference := range result.Comparison.Differences {
			key := summaryKey{difference.Scope, difference.Subject, difference.Metric}
			if samples[key] == nil {
				order = append(order, key)
			}
			samples[key] = append(samples[key], sample{math.Abs(difference.Relative), result.Name})
		}
	}
	table := tabwriter.NewWriter(w, 0, 0, columnPadding, ' ', 0)
	fmt.Fprint(table, summaryHeading)
	for _, key := range order {
		values := samples[key]
		slices.SortFunc(values, func(a, b sample) int { return int(math.Copysign(1, a.difference-b.difference)) })
		at := func(share float64) float64 { return values[int(share*float64(len(values)-1))].difference * percent }
		worst := values[len(values)-1]
		fmt.Fprintf(table, summaryRow, key.scope, key.subject, key.metric, len(values), at(middle), at(high), worst.difference*percent, worst.name)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(w, "%d cases, %d failures\n", len(results), failures)
	return err
}
