package prusayaml

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
)

const (
	optionLayerHeight     = "layer_height"
	optionDefaultPrint    = "default_print_profile"
	optionDefaultFilament = "default_filament_profile"
	optionDefaultTool     = "default_tool_print"
	optionVendor          = "filament_vendor"
	optionOffset          = "extruder_offset"
	optionTechnology      = "printer_technology"
	optionModel           = "printer_model"
	optionVariant         = "printer_variant"
)

type assembler struct {
	vendor    *vendor
	catalogs  map[string]*catalog
	scope     domain.Scope
	prints    collector
	filaments collector
}

type flatPrint struct {
	preset
	scope    variables
	selected bool
}

func (a *assembler) printer(machine machine, tool tool) (domain.Preset, error) {
	printer := domain.Preset{Kind: domain.KindPrinter, Name: fmt.Sprintf("%s %s nozzle", machine.model.Name, tool.id)}
	scope := machine.scope.with(toolPrefix, tool.features)
	sources, err := a.catalogs[kindPrinter].evaluateAll(scope)
	if err != nil {
		return printer, err
	}
	if len(sources) != 1 {
		return printer, fmt.Errorf("expected 1 printer preset, found %d", len(sources))
	}
	printer.Values = maps.Clone(sources[0].values)
	maps.Copy(printer.Values, domain.Values{
		optionTechnology: machine.model.Technology,
		optionModel:      machine.model.ID,
		optionVariant:    tool.variant,
		optionNozzle:     repeat(serialize("", tool.features[optionNozzle]), machine.slotCount),
		optionHighFlow:   repeat(serialize("", tool.features[optionHighFlow]), machine.slotCount),
	})
	if offsets, found := printer.Values[optionOffset]; found {
		printer.Values[optionOffset] = repeat(offsets, machine.toolCount)
	}
	scope = scope.
		with(printerPrefix, a.vendor.info.Features.Presets[kindPrinter].defaults()).
		with(printerPrefix, sources[0].features)
	prints, err := a.flattenPrints(machine, scope, printer.Values[optionDefaultPrint])
	if err != nil {
		return printer, err
	}
	if len(prints) == 0 {
		return printer, fmt.Errorf("no print presets")
	}
	moveExtruderOptions(printer.Values, prints, machine.slotCount)
	for _, print := range prints {
		addPrintDefaults(print.values)
		a.prints.add(printer.Name, print.preset, nil)
	}
	return printer, a.addFilaments(printer, prints)
}

func (a *assembler) flattenPrints(machine machine, scope variables, defaultPrint string) ([]flatPrint, error) {
	prints, err := a.catalogs[kindPrint].evaluateAll(scope)
	if err != nil {
		return nil, err
	}
	var flattened []flatPrint
	defaultPrintIndex := defaultIndex(prints, defaultPrint)
	for printIndex, print := range prints {
		layerHeight, _, err := domain.ParseNumber(print.values[optionLayerHeight])
		if err != nil {
			return nil, fmt.Errorf("layer height of print preset %q: %w", print.name, err)
		}
		printScope := scope.
			with(printPrefix, a.vendor.info.Features.Presets[kindPrint].defaults()).
			with(printPrefix, print.features).
			with(printPrefix, map[string]any{optionLayerHeight: layerHeight})
		tools, err := a.catalogs[kindToolPrint].evaluateAll(printScope)
		if err != nil {
			return nil, err
		}
		if len(tools) == 0 && machine.toolCount == 1 {
			tools = []preset{{}}
		}
		defaultToolIndex := defaultIndex(tools, print.values[optionDefaultTool])
		for toolIndex, tool := range tools {
			combined := preset{name: print.name, values: maps.Clone(print.values)}
			if len(tool.values) > 0 {
				combined.name = tool.name
			}
			maps.Copy(combined.values, tool.values)
			delete(combined.values, optionDefaultTool)
			flattened = append(flattened, flatPrint{
				preset:   combined,
				scope:    printScope,
				selected: printIndex == defaultPrintIndex && toolIndex == defaultToolIndex,
			})
		}
	}
	return flattened, nil
}

func defaultIndex(presets []preset, name string) int {
	return max(0, slices.IndexFunc(presets, func(candidate preset) bool { return shortName(candidate.name) == name }))
}

func moveExtruderOptions(printer domain.Values, prints []flatPrint, slotCount int) {
	selected := prints[max(0, slices.IndexFunc(prints, func(print flatPrint) bool { return print.selected }))]
	printer[optionDefaultPrint] = selected.name
	for key, value := range maps.Clone(selected.values) {
		option := schema.PrusaSlicer[key]
		if !option.IsList() {
			continue
		}
		printer[key] = value
		if !option.IsText() {
			printer[key] = repeat(value, slotCount)
		}
		for _, print := range prints {
			if print.values[key] == value {
				delete(print.values, key)
			}
		}
	}
}

func repeat(list string, count int) string {
	items := strings.Split(list, listSeparator)
	repeated := make([]string, count)
	for i := range repeated {
		repeated[i] = items[i%len(items)]
	}
	return strings.Join(repeated, listSeparator)
}

func (a *assembler) addFilaments(printer domain.Preset, prints []flatPrint) error {
	catalog := a.catalogs[kindFilament]
	defaultFilament := strings.Join(printer.Values.Texts(optionDefaultFilament), "")
	for _, root := range catalog.roots {
		printsOf := map[*outcome][]string{}
		var outcomes []*outcome
		for _, print := range prints {
			result, err := catalog.evaluate(root, print.scope)
			if err != nil {
				return err
			}
			if !result.readsPrint {
				printsOf, outcomes = nil, []*outcome{result}
				break
			}
			if _, found := printsOf[result]; !found {
				outcomes = append(outcomes, result)
			}
			printsOf[result] = append(printsOf[result], print.name)
		}
		for _, result := range outcomes {
			for _, filament := range result.presets {
				if len(a.scope.FilamentVendors) > 0 && !slices.Contains(a.scope.FilamentVendors, filament.values.Text(optionVendor)) {
					continue
				}
				filament.values = maps.Clone(filament.values)
				writePressureAdvance(filament.values, printer.Values[optionFlavor])
				a.filaments.add(printer.Name, filament, printsOf[result])
				if shortName(filament.name) == defaultFilament {
					printer.Values[optionDefaultFilament] = serialize(typeStrings, filament.name)
				}
			}
		}
	}
	return nil
}

type collector struct {
	kind      domain.Kind
	presets   []domain.Preset
	positions map[string]int
}

func newCollector(kind domain.Kind) collector {
	return collector{kind: kind, positions: map[string]int{}}
}

func (c *collector) add(printer string, source preset, prints []string) {
	identity := fmt.Sprintf("%q %q %q", source.name, prints, map[string]string(source.values))
	position, found := c.positions[identity]
	if !found {
		position = len(c.presets)
		c.positions[identity] = position
		c.presets = append(c.presets, domain.Preset{
			Kind: c.kind, Name: source.name, Values: maps.Clone(source.values), Prints: prints,
		})
	}
	c.presets[position].Printers = append(c.presets[position].Printers, printer)
}
