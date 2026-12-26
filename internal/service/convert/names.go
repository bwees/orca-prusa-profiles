package convert

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

type rewriter struct {
	pattern *regexp.Regexp
	replace string
}

type namer struct {
	profile  domain.Profile
	rewrites map[domain.Kind][]rewriter
	existing map[domain.Kind]map[string]string
	targets  map[string]string
}

func newNamer(profile domain.Profile, existing domain.Library) (*namer, error) {
	names := &namer{profile: profile, rewrites: map[domain.Kind][]rewriter{}, existing: map[domain.Kind]map[string]string{}, targets: map[string]string{}}
	for kind, rewrites := range map[domain.Kind][]domain.Rewrite{
		domain.KindPrint:    profile.PrintNames,
		domain.KindFilament: profile.FilamentNames,
	} {
		for _, rewrite := range rewrites {
			pattern, err := regexp.Compile(rewrite.Pattern)
			if err != nil {
				return nil, fmt.Errorf("name pattern: %w", err)
			}
			names.rewrites[kind] = append(names.rewrites[kind], rewriter{pattern: pattern, replace: rewrite.Replace})
		}
	}
	for _, kind := range []domain.Kind{domain.KindPrinter, domain.KindPrint, domain.KindFilament} {
		names.existing[kind] = map[string]string{}
		for _, preset := range existing.Presets(kind) {
			names.existing[kind][names.normalize(preset.Name)] = preset.Name
			if _, target, found := strings.Cut(preset.Name, "@"); found {
				names.targets[compact(target)] = target
			}
		}
	}
	return names, nil
}

func compact(text string) string { return strings.ReplaceAll(strings.ToLower(text), " ", "") }

func (n *namer) normalize(name string) string {
	name = compact(name)
	product, target, found := strings.Cut(name, "@")
	if !found {
		return name
	}
	return product + "@" + strings.TrimPrefix(target, compact(n.profile.Vendor))
}

func (n *namer) known(kind domain.Kind, name string) string {
	if existing, found := n.existing[kind][n.normalize(name)]; found {
		return existing
	}
	product, target, _ := strings.Cut(name, "@")
	if spelling, found := n.targets[compact(target)]; found {
		return product + "@" + spelling
	}
	return name
}

func (n *namer) rewrite(kind domain.Kind, name string) string {
	for _, rewrite := range n.rewrites[kind] {
		name = rewrite.pattern.ReplaceAllString(name, rewrite.replace)
	}
	return name
}

func (n *namer) preset(kind domain.Kind, source string) string {
	return n.known(kind, n.rewrite(kind, source))
}

func commonWords(texts []string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(texts[0]), func(word string) bool {
		return slices.ContainsFunc(texts, func(text string) bool { return !slices.Contains(strings.Fields(text), word) })
	}), " ")
}

func (n *namer) belongsTo(name string, printers []*machine) bool {
	_, target, _ := strings.Cut(name, "@")
	withoutVendor := func(text string) string { return strings.TrimPrefix(compact(text), compact(n.profile.Vendor)) }
	return slices.ContainsFunc(printers, func(printer *machine) bool {
		return withoutVendor(strings.TrimSuffix(printer.name, nozzleSuffix)) == withoutVendor(target)
	})
}

func (n *namer) variant(name string, printers []*machine, taken map[string]bool) string {
	product, target, _ := strings.Cut(name, "@")
	if strings.HasPrefix(target, n.profile.Vendor) {
		product += "@" + n.profile.Vendor + " "
	} else {
		product += "@"
	}
	printers = slices.SortedStableFunc(slices.Values(printers), func(a, b *machine) int { return b.tools() - a.tools() })
	models := make([]string, len(printers))
	for i, printer := range printers {
		models[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSuffix(printer.name, nozzleSuffix), n.profile.Vendor))
	}
	var candidates []string
	shared := commonWords(models)
	if family, _, _ := strings.Cut(shared, " "); family != "" && strings.HasPrefix(models[0], family+" ") {
		candidates = append(candidates, product+shared)
	}
	for i, printer := range printers {
		if !strings.HasSuffix(target, printer.nozzle) {
			candidates = append(candidates, product+strings.TrimSpace(strings.TrimSuffix(models[i], printer.nozzle)))
		}
		candidates = append(candidates, product+models[i])
	}
	for number := 2; ; number++ {
		for _, candidate := range candidates {
			if !taken[candidate] {
				return candidate
			}
		}
		candidates = []string{fmt.Sprintf("%s (%d)", name, number)}
	}
}

