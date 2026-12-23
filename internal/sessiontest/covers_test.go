// SPDX-License-Identifier: Apache-2.0
package sessiontest

import "testing"

// TestAGTV1014OutcomeCovers reads each kind of outcome a run records back to the selected unit.
func TestAGTV1014OutcomeCovers(t *testing.T) {
	t.Parallel()
	const vitest, python, swift = "typescript:vitest:web/w.test.ts", "python:pkg.mod", "swift:spm:app/AppTests"
	tests := []struct {
		unit, outcome string
		want          Coverage
	}{
		{"go:m/a", "go:m/a", CoversUnit},
		{"go:m/a", "go:m/ab", CoversNothing},
		{"go:m/a", "declared:go", CoversUnit},
		{"go:m/a", "declared:typescript", CoversNothing},
		{"go:m/a", "go-module:nested", CoversUnknown},
		{"go-module:nested", "go-module:nested", CoversUnit},
		{"declared-consumer:gate", "declared:declared-consumer:gate", CoversUnit},
		{"declared-consumer:gate", "declared:declared-consumer:other", CoversNothing},
		{vitest, vitest, CoversUnit},
		{vitest, "declared:typescript", CoversUnit},
		{vitest, "vitest:web/w.test.ts", CoversInstance},
		{vitest, "vitest:web/other.test.ts", CoversNothing},
		{vitest, "declared:vitest@web", CoversInstance},
		{vitest, "declared:vitest@api", CoversNothing},
		{vitest, "declared:jest@web", CoversNothing},
		{vitest, "declared:gradle::app:test", CoversNothing},
		{python, "declared:python", CoversUnit},
		{python, "pytest:tests/test_mod.py", CoversUnknown},
		{python, "declared:pytest@.", CoversUnknown},
		{python, "declared:vitest@.", CoversNothing},
		{python, "go:m/a", CoversNothing},
		{swift, "declared:swift", CoversUnit},
		{swift, "declared:swift-target:app/AppTests", CoversUnit},
		{swift, "declared:swift-target:app/OtherTests", CoversNothing},
		{swift, "declared:swift-package:app", CoversUnit},
		{swift, "declared:swift-package:other", CoversNothing},
		{"kotlin:app/FooTest", "declared:kotlin", CoversUnit},
		{"kotlin:app/FooTest", "declared:gradle::app:test", CoversUnknown},
		{"driver:make:Makefile#check", "driver:make:Makefile#check", CoversNothing},
		{"driver:make:Makefile#check", "declared:driver", CoversNothing},
	}
	for _, test := range tests {
		if got := (Outcome{Unit: test.outcome}).Covers(test.unit); got != test.want {
			t.Errorf("%s says %d about %s, want %d", test.outcome, got, test.unit, test.want)
		}
	}
	if RunsUnit("driver:ci:.github/workflows/ci.yml#check") || !RunsUnit("go:m/a") || !RunsUnit(vitest) {
		t.Error("only a make target or a CI job is never run")
	}
}
