package domain

type Kind string

const (
	KindPrinter  Kind = "printer"
	KindPrint    Kind = "print"
	KindFilament Kind = "filament"
)

type Values map[string]string

type Preset struct {
	Kind        Kind
	Name        string
	Values      Values
	RenamedFrom []string
	Printers    []string
	Prints      []string
}

type Model struct {
	ID               string
	Name             string
	Family           string
	Technology       string
	Variants         []string
	BedModel         string
	BedTexture       string
	Thumbnail        string
	DefaultMaterials []string
}

type Bundle struct {
	Vendor    string
	Version   string
	Models    []Model
	Printers  []Preset
	Prints    []Preset
	Filaments []Preset
}

type Scope struct {
	ExcludePrinterModels []string `yaml:"exclude_printer_models"`
	FilamentVendors      []string `yaml:"filament_vendors"`
}
