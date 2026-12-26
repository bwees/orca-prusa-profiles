package domain

type Rewrite struct {
	Pattern string `yaml:"pattern"`
	Replace string `yaml:"replace"`
}

type Override struct {
	Names         string            `yaml:"names"`
	Kind          Kind              `yaml:"kind"`
	Settings      map[string]string `yaml:"settings"`
	AddedPrinters Rewrite           `yaml:"added_printers"`
	Reason        string            `yaml:"reason"`
}

type Patch struct {
	Printers string `yaml:"printers"`
	Setting  string `yaml:"setting"`
	Find     string `yaml:"find"`
	Replace  string `yaml:"replace"`
	Reason   string `yaml:"reason"`
}

type ChamberWait struct {
	Printers     string `yaml:"printers"`
	Above        string `yaml:"above"`
	ExceptVendor string `yaml:"except_vendor"`
	Reason       string `yaml:"reason"`
}

type Profile struct {
	Vendor         string            `yaml:"vendor"`
	Scope          Scope             `yaml:"scope"`
	Models         map[string]string `yaml:"models"`
	ModelFamily    string            `yaml:"model_family"`
	PresetGroups   []string          `yaml:"preset_groups"`
	PrintNames     []Rewrite         `yaml:"print_names"`
	FilamentNames  []Rewrite         `yaml:"filament_names"`
	Overrides      []Override        `yaml:"overrides"`
	Patches        []Patch           `yaml:"patches"`
	ChamberWait    ChamberWait       `yaml:"chamber_wait"`
	ChamberTargets map[string]string `yaml:"chamber_targets"`
	Ignored        map[string]string `yaml:"ignored_settings"`
}
