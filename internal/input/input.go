// Package input parses the tab-separated base description files produced each
// quarter by planners. A single call to Parse reads one stream; the CLI merges
// several streams so per-base files and a single combined file are both
// supported.
package input

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/model"
)

// expectedHeader is the required first row of every input stream.
const expectedHeader = "base_id\tcountry\tcapacity\tenergy_price\ttax_rate\tlabor_rate\tsubsidy\ttransform_weeks"

// fieldCount is the number of columns expected per data row.
const fieldCount = 8

// Parse reads a TSV stream and returns the bases it describes. It performs
// structural validation only: header correctness, column count and numeric
// parsing. Semantic checks (negatives, duplicates) live in the validate
// package. The context allows cancellation of a long or large read.
func Parse(ctx context.Context, r io.Reader) ([]model.Base, error) {
	if r == nil {
		return nil, apperr.NewInput("INPUTNilREADER", "input reader is nil", nil)
	}
	if err := ctx.Err(); err != nil {
		return nil, apperr.NewInternal("INPUT_CANCELLED", "input parsing cancelled", err)
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNo := 0
	headerSeen := false
	var bases []model.Base

	for scanner.Scan() {
		lineNo++
		if err := ctx.Err(); err != nil {
			return nil, apperr.NewInternal("INPUT_CANCELLED", "input parsing cancelled", err)
		}

		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}

		if !headerSeen {
			if line != expectedHeader {
				return nil, apperr.NewInput(
					"INPUT_BAD_HEADER",
					fmt.Sprintf("line %d: unexpected header", lineNo),
					fmt.Errorf("got %q want %q", line, expectedHeader),
				)
			}
			headerSeen = true
			continue
		}

		base, err := parseRow(lineNo, line)
		if err != nil {
			return nil, err
		}
		bases = append(bases, base)
	}

	if err := scanner.Err(); err != nil {
		return nil, apperr.NewInternal("INPUT_READ_FAILED", "failed reading input stream", err)
	}
	if !headerSeen {
		return nil, apperr.NewInput("INPUT_NO_HEADER", "input stream has no header row", nil)
	}
	return bases, nil
}

// parseRow parses a single data line into a Base, returning an input error with
// a precise code and message when a field is missing or non-numeric.
func parseRow(lineNo int, line string) (model.Base, error) {
	fields := strings.Split(line, "\t")
	if len(fields) != fieldCount {
		return model.Base{}, apperr.NewInput(
			"INPUT_COLUMN_COUNT",
			fmt.Sprintf("line %d: expected %d columns, got %d", lineNo, fieldCount, len(fields)),
			nil,
		)
	}

	var b model.Base
	b.ID = strings.TrimSpace(fields[0])
	b.Country = strings.TrimSpace(fields[1])
	if b.ID == "" {
		return model.Base{}, apperr.NewInput("INPUT_EMPTY_BASE_ID", fmt.Sprintf("line %d: base_id is empty", lineNo), nil)
	}
	if b.Country == "" {
		return model.Base{}, apperr.NewInput("INPUT_EMPTY_COUNTRY", fmt.Sprintf("line %d: country is empty", lineNo), nil)
	}

	var err error
	b.Capacity, err = parseIntField(lineNo, "capacity", fields[2])
	if err != nil {
		return model.Base{}, err
	}
	b.EnergyPrice, err = parseFloatField(lineNo, "energy_price", fields[3])
	if err != nil {
		return model.Base{}, err
	}
	b.TaxRate, err = parseFloatField(lineNo, "tax_rate", fields[4])
	if err != nil {
		return model.Base{}, err
	}
	b.LaborRate, err = parseFloatField(lineNo, "labor_rate", fields[5])
	if err != nil {
		return model.Base{}, err
	}
	b.Subsidy, err = parseFloatField(lineNo, "subsidy", fields[6])
	if err != nil {
		return model.Base{}, err
	}
	b.TransformWeeks, err = parseFloatField(lineNo, "transform_weeks", fields[7])
	if err != nil {
		return model.Base{}, err
	}
	return b, nil
}

// parseFloatField parses a float field, treating an empty value as a missing
// required value (energy_price and subsidy are explicitly required).
func parseFloatField(lineNo int, name, raw string) (float64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, apperr.NewInput(
			"INPUT_MISSING_"+strings.ToUpper(name),
			fmt.Sprintf("line %d: %s is missing", lineNo, name),
			nil,
		)
	}
	v, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, apperr.NewInput(
			"INPUT_BAD_NUMBER",
			fmt.Sprintf("line %d: %s is not a number", lineNo, name),
			fmt.Errorf("value %q: %w", trimmed, err),
		)
	}
	return v, nil
}

// parseIntField parses an integer field, treating an empty value as missing.
func parseIntField(lineNo int, name, raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, apperr.NewInput(
			"INPUT_MISSING_"+strings.ToUpper(name),
			fmt.Sprintf("line %d: %s is missing", lineNo, name),
			nil,
		)
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, apperr.NewInput(
			"INPUT_BAD_NUMBER",
			fmt.Sprintf("line %d: %s is not an integer", lineNo, name),
			fmt.Errorf("value %q: %w", trimmed, err),
		)
	}
	return v, nil
}

// Merge concatenates several parsed base slices in order. Duplicates are not
// detected here; the validate stage reports them with full context.
func Merge(slices ...[]model.Base) []model.Base {
	total := 0
	for _, s := range slices {
		total += len(s)
	}
	merged := make([]model.Base, 0, total)
	for _, s := range slices {
		merged = append(merged, s...)
	}
	return merged
}
