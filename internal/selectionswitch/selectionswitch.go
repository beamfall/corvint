// SPDX-License-Identifier: Apache-2.0

// Package selectionswitch is the MCP affected tool's view of the
// CORVINT_SELECTION kill switch (MTT-V1-008). It defines no grammar: Parse
// reads the value with internal/testrunner/killswitch, the one parser every
// surface shares (NMS-V1-008), and keeps the tool's own answer shape. The one
// difference is stricter: a value naming a runner twice, which the command
// line reads as naming it once, is reported as unknown here. Both readings
// select every test in this tool.
package selectionswitch

import "github.com/Beamfall/corvint/internal/testrunner/killswitch"

const (
	// Variable is the environment variable the switch is read from.
	Variable = killswitch.Env
	// ReasonKillSwitch names a selection forced full by a valid value.
	ReasonKillSwitch = killswitch.Reason
	// ReasonUnknownValue names a selection forced full because the value is
	// not in the grammar; it is also the CLI's refusal code.
	ReasonUnknownValue = killswitch.CodeUnknown
)

// Switch is one parsed CORVINT_SELECTION value.
type Switch struct {
	// Value is the raw value; empty means the switch is off.
	Value string
	// All is true for `full`.
	All bool
	// Runners lists the runners `full:<runner>[,<runner>]` names, in order.
	Runners []string
	// Unknown is true for a non-empty value outside the grammar, including a
	// runner list naming a runner that is not one of the seven.
	Unknown bool
}

// Parse reads one value. The empty value is the switch off; nothing is
// trimmed, so a value with stray spaces is unknown.
func Parse(value string) Switch {
	reading := killswitch.Read(value)
	return Switch{
		Value: value, All: reading.All,
		Runners: reading.Named,
		Unknown: reading.Unknown,
	}.strict(len(reading.Runners))
}

// strict makes a value that names a runner more than once unknown; distinct
// is the number of different runners it names.
func (s Switch) strict(distinct int) Switch {
	if len(s.Runners) != distinct {
		return Switch{Value: s.Value, Unknown: true}
	}
	return s
}

// On reports whether the value forces any selection full or is unknown.
func (s Switch) On() bool { return s.Value != "" }

// Reason is the typed reason a forced-full selection carries: kill-switch for
// a valid value, kill-switch-value-unknown for an unknown one, "" when off.
func (s Switch) Reason() string {
	switch {
	case s.Unknown:
		return ReasonUnknownValue
	case s.On():
		return ReasonKillSwitch
	}
	return ""
}
