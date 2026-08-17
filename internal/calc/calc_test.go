package calc

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func de01() model.Base {
	return model.Base{
		ID: "DE01", Country: "Germany", Capacity: 120000,
		EnergyPrice: 0.28, TaxRate: 0.19, LaborRate: 42.5,
		Subsidy: 1500000, TransformWeeks: 16,
	}
}

func engineBlock() model.ComponentSpec {
	return model.ComponentSpec{Name: "engine_block", Type: model.Traditional, Material: 380, EnergyKWh: 18, LaborHours: 3.2}
}

func batteryPack() model.ComponentSpec {
	return model.ComponentSpec{Name: "battery_pack", Type: model.Electrified, Material: 4200, EnergyKWh: 45, LaborHours: 4.0}
}

func TestUnitCost_Traditional(t *testing.T) {
	// 380 + 0.28*18 + 42.5*3.2 = 521.04 ; *1.19 = 620.0376
	got := UnitCost(de01(), engineBlock())
	if !approx(got, 620.0376) {
		t.Errorf("traditional unit cost = %v, want 620.0376", got)
	}
}

func TestUnitCost_ElectrifiedSubsidy(t *testing.T) {
	b := de01()
	got := UnitCost(b, batteryPack())
	// 4200 + 0.28*45 + 42.5*4 = 4382.6 ; subsidy/unit = 1500000/120000 = 12.5
	// direct = 4370.1 ; *1.19 = 5200.419
	if !approx(got, 5200.419) {
		t.Errorf("electrified unit cost = %v, want 5200.419", got)
	}
	// Without subsidy the cost should be higher.
	noSubsidy := model.Base{ID: "X", Country: "X", Capacity: 120000, EnergyPrice: 0.28, TaxRate: 0.19, LaborRate: 42.5, Subsidy: 0}
	if got >= UnitCost(noSubsidy, batteryPack()) {
		t.Error("subsidy should reduce electrified unit cost")
	}
}

func TestComputeCosts_Feasibility(t *testing.T) {
	p := Params{TargetYear: 2027, WindowWeeks: 104, BEVRatio: 0.5, HybridRatio: 0.2, Demand: 1000}
	feasible := de01() // 16 weeks < 104 -> feasible
	slow := de01()     // copy then make slow
	slow.ID = "ES01"
	slow.TransformWeeks = 120 // > 104 -> infeasible

	costs, err := ComputeCosts(context.Background(), []model.Base{feasible, slow}, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	byID := map[string]model.CostResult{}
	for _, c := range costs {
		byID[c.BaseID] = c
	}
	if !byID["DE01"].Feasible || byID["DE01"].EffectiveCap <= 0 || byID["DE01"].EffectiveCap >= 120000 {
		t.Errorf("DE01 should be feasible with reduced cap, got %+v", byID["DE01"])
	}
	if byID["ES01"].Feasible || byID["ES01"].EffectiveCap != 0 {
		t.Errorf("ES01 should be infeasible, got %+v", byID["ES01"])
	}
}

func TestComputeCosts_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ComputeCosts(ctx, []model.Base{de01()}, Params{WindowWeeks: 104})
	if err == nil || !apperr.IsInternal(err) {
		t.Fatalf("expected internal error, got %v", err)
	}
}

func TestComputeCosts_Deterministic(t *testing.T) {
	bases := []model.Base{de01(), de01(), de01()}
	bases[1].ID = "FR01"
	bases[2].ID = "ES01"
	p := Params{WindowWeeks: 104, BEVRatio: 0.4, HybridRatio: 0.3, Demand: 1000}
	first, err := ComputeCosts(context.Background(), bases, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := ComputeCosts(context.Background(), bases, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("ComputeCosts is not deterministic across runs")
	}
}

func TestAllocate_GreedySplit(t *testing.T) {
	// Two feasible bases: cheap has lower electrified set cost, so it should be
	// filled first for electrified demand.
	cheap := model.CostResult{BaseID: "CHEAP", Country: "X", Feasible: true, EffectiveCap: 1000, ElectrifiedSet: 100, TraditionalSet: 50}
	costly := model.CostResult{BaseID: "COSTLY", Country: "X", Feasible: true, EffectiveCap: 1000, ElectrifiedSet: 500, TraditionalSet: 60}
	bases := []model.Base{{ID: "CHEAP", Capacity: 1000}, {ID: "COSTLY", Capacity: 1000}}
	p := Params{WindowWeeks: 104, BEVRatio: 1.0, HybridRatio: 0.0, Demand: 800}
	alloc, err := Allocate(context.Background(), []model.CostResult{cheap, costly}, bases, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if alloc.ElecDemand != 800 {
		t.Errorf("elec demand = %d, want 800", alloc.ElecDemand)
	}
	byID := map[string]model.AllocResult{}
	for _, a := range alloc.Results {
		byID[a.BaseID] = a
	}
	if byID["CHEAP"].ElectrifiedVol != 800 {
		t.Errorf("cheap base should absorb all 800 electrified, got %d", byID["CHEAP"].ElectrifiedVol)
	}
	if byID["COSTLY"].ElectrifiedVol != 0 {
		t.Errorf("costly base should get 0 electrified, got %d", byID["COSTLY"].ElectrifiedVol)
	}
	if alloc.ElecUnmet != 0 {
		t.Errorf("expected 0 unmet electrified, got %d", alloc.ElecUnmet)
	}
}

func TestAllocate_UnmetDemand(t *testing.T) {
	cheap := model.CostResult{BaseID: "CHEAP", Country: "X", Feasible: true, EffectiveCap: 100, ElectrifiedSet: 100, TraditionalSet: 50}
	bases := []model.Base{{ID: "CHEAP", Capacity: 100}}
	p := Params{WindowWeeks: 104, BEVRatio: 1.0, HybridRatio: 0.0, Demand: 1000}
	alloc, err := Allocate(context.Background(), []model.CostResult{cheap}, bases, p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if alloc.ElecAlloc != 100 || alloc.ElecUnmet != 900 {
		t.Errorf("expected 100 allocated and 900 unmet, got alloc=%d unmet=%d", alloc.ElecAlloc, alloc.ElecUnmet)
	}
}
