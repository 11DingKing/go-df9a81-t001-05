// Package validate performs semantic validation of parsed bases: negative or
// out-of-range numeric values and duplicate base identifiers. It is kept
// separate from structural parsing so the two concerns can be tested and
// evolved independently.
package validate

import (
	"fmt"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

// Check runs all semantic validations over the merged base list and returns the
// first input error encountered, or nil when every base is well-formed.
func Check(bases []model.Base) error {
	seen := make(map[string]int, len(bases))
	for i := range bases {
		b := bases[i]
		if err := checkRanges(b); err != nil {
			return err
		}
		if prev, dup := seen[b.ID]; dup {
			return apperr.NewInput(
				"INPUT_DUPLICATE_BASE",
				fmt.Sprintf("base %q appears more than once", b.ID),
				fmt.Errorf("first at index %d, duplicate at index %d", prev, i),
			)
		}
		seen[b.ID] = i
	}
	return nil
}

// checkRanges validates the numeric fields of a single base.
func checkRanges(b model.Base) error {
	switch {
	case b.Capacity < 0:
		return apperr.NewInput("INPUT_NEGATIVE_CAPACITY", fmt.Sprintf("base %q: capacity must not be negative", b.ID), nil)
	case b.EnergyPrice < 0:
		return apperr.NewInput("INPUT_NEGATIVE_ENERGY_PRICE", fmt.Sprintf("base %q: energy_price must not be negative", b.ID), nil)
	case b.TaxRate < 0 || b.TaxRate >= 1:
		return apperr.NewInput("INPUT_BAD_TAX_RATE", fmt.Sprintf("base %q: tax_rate must be in [0,1)", b.ID), nil)
	case b.LaborRate < 0:
		return apperr.NewInput("INPUT_NEGATIVE_LABOR_RATE", fmt.Sprintf("base %q: labor_rate must not be negative", b.ID), nil)
	case b.Subsidy < 0:
		return apperr.NewInput("INPUT_NEGATIVE_SUBSIDY", fmt.Sprintf("base %q: subsidy must not be negative", b.ID), nil)
	case b.TransformWeeks < 0:
		return apperr.NewInput("INPUT_NEGATIVE_TRANSFORM_WEEKS", fmt.Sprintf("base %q: transform_weeks must not be negative", b.ID), nil)
	}
	return nil
}
