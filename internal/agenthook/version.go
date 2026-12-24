// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"cmp"
	"errors"
	"strconv"
	"strings"
)

// Range is the span of Corvint versions a package supports (AGT-V1-006), both
// ends included. The upper end may end in ".x": any patch of that minor version.
type Range struct{ Low, High string }

func (r Range) String() string { return r.Low + " to " + r.High }

// ParseRange reads "MIN..MAX".
func ParseRange(text string) (Range, error) {
	low, high, found := strings.Cut(text, "..")
	parsed := Range{Low: low, High: high}
	if _, ok := parseVersion(low); !found || !ok {
		return Range{}, errors.New("a version range is MIN..MAX, for example 1.0.0..1.0.x")
	}
	if _, ok := parseVersion(strings.TrimSuffix(high, ".x") + map[bool]string{true: ".0"}[strings.HasSuffix(high, ".x")]); !ok {
		return Range{}, errors.New("a version range is MIN..MAX, for example 1.0.0..1.0.x")
	}
	return parsed, nil
}

// Contains reports whether version is in the range. A version that cannot be
// read is not.
func (r Range) Contains(version string) bool {
	found, ok := parseVersion(version)
	low, lowOK := parseVersion(r.Low)
	if !ok || !lowOK || compareVersions(found, low) < 0 {
		return false
	}
	if minor, open := strings.CutSuffix(r.High, ".x"); open {
		high, highOK := parseVersion(minor + ".0")
		return highOK && cmp.Or(cmp.Compare(found.number[0], high.number[0]), cmp.Compare(found.number[1], high.number[1])) <= 0
	}
	high, highOK := parseVersion(r.High)
	return highOK && compareVersions(found, high) <= 0
}

type semanticVersion struct {
	number     [3]int
	prerelease []string
}

// parseVersion reads MAJOR.MINOR.PATCH[-PRERELEASE][+BUILD] from the first word of text.
func parseVersion(text string) (semanticVersion, bool) {
	text, _, _ = strings.Cut(text, " ")
	text, _, _ = strings.Cut(text, "+")
	core, prerelease, hasPrerelease := strings.Cut(text, "-")
	var parsed semanticVersion
	numbers := strings.Split(core, ".")
	if len(numbers) != 3 {
		return parsed, false
	}
	for index, number := range numbers {
		value, err := strconv.Atoi(number)
		if err != nil || value < 0 || len(number) > 9 {
			return parsed, false
		}
		parsed.number[index] = value
	}
	if hasPrerelease {
		parsed.prerelease = strings.Split(prerelease, ".")
	}
	return parsed, true
}

// compareVersions is semantic version precedence.
func compareVersions(a, b semanticVersion) int {
	for index := range a.number {
		if order := cmp.Compare(a.number[index], b.number[index]); order != 0 {
			return order
		}
	}
	if len(a.prerelease) == 0 || len(b.prerelease) == 0 {
		return cmp.Compare(len(b.prerelease), len(a.prerelease))
	}
	for index := range min(len(a.prerelease), len(b.prerelease)) {
		left, right := a.prerelease[index], b.prerelease[index]
		leftNumber, leftErr := strconv.Atoi(left)
		rightNumber, rightErr := strconv.Atoi(right)
		order := cmp.Compare(left, right)
		switch {
		case leftErr == nil && rightErr == nil:
			order = cmp.Compare(leftNumber, rightNumber)
		case leftErr == nil:
			order = -1
		case rightErr == nil:
			order = 1
		}
		if order != 0 {
			return order
		}
	}
	return cmp.Compare(len(a.prerelease), len(b.prerelease))
}
