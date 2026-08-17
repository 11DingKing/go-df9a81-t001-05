// Package plan orchestrates the end-to-end planning run: it validates options,
// reads and parses every input stream, validates the merged bases, computes
// costs and the suggested allocation, and writes the report atomically. Errors
// are classified as input or internal so the CLI can choose a stable exit code,
// and a failed run never leaves a partial report behind.
package plan

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/calc"
	"github.com/eucapacity/realloc/internal/input"
	"github.com/eucapacity/realloc/internal/model"
	"github.com/eucapacity/realloc/internal/report"
	"github.com/eucapacity/realloc/internal/validate"
)

// Options describes one planner invocation.
type Options struct {
	TargetYear  int
	From        time.Time // planning start; deadline is 31 Dec of TargetYear
	BEVRatio    float64
	HybridRatio float64
	Demand      int
	Inputs      []string // file paths, or "-" for stdin
	Output      string   // file path, or "-" / "" for stdout
	Format      string   // "text" or "json"
	Stdin       io.Reader
	Stdout      io.Writer
}

// Run executes the full pipeline. Every error it returns is a typed apperr.Error
// so the caller can derive a stable exit code.
func Run(ctx context.Context, opts Options) error {
	if err := validateOptions(opts); err != nil {
		return err
	}

	bases, err := readInputs(ctx, opts)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return apperr.NewInternal("PLAN_CANCELLED", "planning cancelled before validation", err)
	}
	if err := validate.Check(bases); err != nil {
		return err
	}

	p := calc.Params{
		TargetYear:  opts.TargetYear,
		WindowWeeks: windowWeeks(opts.From, opts.TargetYear),
		BEVRatio:    opts.BEVRatio,
		HybridRatio: opts.HybridRatio,
		Demand:      opts.Demand,
	}
	if err := ctx.Err(); err != nil {
		return apperr.NewInternal("PLAN_CANCELLED", "planning cancelled before costing", err)
	}

	costs, err := calc.ComputeCosts(ctx, bases, p)
	if err != nil {
		return err
	}
	alloc, err := calc.Allocate(ctx, costs, bases, p)
	if err != nil {
		return err
	}

	data := report.Build(p, costs, alloc)
	return report.Write(ctx, opts.Output, opts.Format, data, opts.Stdout)
}

// validateOptions checks CLI-level parameters and returns an input error on any
// violation, so misconfiguration is surfaced before any file is touched.
func validateOptions(opts Options) error {
	if opts.TargetYear < 2000 || opts.TargetYear > 2100 {
		return apperr.NewInput("INPUT_BAD_TARGET_YEAR", "target-year must be between 2000 and 2100", nil)
	}
	if opts.From.IsZero() {
		return apperr.NewInput("INPUT_BAD_FROM", "from date is required", nil)
	}
	deadline := endOfYear(opts.TargetYear)
	if !opts.From.Before(deadline) {
		return apperr.NewInput("INPUT_BAD_WINDOW",
			fmt.Sprintf("from date %s must be before the target-year deadline %s", opts.From.Format("2006-01-02"), deadline.Format("2006-01-02")), nil)
	}
	if opts.BEVRatio < 0 || opts.BEVRatio > 1 {
		return apperr.NewInput("INPUT_BAD_BEV_RATIO", "bev-ratio must be in [0,1]", nil)
	}
	if opts.HybridRatio < 0 || opts.HybridRatio > 1 {
		return apperr.NewInput("INPUT_BAD_HYBRID_RATIO", "hybrid-ratio must be in [0,1]", nil)
	}
	if opts.BEVRatio+opts.HybridRatio > 1 {
		return apperr.NewInput("INPUT_BAD_DEMAND_SPLIT", "bev-ratio + hybrid-ratio must not exceed 1", nil)
	}
	if opts.Demand <= 0 {
		return apperr.NewInput("INPUT_BAD_DEMAND", "demand must be positive", nil)
	}
	if len(opts.Inputs) == 0 {
		return apperr.NewInput("INPUT_NO_INPUT", "at least one --input is required", nil)
	}
	if opts.Output == "" {
		return apperr.NewInput("INPUT_NO_OUTPUT", "--output is required", nil)
	}
	if _, err := report.ParseFormat(opts.Format); err != nil {
		return err
	}
	return nil
}

// readInputs opens every input path (or stdin) and parses it, merging the
// resulting base slices in the order given so the duplicate check sees the
// full set.
func readInputs(ctx context.Context, opts Options) ([]model.Base, error) {
	var slices [][]model.Base
	for _, path := range opts.Inputs {
		r, closeFn, err := openInput(path, opts.Stdin)
		if err != nil {
			return nil, err
		}
		bases, perr := input.Parse(ctx, r)
		_ = closeFn()
		if perr != nil {
			return nil, perr
		}
		slices = append(slices, bases)
		if err := ctx.Err(); err != nil {
			return nil, apperr.NewInternal("PLAN_CANCELLED", "planning cancelled during input read", err)
		}
	}
	return input.Merge(slices...), nil
}

// openInput returns a reader for a path, using stdin for the "-" sentinel.
func openInput(path string, stdin io.Reader) (io.Reader, func() error, error) {
	if path == "-" {
		if stdin == nil {
			return nil, nil, apperr.NewInput("INPUT_NO_STDIN", "stdin requested but no reader provided", nil)
		}
		return stdin, func() error { return nil }, nil
	}
	if err := report.EnsureFilePresent(path); err != nil {
		return nil, nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, apperr.NewInput("INPUT_OPEN_FAILED", "failed to open input file: "+path, err)
	}
	return f, f.Close, nil
}

// windowWeeks is the number of weeks between the planning start and the
// target-year deadline.
func windowWeeks(from time.Time, targetYear int) float64 {
	return endOfYear(targetYear).Sub(from).Hours() / 24 / 7
}

// endOfYear returns the last instant of the given calendar year in UTC.
func endOfYear(year int) time.Time {
	return time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC)
}
