// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"path"
	"strings"
)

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
// name test frameworks, and the `Package.resolved` pins SATS-V0-013 attributes
// to the Swift suite, which choose the dependency versions every target builds.
// The unmapped-source and run-script declarations decide which entries bear
// (SATS-V0-773, SATS-V0-776).
func (Language) ResolutionInput(relative string) bool {
	base := path.Base(relative)
	return metadataFile(base) || base == "Package.resolved" || relative == UnmappedSourcesPath || relative == RunScriptPhasesPath
}

// SuiteInput reports whether a change to the unowned path relative can rebind
// the observed unit id, so a dirty one is attributed to the declared Swift
// suite instead of every test (SATS-V0-013). Two closed forms qualify: a
// SwiftPM `Package.resolved` beside the manifest of the package whose target
// id is, and an Xcode bundle's `project.pbxproj` or its embedded workspace's
// `xcshareddata/swiftpm/Package.resolved`, for every unit of that bundle. A
// standalone workspace, an XcodeGen spec and every other path stay unowned.
func (Language) SuiteInput(relative, id string) bool {
	if bundle, ok := xcodeSuiteInputBundle(relative); ok {
		return strings.HasPrefix(id, "swift:xcode:"+bundle+"/")
	}
	if path.Base(relative) != "Package.resolved" {
		return false
	}
	target, ok := strings.CutPrefix(id, "swift:spm:"+path.Dir(relative)+"/")
	return ok && target != "" && !strings.Contains(target, "/")
}

// xcodeSuiteInputBundle returns the `.xcodeproj` bundle a project file or its
// embedded workspace's package pin file belongs to.
func xcodeSuiteInputBundle(relative string) (string, bool) {
	if bundle, ok := strings.CutSuffix(relative, "/project.xcworkspace/xcshareddata/swiftpm/Package.resolved"); ok && strings.HasSuffix(bundle, ".xcodeproj") {
		return bundle, true
	}
	if bundle, ok := strings.CutSuffix(relative, "/project.pbxproj"); ok && strings.HasSuffix(bundle, ".xcodeproj") {
		return bundle, true
	}
	return "", false
}

// SiteScopedFrontiers declares that the plugin's unit frontier entries are
// plugin entries scoped to their site target (SATS-V0-764): they also bear
// on a dirty resolution input or unowned path as the plugin-wide entry would.
func (Language) SiteScopedFrontiers() bool { return true }

// SharedMemberships declares that Xcode and SwiftPM compile one file into
// several targets, so several units may own one path (SATS-V0-790).
func (Language) SharedMemberships() bool { return true }

// PackageDirectory returns the package directory of a `swift:spm:` unit id.
func PackageDirectory(id string) (string, bool) {
	rest, ok := strings.CutPrefix(id, "swift:spm:")
	index := strings.LastIndex(rest, "/")
	if !ok || index <= 0 {
		return "", false
	}
	return rest[:index], true
}

// PackageWideEntry reports whether a site entry of a SwiftPM unit is
// heuristic-dependent evidence about its whole package (SATS-V0-765,
// STR-V0-8709). Every entry is, including one added later, except the
// overlapping membership, bare or naming its file, which also marks a SwiftPM
// target that shares files with an Xcode target; overlap within a package
// raises FrontierPackageOverlap as well.
func PackageWideEntry(entry string) bool {
	return entry != FrontierOverlappingMembership && !strings.HasPrefix(entry, FrontierOverlappingMembership+":")
}
