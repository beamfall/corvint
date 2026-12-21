package linecov

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

// referencePlanProbeP95 is planCalibrationProbe's process-CPU p95 on the
// GLS-V0-003 reference host class (Apple M2 Max, darwin/arm64, uninstrumented):
// 20 to 30 ms over 40 runs on 2026-12-20, beside open+plan p95 78 to 82 ms
// (3.2 probes) and a segmented plan p95 26 to 27 ms. A plan budget is
// absolute at or above that speed: a host whose probe is slower is judged in
// probe units, as V1-1343 judges the live selection budgets, so 100 ms is
// 4 probes there and a plan regression still fails on a slow runner.
const referencePlanProbeP95 = 25 * time.Millisecond

// planProbeSink keeps the probe's result live so the compiler cannot drop it.
var planProbeSink int

// planCalibrationProbe is a fixed, deterministic workload shaped like a plan
// (string keys, map lookups, slice growth and sorting, so allocation and
// cache behaviour inflate it as they inflate the plan) whose process CPU time
// measures this host's speed against the reference host.
func planCalibrationProbe() {
	const nodes = 2048
	names := make([]string, nodes)
	for index := range names {
		names[index] = fmt.Sprintf("pkg/unit/%05d.go", index)
	}
	edges := make(map[string][]string, nodes)
	state := uint32(1)
	for index, name := range names {
		for range 8 {
			state = state*1664525 + 1013904223
			edges[name] = append(edges[name], names[(index+1+int(state>>8)%(nodes-1))%nodes])
		}
	}
	total := 0
	for seed := range 24 {
		origin := names[(seed*7919)%nodes]
		seen := map[string]int{origin: 0}
		frontier := []string{origin}
		for len(frontier) != 0 {
			next := make([]string, 0, len(frontier))
			for _, id := range frontier {
				for _, dependent := range edges[id] {
					if _, ok := seen[dependent]; ok {
						continue
					}
					seen[dependent] = seen[id] + 1
					next = append(next, dependent)
				}
			}
			slices.Sort(next)
			frontier = next
		}
		total += len(seen)
	}
	planProbeSink += total
}

// planProbeP95 is the calibration probe's process-CPU p95 over runs.
func planProbeP95(runs int) (time.Duration, error) {
	_, p95, err := measurePlanCPU(runs, planCPUTime, planCalibrationProbe)
	return p95, err
}

// planBudgetExceeded is the calibrated plan-budget verdict: a p95 within the
// budget never exceeds it, and one above it exceeds it only when it is more
// than budget/referencePlanProbeP95 calibration probes, so on the reference
// host (probe = reference) the budget is absolute and only a slower host earns
// room, in proportion to how much slower its probe ran. That room is capped at
// contendedPlanBudgetFactor: a probe slower than that many references (a load
// or GC spike during the probe, or a far slower machine) is clamped, so no host
// excuses a p95 beyond contendedPlanBudgetFactor times the budget.
func planBudgetExceeded(p95, probe, budget time.Duration) (exceeded bool, ratio, bound float64) {
	bound = float64(budget) / float64(referencePlanProbeP95)
	probe = min(max(probe, time.Nanosecond), contendedPlanBudgetFactor*referencePlanProbeP95)
	ratio = float64(p95) / float64(probe)
	return p95 > budget && ratio > bound, ratio, bound
}

// V1-5003 follow-up (#192): the calibrated verdict is absolute at reference
// speed, gives a slower host room only in proportion, and still bites there.
func TestPlanBudgetExceededIsCalibrated(t *testing.T) {
	budget := 100 * time.Millisecond
	for _, c := range []struct {
		name       string
		p95, probe time.Duration
		want       bool
	}{
		{"within budget on a slow host", 90 * time.Millisecond, 3 * referencePlanProbeP95, false},
		{"within budget on a fast host", 90 * time.Millisecond, referencePlanProbeP95 / 2, false},
		{"over budget at reference speed", 101 * time.Millisecond, referencePlanProbeP95, true},
		{"over budget on a faster host", 101 * time.Millisecond, referencePlanProbeP95 / 2, true},
		{"over budget in proportion on a slower host", 121 * time.Millisecond, referencePlanProbeP95 * 13 / 10, false},
		{"a doubled plan on the nightly runner", 160 * time.Millisecond, referencePlanProbeP95 * 13 / 10, true},
		{"over budget beyond proportion on a slower host", 200 * time.Millisecond, referencePlanProbeP95 * 13 / 10, true},
		{"a far slower probe is capped at the contention factor", 200 * time.Millisecond, referencePlanProbeP95 * 5, false},
		{"beyond the contention factor on any probe", 201 * time.Millisecond, referencePlanProbeP95 * 5, true},
		{"a zero probe does not divide by zero", 101 * time.Millisecond, 0, true},
	} {
		if got, ratio, bound := planBudgetExceeded(c.p95, c.probe, budget); got != c.want {
			t.Errorf("%s: exceeded %v (%.2f probes, bound %.2f), want %v", c.name, got, ratio, bound, c.want)
		}
	}
}

// TestPlanCalibrationProbeIsMeasurable reports the probe on this host, which
// is how referencePlanProbeP95 is re-measured on the reference host.
func TestPlanCalibrationProbeIsMeasurable(t *testing.T) {
	probe, err := planProbeP95(40)
	if err != nil {
		t.Skipf("process CPU measurement NOT_OBSERVED: %v", err)
	}
	if probe <= 0 {
		t.Fatalf("calibration probe p95 %s", probe)
	}
	t.Logf("calibration probe CPU p95 %s (reference %s, %.2fx)", probe, referencePlanProbeP95, float64(probe)/float64(referencePlanProbeP95))
}

// judgeCalibratedPlanBudget withholds a plan budget's verdict, with a skip,
// when the p95 is over budget only because this host is slower than the
// reference host: the calibration probe, timed before and after the plan runs,
// says the plan stayed within budget/referencePlanProbeP95 probes. An explicit
// LINECOV_PLAN_P95_BUDGET is a host-specific budget and is never calibrated,
// and neither is a -race build: its budget is already scaled by raceScale and
// the race detector slows the probe too, so calibrating would count the race
// slowdown twice. The faster of the two probes is used, so one noisy probe
// window cannot loosen the verdict.
func judgeCalibratedPlanBudget(t *testing.T, label string, p95, budget time.Duration, override bool, probeBefore, probeAfter time.Duration) {
	t.Helper()
	if p95 <= budget || override || raceScale > 1 {
		return
	}
	probe := min(probeBefore, probeAfter)
	exceeded, ratio, bound := planBudgetExceeded(p95, probe, budget)
	if !exceeded {
		t.Skipf("%s NOT_JUDGED: CPU p95 %s exceeds %s, but the calibration probe p95 was %s and %s (reference %s), so the plan is %.2f probes, within the %.2f bound: this host is slower than the reference host",
			label, p95, budget, probeBefore, probeAfter, referencePlanProbeP95, ratio, bound)
	}
}
