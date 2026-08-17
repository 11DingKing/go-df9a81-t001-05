package model

import "testing"

func TestComponentTypeString(t *testing.T) {
	cases := map[ComponentType]string{
		Traditional:       "traditional",
		Electrified:       "electrified",
		ComponentType(99): "unknown",
	}
	for ct, want := range cases {
		if got := ct.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", ct, got, want)
		}
	}
}

func TestComponentSpecsIntegrity(t *testing.T) {
	if len(ComponentSpecs) == 0 {
		t.Fatal("ComponentSpecs must not be empty")
	}
	seen := map[string]bool{}
	var elec, trad int
	for _, c := range ComponentSpecs {
		if c.Name == "" {
			t.Error("component spec has empty name")
		}
		if seen[c.Name] {
			t.Errorf("duplicate component name %q", c.Name)
		}
		seen[c.Name] = true
		if c.Material < 0 || c.EnergyKWh < 0 || c.LaborHours < 0 {
			t.Errorf("component %q has negative resource usage", c.Name)
		}
		switch c.Type {
		case Electrified:
			elec++
		case Traditional:
			trad++
		default:
			t.Errorf("component %q has unknown type %d", c.Name, c.Type)
		}
	}
	if elec == 0 || trad == 0 {
		t.Errorf("expected both electrified and traditional components, got elec=%d trad=%d", elec, trad)
	}
}
