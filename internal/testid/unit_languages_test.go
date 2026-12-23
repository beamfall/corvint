// SPDX-License-Identifier: Apache-2.0
package testid_test

import (
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected/languages"
	"github.com/Beamfall/corvint/internal/testid"
)

// CTI-V1-012: every language Corvint plans has a known unit namespace, so a new
// language cannot be read as an unknown one.
func TestCTIV1012EveryLanguageHasARunner(t *testing.T) {
	for _, language := range languages.All() {
		unit := language.Name() + ":x"
		switch language.Name() {
		case "driver": // its selections carry a kind, not a runner
			continue
		case "typescript":
			unit = "typescript:vitest:x.test.ts"
		case "ruby":
			unit = "ruby:rspec:x_spec"
		}
		if _, ok := testid.UnitRunner(unit); !ok {
			t.Errorf("units of language %q have no runner", language.Name())
		}
	}
}
