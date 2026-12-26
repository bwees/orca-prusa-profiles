package domain

import (
	"strconv"
	"strings"
)

const Nil = "nil"

func (v Values) List(key string) []string {
	raw, found := v[key]
	if !found || raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func (v Values) Text(key string) string {
	return Unescape(v[key])
}

func (v Values) Texts(key string) []string {
	raw := strings.TrimSpace(v[key])
	if raw == "" {
		return nil
	}
	var texts []string
	for raw != "" {
		raw = strings.TrimLeft(raw, " \t")
		if !strings.HasPrefix(raw, `"`) {
			text, rest, _ := strings.Cut(raw, ";")
			texts = append(texts, strings.TrimSpace(text))
			raw = rest
			continue
		}
		end := closingQuote(raw)
		texts = append(texts, Unescape(raw[1:end]))
		_, raw, _ = strings.Cut(raw[end:], ";")
	}
	return texts
}

func closingQuote(raw string) int {
	for i := 1; i < len(raw); i++ {
		switch raw[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(raw)
}

var escapes = map[byte]byte{'n': '\n', 'r': '\r', 't': '\t'}

func Unescape(raw string) string {
	var text strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' || i == len(raw)-1 {
			text.WriteByte(raw[i])
			continue
		}
		i++
		if replacement, found := escapes[raw[i]]; found {
			text.WriteByte(replacement)
			continue
		}
		text.WriteByte(raw[i])
	}
	return text.String()
}

func Escape(text string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`).Replace(text)
}

func Quote(texts []string) string {
	quoted := make([]string, len(texts))
	for i, text := range texts {
		quoted[i] = `"` + strings.ReplaceAll(Escape(text), `"`, `\"`) + `"`
	}
	return strings.Join(quoted, ";")
}

func ParseNumber(raw string) (value float64, percent bool, err error) {
	raw = strings.TrimSpace(raw)
	value, err = strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
	return value, strings.HasSuffix(raw, "%"), err
}

func FormatNumber(value float64) string {
	const significantDigits = 7
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(value, 'g', significantDigits, 64), 64)
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}
