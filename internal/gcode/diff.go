package gcode

import "slices"

type DiffOperation string

const (
	DiffKeep   DiffOperation = " "
	DiffRemove DiffOperation = "-"
	DiffAdd    DiffOperation = "+"
)

type DiffLine struct {
	Operation DiffOperation `json:"operation"`
	Text      string        `json:"text"`
}

func DiffLines(reference, candidate []string) []DiffLine {
	common := commonLengths(reference, candidate)
	var lines []DiffLine
	i, j := 0, 0
	for i < len(reference) || j < len(candidate) {
		switch {
		case i < len(reference) && j < len(candidate) && reference[i] == candidate[j]:
			lines = append(lines, DiffLine{DiffKeep, reference[i]})
			i++
			j++
		case j == len(candidate) || i < len(reference) && common[i+1][j] >= common[i][j+1]:
			lines = append(lines, DiffLine{DiffRemove, reference[i]})
			i++
		default:
			lines = append(lines, DiffLine{DiffAdd, candidate[j]})
			j++
		}
	}
	return lines
}

func commonLengths(reference, candidate []string) [][]int {
	lengths := make([][]int, len(reference)+1)
	lengths[len(reference)] = make([]int, len(candidate)+1)
	for i, line := range slices.Backward(reference) {
		lengths[i] = make([]int, len(candidate)+1)
		for j, other := range slices.Backward(candidate) {
			if line == other {
				lengths[i][j] = lengths[i+1][j+1] + 1
				continue
			}
			lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
		}
	}
	return lengths
}

func changedLines(lines []DiffLine) []DiffLine {
	return slices.DeleteFunc(slices.Clone(lines), func(line DiffLine) bool {
		return line.Operation == DiffKeep
	})
}
