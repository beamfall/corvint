//go:build darwin || linux

// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"slices"
	"testing"
)

// TestSTRV0010ReceiptNamesUntestedPackages runs real packages, of which only two run a test.
func TestSTRV0010ReceiptNamesUntestedPackages(t *testing.T) {
	const failing = "package d\n\nimport \"testing\"\n\nfunc TestD(t *testing.T) { t.Fatal() }\n"
	runner, _ := excludedFixture(t, map[string]string{
		"b/b.go":      "package b\n",
		"c/c.go":      "package c\n",
		"c/c_test.go": "//go:build integration\n\npackage c\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {}\n",
		"d/d_test.go": failing,
		"e/e.go":      "package e\n",
		"e/e_test.go": "package e\n\nfunc Example() { println() }\n",
	})
	packages := []string{"example.test/m/a", "example.test/m/b", "example.test/m/c", "example.test/m/d", "example.test/m/e"}
	_, _, receipt := excludedRun(t, runner, wholeUnits(packages...), packages...)
	if len(receipt.Invocations) != 1 || receipt.Result != ResultFail {
		t.Fatalf("receipt %+v", receipt)
	}
	if got, want := receipt.Invocations[0].Untested, (Untested{"go:example.test/m/b", "go:example.test/m/c", "go:example.test/m/e"}); !slices.Equal(got, want) {
		t.Errorf("untested %v, want %v; outcomes %v", got, want, unitOutcomes(receipt))
	}
}

// TestSTRV0010NestedModuleUntested covers a nested module, whose unit stands for all its packages.
func TestSTRV0010NestedModuleUntested(t *testing.T) {
	unit := ModuleUnitPrefix + "sub"
	for _, test := range []struct {
		name, body string
		want       Untested
	}{
		{"a test", "package n\n\nimport \"testing\"\n\nfunc TestN(t *testing.T) {}\n", Untested{}},
		{"no test", "package n\n\nfunc Example() { println() }\n", Untested{unit}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner, _ := excludedFixture(t, map[string]string{
				"sub/go.mod":       "module example.test/n\n\ngo 1.27\n",
				"sub/n_test.go":    test.body,
				"sub/idle/idle.go": "package idle\n",
			})
			_, _, receipt := excludedRun(t, runner, []Unit{{Adapter: AdapterGo, Dir: "sub", Reason: moduleReason, Slice: SliceWhole, Unit: unit}})
			if len(receipt.Invocations) != 1 || receipt.Result != ResultPass {
				t.Fatalf("receipt %+v", receipt)
			}
			if got := receipt.Invocations[0].Untested; got == nil || !slices.Equal(got, test.want) {
				t.Errorf("untested %#v, want %#v", got, test.want)
			}
		})
	}
}