func (n *namer) group(kind domain.Kind, source string) string {
	name := n.preset(kind, source)
	if kind == domain.KindFilament {
		return productName(name)
	}
	_, target, _ := strings.Cut(name, "@")
	return target
}

const nozzleSuffix = " nozzle"

var nozzleVariant = regexp.MustCompile(`^(\D*?)\s*([\d.]+)$`)

func (n *namer) machines(bundle domain.Bundle) (map[string]*machine, error) {
	type slot struct{ model, nozzle string }
	prefixes := map[slot][]string{}
	assignments := map[string]*machine{}
	variants := map[string]string{}
	for _, preset := range bundle.Printers {
		values := newSource(preset.Values)
		id := values.text("printer_model")
		base, found := n.profile.Models[id]
		if !found {
			base = id
		}
		for _, group := range n.profile.PresetGroups {
			if strings.Contains(preset.Name, " "+group) {
				base += " " + group
			}
		}
		parts := nozzleVariant.FindStringSubmatch(values.text("printer_variant"))
		if parts == nil {
			return nil, fmt.Errorf("printer %q: unknown variant %q", preset.Name, values.text("printer_variant"))
		}
		prefix := strings.Fields(parts[1] + " ")
		if len(prefix) > 0 {
			variants[preset.Name] = " " + prefix[0]
		}
		assignments[preset.Name] = &machine{model: base, nozzle: parts[2]}
		key := slot{base, parts[2]}
		prefixes[key] = append(prefixes[key], variants[preset.Name])
	}
	split := map[string]bool{}
	for key, values := range prefixes {
		if len(values) > 1 {
			split[key.model] = true
		}
	}
	for name, entry := range assignments {
		base := entry.model
		if split[base] {
			entry.model += variants[name]
		}
		entry.name = n.known(domain.KindPrinter, base+variants[name]+" "+entry.nozzle+nozzleSuffix)
	}
	return assignments, nil
}

func (c *conversion) models(bundle domain.Bundle, library domain.Library) []domain.TargetModel {
	sources := map[string]domain.Model{}
	for _, model := range bundle.Models {
		sources[model.ID] = model
	}
	kept := map[string]domain.TargetModel{}
	for _, model := range c.existing.Models {
		kept[model.Name] = model
	}
	var models []domain.TargetModel
	positions := map[string]int{}
	for _, preset := range library.Printers {
		name, nozzle := preset.Settings.First("printer_model"), preset.Settings.First("printer_variant")
		position, found := positions[name]
		if !found {
			position = len(models)
			positions[name] = position
			models = append(models, c.model(name, preset, sources, kept))
		}
		model := &models[position]
		model.Nozzles = append(model.Nozzles, nozzle)
		slices.Sort(model.Nozzles)
		materials := defaultMaterials(sources[model.Source], preset.Name, library.Filaments)
		for _, material := range append(materials, preset.Settings.First("default_filament_profile")) {
			if !slices.Contains(model.DefaultMaterials, material) {
				model.DefaultMaterials = append(model.DefaultMaterials, material)
			}
		}
	}
	return models
}

func (c *conversion) model(name string, printer domain.TargetPreset, sources map[string]domain.Model, kept map[string]domain.TargetModel) domain.TargetModel {
	old, exists := kept[name]
	if printer.CarriedOver {
		old.Nozzles = nil
		return old
	}
	origin := sources[c.printers[printer.Sources[0]].values.text("printer_model")]
	model := domain.TargetModel{
		Name: name, Source: origin.ID, Family: c.profile.ModelFamily,
		BedModel: origin.BedModel, BedTexture: origin.BedTexture, Cover: origin.Thumbnail,
	}
	if exists {
		model.BedModel, model.BedTexture, model.Cover = old.BedModel, old.BedTexture, old.Cover
		return model
	}
	for _, other := range c.existing.Models {
		if filepath.Base(other.BedModel) == filepath.Base(model.BedModel) {
			model.BedModel = other.BedModel
		}
		if filepath.Base(other.BedTexture) == filepath.Base(model.BedTexture) {
			model.BedTexture = other.BedTexture
		}
	}
	return model
}

func defaultMaterials(model domain.Model, printer string, filaments []domain.TargetPreset) []string {
	products := make([]string, len(model.DefaultMaterials))
	for i, material := range model.DefaultMaterials {
		products[i] = productName(material)
	}
	var materials []string
	for _, filament := range filaments {
		if !filament.CarriedOver && slices.Contains(filament.Printers, printer) && slices.Contains(products, productName(filament.Sources[0])) {
			materials = append(materials, filament.Name)
		}
	}
	return materials
}

func productName(preset string) string {
	name, _, _ := strings.Cut(preset, "@")
	return strings.TrimSpace(name)
}
