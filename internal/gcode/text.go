package gcode

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

const (
	columnPadding  = 2
	outsideMark    = "!"
	differenceRow  = "%s\t%s\t%s\t%s\t%.3f\t%.3f\t%+.1f%%\n"
	differenceHead = "\tscope\tsubject\tmetric\t%s\t%s\tdifference\n"
)

func (c Comparison) String() string {
	var text strings.Builder
	_ = c.WriteText(&text)
	return text.String()
}

func (c Comparison) WriteText(w io.Writer) error {
	table := tabwriter.NewWriter(w, 0, 0, columnPadding, ' ', 0)
	fmt.Fprintf(table, differenceHead, c.Reference, c.Candidate)
	for _, d := range c.Differences {
		mark := ""
		if d.Outside {
			mark = outsideMark
		}
		fmt.Fprintf(table, differenceRow, mark, d.Scope, d.Subject, d.Metric, d.Reference, d.Candidate, d.Relative*fullPercent)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	for _, block := range c.Blocks {
		if err := block.writeText(w); err != nil {
			return err
		}
	}
	return nil
}

func (b BlockDiff) writeText(w io.Writer) error {
	changed := changedLines(b.Lines)
	if _, err := fmt.Fprintf(w, "\n%s: %d of %d lines differ\n", b.Block, len(changed), len(b.Lines)); err != nil {
		return err
	}
	for _, line := range changed {
		if _, err := fmt.Fprintf(w, "%s %s\n", line.Operation, line.Text); err != nil {
			return err
		}
	}
	return nil
}
