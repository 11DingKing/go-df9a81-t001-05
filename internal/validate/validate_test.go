package validate

import (
	"testing"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

func base(id string) model.Base {
	return model.Base{
		ID: id, Country: "Germany", Capacity: 1000,
		EnergyPrice: 0.25, TaxRate: 0.19, LaborRate: 40,
		Subsidy: 1000, TransformWeeks: 12,
	}
}

func TestCheck_AllValid(t *testing.T) {
	if err := Check([]model.Base{base("DE01"), base("FR01")}); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestCheck_NegativeCapacity(t *testing.T) {
	b := base("DE01")
	b.Capacity = -5
	err := Check([]model.Base{b})
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_NEGATIVE_CAPACITY" {
		t.Errorf("expected INPUT_NEGATIVE_CAPACITY, got %q", apperr.CodeOf(err))
	}
}

func TestCheck_DuplicateBase(t *testing.T) {
	err := Check([]model.Base{base("DE01"), base("DE01")})
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_DUPLICATE_BASE" {
		t.Errorf("expected INPUT_DUPLICATE_BASE, got %q", apperr.CodeOf(err))
	}
}

func TestCheck_NegativeEnergyPrice(t *testing.T) {
	b := base("DE01")
	b.EnergyPrice = -0.1
	err := Check([]model.Base{b})
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_NEGATIVE_ENERGY_PRICE" {
		t.Errorf("expected INPUT_NEGATIVE_ENERGY_PRICE, got %q", apperr.CodeOf(err))
	}
}

func TestCheck_BadTaxRate(t *testing.T) {
	b := base("DE01")
	b.TaxRate = 1.5
	err := Check([]model.Base{b})
	if err == nil || !apperr.IsInput(err) {
		t.Fatalf("expected input error, got %v", err)
	}
	if apperr.CodeOf(err) != "INPUT_BAD_TAX_RATE" {
		t.Errorf("expected INPUT_BAD_TAX_RATE, got %q", apperr.CodeOf(err))
	}
}
