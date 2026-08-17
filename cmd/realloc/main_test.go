package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eucapacity/realloc/internal/exitcode"
)

const headerLine = "base_id\tcountry\tcapacity\tenergy_price\ttax_rate\tlabor_rate\tsubsidy\ttransform_weeks"

func TestRun_Version(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"version"}, nil, &out, &errOut)
	if code != exitcode.Success {
		t.Errorf("version exit = %d, want %d", code, exitcode.Success)
	}
	if !strings.Contains(out.String(), "realloc") {
		t.Errorf("version output unexpected: %q", out.String())
	}
}

func TestRun_NoArgsShowsUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(nil, nil, &out, &errOut)
	if code != exitcode.Success {
		t.Errorf("no-args exit = %d, want %d", code, exitcode.Success)
	}
	if !strings.Contains(errOut.String(), "Subcommands") {
		t.Errorf("expected usage on stderr, got %q", errOut.String())
	}
}

func TestRun_UnknownSubcommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"bogus"}, nil, &out, &errOut)
	if code != exitcode.InputError {
		t.Errorf("unknown subcommand exit = %d, want %d", code, exitcode.InputError)
	}
}

func TestRun_PlanHappy(t *testing.T) {
	dir := t.TempDir()
	tsv := headerLine + "\n" +
		"DE01\tGermany\t120000\t0.28\t0.19\t42.5\t1500000\t16\n" +
		"FR01\tFrance\t90000\t0.25\t0.20\t38.0\t1200000\t20\n" +
		"ES01\tSpain\t80000\t0.22\t0.21\t30.0\t900000\t120\n"
	in := filepath.Join(dir, "bases.tsv")
	if err := os.WriteFile(in, []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "report.txt")
	args := []string{"plan",
		"--target-year", "2027", "--from", "2026-01-01",
		"--bev-ratio", "0.35", "--hybrid-ratio", "0.25",
		"--demand", "500000", "--input", in, "--output", out,
	}
	var sout, serr bytes.Buffer
	code := run(args, nil, &sout, &serr)
	if code != exitcode.Success {
		t.Fatalf("plan exit = %d, want %d; stderr=%q", code, exitcode.Success, serr.String())
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if !bytes.Contains(b, []byte("Suggested Production Volumes")) {
		t.Error("report missing suggested volumes section")
	}
}

func TestRun_PlanInputError(t *testing.T) {
	dir := t.TempDir()
	tsv := headerLine + "\nDE01\tGermany\t-1\t0.28\t0.19\t42.5\t1500000\t16\n"
	in := filepath.Join(dir, "bases.tsv")
	if err := os.WriteFile(in, []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "report.txt")
	args := []string{"plan",
		"--target-year", "2027", "--from", "2026-01-01",
		"--bev-ratio", "0.35", "--hybrid-ratio", "0.25",
		"--demand", "500000", "--input", in, "--output", out,
	}
	var sout, serr bytes.Buffer
	code := run(args, nil, &sout, &serr)
	if code != exitcode.InputError {
		t.Fatalf("plan input-error exit = %d, want %d; stderr=%q", code, exitcode.InputError, serr.String())
	}
	if !strings.Contains(serr.String(), "input error") {
		t.Errorf("stderr should label the failure, got %q", serr.String())
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("no report file should be produced on input error")
	}
}
