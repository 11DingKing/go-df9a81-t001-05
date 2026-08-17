// Package calc performs the per-base unit-cost computation, time-window
// feasibility analysis and demand allocation that drive the planner's output.
// All computation is deterministic: results are sorted and free of map-iteration
// order so re-runs produce byte-identical reports.
package calc

import (
	"context"
	"sort"
	"sync"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

// Params bundles the planning parameters shared by every base computation.
type Params struct {
	TargetYear  int                   // deadline year (deadline is 31 Dec of this year)
	WindowWeeks float64               // weeks available between planning start and deadline
	BEVRatio    float64               // share of demand that is pure-electric
	HybridRatio float64               // share of demand that is hybrid
	Demand      int                   // total vehicle-equivalent sets demanded for the year
	Components  []model.ComponentSpec // component catalogue (defaults to model.ComponentSpecs)
}

// ElecDemand returns the number of electrified vehicle-sets demanded. A BEV and
// a hybrid each require one electrified set.
func (p Params) ElecDemand() int { return ratio(p.Demand, p.BEVRatio+p.HybridRatio) }

// TradDemand returns the number of traditional vehicle-sets demanded. A hybrid
// and a pure-ICE vehicle each require one traditional set.
func (p Params) TradDemand() int { return ratio(p.Demand, p.HybridRatio+(1-p.BEVRatio-p.HybridRatio)) }

// ratio rounds a demand*ratio product to the nearest non-negative integer.
func ratio(demand int, r float64) int {
	if demand <= 0 || r <= 0 {
		return 0
	}
	v := int(float64(demand)*r + 0.5)
	if v < 0 {
		return 0
	}
	return v
}

// UnitCost computes the unit cost (EUR) of a single component at a base. The
// one-off electrification subsidy is amortised across the base's annual
// capacity and applied only to electrified components, never reducing the
// direct cost below zero. Tax is applied last.
func UnitCost(b model.Base, spec model.ComponentSpec) float64 {
	direct := spec.Material + b.EnergyPrice*spec.EnergyKWh + b.LaborRate*spec.LaborHours
	if spec.Type == model.Electrified && b.Capacity > 0 {
		subsidyPerUnit := b.Subsidy / float64(b.Capacity)
		if subsidyPerUnit > direct {
			subsidyPerUnit = direct
		}
		direct -= subsidyPerUnit
	}
	if direct < 0 {
		direct = 0
	}
	return direct * (1 + b.TaxRate)
}

// ComputeCosts evaluates every base concurrently, producing sorted CostResults.
// A base is feasible for electrified production when its transform time is
// strictly less than the planning window; its effective electrified capacity
// scales by the production fraction remaining after transformation.
func ComputeCosts(ctx context.Context, bases []model.Base, p Params) ([]model.CostResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, apperr.NewInternal("CALC_CANCELLED", "cost computation cancelled", err)
	}
	components := p.Components
	if len(components) == 0 {
		components = model.ComponentSpecs
	}

	results := make([]model.CostResult, len(bases))
	type job struct {
		index int
		base  model.Base
	}
	jobs := make(chan job)
	var workerErr error
	var workerErrMu sync.Mutex

	var wg sync.WaitGroup
	workers := 4
	if workers > len(bases) {
		workers = len(bases)
	}
	if workers < 1 {
		workers = 1
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if err := ctx.Err(); err != nil {
					workerErrMu.Lock()
					if workerErr == nil {
						workerErr = apperr.NewInternal("CALC_CANCELLED", "cost computation cancelled", err)
					}
					workerErrMu.Unlock()
					continue
				}
				results[j.index] = computeOne(j.base, components, p)
			}
		}()
	}
	for i, b := range bases {
		jobs <- job{index: i, base: b}
	}
	close(jobs)
	wg.Wait()

	if workerErr != nil {
		return nil, workerErr
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].BaseID < results[j].BaseID
	})
	return results, nil
}

