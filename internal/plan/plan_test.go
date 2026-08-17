package plan

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/eucapacity/realloc/internal/apperr"
)

const headerLine = "base_id\tcountry\tcapacity\tenergy_price\ttax_rate\tlabor_rate\tsubsidy\ttransform_weeks"

func validTSV() string {
	return headerLine + "\n" +
		"DE01\tGermany\t120000\t0.28\t0.19\t42.5\t1500000\t16\n" +
		"FR01\tFrance\t90000\t0.25\t0.20\t38.0\t1200000\t20\n" +
		"ES01\tSpain\t80000\t0.22\t0.21\t30.0\t900000\t120\n" +
		"IT01\tItaly\t70000\t0.30\t0.22\t34.0\t0\t10\n"
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func baseOpts(input, output string) Options {
	return Options{
		TargetYear:  2027,
		From:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		BEVRatio:    0.35,
		HybridRatio: 0.25,
		Demand:      500000,
		Inputs:      []string{input},
		Output:      output,
		Format:      "text",
		Stdout:      &bytes.Buffer{},
	}
}

func TestRun_HappyPath(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out := filepath.Join(dir, "report.txt")

	if err := Run(context.Background(), baseOpts(in, out)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	s := string(b)
	for _, want := range []string{"Target Year: 2027", "DE01", "FR01", "ES01", "Suggested Production Volumes"} {
		if !bytesContains(b, want) {
			t.Errorf("report missing %q", want)
		}
	}
	// ES01 (120 weeks) cannot transform within the ~104 week window.
	if !bytesContains(b, "Bases Unable to Complete Transformation in Time") {
		t.Error("infeasible section missing")
	}
	_ = s
}

func bytesContains(b []byte, want string) bool { return bytes.Contains(b, []byte(want)) }

func TestRun_InputError_MissingEnergy(t *testing.T) {
	dir := t.TempDir()
	bad := headerLine + "\nDE01\tGermany\t120000\t\t0.19\t42.5\t1500000\t16\n"
	in := writeFile(t, dir, "bad.tsv", bad)
	out := filepath.Join(dir, "report.txt")

	err := Run(context.Background(), baseOpts(in, out))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Error("no report file should be produced on input error")
	}
}

func TestRun_InputError_DuplicateBase(t *testing.T) {
	dir := t.TempDir()
	dup := headerLine + "\nDE01\tGermany\t120000\t0.28\t0.19\t42.5\t1500000\t16\nDE01\tGermany\t100\t0.28\t0.19\t42.5\t1500000\t16\n"
	in := writeFile(t, dir, "dup.tsv", dup)
	out := filepath.Join(dir, "report.txt")

	err := Run(context.Background(), baseOpts(in, out))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_DUPLICATE_BASE" {
		t.Errorf("expected INPUT_DUPLICATE_BASE, got %q", apperr.CodeOf(err))
	}
}

func TestRun_InternalError_Cancelled(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out := filepath.Join(dir, "report.txt")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Run(ctx, baseOpts(in, out))
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
	if apperr.IsInput(err) {
		t.Errorf("cancellation should not be an input error, got %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Error("no report file should be produced when cancelled")
	}
}

func TestRun_IdempotentOverwriteAndFailureRecovery(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out := filepath.Join(dir, "report.txt")

	// First successful run.
	opts := baseOpts(in, out)
	opts.Demand = 500000
	if err := Run(context.Background(), opts); err != nil {
		t.Fatalf("first run: %v", err)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read first: %v", err)
	}

	// Second run with different demand fully overwrites the report.
	opts.Demand = 600000
	if err := Run(context.Background(), opts); err != nil {
		t.Fatalf("second run: %v", err)
	}
	second, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read second: %v", err)
	}
	if string(first) == string(second) {
		t.Error("report should change when demand changes")
	}

	// A failing run must not corrupt the existing report.
	bad := writeFile(t, dir, "bad.tsv", headerLine+"\nDE01\tGermany\t-1\t0.28\t0.19\t42.5\t1500000\t16\n")
	badOpts := baseOpts(bad, out)
	if err := Run(context.Background(), badOpts); err == nil {
		t.Fatal("expected error for negative capacity")
	}
	still, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read after failure: %v", err)
	}
	if string(still) != string(second) {
		t.Error("failed run must leave the previous report intact (failure recovery)")
	}
}

func TestRun_Deterministic(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out1 := filepath.Join(dir, "report1.txt")
	out2 := filepath.Join(dir, "report2.txt")

	if err := Run(context.Background(), baseOpts(in, out1)); err != nil {
		t.Fatalf("run1: %v", err)
	}
	if err := Run(context.Background(), baseOpts(in, out2)); err != nil {
		t.Fatalf("run2: %v", err)
	}
	a, _ := os.ReadFile(out1)
	b, _ := os.ReadFile(out2)
	if string(a) != string(b) {
		t.Error("results must not change between runs (non-deterministic output)")
	}
}

func TestRun_JSONFormat(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out := filepath.Join(dir, "report.json")
	opts := baseOpts(in, out)
	opts.Format = "json"
	if err := Run(context.Background(), opts); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if !bytesContains(b, "target_year") {
		t.Error("JSON report should contain target_year field")
	}
}

func TestRun_BadOptions(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "bases.tsv", validTSV())
	out := filepath.Join(dir, "report.txt")
	opts := baseOpts(in, out)
	opts.BEVRatio = 1.5 // out of range
	err := Run(context.Background(), opts)
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error for bad ratio, got %v", err)
	}
}
