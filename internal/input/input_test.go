package input

import (
	"context"
	"strings"
	"testing"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

const headerLine = "base_id\tcountry\tcapacity\tenergy_price\ttax_rate\tlabor_rate\tsubsidy\ttransform_weeks"

func validRow() string {
	return "DE01\tGermany\t120000\t0.28\t0.19\t42.5\t1500000\t16"
}

func TestParse_Valid(t *testing.T) {
	tsv := headerLine + "\n" + validRow() + "\n" + "FR01\tFrance\t90000\t0.25\t0.20\t38.0\t1200000\t20\n"
	bases, err := Parse(context.Background(), strings.NewReader(tsv))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(bases) != 2 {
		t.Fatalf("expected 2 bases, got %d", len(bases))
	}
	if bases[0].ID != "DE01" || bases[0].Country != "Germany" {
		t.Errorf("first base mismatch: %+v", bases[0])
	}
	if bases[0].Capacity != 120000 || bases[0].EnergyPrice != 0.28 {
		t.Errorf("capacity/energy mismatch: %+v", bases[0])
	}
	if bases[0].Subsidy != 1500000 || bases[0].TransformWeeks != 16 {
		t.Errorf("subsidy/weeks mismatch: %+v", bases[0])
	}
}

func TestParse_MissingEnergyPrice(t *testing.T) {
	tsv := headerLine + "\nDE01\tGermany\t120000\t\t0.19\t42.5\t1500000\t16\n"
	_, err := Parse(context.Background(), strings.NewReader(tsv))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_MISSING_ENERGY_PRICE" {
		t.Errorf("expected INPUT_MISSING_ENERGY_PRICE code, got %q", apperr.CodeOf(err))
	}
}

func TestParse_MissingSubsidy(t *testing.T) {
	tsv := headerLine + "\nDE01\tGermany\t120000\t0.28\t0.19\t42.5\t\t16\n"
	_, err := Parse(context.Background(), strings.NewReader(tsv))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_MISSING_SUBSIDY" {
		t.Errorf("expected INPUT_MISSING_SUBSIDY code, got %q", apperr.CodeOf(err))
	}
}

func TestParse_BadNumber(t *testing.T) {
	tsv := headerLine + "\nDE01\tGermany\tnotanumber\t0.28\t0.19\t42.5\t1500000\t16\n"
	_, err := Parse(context.Background(), strings.NewReader(tsv))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_BAD_NUMBER" {
		t.Errorf("expected INPUT_BAD_NUMBER code, got %q", apperr.CodeOf(err))
	}
}

func TestParse_BadHeader(t *testing.T) {
	tsv := "base_id\tcountry\tcapacity\nDE01\tGermany\t120000\n"
	_, err := Parse(context.Background(), strings.NewReader(tsv))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_BAD_HEADER" {
		t.Errorf("expected INPUT_BAD_HEADER code, got %q", apperr.CodeOf(err))
	}
}

func TestParse_ColumnCount(t *testing.T) {
	tsv := headerLine + "\nDE01\tGermany\t120000\t0.28\t0.19\t42.5\t1500000\n"
	_, err := Parse(context.Background(), strings.NewReader(tsv))
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_COLUMN_COUNT" {
		t.Errorf("expected INPUT_COLUMN_COUNT code, got %q", apperr.CodeOf(err))
	}
}

func TestParse_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Parse(ctx, strings.NewReader(headerLine+"\n"+validRow()+"\n"))
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
	if !apperr.IsInternal(err) {
		t.Errorf("expected internal-classified error, got %v", err)
	}
}

func TestMerge(t *testing.T) {
	merged := Merge(
		[]model.Base{{ID: "DE01"}},
		[]model.Base{{ID: "FR01"}, {ID: "ES01"}},
	)
	if len(merged) != 3 {
		t.Fatalf("expected 3 merged bases, got %d", len(merged))
	}
	if merged[1].ID != "FR01" {
		t.Errorf("order not preserved: %+v", merged)
	}
}
