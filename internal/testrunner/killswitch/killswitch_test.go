// SPDX-License-Identifier: Apache-2.0
package killswitch

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/testid"
)

// RNC-V1-008 (the narrowing-measurement grammar): exactly `full` or
// `full:<runner>[,<runner>]` with known runner tokens; an empty value is
// off; anything else is refused with the value and the accepted forms.
func TestRNCV1008KillSwitchGrammar(t *testing.T) {
	for value, want := range map[string]Switch{
		"":                    {},
		"full":                {Raw: "full", All: true},
		"full:jest":           {Raw: "full:jest", Runners: []string{"jest"}},
		"full:pytest,go":      {Raw: "full:pytest,go", Runners: []string{"go", "pytest"}},
		"full:jest,jest":      {Raw: "full:jest,jest", Runners: []string{"jest"}},
		"full:minitest,rspec": {Raw: "full:minitest,rspec", Runners: []string{"minitest", "rspec"}},
	} {
		got, err := Parse(value)
		if err != nil || got.Raw != want.Raw || got.All != want.All || !slices.Equal(got.Runners, want.Runners) {
			t.Fatalf("Parse(%q) = %+v, %v; want %+v", value, got, err, want)
		}
	}
	for _, value := range []string{"fulll", "fast", "FULL", "full:", "full:jest,", "full:,jest", "full:cypress", "full: jest", " full", "jest=full", "go=full,jest=full", "full:Jest"} {
		_, err := Parse(value)
		if err == nil || !strings.Contains(err.Error(), "CORVINT_SELECTION=") || !strings.Contains(err.Error(), "`full` or `full:<runner>[,<runner>]`") {
			t.Fatalf("Parse(%q) error %v", value, err)
		}
	}
}

// RNC-V1-008: Full applies a runner-name switch to that runner only, and
// `full` to every runner; Describe names the raw value and the reason.
func TestRNCV1008KillSwitchScope(t *testing.T) {
	jest, _ := Parse("full:jest")
	if !jest.Active() || !jest.Full("jest") || jest.Full("vitest") || jest.Describe() != "kill-switch: CORVINT_SELECTION=full:jest makes jest run the full command on every instance" {
		t.Fatalf("full:jest %+v %q", jest, jest.Describe())
	}
	all, _ := Parse("full")
	if !all.Full("go") || !all.Full("minitest") || all.Describe() != "kill-switch: CORVINT_SELECTION=full makes every runner run its full command" {
		t.Fatalf("full %+v %q", all, all.Describe())
	}
	off, err := FromEnv(func(string) string { return "" })
	if err != nil || off.Active() || off.Full("go") {
		t.Fatalf("off %+v %v", off, err)
	}
	if _, err := FromEnv(func(name string) string { return map[string]string{Env: "fulll"}[name] }); err == nil {
		t.Fatal("FromEnv accepted fulll")
	}
}

// NMS-V1-008: a surface that answers instead of exiting 2 (an agent hook, the
// MCP affected tool) reads the value with Read. A value outside the grammar,
// whatever is wrong with it, selects every test and names the value; it never
// reads as off or as a runner list.
func TestNMSV1008HookReadingNeverNarrowsOnAnUnknownValue(t *testing.T) {
	for _, value := range []string{
		"ful", "fulll", "fast", "FULL", "Full", "full:", "full:Jest", "full:jest,", "full:cypress", "full:go,cypress",
		"go=full", " ", " full", "full ", "full\n", "\tfull", "full: jest", "full :jest", "full:go, jest", "off", "0", "false",
	} {
		reading := Read(value)
		if !reading.Unknown || !reading.SelectsAll() || reading.Active() || reading.Reason() != CodeUnknown || reading.Raw != value ||
			!strings.Contains(reading.Detail, "every test is selected") || !strings.HasPrefix(reading.Detail, Env+"=") || strings.Contains(reading.Detail, "\n") {
			t.Errorf("Read(%q) = %+v reason %q", value, reading, reading.Reason())
		}
	}
	if off := Read(""); off.Unknown || off.SelectsAll() || off.Active() || off.Reason() != "" || off.Detail != "" {
		t.Errorf("Read(empty) = %+v", off)
	}
	if all := Read("full"); all.Unknown || !all.SelectsAll() || all.Reason() != Reason || all.Detail == "" {
		t.Errorf("Read(full) = %+v", all)
	}
	for _, runner := range testid.Runners {
		if one := Read("full:" + runner); one.Unknown || one.SelectsAll() || !one.Full(runner) || one.Reason() != Reason || len(one.Runners) != 1 {
			t.Errorf("Read(full:%s) = %+v", runner, one)
		}
	}
}

// RSP-V0-037: Force only widens, keeps the variable's own words first and
// unchanged, and leaves the switch it was called on as it was.
func TestRSPV0037ForceWidensTheSwitch(t *testing.T) {
	jest, _ := Parse("full:jest")
	both := jest.Force("miss one", "go").Force("miss one", "go").Force("miss two", "go")
	if both.All || !slices.Equal(both.Runners, []string{"go", "jest"}) ||
		both.Describe() != jest.Describe()+"; miss one; miss two" {
		t.Fatalf("both %+v %q", both, both.Describe())
	}
	if jest.Full("go") || len(jest.Causes) != 0 {
		t.Fatalf("Force edited its receiver: %+v", jest)
	}
	off := Switch{}.Force("unreadable")
	if !off.Active() || !off.Full("minitest") || off.Describe() != "kill-switch: unreadable" {
		t.Fatalf("every runner %+v %q", off, off.Describe())
	}
	all, _ := Parse("full")
	if forced := all.Force("miss one", "go"); !forced.All || forced.Describe() != all.Describe()+"; miss one" {
		t.Fatalf("full %+v %q", forced, forced.Describe())
	}
}
