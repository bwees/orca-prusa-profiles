package convert

import (
	"fmt"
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
}

func newNamer(profile domain.Profile, existing domain.Library) (*namer, error) {
	names := &namer{profile: profile, rewrites: map[domain.Kind][]rewriter{}, existing: map[domain.Kind]map[string]string{}}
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
			names.existing[kind][normalize(preset.Name)] = preset.Name
		}
	}
	return names, nil
}

func normalize(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), " ", "")
	product, target, found := strings.Cut(name, "@")
	if !found {
		return name
	}
	return product + "@" + strings.TrimPrefix(target, "prusa")
}

func (n *namer) known(kind domain.Kind, name string) string {
	if existing, found := n.existing[kind][normalize(name)]; found {
		return existing
	}
	return name
}

func (n *namer) preset(kind domain.Kind, source string) string {
	for _, rewrite := range n.rewrites[kind] {
		source = rewrite.pattern.ReplaceAllString(source, rewrite.replace)
	}
	return n.known(kind, source)
}

func (n *namer) variant(name, model string) string {
	return name + " + " + strings.TrimPrefix(model, n.profile.Vendor+" ")
}

func (n *namer) group(kind domain.Kind, source string) string {
	product, target, _ := strings.Cut(n.preset(kind, source), "@")
	if kind == domain.KindFilament {
		return strings.TrimSpace(product)
	}
	return target
}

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
		entry.name = n.known(domain.KindPrinter, base+variants[name]+" "+entry.nozzle+" nozzle")
	}
	return assignments, nil
}

func (c *conversion) models(bundle domain.Bundle, filaments []domain.TargetPreset) []domain.TargetModel {
	sources := map[string]domain.Model{}
	for _, model := range bundle.Models {
		sources[model.ID] = model
	}
	kept := map[string]domain.TargetModel{}
	for _, model := range c.existing.Models {
		kept[model.Name] = model
	}
	var models []domain.TargetModel
	for _, name := range c.order {
		printer := c.printers[name]
		index := slices.IndexFunc(models, func(model domain.TargetModel) bool { return model.Name == printer.model })
		if index >= 0 {
			models[index].Nozzles = append(models[index].Nozzles, printer.nozzle)
			continue
		}
		origin := sources[printer.values.text("printer_model")]
		model := domain.TargetModel{
			Name: printer.model, Source: origin.ID, Family: c.profile.ModelFamily, Nozzles: []string{printer.nozzle},
			BedModel: origin.BedModel, BedTexture: origin.BedTexture, Cover: origin.Thumbnail,
			DefaultMaterials: defaultMaterials(origin, printer, filaments),
		}
		if old, found := kept[printer.model]; found {
			model.BedModel, model.BedTexture, model.Cover = old.BedModel, old.BedTexture, old.Cover
		}
		models = append(models, model)
	}
	for i := range models {
		slices.Sort(models[i].Nozzles)
	}
	return models
}

func defaultMaterials(model domain.Model, printer *machine, filaments []domain.TargetPreset) []string {
	products := []string{}
	for _, material := range model.DefaultMaterials {
		product, _, _ := strings.Cut(material, "@")
		products = append(products, strings.TrimSpace(product))
	}
	var materials []string
	for _, filament := range filaments {
		product, _, _ := strings.Cut(filament.Sources[0], "@")
		product = strings.TrimSpace(product)
		if slices.Contains(filament.Printers, printer.name) && slices.Contains(products, product) && len(filament.Prints) == 0 {
			materials = append(materials, filament.Name)
		}
	}
	return materials
}
