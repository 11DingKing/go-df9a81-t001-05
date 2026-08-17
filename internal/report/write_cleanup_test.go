package report

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// strayTempFiles lists the scratch files the writer may have left behind in dir.
func strayTempFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	stray := []string{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".realloc-report-") {
			stray = append(stray, e.Name())
		}
	}
	return stray
}

// TestWrite_UnwritableTargetLeavesNoScratchFile pins the documented promise
// that a failed run never leaves anything behind: when the report cannot be put
// in place, the writer must return an error and the output directory must be
// exactly as clean as it was before the attempt.
func TestWrite_UnwritableTargetLeavesNoScratchFile(t *testing.T) {
	dir := t.TempDir()
	// An operator pointed --output at a path that is already a directory.
	target := filepath.Join(dir, "report.txt")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Write(context.Background(), target, "text", sampleData(), nil)
	if err == nil {
		t.Fatal("expected an error when the report target cannot be replaced")
	}
	if stray := strayTempFiles(t, dir); len(stray) != 0 {
		t.Errorf("failed write left %d scratch file(s) behind: %v", len(stray), stray)
	}
}

// TestWrite_RepeatedFailuresDoNotAccumulate models a scheduler retrying a
// misconfigured job: no matter how many times the write fails, the output
// directory must not fill up with scratch files.
func TestWrite_RepeatedFailuresDoNotAccumulate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "quarterly.txt")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		if err := Write(context.Background(), target, "text", sampleData(), nil); err == nil {
			t.Fatalf("attempt %d: expected an error", i+1)
		}
	}
	if stray := strayTempFiles(t, dir); len(stray) != 0 {
		t.Errorf("5 failed writes left %d scratch file(s) behind: %v", len(stray), stray)
	}
}

// TestWrite_SuccessLeavesNoScratchFile guards the other side: the happy path
// must place the report and keep the directory clean.
func TestWrite_SuccessLeavesNoScratchFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "report.txt")

	if err := Write(context.Background(), target, "text", sampleData(), nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("report not written: %v", err)
	}
	if stray := strayTempFiles(t, dir); len(stray) != 0 {
		t.Errorf("successful write left %d scratch file(s) behind: %v", len(stray), stray)
	}
}

// TestWrite_BadFormatLeavesNoScratchFile covers the other failure branch of the
// same writer.
func TestWrite_BadFormatLeavesNoScratchFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "report.txt")

	if err := Write(context.Background(), target, "yaml", sampleData(), nil); err == nil {
		t.Fatal("expected an error for an unsupported format")
	}
	if stray := strayTempFiles(t, dir); len(stray) != 0 {
		t.Errorf("failed write left %d scratch file(s) behind: %v", len(stray), stray)
	}
}
