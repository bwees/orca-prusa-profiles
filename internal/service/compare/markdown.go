package compare

import (
	"embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/gcode"
)

const (
	frequentSettings = 20
	longestValue     = 160
	namedPresets     = 6
	omittedLines     = " ...\n"
)

//go:embed templates/*.md.tmpl
var templateFiles embed.FS

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"title":    title,
	"value":    value,
	"names":    names,
	"diff":     diff,
	"isText":   isText,
	"frequent": func(all []Frequency) []Frequency { return all[:min(len(all), frequentSettings)] },
	"join":     strings.Join,
	"count":    func(counts map[Status]int, status string) int { return counts[Status(status)] },
	"rules":    rulesOf,
}).ParseFS(templateFiles, "templates/*.md.tmpl"))

func (c Comparison) Markdown() (map[string]string, error) {
	files := map[string]string{}
	render := func(file, name string, data any) error {
		var content strings.Builder
		err := templates.ExecuteTemplate(&content, name+".md.tmpl", data)
		files[file+".md"] = content.String()
		return err
	}
	if err := render("summary", "summary", c); err != nil {
		return nil, err
	}
	for _, kind := range c.Kinds {
		if err := render(strings.ToLower(title(kind.Kind)), "presets", kind); err != nil {
			return nil, err
		}
	}
	return files, render("settings", "settings", c)
}

func title(kind domain.Kind) string {
	switch kind {
	case domain.KindPrinter:
		return "Machines"
	case domain.KindPrint:
		return "Processes"
	default:
		return "Filaments"
	}
}

func isText(change domain.Change) bool { return strings.Contains(change.Before+change.After, "\n") }

func value(text string) string {
	if text == unset {
		return "*" + unset + "*"
	}
	if characters := []rune(text); len(characters) > longestValue {
		text = string(characters[:longestValue]) + "..."
	}
	return "`" + strings.NewReplacer("|", `\|`, "\n", " ", "`", "'").Replace(text) + "`"
}

func names(presets []string, all int) string {
	switch {
	case len(presets) == all:
		return "all"
	case len(presets) > namedPresets:
		return fmt.Sprintf("%s and %d more", strings.Join(presets[:namedPresets], "<br>"), len(presets)-namedPresets)
	default:
		return strings.Join(presets, "<br>")
	}
}

func diff(change domain.Change) string {
	var result strings.Builder
	omitted := false
	for _, line := range gcode.DiffLines(strings.Split(change.Before, "\n"), strings.Split(change.After, "\n")) {
		if line.Operation == gcode.DiffKeep {
			omitted = true
			continue
		}
		if omitted {
			result.WriteString(omittedLines)
			omitted = false
		}
		result.WriteString(string(line.Operation) + line.Text + "\n")
	}
	return result.String()
}

func rulesOf(rules []domain.SettingRule, kind domain.Kind) []domain.SettingRule {
	var result []domain.SettingRule
	for _, rule := range rules {
		if rule.Kind == kind {
			result = append(result, rule)
		}
	}
	return result
}
