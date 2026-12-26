package verify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/bwees/orca-prusa-profiles/internal/gcode"
	"github.com/bwees/orca-prusa-profiles/internal/schema"
	"golang.org/x/sync/errgroup"
)

type ReferenceSlicer interface {
	Slice(ctx context.Context, settings domain.Values, center, model, directory string) (string, error)
}

type CandidateSlicer interface {
	Slice(ctx context.Context, presets map[domain.Kind]domain.TargetPreset, filamentCount int, model, directory string) (string, error)
}

type Service struct{}

func New() *Service { return &Service{} }

type Request struct {
	Bundle    domain.Bundle
	Library   domain.Library
	Links     []domain.Link
	Reference ReferenceSlicer
	Candidate CandidateSlicer
	Model     string
	Directory string
	Focus     domain.Kind
	Names     *regexp.Regexp
	Jobs      int
	KeepGCode bool
	Supports  bool
}

type Case struct {
	Name     string `json:"name"`
	Printer  string `json:"printer"`
	Print    string `json:"print"`
	Filament string `json:"filament"`
	TwoTools bool   `json:"two_tools"`
}

type Result struct {
	Case
	Error      string            `json:"error,omitempty"`
	Comparison *gcode.Comparison `json:"comparison,omitempty"`
}

const (
	folderPermission = 0o755
	filePermission   = 0o644
	secondTool       = "2"
	multiTool        = 2
	bedCenterDivisor = 2
)

func (s *Service) Verify(ctx context.Context, request Request) ([]Result, error) {
	cases := selectCases(request)
	results := make([]Result, len(cases))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(request.Jobs)
	for i, entry := range cases {
		group.Go(func() error {
			comparison, err := runCase(ctx, request, entry)
			results[i] = Result{Case: entry}
			if err != nil {
				results[i].Error = err.Error()
				return ctx.Err()
			}
			results[i].Comparison = &comparison
			return nil
		})
	}
	return results, group.Wait()
}

func selectCases(request Request) []Case {
	printers := map[string]domain.Preset{}
	for _, printer := range request.Bundle.Printers {
		printers[printer.Name] = printer
	}
	complete := func(printer domain.Preset) Case {
		filament, _ := request.Bundle.DefaultFilament(printer)
		print, _ := request.Bundle.DefaultPrint(printer, filament)
		return Case{Name: printer.Name, Printer: printer.Name, Print: print.Name, Filament: filament.Name}
	}
	var cases []Case
	switch request.Focus {
	case domain.KindPrinter:
		for _, printer := range request.Bundle.Printers {
			entry := complete(printer)
			cases = append(cases, entry)
			if len(printer.Values.List("nozzle_diameter")) >= multiTool {
				entry.Name += " two tools"
				entry.TwoTools = true
				cases = append(cases, entry)
			}
		}
	case domain.KindPrint:
		for _, print := range request.Bundle.Prints {
			entry := complete(printers[print.Printers[0]])
			entry.Name, entry.Print = print.Name, print.Name
			cases = append(cases, entry)
		}
	case domain.KindFilament:
		for _, filament := range request.Bundle.Filaments {
			entry := complete(printers[filament.Printers[0]])
			print, _ := request.Bundle.DefaultPrint(printers[filament.Printers[0]], filament)
			entry.Name, entry.Filament, entry.Print = filament.Name, filament.Name, print.Name
			cases = append(cases, entry)
		}
	}
	return slices.DeleteFunc(cases, func(entry Case) bool { return !request.Names.MatchString(entry.Name) })
}

func runCase(ctx context.Context, request Request, entry Case) (gcode.Comparison, error) {
	directory := filepath.Join(request.Directory, string(request.Focus), strings.ReplaceAll(entry.Name, "/", "_"))
	if err := errors.Join(os.RemoveAll(directory), os.MkdirAll(directory, folderPermission)); err != nil {
		return gcode.Comparison{}, err
	}
	settings, err := sourceSettings(request, entry)
	if err != nil {
		return gcode.Comparison{}, err
	}
	presets, err := targetPresets(request, entry)
	if err != nil {
		return gcode.Comparison{}, err
	}
	reference, err := request.Reference.Slice(ctx, settings, bedCenter(settings), request.Model, directory)
	if err != nil {
		return gcode.Comparison{}, err
	}
	candidate, err := request.Candidate.Slice(ctx, presets, len(settings.List("nozzle_diameter")), request.Model, directory)
	if err != nil {
		return gcode.Comparison{}, err
	}
	comparison, err := compare(reference, candidate)
	if err != nil {
		return comparison, err
	}
	if !request.KeepGCode {
		if err := errors.Join(os.Remove(reference), os.Remove(candidate)); err != nil {
			return comparison, err
		}
	}
	content, err := json.MarshalIndent(comparison, "", " ")
	if err != nil {
		return comparison, err
	}
	return comparison, errors.Join(
		os.WriteFile(filepath.Join(directory, "comparison.json"), content, filePermission),
		os.WriteFile(filepath.Join(directory, "comparison.txt"), []byte(comparison.String()), filePermission),
	)
}

