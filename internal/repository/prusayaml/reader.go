package prusayaml

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

const (
	extension         = ".yaml"
	presetFiles       = "preset-*" + extension
	fffTechnology     = "FFF"
	kindVendor        = "vendor"
	kindPrinter       = "printer"
	kindPrint         = "print"
	kindToolPrint     = "tool_print"
	kindFilament      = "filament"
	kindMaterial      = "material"
	kindTool          = "tool"
	kindFeeder        = "feeder"
	kindSheet         = "sheet"
	kindConfiguration = "printer_config"
)

type Reader struct{}

func New() *Reader { return &Reader{} }

func (r *Reader) Extension() string { return extension }

func (r *Reader) Read(path string, scope domain.Scope) (domain.Bundle, error) {
	directory := filepath.Dir(path)
	vendor, err := readVendor(path)
	if err != nil {
		return domain.Bundle{}, err
	}
	catalogs, err := readCatalogs(directory)
	if err != nil {
		return domain.Bundle{}, err
	}
	assembler := assembler{
		vendor:    vendor,
		catalogs:  catalogs,
		scope:     scope,
		prints:    newCollector(domain.KindPrint),
		filaments: newCollector(domain.KindFilament),
	}
	bundle := domain.Bundle{Vendor: vendor.info.Name, Version: vendor.info.Version}
	for _, config := range vendor.configurations {
		machine, err := vendor.machine(config, directory)
		if err != nil {
			return bundle, fmt.Errorf("printer configuration %q: %w", config.ID, err)
		}
		if machine.model.Technology != fffTechnology || slices.Contains(scope.ExcludePrinterModels, machine.model.ID) {
			continue
		}
		bundle.Models = append(bundle.Models, machine.model)
		for _, tool := range machine.tools {
			printer, err := assembler.printer(machine, tool)
			if err != nil {
				return bundle, fmt.Errorf("%s: %w", printer.Name, err)
			}
			bundle.Printers = append(bundle.Printers, printer)
		}
	}
	bundle.Prints = assembler.prints.presets
	bundle.Filaments = assembler.filaments.presets
	return bundle, nil
}

func readDocuments(path string, visit func(kind string, body ast.Node) error) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := parser.ParseBytes(content, 0)
	if err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	for _, document := range file.Docs {
		if document.Body == nil {
			continue
		}
		var header struct {
			Kind string `yaml:"kind"`
		}
		if err := yaml.NodeToValue(document.Body, &header); err != nil {
			return fmt.Errorf("decode %s: %w", path, err)
		}
		if err := visit(header.Kind, document.Body); err != nil {
			return fmt.Errorf("decode %s: %w", path, err)
		}
	}
	return nil
}

func readVendor(path string) (*vendor, error) {
	result := &vendor{parts: map[string][]part{}}
	err := readDocuments(path, func(kind string, body ast.Node) error {
		switch kind {
		case kindVendor:
			return yaml.NodeToValue(body, &result.info)
		case kindConfiguration:
			var config configuration
			err := yaml.NodeToValue(body, &config)
			result.configurations = append(result.configurations, config)
			return err
		}
		var decoded part
		err := yaml.NodeToValue(body, &decoded)
		result.parts[kind] = append(result.parts[kind], decoded)
		return err
	})
	return result, err
}

func readCatalogs(directory string) (map[string]*catalog, error) {
	filaments := newCatalog(kindFilament)
	catalogs := map[string]*catalog{
		kindPrinter:   newCatalog(kindPrinter),
		kindPrint:     newCatalog(kindPrint),
		kindToolPrint: newCatalog(kindToolPrint),
		kindFilament:  filaments,
		kindMaterial:  filaments,
	}
	paths, err := filepath.Glob(filepath.Join(directory, presetFiles))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		err := readDocuments(path, func(kind string, body ast.Node) error {
			catalog, found := catalogs[kind]
			if !found {
				return fmt.Errorf("unknown preset kind %q", kind)
			}
			var root node
			if err := yaml.NodeToValue(body, &root); err != nil {
				return err
			}
			catalog.add(&root)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return catalogs, nil
}
