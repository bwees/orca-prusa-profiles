package domain

type Rewrite struct {
	Pattern string `yaml:"pattern"`
	Replace string `yaml:"replace"`
}

type Profile struct {
	Vendor        string            `yaml:"vendor"`
	PrusaSlicer   int               `yaml:"prusaslicer"`
	Scope         Scope             `yaml:"scope"`
	Models        map[string]string `yaml:"models"`
	ModelFamily   string            `yaml:"model_family"`
	PresetGroups  []string          `yaml:"preset_groups"`
	PrintNames    []Rewrite         `yaml:"print_names"`
	FilamentNames []Rewrite         `yaml:"filament_names"`
	Ignored       map[string]string `yaml:"ignored_settings"`
}
