// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// crashFixture has a suite package, boot, that declares no test: its TestMain
// alone fails when a calc mutant changes Boot, whose own test asserts nothing.
var crashFixture = map[string]string{
	"go.mod": "module example.com/m\n\ngo 1.22\n",
	"calc/calc.go": `package calc

func Boot() int {
	n := 1
	n = 2
	return n
}
`,
	"calc/calc_test.go": `package calc

import "testing"

func TestBoot(t *testing.T) { Boot() }
`,
	"boot/boot.go": "package boot\n",
	"boot/boot_test.go": `package boot

import (
	"os"
	"testing"

	"example.com/m/calc"
)

func TestMain(m *testing.M) {
	if calc.Boot() != 2 {
		os.Exit(3)
	}
	os.Exit(m.Run())
}
`,
}

// LPCV-V0-7641 (V1-5164): a package that crashes and declares no test has no
// name to compare with the selection, so its crash fails the qualification
// instead of leaving the mutant survived.
func TestQualifyFailsOnACrashWithoutDeclaredTests(t *testing.T) {
	saved := qualifyFixture
	qualifyFixture = crashFixture
	t.Cleanup(func() { qualifyFixture = saved })
	root := qualifyModule(t)
	index := filepath.Join(t.TempDir(), "index")
	if err := collect([]string{"-root", root, "-out", index, "-test-timeout", "20s"}); err != nil {
		t.Fatal(err)
	}
	args := []string{"-root", root, "-index", index, "-packages", "calc", "-start", "0", "-count", "1000", "-report", filepath.Join(t.TempDir(), "report.json")}
	if err := qualify(args); err != nil {
		t.Fatalf("calc alone does not crash: %v", err)
	}
	err := qualify(append(args, "-suite", "calc,boot"))
	if err == nil || !strings.Contains(err.Error(), "boot crashed and declares no test") {
		t.Fatalf("qualify accepted a crash it cannot compare: %v", err)
	}
}
