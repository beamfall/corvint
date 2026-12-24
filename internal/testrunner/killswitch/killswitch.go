// SPDX-License-Identifier: Apache-2.0

// Package killswitch reads the CORVINT_SELECTION kill switch. Parse is the one
// parser of the NMS-V1-008 grammar (GHA-V1-009 cites it): exactly `full`,
// which makes every runner run its full command, or
// `full:<runner>[,<runner>]`, which makes each named runner run its full
// command on every instance. Every surface reads the parsed value from this
// package and defines no grammar of its own (RNC-V1-008): a command that
// plans or runs tests (affected, test, watch, review, ci) calls FromEnv and
// exits 2 on an error; `context --path`, whose other parts do not depend on a
// plan, calls FromEnv, withholds its plan and exits 0; a surface that must
// answer instead of failing (an agent hook, the MCP affected tool) calls Read,
// which selects every test on an unknown value. The package reads no file and
// starts no process.
package killswitch

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/testid"
)

// Env is the environment variable the switch is read from.
const Env = "CORVINT_SELECTION"

// Reason is the fallback reason a switched runner prints and records.
const Reason = "kill-switch"

// CodeUnknown is the refusal code of a value outside the grammar: a CLI
// surface exits 2 with it and runs nothing (owner decision R13).
const CodeUnknown = "kill-switch-value-unknown"

// CodeActive is the refusal of a surface that cannot run the full command
// the switch asks for (corvint watch, which answers only narrowed Go
// selections): it exits 2 rather than answer narrowed.
const CodeActive = "kill-switch-full-unsupported"

// Switch is one parsed value. The zero Switch is off.
type Switch struct {
	// Raw is the value as received.
	Raw string
	// All is set by `full`: every runner runs its full command.
	All bool
	// Runners are the runners `full:<runner>[,<runner>]` names, sorted and
	// unique.
	Runners []string
	// Named are the runners as the value lists them, in order, a repeated
	// name included.
	Named []string
	// Causes are the reasons Force gave, in order and unique: what sends a
	// runner to its full command beside the variable's own value.
	Causes []string
}

// Active reports whether the switch forces any runner to run in full.
func (s Switch) Active() bool { return s.All || len(s.Runners) != 0 }

// Full reports whether runner runs its full command under the switch.
func (s Switch) Full(runner string) bool { return s.All || slices.Contains(s.Runners, runner) }

// Force is s with runners also sent to their full command, every runner when
// none is named, because of cause. It only widens: nothing s forces is
// released. A confirmed miss turns its runner off through it
// (internal/selectionpolicy, RSP-V0-037), so every surface that honours the
// variable honours the miss too. s is not edited.
func (s Switch) Force(cause string, runners ...string) Switch {
	s.All = s.All || len(runners) == 0
	s.Runners = sortedUnique(slices.Concat(s.Runners, runners))
	if !slices.Contains(s.Causes, cause) {
		s.Causes = append(slices.Clone(s.Causes), cause)
	}
	return s
}

// Describe is the switch as one line a surface prints: the raw value first,
// when the variable is set, then each cause Force gave.
func (s Switch) Describe() string {
	causes := s.Causes
	if s.Raw != "" || len(causes) == 0 {
		effect := "every runner run its full command"
		if s.Raw != "full" {
			effect = strings.Join(sortedUnique(slices.Clone(s.Named)), ", ") + " run the full command on every instance"
		}
		causes = slices.Concat([]string{Env + "=" + s.Raw + " makes " + effect}, causes)
	}
	return Reason + ": " + strings.Join(causes, "; ")
}

func sortedUnique(runners []string) []string {
	slices.Sort(runners)
	return slices.Compact(runners)
}

// Accepted names the accepted forms, for a refusal message.
func Accepted() string {
	return "`full` or `full:<runner>[,<runner>]` with runners " + strings.Join(testid.Runners, ", ")
}

// Parse reads value. An empty value is off, as an unset variable is. Any
// other value must be exactly `full` or `full:` followed by a comma list of
// known runner tokens; anything else, a different case, whitespace or an
// empty list item included, is refused with an error naming the value and
// the accepted forms, never guessed.
func Parse(value string) (Switch, error) {
	switch {
	case value == "":
		return Switch{}, nil
	case value == "full":
		return Switch{Raw: value, All: true}, nil
	}
	list, ok := strings.CutPrefix(value, "full:")
	if !ok || list == "" {
		return Switch{}, unknown(value)
	}
	named := strings.Split(list, ",")
	for _, runner := range named {
		if !testid.KnownRunner(runner) {
			return Switch{}, unknown(value)
		}
	}
	return Switch{Raw: value, Runners: sortedUnique(slices.Clone(named)), Named: named}, nil
}

// FromEnv parses the switch from getenv(Env).
func FromEnv(getenv func(string) string) (Switch, error) {
	return Parse(getenv(Env))
}

// Reading is the switch as a surface that never exits 2 reads it: an agent
// hook or the MCP affected tool (NMS-V1-008). A value outside the grammar is
// Unknown and selects every test, never fewer.
type Reading struct {
	Switch
	// Unknown is true for a non-empty value outside the grammar.
	Unknown bool
	// Detail is one line naming the value and what it does; empty when off.
	Detail string
}

// SelectsAll reports whether every test of every runner is selected.
func (r Reading) SelectsAll() bool { return r.All || r.Unknown }

// Reason is CodeUnknown for a value outside the grammar, Reason for a valid
// one and empty when the switch is off.
func (r Reading) Reason() string {
	switch {
	case r.Unknown:
		return CodeUnknown
	case r.Active():
		return Reason
	}
	return ""
}

// Read parses value without refusing it.
func Read(value string) Reading {
	parsed, err := Parse(value)
	switch {
	case err != nil:
		return Reading{Switch: Switch{Raw: value}, Unknown: true, Detail: err.Error() + "; every test is selected"}
	case parsed.Active():
		return Reading{Switch: parsed, Detail: parsed.Describe()}
	}
	return Reading{}
}

func unknown(value string) error {
	return fmt.Errorf("%s=%q is not a kill-switch value; the accepted forms are %s", Env, value, Accepted())
}
