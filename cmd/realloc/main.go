// Command realloc is a command-line planner that reallocates traditional and
// electrified component capacity across European production bases.
//
// Usage:
//
//	realloc plan --target-year 2027 --from 2026-01-01 \
//	  --bev-ratio 0.35 --hybrid-ratio 0.25 --demand 500000 \
//	  --input bases.tsv --output report.txt
//	realloc version
//
// Exit codes: 0 success, 2 input error, 3 internal error.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eucapacity/realloc/internal/apperr"
	"github.com/eucapacity/realloc/internal/exitcode"
	"github.com/eucapacity/realloc/internal/plan"
)

// version is set at build time via -ldflags.
var version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run parses the subcommand and flags and returns the exit code. It is split
// from main so it can be tested without spawning a process.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return exitcode.Success
	}

	switch args[0] {
	case "plan":
		return runPlan(args[1:], stdin, stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "realloc %s\n", version)
		return exitcode.Success
	case "-h", "--help", "help":
		printUsage(stderr)
		return exitcode.Success
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n", args[0])
		printUsage(stderr)
		return exitcode.InputError
	}
}

// runPlan parses plan flags, wires up a cancellable context and delegates to
// plan.Run, mapping any error to a stable exit code.
func runPlan(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		targetYear  = fs.Int("target-year", 0, "deadline year (deadline is 31 Dec of this year)")
		fromStr     = fs.String("from", "", "planning start date YYYY-MM-DD")
		bevRatio    = fs.Float64("bev-ratio", 0, "share of demand that is pure-electric [0,1]")
		hybridRatio = fs.Float64("hybrid-ratio", 0, "share of demand that is hybrid [0,1]")
		demand      = fs.Int("demand", 0, "total vehicle-equivalent sets demanded for the year")
		output      = fs.String("output", "", "report path, or - for stdout")
		format      = fs.String("format", "text", "report format: text or json")
		inputs      = newStringSlice()
	)
	fs.Var(inputs, "input", "input TSV path (repeatable), or - for stdin")

	fs.Usage = func() { printPlanUsage(stderr, fs) }
	if err := fs.Parse(args); err != nil {
		return exitcode.InputError
	}

	opts, err := buildOptions(*targetYear, *fromStr, *bevRatio, *hybridRatio, *demand, inputs.values, *output, *format, stdin, stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitcode.InputError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := plan.Run(ctx, opts); err != nil {
		fmt.Fprintf(stderr, "%s: %s\n", exitcode.Describe(exitcode.Classify(err)), err)
		var ae *apperr.Error
		if errors.As(err, &ae) && apperr.IsInput(err) {
			return exitcode.InputError
		}
		return exitcode.InternalError
	}
	return exitcode.Success
}

// buildOptions converts parsed flags into plan.Options, validating date format.
func buildOptions(targetYear int, fromStr string, bev, hybrid float64, demand int, inputs []string, output, format string, stdin io.Reader, stdout io.Writer) (plan.Options, error) {
	var from time.Time
	if fromStr != "" {
		parsed, err := time.Parse("2006-01-02", fromStr)
		if err != nil {
			return plan.Options{}, fmt.Errorf("invalid --from date %q (use YYYY-MM-DD)", fromStr)
		}
		from = parsed
	}
	return plan.Options{
		TargetYear:  targetYear,
		From:        from,
		BEVRatio:    bev,
		HybridRatio: hybrid,
		Demand:      demand,
		Inputs:      inputs,
		Output:      output,
		Format:      format,
		Stdin:       stdin,
		Stdout:      stdout,
	}, nil
}

// stringSlice is a repeatable string flag value for multiple --input paths.
type stringSlice struct{ values []string }

func newStringSlice() *stringSlice { return &stringSlice{} }

func (s *stringSlice) String() string {
	if s == nil {
		return ""
	}
	return fmt.Sprint(s.values)
}

func (s *stringSlice) Set(v string) error {
	s.values = append(s.values, v)
	return nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "realloc - electrification capacity reallocation planner")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  plan     Run a planning pass and write the report")
	fmt.Fprintln(w, "  version  Print the version")
	fmt.Fprintln(w, "  help     Show this help")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Run 'realloc plan -h' for plan flags.")
	fmt.Fprintln(w, "Exit codes: 0 success, 2 input error, 3 internal error.")
}

func printPlanUsage(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprintln(w, "Usage: realloc plan [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Flags:")
	fs.PrintDefaults()
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Input TSV header (tab-separated):")
	fmt.Fprintln(w, "  base_id  country  capacity  energy_price  tax_rate  labor_rate  subsidy  transform_weeks")
}