func compare(reference, candidate string) (gcode.Comparison, error) {
	var reports [2]gcode.Report
	for i, path := range []string{reference, candidate} {
		file, err := os.Open(path)
		if err != nil {
			return gcode.Comparison{}, err
		}
		reports[i], err = gcode.Analyze(file)
		if err := errors.Join(err, file.Close()); err != nil {
			return gcode.Comparison{}, err
		}
	}
	const tolerance = 0.05
	return gcode.Compare(reports[0], reports[1], gcode.Tolerance{Default: tolerance}), nil
}

func sourceSettings(request Request, entry Case) (domain.Values, error) {
	bundle := request.Bundle
	settings := domain.Values{}
	for _, choice := range []struct {
		name    string
		presets []domain.Preset
	}{{entry.Printer, bundle.Printers}, {entry.Print, bundle.Prints}, {entry.Filament, bundle.Filaments}} {
		index := slices.IndexFunc(choice.presets, func(preset domain.Preset) bool { return preset.Name == choice.name })
		if index < 0 {
			return nil, fmt.Errorf("source preset %q does not exist", choice.name)
		}
		values := choice.presets[index].Values
		if choice.presets[index].Kind == domain.KindFilament {
			values = forEachTool(values, len(settings.List("nozzle_diameter")))
		}
		maps.Copy(settings, values)
	}
	maps.DeleteFunc(settings, func(key, _ string) bool { _, known := schema.PrusaSlicer[key]; return !known })
	settings["print_settings_id"] = entry.Print
	settings["printer_settings_id"] = entry.Printer
	settings["filament_settings_id"] = domain.Quote(slices.Repeat([]string{entry.Filament}, len(settings.List("nozzle_diameter"))))
	if entry.TwoTools {
		settings["infill_extruder"] = secondTool
	}
	if request.Supports {
		settings["support_material"], settings["support_material_auto"] = "1", "1"
	}
	return settings, nil
}

func forEachTool(values domain.Values, tools int) domain.Values {
	repeated := domain.Values{}
	for key, value := range values {
		option := schema.PrusaSlicer[key]
		switch {
		case !option.IsList():
			repeated[key] = value
		case strings.HasPrefix(option.Type, "String"):
			repeated[key] = domain.Quote(slices.Repeat(values.Texts(key), tools))
		default:
			repeated[key] = strings.Join(slices.Repeat([]string{value}, tools), ",")
		}
	}
	return repeated
}

func targetPresets(request Request, entry Case) (map[domain.Kind]domain.TargetPreset, error) {
	presets := map[domain.Kind]domain.TargetPreset{}
	for _, choice := range []struct {
		kind   domain.Kind
		source string
	}{{domain.KindPrinter, entry.Printer}, {domain.KindPrint, entry.Print}, {domain.KindFilament, entry.Filament}} {
		for _, preset := range request.Library.Presets(choice.kind) {
			compatible := choice.kind == domain.KindPrinter || slices.Contains(preset.Printers, presets[domain.KindPrinter].Name)
			if compatible && slices.Contains(request.Links, domain.Link{Kind: choice.kind, Source: choice.source, Target: preset.Name}) {
				presets[choice.kind] = preset
			}
		}
		if _, found := presets[choice.kind]; !found {
			return nil, fmt.Errorf("no target %s for %q on %q", choice.kind, choice.source, entry.Printer)
		}
	}
	print := presets[domain.KindPrint]
	print.Settings = maps.Clone(print.Settings)
	if entry.TwoTools {
		print.Settings.Set("sparse_infill_filament_id", secondTool)
	}
	if request.Supports {
		print.Settings.Set("enable_support", "1")
		print.Settings.Set("support_type", strings.Replace(print.Settings.First("support_type"), "manual", "auto", 1))
	}
	presets[domain.KindPrint] = print
	return presets, nil
}

func bedCenter(settings domain.Values) string {
	low, high := [2]float64{}, [2]float64{}
	for i, point := range settings.List("bed_shape") {
		for axis, text := range strings.SplitN(point, "x", len(low)) {
			value, _ := strconv.ParseFloat(text, 64)
			if i == 0 {
				low[axis], high[axis] = value, value
			}
			low[axis], high[axis] = min(low[axis], value), max(high[axis], value)
		}
	}
	return fmt.Sprintf("%g,%g", (low[0]+high[0])/bedCenterDivisor, (low[1]+high[1])/bedCenterDivisor)
}
