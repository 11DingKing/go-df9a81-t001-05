# realloc — Electrification Capacity Reallocation Planner

`realloc` is a self-contained Go command-line tool that helps planning teams
reallocate production capacity for **traditional** (combustion) and
**electrified** (battery-electric / hybrid) components across manufacturing
bases in Germany, France, Spain and Italy.

Each quarter, planners collect per-base data — capacity ceiling, energy unit
price, tax rate, labour hourly rate, local electrification retrofit subsidy and
estimated transformation lead time — into a **tab-separated file**. Given a
target year and the pure-electric / hybrid demand split, the tool computes, per
base, the unit cost of every component type and whether the base can complete
its electrification retrofit within the available time window. It then emits a
**cost ranking table**, **suggested production volumes** and the list of bases
that **cannot transform in time**.

The tool is deterministic, idempotent and safe to drive from a scheduler: a
failed run never leaves a half-written report, and a re-run fully overwrites the
previous one with byte-identical results for the same inputs.

## Exit codes

| Code | Meaning            | Scheduler action            |
|------|--------------------|-----------------------------|
| `0`  | success            | none                        |
| `2`  | input error        | do not retry without a fix  |
| `3`  | internal error     | retry or alert              |

Context cancellation (SIGINT/SIGTERM) is reported as `3`.

## Installation / build

```bash
go build -o bin/realloc ./cmd/realloc
# or
make build
```

Requires **Go 1.26** (the `go.mod` pins `go 1.26`).

## Usage

```bash
realloc plan \
  --target-year 2027 \
  --from 2026-01-01 \
  --bev-ratio 0.35 \
  --hybrid-ratio 0.25 \
  --demand 500000 \
  --input sample/bases.tsv \
  --output report.txt
```

Flags:

| Flag            | Description                                                        |
|-----------------|--------------------------------------------------------------------|
| `--target-year` | Deadline year; the window ends on 31 Dec of this year.             |
| `--from`        | Planning start date `YYYY-MM-DD`.                                  |
| `--bev-ratio`   | Share of demand that is pure-electric, in `[0,1]`.                 |
| `--hybrid-ratio`| Share of demand that is hybrid, in `[0,1]`.                        |
| `--demand`      | Total vehicle-equivalent sets demanded for the year.               |
| `--input`       | Input TSV path; repeatable; use `-` for stdin.                     |
| `--output`      | Report path; use `-` for stdout.                                   |
| `--format`      | `text` (default) or `json`.                                        |

Other subcommands: `realloc version`, `realloc help`.

## Input format (TSV)

The first line must be exactly this header (tab-separated):

```
base_id	country	capacity	energy_price	tax_rate	labor_rate	subsidy	transform_weeks
```

Each subsequent row describes one base. Example rows:

```
DE01	Germany	120000	0.28	0.19	42.50	1500000	16
ES01	Spain	80000	0.22	0.21	30.00	900000	120
```

Multiple `--input` files are merged in order, so one file per base or a single
combined file both work. Duplicates are detected across all inputs.

## Output

The text report contains:

- **Unit Cost by Base** — electrified and traditional vehicle-set costs,
  feasibility flag and effective electrified capacity.
- **Electrified Cost Ranking** — feasible bases ordered by ascending
  electrified-set cost.
- **Suggested Production Volumes** — electrified and traditional volumes per
  base (capacity is shared; electrified allocation reduces traditional headroom).
- **Bases Unable to Complete Transformation in Time** — sites whose
  `transform_weeks` meet or exceed the planning window.
- **Demand Coverage** — allocated vs. unmet electrified and traditional demand.

Use `--format json` for a machine-readable equivalent.

## Cost model

For each component the unit cost is

```
direct   = material + energy_price * energy_kwh + labor_rate * labor_hours
electrified only: direct -= subsidy / annual_capacity   (never below 0)
unit     = direct * (1 + tax_rate)
```

A base is **feasible** for electrified production when
`transform_weeks < window_weeks`; its effective electrified capacity is
`capacity * (window_weeks - transform_weeks) / window_weeks`. Allocation is a
deterministic greedy fill: electrified demand fills the cheapest feasible bases
first, then traditional demand fills remaining capacity across all bases by
ascending traditional-set cost. Ties break by `base_id`, so output never depends
on input ordering or map iteration.

## Input validation

The tool stops with exit code `2` and writes a clear message to stderr (no
partial report) when:

- `energy_price` or `subsidy` is missing,
- `capacity` or any numeric field is negative,
- the same `base_id` appears more than once (across all inputs),
- any field is missing, non-numeric, or the header/column count is wrong,
- CLI parameters are out of range (`bev-ratio`, `hybrid-ratio`, `demand`, dates).

Fix the input and re-run: the new report atomically replaces the old one.

## Testing

```bash
go test -timeout=120s -count=1 ./...
make test
```

Tests cover normal paths, error paths, the report lifecycle (created →
overwritten → preserved on failure), concurrent cost computation with context
cancellation, and determinism, with no external services.

## Docker

The Dockerfile uses a pinned `golang:1.26-bookworm` builder (no `latest`), a
distroless non-root runtime image containing only the executable, and supports
amd64/arm64 via buildx. This is a CLI tool, so **no ports are exposed**.

```bash
# Build for the host platform
docker build -t realloc:0.1.0 .

# Build multi-arch
docker buildx build --platform linux/amd64,linux/arm64 -t realloc:0.1.0 .

# Run: stream a TSV on stdin and the report on stdout
docker run --rm -i realloc:0.1.0 plan \
  --target-year 2027 --from 2026-01-01 \
  --bev-ratio 0.35 --hybrid-ratio 0.25 \
  --demand 500000 --input - --output - < sample/bases.tsv

# Run with a file mounted into a writable volume
docker run --rm -v "$PWD/sample:/in" -v "$PWD:/out" realloc:0.1.0 plan \
  --target-year 2027 --from 2026-01-01 \
  --bev-ratio 0.35 --hybrid-ratio 0.25 \
  --demand 500000 --input /in/bases.tsv --output /out/report.txt
```

## Project layout

```
cmd/realloc/      CLI entry point (plan / version / help subcommands)
internal/
  model/          domain types and component catalogue
  apperr/         typed input/internal errors
  exitcode/       stable exit codes and error classification
  input/          TSV parsing (multi-file, stdin)
  validate/       semantic validation (negatives, duplicates, ranges)
  calc/           unit cost, feasibility, allocation (concurrent, ctx-aware)
  report/         text/JSON rendering and atomic report writes
  plan/           end-to-end orchestration
sample/           example input
```
