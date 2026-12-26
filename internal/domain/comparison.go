package domain

type Change struct {
	Setting string
	Before  string
	After   string
}

type SettingRule struct {
	Kind   Kind
	Source string
	Target string
	Value  string
	Reason string
}

type Adjustment struct {
	Name    string
	Reason  string
	Presets int
}
