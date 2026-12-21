// SPDX-License-Identifier: Apache-2.0
package sessiontest

import "testing"

// SATS-V0-013: each suite-input entry adds its own language's declared suite
// and never forces every test to run; the same path left unowned still does.
func TestSuiteInputEntryAddsItsLanguageSuite(t *testing.T) {
	for _, language := range []string{"swift", "python"} {
		entry := Unknown{Reason: "LANGUAGE_FRONTIER", Detail: language + ":suite-input:Package.resolved"}
		action := decideUnknown(entry, AttributionNone, "")
		if action.effect != EffectAddsSuite+language || action.suite != language || action.full != "" {
			t.Fatalf("%s: %+v", language, action)
		}
	}
	action := decideUnknown(Unknown{Reason: "UNOWNED_DIRTY_PATH", Detail: "Package.resolved"}, AttributionNone, "")
	if action.effect != EffectForcesFull {
		t.Fatalf("unowned: %+v", action)
	}
}
