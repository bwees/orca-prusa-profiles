package convert

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

var (
	macro          = regexp.MustCompile(`(?s)\{[^{}]*\}|\[[a-z_0-9]+\]`)
	token          = regexp.MustCompile(`(?s)(print_settings_id)\s*=~\s*/((?:\\.|[^/\\])*)/|is_nil\(\s*(\w+)(\[[^\[\]]*\])\s*\)|"(?:\\.|[^"\\])*"|~\s*/(?:\\.|[^/\\])*/|([A-Za-z_]\w*)(\[[^\[\]]*\])?`)
	gcodeVariables = variableNames()
)

const (
	indexPlaceholder = "[]"
	firstIndex       = "[0]"
	firstTool        = "0"
	initialTool      = "initial_tool"
	initialToolIndex = "[" + initialTool + "]"

	balanceToolChangeRetraction = "\n{if old_retract_length_toolchange > 0}G1 E-{old_retract_length_toolchange} F{retraction_speed[next_extruder] * 60}{endif}"
)

const (
	tokenProfile = iota + 1
	tokenProfilePattern
	tokenNilName
	tokenNilIndex
	tokenName
	tokenIndex
)

var expressions = map[string]string{
	"filament_abrasive":             "(required_nozzle_HRC[] >= " + abrasiveHardness + ")",
	"filament_flush_speed":          "(filament_flush_volumetric_speed[] / (0.785398 * filament_diameter[] * filament_diameter[]))",
	"filament_max_volumetric_speed": "(filament_max_volumetric_speed[] / filament_flow_ratio[])",
}

func variableNames() map[string]string {
	names := map[string]string{}
	for _, table := range []kindRules{rules.Printer, rules.Print, rules.Filament} {
		maps.Copy(names, table.Rename)
	}
	names["external_perimeter_speed"] = "outer_wall_speed"
	names["perimeter_speed"] = "inner_wall_speed"
	names["external_perimeter_extrusion_width"] = "outer_wall_line_width"
	maps.Copy(names, rules.GCodeRename)
	return names
}

type gcodeTranslator struct {
	printerModel string
	singleTool   bool
	highFlow     []string
	maximumLift  string
	flushVolumes []string

	maximumLiftWithoutRamp string
	matchingPrints         func(pattern string) []string
}

func (t gcodeTranslator) translate(gcode string) string {
	return macro.ReplaceAllStringFunc(gcode, func(block string) string {
		if block == "[printer_model]" {
			return t.printerModel
		}
		if strings.HasPrefix(block, "[") {
			return "[" + rename(strings.Trim(block, "[]")) + "]"
		}
		return t.translateExpression(block)
	})
}

func (t gcodeTranslator) translateExpression(expression string) string {
	return replaceTokens(expression, t.translateToken)
}

func replaceTokens(block string, translate func([]string) string) string {
	var result strings.Builder
	end := 0
	for _, position := range token.FindAllStringSubmatchIndex(block, -1) {
		groups := make([]string, len(position)/2)
		for i := range groups {
			if position[2*i] >= 0 {
				groups[i] = block[position[2*i]:position[2*i+1]]
			}
		}
		result.WriteString(block[end:position[0]])
		result.WriteString(translate(groups))
		end = position[1]
	}
	return result.String() + block[end:]
}

func (t gcodeTranslator) translateToken(groups []string) string {
	name, index := groups[tokenName], groups[tokenIndex]
	if t.singleTool && index == firstIndex && isFilamentOption(name) {
		index = initialToolIndex
	}
	switch {
	case t.singleTool && name == initialTool:
		return firstTool
	case groups[tokenProfile] != "":
		patterns := t.profilePatterns(groups[tokenProfilePattern])
		if len(patterns) == 0 {
			return groups[tokenProfile] + " =~ /()/"
		}
		return fmt.Sprintf("%s =~ /.*(%s).*/", groups[tokenProfile], strings.Join(patterns, "|"))
	case groups[tokenNilName] == "idle_temperature":
		return "(idle_temperature" + groups[tokenNilIndex] + " == 0)"
	case groups[tokenNilName] != "":
		return "is_nil(" + rename(groups[tokenNilName]) + groups[tokenNilIndex] + ")"
	case groups[0] == `"FLEX"`:
		return `"TPU"`
	case name == "":
		return groups[0]
	case name == "nozzle_high_flow":
		return "(1 == " + t.highFlowAt(index) + ")"
	case name == "travel_max_lift":
		return strings.ReplaceAll("(is_nil(filament_z_hop[]) ? "+t.maximumLift+" : (filament_z_hop[] == 0 ? "+t.maximumLiftWithoutRamp+" : filament_z_hop[]))", indexPlaceholder, index)
	case name == flushVolumeOption:
		return t.flushVolume(index)
	case expressions[name] != "":
		return strings.ReplaceAll(expressions[name], indexPlaceholder, index)
	}
	target := rename(name)
	from, known := schema.PrusaSlicer[name]
	if index == "" && known && !from.IsList() && schema.OrcaSlicer[target].IsList() {
		index = firstIndex
	}
	return target + index
}

func isFilamentOption(name string) bool {
	_, renamed := rules.Filament.Rename[name]
	_, computed := expressions[name]
	return renamed || computed || schema.OrcaSlicer[name].Scope == string(domain.KindFilament)
}

func (t gcodeTranslator) flushVolume(index string) string {
	expression := disabled
	for _, volume := range t.flushVolumes {
		expression = fmt.Sprintf("(filament_notes%s =~ /.*%s.*/ ? %s : %s)", index, regexp.QuoteMeta(flushVolumeNote(volume)), volume, expression)
	}
	return expression
}

func (t gcodeTranslator) highFlowAt(index string) string {
	position, err := strconv.Atoi(strings.Trim(index, "[]"))
	if err != nil || position >= len(t.highFlow) {
		position = 0
	}
	return t.highFlow[position]
}

func (t gcodeTranslator) profilePatterns(pattern string) []string {
	names := t.matchingPrints(pattern)
	patterns := make([]string, len(names))
	for i, name := range names {
		patterns[i] = regexp.QuoteMeta(name)
	}
	slices.Sort(patterns)
	return patterns
}

func rename(name string) string {
	if target, found := gcodeVariables[name]; found {
		return target
	}
	return name
}
