package prusayaml

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bwees/orca-prusa-profiles/internal/condition"
	"github.com/bwees/orca-prusa-profiles/internal/domain"
)

const (
	abstractPrefix = "*"
	tagSeparator   = "@"
	matchAll       = "all_matches"
	anyTool        = "any_tool"
	anyFeeder      = "any_feeder"
)

type node struct {
	ID                    string         `yaml:"id"`
	Name                  string         `yaml:"name"`
	Condition             string         `yaml:"condition"`
	Inherits              []string       `yaml:"inherits"`
	UnconditionalInherits []string       `yaml:"unconditional_inherits"`
	MatchMode             string         `yaml:"match_mode"`
	Values                map[string]any `yaml:"values"`
	Features              map[string]any `yaml:"features"`
	Variants              []node         `yaml:"variants"`
}

type fragment struct {
	name      string
	matchMode string
	values    map[string]any
	features  map[string]any
}

func (f fragment) with(override fragment) fragment {
	values := make(map[string]any, len(f.values)+len(override.values))
	maps.Copy(values, f.values)
	maps.Copy(values, override.values)
	features := make(map[string]any, len(f.features)+len(override.features))
	maps.Copy(features, f.features)
	maps.Copy(features, override.features)
	return fragment{
		name:      deriveName(override.name, f.name),
		matchMode: cmp.Or(override.matchMode, f.matchMode),
		values:    values,
		features:  features,
	}
}

func deriveName(name, parent string) string {
	if name == "" {
		return parent
	}
	parts := strings.Split(name, tagSeparator)
	inheritedTags := strings.Split(parent, tagSeparator)[1:]
	ownTags := slices.DeleteFunc(parts[1:], func(tag string) bool { return slices.Contains(inheritedTags, tag) })
	return strings.Join(slices.Concat(parts[:1], ownTags, inheritedTags), tagSeparator)
}

func shortName(name string) string {
	short, _, _ := strings.Cut(name, tagSeparator)
	return strings.TrimRight(short, " ")
}

type variables map[string]any

func (v variables) with(prefix string, features map[string]any) variables {
	extended := maps.Clone(v)
	for name, value := range features {
		if number, isNumber := toNumber(value); isNumber {
			value = number
		}
		extended[prefix+name] = value
	}
	return extended
}

type preset struct {
	name     string
	values   domain.Values
	features map[string]any
}

type outcome struct {
	reads      variables
	readsPrint bool
	presets    []preset
}

func (o *outcome) validFor(scope variables) bool {
	for name, value := range o.reads {
		if scope[name] != value {
			return false
		}
	}
	return true
}

type catalog struct {
	kind     string
	roots    []*node
	paths    map[string][]*node
	outcomes map[*node][]*outcome
}

func newCatalog(kind string) *catalog {
	return &catalog{kind: kind, paths: map[string][]*node{}, outcomes: map[*node][]*outcome{}}
}

func (c *catalog) add(root *node) {
	c.roots = append(c.roots, root)
	c.index(root, nil)
}

func (c *catalog) index(n *node, ancestors []*node) {
	path := append(slices.Clone(ancestors), n)
	id := cmp.Or(n.ID, n.Name)
	if _, found := c.paths[id]; !found {
		c.paths[id] = path
	}
	for i := range n.Variants {
		c.index(&n.Variants[i], path)
	}
}

func (c *catalog) path(id string) ([]*node, error) {
	path, found := c.paths[id]
	if !found {
		return nil, fmt.Errorf("%s preset %q does not exist", c.kind, id)
	}
	return path, nil
}

func (c *catalog) evaluateAll(scope variables) ([]preset, error) {
	var presets []preset
	for _, root := range c.roots {
		result, err := c.evaluate(root, scope)
		if err != nil {
			return nil, err
		}
		presets = append(presets, result.presets...)
	}
	slices.SortStableFunc(presets, func(a, b preset) int { return strings.Compare(a.name, b.name) })
	return presets, nil
}

