package gcode

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	numericWord   = regexp.MustCompile(`^([A-Za-z])([-+]?(?:\d+\.?\d*|\.\d+))$`)
	detachedQuote = regexp.MustCompile(`(\s[A-Za-z])\s+"`)
)

type words map[byte]float64

func parseWords(fields []string) words {
	result := make(words, len(fields))
	for _, field := range fields {
		if value, err := strconv.ParseFloat(field[1:], 64); err == nil {
			result[field[0]] = value
		}
	}
	return result
}

func (w words) has(letters ...byte) bool {
	for _, letter := range letters {
		if _, ok := w[letter]; ok {
			return true
		}
	}
	return false
}

func (w words) or(letter byte, fallback float64) float64 {
	if value, ok := w[letter]; ok {
		return value
	}
	return fallback
}

func normalize(command string) string {
	joined := detachedQuote.ReplaceAllString(command, `$1"`)
	fields := strings.Fields(joined)
	for i, field := range fields {
		if match := numericWord.FindStringSubmatch(field); match != nil {
			fields[i] = match[1] + formatNumber(parseNumber(match[2])+0)
		}
	}
	return strings.Join(fields, " ")
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func parseNumber(text string) float64 {
	value, _ := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return value
}

func parseNumbers(text string) []float64 {
	var values []float64
	for part := range strings.SplitSeq(text, ",") {
		values = append(values, parseNumber(part))
	}
	return values
}

func parseSeconds(text string) float64 {
	const day = 24 * time.Hour
	var total time.Duration
	for field := range strings.FieldsSeq(text) {
		if days, ok := strings.CutSuffix(field, "d"); ok {
			total += time.Duration(parseNumber(days)) * day
			continue
		}
		part, _ := time.ParseDuration(field)
		total += part
	}
	return total.Seconds()
}
