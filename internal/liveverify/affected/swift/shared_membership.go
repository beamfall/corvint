// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// maxSharedTargets bounds the targets that may own one path, and
// maxNamedOverlaps the entries of one target that name a path: the bare entry
// stands for the rest (SATS-V0-793).
const (
	maxSharedTargets = 32
	maxNamedOverlaps = 64
)

const (
	conditionPlatform = "platform filter"
	conditionExcluded = "excluded source setting"
	conditionConfig   = "configuration file"
	conditionPackage  = "targets of one package"
	conditionTargets  = "too many targets"
	conditionPaths    = "too many files"
)

// shareMemberships settles the paths several targets compile and returns every
// claimed path. Each target keeps the path (SATS-V0-792), so a change to it
// selects the tests that reach any of them.
//
// A membership the plugin could not prove is also an entry of every claimant
// that names the file and the targets (SATS-V0-793). Beyond a count limit only
// the first claimant keeps the path, and the entry says so.
//
// Two SwiftPM targets of one package that compile one path also bear
// FrontierPackageOverlap (SATS-V0-765): SwiftPM rejects that, so the scan
// misread a manifest, and STR-V0-8709 runs their packages unfiltered. A
// SwiftPM target sharing a path with an Xcode target is an ordinary layout.
func shareMemberships(candidates []candidate) map[string]bool {
	claimants := make(map[string][]int, 1024)
	for index := range candidates {
		if candidates[index].frontier == nil {
			candidates[index].frontier = map[string]bool{}
		}
		unit := candidates[index].unit
		for _, value := range uniqueSorted(slices.Concat(unit.Sources, unit.Tests)) {
			claimants[value] = append(claimants[value], index)
		}
	}
	claimed := make(map[string]bool, len(claimants))
	lost := map[int]map[string]bool{}
	named := map[int]int{}
	for _, value := range slices.Sorted(maps.Keys(claimants)) {
		claimed[value] = true
		sharing := claimants[value]
		if len(sharing) == 1 {
			continue
		}
		conditions, bounded := membershipConditions(candidates, sharing, value)
		if len(conditions) == 0 {
			continue
		}
		entry := overlapEntry(candidates, sharing, value, conditions)
		for position, index := range sharing {
			if named[index]++; named[index] <= maxNamedOverlaps {
				candidates[index].frontier[entry] = true
			} else {
				candidates[index].frontier[FrontierOverlappingMembership] = true
			}
			if bounded || position == 0 {
				continue
			}
			if lost[index] == nil {
				lost[index] = map[string]bool{}
			}
			lost[index][value] = true
		}
	}
	for index, paths := range lost {
		// SATS-V0-764: a target that loses every path stays as a unit with
		// no paths, so its edges still carry a change through it.
		unit := &candidates[index].unit
		unit.Sources = filterPaths(unit.Sources, func(value string) bool { return !paths[value] })
		unit.Tests = filterPaths(unit.Tests, func(value string) bool { return !paths[value] })
	}
	return claimed
}

// membershipConditions says why the memberships of value are not proven, sorted
// and empty when they are, and whether the counts let every target own it.
func membershipConditions(candidates []candidate, sharing []int, value string) ([]string, bool) {
	conditions := map[string]bool{}
	bounded := true
	if len(sharing) > maxSharedTargets {
		conditions[conditionTargets] = true
		bounded = false
	}
	packages := map[string]int{}
	for _, index := range sharing {
		unit := candidates[index].unit
		if condition := candidates[index].conditional[value]; condition != "" {
			conditions[condition] = true
		}
		if max(len(unit.Sources), len(unit.Tests)) > affected.MaxPathsPerUnit {
			conditions[conditionPaths] = true
			bounded = false
		}
		directory, ok := PackageDirectory(unit.ID)
		if !ok {
			continue
		}
		previous, repeated := packages[directory]
		if !repeated {
			packages[directory] = index
			continue
		}
		conditions[conditionPackage] = true
		candidates[previous].frontier[FrontierPackageOverlap] = true
		candidates[index].frontier[FrontierPackageOverlap] = true
	}
	return sortedKeys(conditions), bounded
}

// overlapEntry names the file, the reasons and the targets. It starts with a
// count so that it never reads as the path of a site, which would bound it.
func overlapEntry(candidates []candidate, sharing []int, value string, conditions []string) string {
	targets := make([]string, 0, len(sharing))
	for _, index := range sharing {
		targets = append(targets, candidates[index].unit.ID)
	}
	slices.Sort(targets)
	more := ""
	if len(targets) > maxSharedTargets {
		more = fmt.Sprintf(" and %d more", len(targets)-maxSharedTargets)
		targets = targets[:maxSharedTargets]
	}
	return fmt.Sprintf("%s:%d targets compile %s (%s): %s%s", FrontierOverlappingMembership, len(sharing),
		strings.ReplaceAll(plainText(value), ":", "_"), strings.Join(conditions, ", "), plainText(strings.Join(targets, ", ")), more)
}

// plainText replaces the characters no plain text prints.
func plainText(value string) string {
	return strings.Map(func(char rune) rune {
		if char == '\\' || char == '`' || char == unicode.ReplacementChar || !unicode.IsPrint(char) {
			return '_'
		}
		return char
	}, value)
}

// platformCondition says why a build file may leave its source out of some
// builds of the target, or is empty.
func platformCondition(build pbxObject) string {
	if build.field("platformFilter") == "" && build.field("platformFilters") == "" {
		return ""
	}
	return conditionPlatform
}

// sourceSettingsCondition says why the build settings of a project may leave a
// listed source out of a target, or is empty when none can. A configuration
// file is read; one that is not found, includes another or is named by a
// synchronized folder proves nothing.
func sourceSettingsCondition(root *affected.Source, body string, objects map[string]pbxObject, resolve func(string) (string, bool)) string {
	if selectsSources(body) {
		return conditionExcluded
	}
	if strings.Contains(body, "baseConfigurationReferenceAnchor") || strings.Contains(body, "baseConfigurationReferenceRelativePath") {
		return conditionConfig
	}
	files := map[string]bool{}
	for _, object := range objects {
		if object.field("isa") != "XCBuildConfiguration" || object.field("baseConfigurationReference") == "" {
			continue
		}
		file, ok := resolve(object.fieldID("baseConfigurationReference"))
		if !ok || path.Ext(file) != ".xcconfig" {
			return conditionConfig
		}
		files[file] = true
	}
	for _, file := range sortedKeys(files) {
		text, err := root.Read(file)
		if err != nil || strings.Contains(string(text), "#include") || selectsSources(string(text)) {
			return conditionConfig
		}
	}
	return ""
}

func selectsSources(settings string) bool {
	return strings.Contains(settings, "EXCLUDED_SOURCE_FILE_NAMES") || strings.Contains(settings, "INCLUDED_SOURCE_FILE_NAMES")
}
