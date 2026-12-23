// SPDX-License-Identifier: Apache-2.0

package sessiontest

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// STR-V0-010, AGT-V1-014 (V1-5840): the reasons a reader of receipts tells apart are the ones the
// runner and corvint watch write.
func TestAGTV1014IncompleteReasons(t *testing.T) {
	planned, other := SourceIdentity{Tree: "a"}, SourceIdentity{Tree: "b"}
	if got := DriftReason(planned, planned, nil); got != "" {
		t.Errorf("the same source: %q", got)
	}
	for want, got := range map[string]string{
		"source drift":                         DriftReason(planned, other, nil),
		"source identity unavailable (no git)": DriftReason(planned, planned, errors.New("no git")),
	} {
		if got != want || !SourceDrifted([]string{"x", got + " after the last adapter launch"}) {
			t.Errorf("reason %q, want %q", got, want)
		}
	}
	if SourceDrifted([]string{"go:m/a: did not run"}) || SourceDrifted(nil) {
		t.Error("another reason counts as source drift")
	}
	if !OutcomesDropped([]string{fmt.Sprintf("the receipt exceeded %d bytes; argv and outcomes dropped", MaxDocumentBytes)}) || OutcomesDropped([]string{"source drift"}) {
		t.Error("dropped outcomes are not told apart")
	}
	if watch := WatchReceipt(planned, nil, time.Now(), nil, "source drift after the last run"); watch.Result != ResultIncomplete || !SourceDrifted(watch.Incomplete) {
		t.Errorf("watch receipt %+v", watch)
	}
}

// STR-V0-010, GLS-V0-020 (V1-5840): a package whose tests only the line selection left out or cut
// down is listed, in the manifest and in the receipt. One with a typed slice that names tests, one
// that runs whole and one whose suite a kill switch adds are not.
func TestAGTV1013LineNarrowedUnits(t *testing.T) {
	const a = "example.test/m/a"
	build := func(line LineUnit, static string, edit func(*Input)) Manifest {
		input := fixtureInput()
		input.Selected, input.LineUnits = []string{"go:" + a}, map[string]LineUnit{a: line}
		if static != "" {
			input.GoSlices = map[string]GoSlice{a: {Pattern: static, Reason: "typed"}}
		}
		if edit != nil {
			edit(&input)
		}
		manifest, err := Build(input)
		if err != nil {
			t.Fatal(err)
		}
		return manifest
	}
	compile, some := LineUnit{Mode: "compile", Reason: "r"}, LineUnit{Mode: "tests", Pattern: "^(TestA)$", Reason: "r"}
	tests := []struct {
		name   string
		line   LineUnit
		static string
		edit   func(*Input)
		want   string
	}{
		{"compile", compile, "", nil, "go:" + a + ": r"},
		{"tests", some, "", nil, "go:" + a + ": r"},
		{"compile beside a typed slice", compile, "^(TestB)$", nil, ""},
		{"compile of a package no typed test reaches", compile, "^$", nil, "go:" + a + ": r"},
		{"tests beside a typed slice", some, "^(TestB)$", nil, ""},
		{"whole", LineUnit{Mode: "whole", Reason: "r"}, "", nil, ""},
		{"exclude", LineUnit{Mode: "exclude", Reason: "r"}, "", nil, ""},
		{"the whole Go suite", compile, "", func(input *Input) { input.FullGoInstances = map[string]string{"go@.": "r"} }, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := build(test.line, test.static, test.edit)
			receipt := NewReceipt(manifest, "", 0, "t")
			encoded, err := Encode(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(manifest.LineNarrowed, ","); got != test.want || strings.Join(receipt.LineNarrowed, ",") != got || strings.Contains(string(encoded), "lineNarrowed") != (got != "") {
				t.Errorf("manifest %q, receipt %q, want %q", got, receipt.LineNarrowed, test.want)
			}
		})
	}
}
