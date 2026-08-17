// Package report renders the planner's outcome as a human-readable text table or
// machine-readable JSON, and writes it atomically so a re-run fully replaces the
// previous report without ever leaving a partial file on disk.
package report

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/calc"
	"github.com/eucapacity/realloc/internal/model"
)

// Data is the fully computed view handed to the renderers.
type Data struct {
	TargetYear  int
	WindowWeeks float64
	BEVRatio    float64
	HybridRatio float64
	ICERatio    float64
	Demand      int
	ElecDemand  int
	TradDemand  int
	Costs       []model.CostResult
	Allocation  model.Allocation
}

// Build assembles report Data from params, cost results and allocation.
func Build(p calc.Params, costs []model.CostResult, alloc model.Allocation) Data {
	return Data{
		TargetYear:  p.TargetYear,
		WindowWeeks: p.WindowWeeks,
		BEVRatio:    p.BEVRatio,
		HybridRatio: p.HybridRatio,
		ICERatio:    1 - p.BEVRatio - p.HybridRatio,
		Demand:      p.Demand,
		ElecDemand:  alloc.ElecDemand,
		TradDemand:  alloc.TradDemand,
		Costs:       costs,
		Allocation:  alloc,
	}
}

// RenderText returns the human-readable report. All sections iterate sorted
// slices so the output is deterministic across runs.
func RenderText(d Data) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Electrification Capacity Reallocation Report\n")
	fmt.Fprintf(&b, "Target Year: %d\n", d.TargetYear)
	fmt.Fprintf(&b, "Planning Window: %.2f weeks\n", d.WindowWeeks)
	fmt.Fprintf(&b, "Demand: %d sets (BEV %.1f%%, Hybrid %.1f%%, ICE %.1f%%)\n",
		d.Demand, d.BEVRatio*100, d.HybridRatio*100, d.ICERatio*100)
	fmt.Fprintf(&b, "  Electrified sets needed: %d\n", d.ElecDemand)
	fmt.Fprintf(&b, "  Traditional sets needed: %d\n\n", d.TradDemand)

	b.WriteString("== Unit Cost by Base (EUR per vehicle-equivalent set) ==\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Base\tCountry\tElectrifiedSet\tTraditionalSet\tFeasible\tEffectiveElecCap")
	for _, c := range sortedCosts(d.Costs) {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%v\t%d\n",
			c.BaseID, c.Country, money(c.ElectrifiedSet), money(c.TraditionalSet), c.Feasible, c.EffectiveCap)
	}
	tw.Flush()
	b.WriteString("\n")

	b.WriteString("== Electrified Cost Ranking (feasible bases) ==\n")
	tw = tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Rank\tBase\tElectrifiedSet")
	for i, c := range rankedFeasible(d.Costs) {
		fmt.Fprintf(tw, "%d\t%s\t%s\n", i+1, c.BaseID, money(c.ElectrifiedSet))
	}
	tw.Flush()
	b.WriteString("\n")

	b.WriteString("== Suggested Production Volumes ==\n")
	tw = tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Base\tCountry\tElectrifiedVol\tTraditionalVol\tCapacity\tFeasible")
	for _, a := range sortedAlloc(d.Allocation.Results) {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%v\n",
			a.BaseID, a.Country, a.ElectrifiedVol, a.TraditionalVol, a.Capacity, a.Feasible)
	}
	tw.Flush()
	b.WriteString("\n")

	b.WriteString("== Bases Unable to Complete Transformation in Time ==\n")
	infeasible := infeasibleBases(d.Costs)
	if len(infeasible) == 0 {
		b.WriteString("(none)\n")
	} else {
		tw = tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "Base\tCountry\tTransformWeeksNeeded\tWindowWeeks")
		for _, c := range infeasible {
			fmt.Fprintf(tw, "%s\t%s\t%.1f\t%.2f\n", c.BaseID, c.Country, c.TransformWeeks, d.WindowWeeks)
		}
		tw.Flush()
	}
	b.WriteString("\n")

	fmt.Fprintf(&b, "== Demand Coverage ==\n")
	fmt.Fprintf(&b, "Electrified: %d allocated, %d unmet\n", d.Allocation.ElecAlloc, d.Allocation.ElecUnmet)
	fmt.Fprintf(&b, "Traditional: %d allocated, %d unmet\n", d.Allocation.TradAlloc, d.Allocation.TradUnmet)

	return b.String()
}