// computeOne evaluates a single base into a CostResult.
func computeOne(b model.Base, components []model.ComponentSpec, p Params) model.CostResult {
	r := model.CostResult{
		BaseID:         b.ID,
		Country:        b.Country,
		TransformWeeks: b.TransformWeeks,
		ComponentCosts: make(map[string]float64, len(components)),
	}
	for _, c := range components {
		cost := UnitCost(b, c)
		r.ComponentCosts[c.Name] = cost
		switch c.Type {
		case model.Electrified:
			r.ElectrifiedSet += cost
		case model.Traditional:
			r.TraditionalSet += cost
		}
	}

	if p.WindowWeeks <= 0 {
		return r
	}
	fraction := (p.WindowWeeks - b.TransformWeeks) / p.WindowWeeks
	if fraction <= 0 || b.TransformWeeks >= p.WindowWeeks {
		return r
	}
	r.Feasible = true
	r.EffectiveCap = int(float64(b.Capacity) * fraction)
	return r
}

// Allocate distributes electrified and traditional demand across bases using a
// deterministic greedy policy: electrified demand fills feasible bases sorted by
// ascending electrified-set cost (then base id); traditional demand then fills
// the remaining capacity of every base sorted by ascending traditional-set cost.
// Capacity is shared, so electrified allocation reduces traditional headroom.
func Allocate(ctx context.Context, costs []model.CostResult, bases []model.Base, p Params) (model.Allocation, error) {
	if err := ctx.Err(); err != nil {
		return model.Allocation{}, apperr.NewInternal("ALLOC_CANCELLED", "allocation cancelled", err)
	}

	capByBase := make(map[string]int, len(bases))
	for _, b := range bases {
		capByBase[b.ID] = b.Capacity
	}

	elecVol := make(map[string]int, len(costs))
	tradVol := make(map[string]int, len(costs))
	used := make(map[string]int, len(costs))

	alloc := model.Allocation{
		Results:    make([]model.AllocResult, 0, len(costs)),
		ElecDemand: p.ElecDemand(),
		TradDemand: p.TradDemand(),
	}

	// Electrified allocation over feasible bases.
	feasible := make([]model.CostResult, 0, len(costs))
	for _, c := range costs {
		if c.Feasible {
			feasible = append(feasible, c)
		}
	}
	sort.Slice(feasible, func(i, j int) bool {
		if feasible[i].ElectrifiedSet != feasible[j].ElectrifiedSet {
			return feasible[i].ElectrifiedSet < feasible[j].ElectrifiedSet
		}
		return feasible[i].BaseID < feasible[j].BaseID
	})

	elecRemaining := alloc.ElecDemand
	for _, c := range feasible {
		if elecRemaining <= 0 {
			break
		}
		avail := c.EffectiveCap - used[c.BaseID]
		if avail <= 0 {
			continue
		}
		take := avail
		if take > elecRemaining {
			take = elecRemaining
		}
		elecVol[c.BaseID] = take
		used[c.BaseID] += take
		elecRemaining -= take
	}
	alloc.ElecAlloc = alloc.ElecDemand - elecRemaining
	alloc.ElecUnmet = elecRemaining

	// Traditional allocation over all bases by ascending traditional-set cost.
	all := make([]model.CostResult, len(costs))
	copy(all, costs)
	sort.Slice(all, func(i, j int) bool {
		if all[i].TraditionalSet != all[j].TraditionalSet {
			return all[i].TraditionalSet < all[j].TraditionalSet
		}
		return all[i].BaseID < all[j].BaseID
	})

	tradRemaining := alloc.TradDemand
	for _, c := range all {
		if tradRemaining <= 0 {
			break
		}
		avail := capByBase[c.BaseID] - used[c.BaseID]
		if avail <= 0 {
			continue
		}
		take := avail
		if take > tradRemaining {
			take = tradRemaining
		}
		tradVol[c.BaseID] = take
		used[c.BaseID] += take
		tradRemaining -= take
	}
	alloc.TradAlloc = alloc.TradDemand - tradRemaining
	alloc.TradUnmet = tradRemaining

	for _, c := range costs {
		alloc.Results = append(alloc.Results, model.AllocResult{
			BaseID:         c.BaseID,
			Country:        c.Country,
			Feasible:       c.Feasible,
			ElectrifiedVol: elecVol[c.BaseID],
			TraditionalVol: tradVol[c.BaseID],
			Capacity:       capByBase[c.BaseID],
		})
	}
	sort.Slice(alloc.Results, func(i, j int) bool {
		return alloc.Results[i].BaseID < alloc.Results[j].BaseID
	})
	return alloc, nil
}
