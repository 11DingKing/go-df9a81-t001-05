// Package model defines the core domain types for the electrification
// capacity reallocation planner: production bases, component specs and the
// result types produced by the calculation stage.
package model

// ComponentType categorises a component as traditional (ICE) or electrified.
type ComponentType int

const (
	// Traditional components serve combustion powertrains.
	Traditional ComponentType = iota
	// Electrified components serve battery-electric and hybrid powertrains.
	Electrified
)

// String returns a human-readable component category name.
func (c ComponentType) String() string {
	switch c {
	case Traditional:
		return "traditional"
	case Electrified:
		return "electrified"
	default:
		return "unknown"
	}
}

// ComponentSpec describes the per-unit resource usage of a component. These
// values are the engineering baseline used to derive unit costs at each base.
type ComponentSpec struct {
	Name       string
	Type       ComponentType
	Material   float64 // EUR of raw material per unit
	EnergyKWh  float64 // kWh consumed per unit
	LaborHours float64 // direct labour hours per unit
}

// ComponentSpecs is the catalogue of components the planner reasons about.
// A vehicle-equivalent electrified set is battery_pack + e_motor + inverter;
// a traditional set is engine_block + transmission + exhaust.
var ComponentSpecs = []ComponentSpec{
	{Name: "engine_block", Type: Traditional, Material: 380, EnergyKWh: 18, LaborHours: 3.2},
	{Name: "transmission", Type: Traditional, Material: 290, EnergyKWh: 12, LaborHours: 2.5},
	{Name: "exhaust", Type: Traditional, Material: 95, EnergyKWh: 6, LaborHours: 1.1},
	{Name: "battery_pack", Type: Electrified, Material: 4200, EnergyKWh: 45, LaborHours: 4.0},
	{Name: "e_motor", Type: Electrified, Material: 680, EnergyKWh: 22, LaborHours: 2.8},
	{Name: "inverter", Type: Electrified, Material: 410, EnergyKWh: 14, LaborHours: 2.0},
}

// Base is a single production site together with its local cost factors and
// electrification transformation parameters for the planning quarter.
type Base struct {
	ID             string  // unique site identifier, e.g. "DE01"
	Country        string  // country name, e.g. "Germany"
	Capacity       int     // annual vehicle-equivalent set ceiling
	EnergyPrice    float64 // EUR per kWh
	TaxRate        float64 // tax fraction applied to direct cost, e.g. 0.19
	LaborRate      float64 // EUR per labour hour
	Subsidy        float64 // one-off EUR grant for electrification retrofit
	TransformWeeks float64 // weeks required to electrify the site
}

// CostResult holds the unit-cost and feasibility outcome for one base.
type CostResult struct {
	BaseID         string
	Country        string
	ComponentCosts map[string]float64 // component name -> unit cost (EUR)
	ElectrifiedSet float64            // sum of electrified component unit costs
	TraditionalSet float64            // sum of traditional component unit costs
	Feasible       bool               // transformation completes within window
	EffectiveCap   int                // electrified sets/yr available after transform
	TransformWeeks float64            // weeks the base needs to electrify
}

// AllocResult holds the suggested production volumes for one base.
type AllocResult struct {
	BaseID         string
	Country        string
	Feasible       bool
	ElectrifiedVol int // suggested electrified vehicle-sets to produce
	TraditionalVol int // suggested traditional vehicle-sets to produce
	Capacity       int // annual capacity ceiling
}

// Allocation is the complete suggested production plan across all bases.
type Allocation struct {
	Results    []AllocResult
	ElecDemand int
	TradDemand int
	ElecUnmet  int
	TradUnmet  int
	ElecAlloc  int
	TradAlloc  int
}
