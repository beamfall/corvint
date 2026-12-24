// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"testing"

	"github.com/Beamfall/corvint/internal/testid"
)

// CTI-V1-012: testid names every runner this provider puts in a unit ID.
func TestCTIV1012EveryRunnerIsNamed(t *testing.T) {
	for _, runner := range []string{
		runnerVitest, runnerJest, runnerMocha, runnerAVA, runnerNode, runnerPlaywright, runnerBun, runnerDeno,
		runnerCypress, runnerWebdriverIO, runnerTestCafe, runnerNightwatch, runnerDetox, runnerStorybook, runnerStorybookVitest, runnerUnknown,
	} {
		if got, ok := testid.UnitRunner("typescript:" + runner + ":a.test.ts"); !ok || got != runner {
			t.Errorf("runner %q reads as %q, %t", runner, got, ok)
		}
	}
	if runnerUnknown != testid.UnknownRunner {
		t.Errorf("the unknown runner is %q here and %q in testid", runnerUnknown, testid.UnknownRunner)
	}
}