func (c *catalog) evaluate(root *node, scope variables) (*outcome, error) {
	for _, known := range c.outcomes[root] {
		if known.validFor(scope) {
			return known, nil
		}
	}
	evaluation := evaluation{catalog: c, scope: scope, reads: variables{}}
	fragments, err := evaluation.resolve(root, []fragment{{}}, false)
	if err != nil {
		return nil, fmt.Errorf("%s preset %q: %w", c.kind, cmp.Or(root.Name, root.ID), err)
	}
	result := &outcome{reads: evaluation.reads}
	for name := range evaluation.reads {
		result.readsPrint = result.readsPrint || strings.HasPrefix(name, printPrefix)
	}
	for _, resolved := range fragments {
		if resolved.name == "" || strings.HasPrefix(resolved.name, abstractPrefix) {
			continue
		}
		result.presets = append(result.presets, preset{
			name:     resolved.name,
			values:   toLegacy(c.kind, resolved.values),
			features: resolved.features,
		})
	}
	c.outcomes[root] = append(c.outcomes[root], result)
	return result, nil
}

type evaluation struct {
	catalog *catalog
	scope   variables
	reads   variables
}

func (e *evaluation) Lookup(name string, _ int) (any, error) {
	value, found := e.scope[name]
	if !found {
		return nil, fmt.Errorf("unknown variable %q", name)
	}
	e.reads[name] = value
	return value, nil
}

func (e *evaluation) Call(function string, argument *condition.Expression) (bool, error) {
	if function != anyTool && function != anyFeeder {
		return false, fmt.Errorf("unknown function %q", function)
	}
	return argument.Evaluate(e)
}

func (e *evaluation) resolve(n *node, inherited []fragment, ignoreCondition bool) ([]fragment, error) {
	if !ignoreCondition {
		if holds, err := condition.Evaluate(n.Condition, e); err != nil || !holds {
			return nil, err
		}
	}
	fragments, err := e.apply(n, inherited, ignoreCondition)
	if err != nil || len(fragments) == 0 {
		return nil, err
	}
	variants, err := e.resolveVariants(n, fragments[0].matchMode)
	if err != nil || len(variants) == 0 {
		return fragments, err
	}
	product := make([]fragment, 0, len(fragments)*len(variants))
	for _, base := range fragments {
		for _, variant := range variants {
			product = append(product, base.with(variant))
		}
	}
	return product, nil
}

func (e *evaluation) apply(n *node, inherited []fragment, ignoreCondition bool) ([]fragment, error) {
	fragments := inherited
	for _, id := range n.Inherits {
		path, err := e.catalog.path(id)
		if err != nil {
			return nil, err
		}
		if len(path) != 1 {
			return nil, fmt.Errorf("inherits %q, which is not a top-level preset", id)
		}
		fragments, err = e.resolve(path[0], fragments, ignoreCondition || n.Condition != "")
		if err != nil || len(fragments) == 0 {
			return nil, err
		}
	}
	own := fragment{}
	for _, id := range n.UnconditionalInherits {
		path, err := e.catalog.path(id)
		if err != nil {
			return nil, err
		}
		for _, step := range path {
			applied, err := e.apply(step, fragments[:1], true)
			if err != nil {
				return nil, err
			}
			own = own.with(fragment{values: applied[0].values, features: applied[0].features})
		}
	}
	own = own.with(fragment{name: n.Name, matchMode: n.MatchMode, values: n.Values, features: n.Features})
	applied := make([]fragment, len(fragments))
	for i, base := range fragments {
		applied[i] = base.with(own)
	}
	return applied, nil
}

func (e *evaluation) resolveVariants(n *node, matchMode string) ([]fragment, error) {
	var resolved []fragment
	for i := range n.Variants {
		variant := &n.Variants[i]
		holds, err := condition.Evaluate(variant.Condition, e)
		if err != nil {
			return nil, err
		}
		if !holds {
			continue
		}
		fragments, err := e.resolve(variant, []fragment{{matchMode: matchMode}}, true)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, fragments...)
		if variant.Condition != "" && matchMode != matchAll {
			break
		}
	}
	return resolved, nil
}
