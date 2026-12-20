// SPDX-License-Identifier: Apache-2.0
package swift

import "path"

// SourceBoundFrontiers names the reason whose hidden edge binds only a Swift
// source file (AFP-V0-511). Since SATS-V0-764 a source `#if` raises nothing
// (its imports are edges); the reason is raised only for a manifest `#if` or a
// condition outside every target, and an unowned path still keeps the plan
// UNKNOWN (AZU-V0-212). A source file mapped to no target binds a manifest or
// project file the plugin does not own, so it stays path-open.
func (Language) SourceBoundFrontiers() []string {
	return []string{FrontierConditionalCompilation}
}

// SourceOnlyFrontiers preserves the source-only conditional-compilation proof
// for bare reasons without requiring located sites (AFP-V0-511, AZU-V1-960).
func (language Language) SourceOnlyFrontiers() []string { return language.SourceBoundFrontiers() }

// FixtureClosedFrontiers names the path-open reasons whose hidden edge is the
// test runner (AFP-V0-511): dynamic test discovery and an unresolved test
// framework bind which tests a target's runner executes, never a file below a
// `testdata` directory in which the plugin owns no path.
func (Language) FixtureClosedFrontiers() []string {
	return []string{FrontierDynamicTestDiscovery, FrontierFrameworkUnresolved}
}

// ResolutionInput reports the files the plugin scans without owning them
// (AFP-V0-511): the package manifest, Xcode project and scheme files, YAML and
// the Appium manifests metadataFile admits, which map sources to targets and
// name test frameworks.
func (Language) ResolutionInput(relative string) bool {
	return metadataFile(path.Base(relative))
}

// SiteScopedFrontiers declares that the plugin's unit frontier entries are
// plugin entries scoped to their site target (SATS-V0-764): they also bear
// on a dirty resolution input or unowned path as the plugin-wide entry would.
func (Language) SiteScopedFrontiers() bool { return true }