// money formats a EUR amount to two decimals.
func money(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func sortedCosts(cs []model.CostResult) []model.CostResult {
	out := make([]model.CostResult, len(cs))
	copy(out, cs)
	sort.Slice(out, func(i, j int) bool { return out[i].BaseID < out[j].BaseID })
	return out
}

func rankedFeasible(cs []model.CostResult) []model.CostResult {
	out := make([]model.CostResult, 0, len(cs))
	for _, c := range cs {
		if c.Feasible {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ElectrifiedSet != out[j].ElectrifiedSet {
			return out[i].ElectrifiedSet < out[j].ElectrifiedSet
		}
		return out[i].BaseID < out[j].BaseID
	})
	return out
}

func infeasibleBases(cs []model.CostResult) []model.CostResult {
	out := make([]model.CostResult, 0, len(cs))
	for _, c := range cs {
		if !c.Feasible {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BaseID < out[j].BaseID })
	return out
}

func sortedAlloc(rs []model.AllocResult) []model.AllocResult {
	out := make([]model.AllocResult, len(rs))
	copy(out, rs)
	sort.Slice(out, func(i, j int) bool { return out[i].BaseID < out[j].BaseID })
	return out
}

// jsonModel is the JSON projection of the report.
type jsonModel struct {
	TargetYear  int              `json:"target_year"`
	WindowWeeks float64          `json:"window_weeks"`
	BEVRatio    float64          `json:"bev_ratio"`
	HybridRatio float64          `json:"hybrid_ratio"`
	ICERatio    float64          `json:"ice_ratio"`
	Demand      int              `json:"demand"`
	ElecDemand  int              `json:"electrified_demand"`
	TradDemand  int              `json:"traditional_demand"`
	Costs       []jsonCostRow    `json:"costs"`
	Ranking     []jsonRankRow    `json:"electrified_ranking"`
	Allocation  []jsonAllocRow   `json:"allocation"`
	Infeasible  []jsonInfeasible `json:"infeasible_bases"`
	ElecAlloc   int              `json:"electrified_allocated"`
	ElecUnmet   int              `json:"electrified_unmet"`
	TradAlloc   int              `json:"traditional_allocated"`
	TradUnmet   int              `json:"traditional_unmet"`
}

type jsonCostRow struct {
	BaseID         string             `json:"base_id"`
	Country        string             `json:"country"`
	ElectrifiedSet float64            `json:"electrified_set"`
	TraditionalSet float64            `json:"traditional_set"`
	Feasible       bool               `json:"feasible"`
	EffectiveCap   int                `json:"effective_elec_cap"`
	TransformWeeks float64            `json:"transform_weeks"`
	ComponentCosts map[string]float64 `json:"component_costs"`
}

type jsonRankRow struct {
	Rank           int     `json:"rank"`
	BaseID         string  `json:"base_id"`
	ElectrifiedSet float64 `json:"electrified_set"`
}

type jsonAllocRow struct {
	BaseID         string `json:"base_id"`
	Country        string `json:"country"`
	Feasible       bool   `json:"feasible"`
	ElectrifiedVol int    `json:"electrified_vol"`
	TraditionalVol int    `json:"traditional_vol"`
	Capacity       int    `json:"capacity"`
}

type jsonInfeasible struct {
	BaseID         string  `json:"base_id"`
	Country        string  `json:"country"`
	TransformWeeks float64 `json:"transform_weeks"`
}

// RenderJSON returns the machine-readable report.
func RenderJSON(d Data) ([]byte, error) {
	m := jsonModel{
		TargetYear:  d.TargetYear,
		WindowWeeks: d.WindowWeeks,
		BEVRatio:    d.BEVRatio,
		HybridRatio: d.HybridRatio,
		ICERatio:    d.ICERatio,
		Demand:      d.Demand,
		ElecDemand:  d.ElecDemand,
		TradDemand:  d.TradDemand,
		ElecAlloc:   d.Allocation.ElecAlloc,
		ElecUnmet:   d.Allocation.ElecUnmet,
		TradAlloc:   d.Allocation.TradAlloc,
		TradUnmet:   d.Allocation.TradUnmet,
	}
	for _, c := range sortedCosts(d.Costs) {
		m.Costs = append(m.Costs, jsonCostRow{
			BaseID:         c.BaseID,
			Country:        c.Country,
			ElectrifiedSet: c.ElectrifiedSet,
			TraditionalSet: c.TraditionalSet,
			Feasible:       c.Feasible,
			EffectiveCap:   c.EffectiveCap,
			TransformWeeks: c.TransformWeeks,
			ComponentCosts: c.ComponentCosts,
		})
	}
	for i, c := range rankedFeasible(d.Costs) {
		m.Ranking = append(m.Ranking, jsonRankRow{Rank: i + 1, BaseID: c.BaseID, ElectrifiedSet: c.ElectrifiedSet})
	}
	for _, a := range sortedAlloc(d.Allocation.Results) {
		m.Allocation = append(m.Allocation, jsonAllocRow{
			BaseID: a.BaseID, Country: a.Country, Feasible: a.Feasible,
			ElectrifiedVol: a.ElectrifiedVol, TraditionalVol: a.TraditionalVol, Capacity: a.Capacity,
		})
	}
	for _, c := range infeasibleBases(d.Costs) {
		m.Infeasible = append(m.Infeasible, jsonInfeasible{BaseID: c.BaseID, Country: c.Country, TransformWeeks: c.TransformWeeks})
	}
	return json.MarshalIndent(m, "", "  ")
}

// Write renders the report in the requested format ("text" or "json") and writes
// it atomically. When path is "-" the report is written to w (typically stdout).
// Otherwise a temp file is created next to the target and renamed, so a failed
// run never partially overwrites an existing report.
func Write(ctx context.Context, path, format string, d Data, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return apperr.NewInternal("REPORT_CANCELLED", "report writing cancelled", err)
	}
	content, err := render(format, d)
	if err != nil {
		return err
	}

	if path == "-" || path == "" {
		if w == nil {
			return apperr.NewInternal("REPORT_NO_WRITER", "stdout writer is nil", nil)
		}
		if _, err := w.Write(content); err != nil {
			return apperr.NewInternal("REPORT_WRITE", "failed to write report to stdout", err)
		}
		return nil
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".realloc-report-*")
	if err != nil {
		return apperr.NewInternal("REPORT_TMP_CREATE", "failed to create temp report file", err)
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		cleanup()
		return apperr.NewInternal("REPORT_TMP_WRITE", "failed to write temp report", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return apperr.NewInternal("REPORT_TMP_CLOSE", "failed to close temp report", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		cleanup()
		return apperr.NewInternal("REPORT_TMP_CHMOD", "failed to set report permissions", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		// The scratch file still exists when the swap fails, so it must be
		// removed here too; otherwise every failed run leaks one.
		cleanup()
		return apperr.NewInternal("REPORT_RENAME", "failed to replace report file", err)
	}
	return nil
}

// render turns the report into bytes for the requested format.
func render(format string, d Data) ([]byte, error) {
	switch strings.ToLower(format) {
	case "text", "":
		return []byte(RenderText(d)), nil
	case "json":
		b, err := RenderJSON(d)
		if err != nil {
			return nil, apperr.NewInternal("REPORT_JSON", "failed to encode JSON report", err)
		}
		return b, nil
	default:
		return nil, apperr.NewInput("REPORT_BAD_FORMAT", "unknown report format: "+format, nil)
	}
}

// ParseFormat validates a format string and returns the canonical lower-cased
// form, defaulting to text. It lets the CLI fail fast with an input error.
func ParseFormat(format string) (string, error) {
	switch strings.ToLower(format) {
	case "", "text":
		return "text", nil
	case "json":
		return "json", nil
	default:
		return "", apperr.NewInput("REPORT_BAD_FORMAT", "unknown report format: "+format, nil)
	}
}

// EnsureFilePresent surfaces a clear input error when an input path does not
// exist; it is a no-op for the stdin sentinel "-".
func EnsureFilePresent(path string) error {
	if path == "-" || path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return apperr.NewInput("INPUT_FILE_MISSING", "cannot read input file: "+path, err)
	}
	return nil
}
