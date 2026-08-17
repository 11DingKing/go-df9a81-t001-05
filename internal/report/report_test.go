package report

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eucapacity/realloc/internal/calc"
	"github.com/eucapacity/realloc/internal/model"
)

func sampleData() Data {
	costs := []model.CostResult{
		{BaseID: "DE01", Country: "Germany", Feasible: true, EffectiveCap: 100000,
			ElectrifiedSet: 5200.42, TraditionalSet: 620.04, TransformWeeks: 16,
			ComponentCosts: map[string]float64{"battery_pack": 5200.42}},
		{BaseID: "ES01", Country: "Spain", Feasible: false, EffectiveCap: 0,
			ElectrifiedSet: 5400.00, TraditionalSet: 510.00, TransformWeeks: 120,
			ComponentCosts: map[string]float64{"battery_pack": 5400.00}},
	}
	alloc := model.Allocation{
		Results: []model.AllocResult{
			{BaseID: "DE01", Country: "Germany", Feasible: true, ElectrifiedVol: 100000, TraditionalVol: 0, Capacity: 120000},
			{BaseID: "ES01", Country: "Spain", Feasible: false, ElectrifiedVol: 0, TraditionalVol: 80000, Capacity: 80000},
		},
		ElecDemand: 100000, TradDemand: 80000, ElecAlloc: 100000, TradAlloc: 80000,
	}
	return Data{TargetYear: 2027, WindowWeeks: 104.29, BEVRatio: 0.35, HybridRatio: 0.25, ICERatio: 0.40,
		Demand: 500000, ElecDemand: 100000, TradDemand: 80000, Costs: costs, Allocation: alloc}
}

func TestRenderText_Sections(t *testing.T) {
	out := RenderText(sampleData())
	for _, want := range []string{
		"Electrification Capacity Reallocation Report",
		"== Unit Cost by Base",
		"== Electrified Cost Ranking",
		"== Suggested Production Volumes",
		"== Bases Unable to Complete Transformation in Time",
		"== Demand Coverage ==",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing section %q", want)
		}
	}
}

func TestRenderText_InfeasibleListed(t *testing.T) {
	out := RenderText(sampleData())
	if !strings.Contains(out, "ES01") {
		t.Error("infeasible base ES01 should appear in report")
	}
	if !strings.Contains(out, "120.0") {
		t.Error("transform weeks for infeasible base should be shown")
	}
}

func TestRenderJSON_Valid(t *testing.T) {
	b, err := RenderJSON(sampleData())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var m jsonModel
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m.TargetYear != 2027 || len(m.Costs) != 2 {
		t.Errorf("unexpected JSON model: %+v", m)
	}
	if len(m.Ranking) != 1 || m.Ranking[0].BaseID != "DE01" {
		t.Errorf("ranking should only include feasible base DE01, got %+v", m.Ranking)
	}
	if len(m.Infeasible) != 1 || m.Infeasible[0].BaseID != "ES01" {
		t.Errorf("infeasible should list ES01, got %+v", m.Infeasible)
	}
}

func TestWrite_AtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	d := sampleData()
	if err := Write(context.Background(), path, "text", d, nil); err != nil {
		t.Fatalf("first write: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}
	// Overwrite with a different target year; content must change.
	d.TargetYear = 2028
	if err := Write(context.Background(), path, "text", d, nil); err != nil {
		t.Fatalf("second write: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if string(first) == string(second) {
		t.Error("report was not overwritten with new content")
	}
	if !strings.Contains(string(second), "Target Year: 2028") {
		t.Error("overwritten report should reflect new target year")
	}
}

func TestWrite_BadFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")
	err := Write(context.Background(), path, "yaml", sampleData(), nil)
	if err == nil {
		t.Fatal("expected error for bad format")
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Error("no file should be written for a bad format")
	}
}

func TestParseFormat(t *testing.T) {
	for _, in := range []string{"", "text", "TEXT", "Json"} {
		if _, err := ParseFormat(in); err != nil {
			t.Errorf("ParseFormat(%q) unexpected error: %v", in, err)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("ParseFormat should reject unsupported format")
	}
}

func TestBuild(t *testing.T) {
	p := calc.Params{TargetYear: 2027, WindowWeeks: 100, BEVRatio: 0.3, HybridRatio: 0.2, Demand: 1000}
	d := Build(p, nil, model.Allocation{ElecDemand: 500, TradDemand: 700})
	if math.Abs(d.ICERatio-0.5) > 1e-9 {
		t.Errorf("ICE ratio = %v, want 0.5", d.ICERatio)
	}
}
