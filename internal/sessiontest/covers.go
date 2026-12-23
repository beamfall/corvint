// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"strings"

	"github.com/Beamfall/corvint/internal/testid"
)

// Coverage says what one outcome tells about one selected plan unit.
type Coverage int

const (
	// CoversNothing is an outcome of another unit.
	CoversNothing Coverage = iota
	// CoversUnit is an outcome of the unit itself, as far as its slice goes, or of a declared
	// command that runs the unit.
	CoversUnit
	// CoversInstance is an outcome of the unit in one runner instance. Another instance may own the
	// same file, so only a complete run of the plan proves the unit with it (RNC-V1-019).
	CoversInstance
	// CoversUnknown is an outcome that may be the unit's, by a name that does not tell: a Gradle
	// task, or a test file of a selected Python module.
	CoversUnknown
)

// driverNamed reports whether unit is a make target or a CI job.
func driverNamed(unit string) bool { return strings.HasPrefix(unit, driverNamespace+":") }

// RunsUnit reports whether `corvint test` has a way to run unit at all. It names a selected make
// target or CI job and never runs it (AZU-V0-001).
func RunsUnit(unit string) bool { return !driverNamed(unit) }

// Covers says what the outcome tells about unit, the plan's ID of a selected test. It is the way
// back from selectedRun: a unit runs under its own ID, under the canonical test ID of its file, or
// under the `declared:` ID of the command that stands for it.
func (o Outcome) Covers(unit string) Coverage {
	language, _, _ := strings.Cut(unit, ":")
	if driverNamed(unit) {
		return CoversNothing
	}
	if o.Unit == unit || o.Unit == "declared:"+unit || o.Unit == "declared:"+language {
		return CoversUnit
	}
	command, declared := strings.CutPrefix(o.Unit, "declared:")
	if directory, target, ok := swiftPackageTarget(unit); ok &&
		(o.Unit == SwiftPackageUnitPrefix+directory || o.Unit == SwiftTargetUnitPrefix+directory+"/"+target) {
		return CoversUnit
	}
	runner, root, instance := strings.Cut(command, "@")
	if id := UnitTestID(unit, nil); id != "" {
		if o.Unit == id || declared && instance && testid.MatchesInstance(runner, root, id) {
			return CoversInstance
		}
		return CoversNothing
	}
	switch {
	case language == "go":
		// A nested module runs whole under the module's ID (STR-V0-064).
		if strings.HasPrefix(o.Unit, ModuleUnitPrefix) {
			return CoversUnknown
		}
	case strings.HasPrefix(o.Unit, GradleUnitPrefix):
		return CoversUnknown
	case language == "python":
		if strings.HasPrefix(o.Unit, testid.Pytest+":") || declared && instance && runnerLanguages[runner] == language {
			return CoversUnknown
		}
	}
	return CoversNothing
}
