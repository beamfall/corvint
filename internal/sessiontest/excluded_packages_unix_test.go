//go:build darwin || linux

// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

const excludedOutcome = "EXCLUDED"

// excludedEntry is the receipt line STR-V0-5802 gives an excluded package.
func excludedEntry(pkg string) string {
	return "go:" + pkg + ": build constraints exclude every Go file; not built or tested"
}

// excludedFixture is a real module run through the real go command. Only a
// builds; every other directory holds nothing the toolchain accepts here.
func excludedFixture(t *testing.T, extra map[string]string) (*Runner, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":      "module example.test/m\n\ngo 1.27\n",
		"a/a.go":      "package a\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	}
	for name, body := range extra {
		files[name] = body
	}
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	output := &bytes.Buffer{}
	echo := &lockedWriter{writer: output}
	return &Runner{
		Declared: Declared{GoEnv: []string{"CGO_ENABLED=0", "GOTOOLCHAIN=local"}, GoFlags: []string{"-count=1"}, Languages: []LanguageCommand{}},
		Environ:  append(os.Environ(), "GOWORK=off", "GOFLAGS="), Errors: echo, Output: echo, Root: root, Tool: "corvint test",
		Recheck: func(context.Context) (SourceIdentity, error) { return excludedSource, nil },
	}, output
}

// lockedWriter lets a run's output and its errors, which arrive on separate
// goroutines, share one buffer.
type lockedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(p)
}

var excludedSource = SourceIdentity{Head: "h", Paths: []PathDigest{}, Tree: "t"}

// excludedRun plans every package of the universe and runs the shard.
func excludedRun(t *testing.T, runner *Runner, units []Unit, universe ...string) (Manifest, string, Receipt) {
	t.Helper()
	return excludedScopedRun(t, runner, ScopeNarrowed, units, universe...)
}

func excludedScopedRun(t *testing.T, runner *Runner, scope string, units []Unit, universe ...string) (Manifest, string, Receipt) {
	t.Helper()
	runner.Universe = universe
	sourceDigest, err := Digest(excludedSource)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{
		Checks: []string{}, Incomplete: []string{}, Profile: ManifestProfile, RunnerProfile: ProfileLocal,
		Scope: scope, ShardCount: 1, Source: excludedSource, SourceDigest: sourceDigest, Units: units,
	}
	digest, err := Digest(m)
	if err != nil {
		t.Fatal(err)
	}
	return m, digest, runner.Execute(context.Background(), m, digest, 0)
}

func wholeUnits(packages ...string) []Unit {
	units := []Unit{}
	for _, pkg := range packages {
		units = append(units, Unit{Adapter: AdapterGo, Slice: SliceWhole, Unit: "go:" + pkg})
	}
	return units
}

func unitOutcomes(receipt Receipt) map[string]string {
	outcomes := map[string]string{}
	for _, invocation := range receipt.Invocations {
		for _, outcome := range invocation.Outcomes {
			outcomes[outcome.Unit] = outcome.Outcome
		}
	}
	return outcomes
}

// STR-V0-5802 (V1-5802): a planned package whose every Go file the toolchain
// excludes, by an ignore tag, an undeclared tag, another platform or cgo off,
// does not end the run. It is EXCLUDED, never a pass, and never an argument
// of go test.
func TestSTRV05802ExcludedPackagesDoNotEndTheRun(t *testing.T) {
	runner, output := excludedFixture(t, map[string]string{
		"gen/gen.go":              "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
		"live/live.go":            "//go:build dev_live\n\npackage live\n",
		"live/live_test.go":       "//go:build dev_live\n\npackage live\n",
		"other/other_plan9.go":    "package other\n",
		"native/native.go":        "package native\n\nimport \"C\"\n",
		".github/helper/tool.go":  "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
		".github/ci/ci.go":        "package ci\n",
		"_hidden/hidden.go":       "//go:build ignore\n\npackage hidden\n",
		".github/workflows/x.yml": "",
	})
	excluded := []string{
		"example.test/m/.github/helper", "example.test/m/_hidden", "example.test/m/gen", "example.test/m/live", "example.test/m/native", "example.test/m/other",
	}
	universe := append([]string{"example.test/m/a", "example.test/m/.github/ci"}, excluded...)
	m, digest, receipt := excludedRun(t, runner, wholeUnits(universe...), universe...)
	if receipt.Result != ResultPass || len(receipt.Incomplete) != 0 {
		t.Fatalf("result %s incomplete %q output %s", receipt.Result, receipt.Incomplete, output)
	}
	outcomes := unitOutcomes(receipt)
	if outcomes["go:example.test/m/a"] != OutcomePass || outcomes["go:example.test/m/.github/ci"] != OutcomeNoTests {
		t.Fatalf("built packages %v", outcomes)
	}
	var entries []string
	for _, pkg := range excluded {
		entries = append(entries, excludedEntry(pkg))
		if outcomes["go:"+pkg] != excludedOutcome {
			t.Errorf("%s is %q", pkg, outcomes["go:"+pkg])
		}
		for _, invocation := range receipt.Invocations {
			if slices.Contains(invocation.Argv, pkg) {
				t.Errorf("go test was given %s: %q", pkg, invocation.Argv)
			}
		}
	}
	if !slices.Equal(receipt.Excluded, entries) {
		t.Fatalf("receipt excluded %q", receipt.Excluded)
	}
	if !strings.HasPrefix(receipt.Summary, "selected units passed: 2 of 8; 6 excluded by build constraints, not tested; ") {
		t.Fatalf("summary %q", receipt.Summary)
	}
	if result, reasons := Verify(m, digest, []Receipt{receipt}, nil); result != ResultPass {
		t.Fatalf("verify-shards %s %q", result, reasons)
	}
	// An EXCLUDED outcome its receipt does not explain is not accepted.
	receipt.Excluded = nil
	if result, reasons := Verify(m, digest, []Receipt{receipt}, nil); result != ResultIncomplete || !strings.Contains(strings.Join(reasons, "\n"), "EXCLUDED") {
		t.Fatalf("unexplained exclusion: %s %q", result, reasons)
	}
}

// untestedReason is the reason a run ends INCOMPLETE when build constraints
// exclude every Go package it selected.
func untestedReason(packages ...string) string {
	return "no selected Go package was tested: build constraints exclude them all (" + strings.Join(packages, ", ") +
		"); declare the build tag in goFlags, or run the full gate"
}

// STR-V0-5802: a run whose every selected Go unit is excluded tested nothing,
// so it is INCOMPLETE and names the packages, whatever other adapters ran. One
// Go unit that ran, passing or not, leaves the result to the outcomes.
func TestSTRV05802OnlyExcludedUnits(t *testing.T) {
	selected := wholeUnits("example.test/m/gen")
	selected[0].Slice, selected[0].Flag, selected[0].Pattern = SliceSelected, "-run", "^TestGen$"
	vet := Unit{Adapter: AdapterDeclared, Slice: SliceWhole, Unit: "declared:vet"}
	for name, test := range map[string]struct {
		units   []Unit
		scope   string
		result  string
		reasons []string
		summary string
	}{
		"narrowed": {
			units: selected, scope: ScopeNarrowed, result: ResultIncomplete, reasons: []string{untestedReason("example.test/m/gen")},
			summary: "selected units passed: 0 of 1; 1 excluded by build constraints, not tested; ",
		},
		"full": {
			units: wholeUnits("example.test/m/gen", "example.test/m/live"), scope: ScopeFull, result: ResultIncomplete,
			reasons: []string{untestedReason("example.test/m/gen", "example.test/m/live")},
			summary: "FULL units passed: 0 of 2; 2 excluded by build constraints, not tested",
		},
		"only another command ran": {
			units: append(wholeUnits("example.test/m/gen"), vet), scope: ScopeNarrowed, result: ResultIncomplete,
			reasons: []string{untestedReason("example.test/m/gen")},
			summary: "selected units passed: 1 of 2; 1 excluded by build constraints, not tested; ",
		},
		"a Go package without tests ran": {
			units: wholeUnits("example.test/m/gen", "example.test/m/plain"), scope: ScopeNarrowed, result: ResultPass,
			summary: "selected units passed: 1 of 2; 1 excluded by build constraints, not tested; ",
		},
		"a Go package failed": {
			units: wholeUnits("example.test/m/gen", "example.test/m/red"), scope: ScopeNarrowed, result: ResultFail,
			summary: "selected units passed: 0 of 2; 1 excluded by build constraints, not tested; ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			runner, output := excludedFixture(t, map[string]string{
				"gen/gen.go":      "//go:build ignore\n\npackage main\n",
				"live/live.go":    "//go:build dev_live\n\npackage live\n",
				"plain/plain.go":  "package plain\n",
				"red/red_test.go": "package red\n\nimport \"testing\"\n\nfunc TestRed(t *testing.T) { t.Fatal() }\n",
			})
			runner.Declared.Languages = []LanguageCommand{{Argv: []string{"go", "vet", "./a"}, Language: "vet"}}
			m, digest, receipt := excludedScopedRun(t, runner, test.scope, test.units,
				"example.test/m/a", "example.test/m/gen", "example.test/m/live", "example.test/m/plain", "example.test/m/red")
			if receipt.Result != test.result || !slices.Equal(receipt.Incomplete, test.reasons) || !strings.HasPrefix(receipt.Summary, test.summary) {
				t.Fatalf("result %s incomplete %q summary %q output %s", receipt.Result, receipt.Incomplete, receipt.Summary, output)
			}
			result, reasons := Verify(m, digest, []Receipt{receipt}, nil)
			if result != test.result {
				t.Fatalf("verify-shards %s %q", result, reasons)
			}
			// The fan-in decides from the outcomes, not from the receipt's result.
			receipt.Result = ResultPass
			if result, reasons := Verify(m, digest, []Receipt{receipt}, nil); result != test.result || (len(test.reasons) != 0 && !slices.Equal(reasons, test.reasons)) {
				t.Fatalf("verify-shards of a claimed PASS %s %q", result, reasons)
			}
		})
	}
}

// STR-V0-5802: the rule is about the run. A shard that holds only excluded
// packages passes when another shard has a Go unit to run, and the union is
// accepted; when no shard has one, each such shard is INCOMPLETE.
func TestSTRV05802OnlyExcludedUnitsPerShard(t *testing.T) {
	for name, test := range map[string]struct {
		other  string
		result string
	}{
		"another shard tests Go": {"example.test/m/a", ResultPass},
		"no shard tests Go":      {"example.test/m/live", ResultIncomplete},
	} {
		t.Run(name, func(t *testing.T) {
			runner, output := excludedFixture(t, map[string]string{
				"gen/gen.go":   "//go:build ignore\n\npackage main\n",
				"live/live.go": "//go:build dev_live\n\npackage live\n",
			})
			units := wholeUnits("example.test/m/gen", test.other)
			units[1].Shard = 1
			m, _, _ := excludedRun(t, runner, units, "example.test/m/a", "example.test/m/gen", "example.test/m/live")
			m.ShardCount = 2
			digest, err := Digest(m)
			if err != nil {
				t.Fatal(err)
			}
			receipts := []Receipt{runner.Execute(context.Background(), m, digest, 0), runner.Execute(context.Background(), m, digest, 1)}
			for _, receipt := range receipts {
				if receipt.Result != test.result {
					t.Fatalf("shard %d %s %q output %s", receipt.ShardIndex, receipt.Result, receipt.Incomplete, output)
				}
			}
			if result, reasons := Verify(m, digest, receipts, nil); result != test.result {
				t.Fatalf("verify-shards %s %q", result, reasons)
			}
		})
	}
}

// STR-V0-5802: the declared go test ./... suite accepts the same exclusions
// and names them, hidden packages included.
func TestSTRV05802DeclaredGoSuite(t *testing.T) {
	runner, output := excludedFixture(t, map[string]string{
		"gen/gen.go":        "//go:build ignore\n\npackage main\n",
		"_hidden/hidden.go": "//go:build ignore\n\npackage hidden\n",
	})
	_, _, receipt := excludedRun(t, runner, []Unit{{Adapter: AdapterDeclared, Slice: SliceWhole, Unit: "declared:go"}},
		"example.test/m/_hidden", "example.test/m/a", "example.test/m/gen")
	if receipt.Result != ResultPass || !slices.Equal(receipt.Excluded, []string{excludedEntry("example.test/m/_hidden"), excludedEntry("example.test/m/gen")}) ||
		!slices.Equal(receipt.Invocations[0].Argv, []string{"go", "test", "-count=1", "./..."}) {
		t.Fatalf("receipt %+v output %s", receipt, output)
	}
}

// STR-V0-5802: go test ./... itself refuses a module whose every package is
// excluded, so the declared suite never passes one.
func TestSTRV05802DeclaredGoSuiteWithoutPackages(t *testing.T) {
	const typo = "//go:build darwn\n\npackage a\n"
	runner, output := excludedFixture(t, map[string]string{"a/a.go": typo, "a/a_test.go": typo})
	_, _, receipt := excludedRun(t, runner, []Unit{{Adapter: AdapterDeclared, Slice: SliceWhole, Unit: "declared:go"}}, "example.test/m/a")
	if receipt.Result != ResultFail || !slices.Equal(receipt.Excluded, []string{excludedEntry("example.test/m/a")}) {
		t.Fatalf("receipt %+v output %s", receipt, output)
	}
}

// STR-V0-5802: a declared build tag is part of the proof, so the package it
// builds runs and the one it excludes is EXCLUDED.
func TestSTRV05802DeclaredTagsDecideTheExclusion(t *testing.T) {
	runner, output := excludedFixture(t, map[string]string{
		"live/live.go":      "//go:build dev_live\n\npackage live\n",
		"live/live_test.go": "//go:build dev_live\n\npackage live\n\nimport \"testing\"\n\nfunc TestLive(t *testing.T) {}\n",
		"plain/plain.go":    "//go:build !dev_live\n\npackage plain\n",
	})
	runner.Declared.GoFlags = []string{"-count=1", "-tags", "dev_live"}
	universe := []string{"example.test/m/a", "example.test/m/live", "example.test/m/plain"}
	_, _, receipt := excludedRun(t, runner, wholeUnits(universe...), universe...)
	outcomes := unitOutcomes(receipt)
	if receipt.Result != ResultPass || outcomes["go:example.test/m/live"] != OutcomePass || outcomes["go:example.test/m/plain"] != excludedOutcome {
		t.Fatalf("result %s incomplete %q outcomes %v output %s", receipt.Result, receipt.Incomplete, outcomes, output)
	}
}

// STR-V0-004, STR-V0-5802: every other difference from the plan still launches
// nothing, beside a proved exclusion or not, and the reason names only the
// packages no exclusion explains.
func TestSTRV05802OtherDifferencesStillRefuse(t *testing.T) {
	const ignored = "//go:build ignore\n\npackage main\n"
	for name, test := range map[string]struct {
		files    map[string]string
		flags    []string
		universe []string
		want     string
	}{
		"deleted": {
			universe: []string{"example.test/m/gen", "example.test/m/gone"},
			want:     "go: go list ./... differs from the planned Go universe: 0 unplanned [], 1 unlisted [example.test/m/gone]",
		},
		"emptied": {
			files:    map[string]string{"empty/README.md": "no Go\n"},
			universe: []string{"example.test/m/gen", "example.test/m/empty"},
			want:     "0 unplanned [], 1 unlisted [example.test/m/empty]",
		},
		"only an underscore file": {
			files:    map[string]string{"off/_off.go": "package off\n"},
			universe: []string{"example.test/m/gen", "example.test/m/off"},
			want:     "0 unplanned [], 1 unlisted [example.test/m/off]",
		},
		"moved into a nested module": {
			files:    map[string]string{"nested/go.mod": "module example.test/m/nested\n\ngo 1.27\n", "nested/n.go": ignored},
			universe: []string{"example.test/m/gen", "example.test/m/nested"},
			want:     "0 unplanned [], 1 unlisted [example.test/m/nested]",
		},
		"unplanned": {
			files:    map[string]string{"extra/extra.go": "package extra\n"},
			universe: []string{"example.test/m/gen"},
			want:     "1 unplanned [example.test/m/extra], 0 unlisted []",
		},
		"broken": {
			files:    map[string]string{"broken/broken.go": "package\n"},
			universe: []string{"example.test/m/gen", "example.test/m/broken"},
			want:     "go: go list ./... failed; the Go universe cannot be confirmed",
		},
		"hidden and deleted": {
			universe: []string{"example.test/m/gen", "example.test/m/_gone"},
			want:     "go: go list ./... failed; the Go universe cannot be confirmed",
		},
		"a flag whose build effect is unknown": {
			flags:    []string{"-count=1", "-gcflags=-N"},
			universe: []string{"example.test/m/gen"},
			want:     "0 unplanned [], 1 unlisted [example.test/m/gen]",
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"gen/gen.go": ignored}
			for path, body := range test.files {
				files[path] = body
			}
			runner, output := excludedFixture(t, files)
			if test.flags != nil {
				runner.Declared.GoFlags = test.flags
			}
			universe := append([]string{"example.test/m/a"}, test.universe...)
			_, _, receipt := excludedRun(t, runner, wholeUnits(universe...), universe...)
			if receipt.Result != ResultIncomplete || len(receipt.Incomplete) == 0 || !strings.HasSuffix(receipt.Incomplete[0], test.want) {
				t.Fatalf("result %s incomplete %q; want %q", receipt.Result, receipt.Incomplete, test.want)
			}
			if len(receipt.Invocations) != 0 || output.Len() != 0 {
				t.Fatalf("a refused run launched %+v: %s", receipt.Invocations, output)
			}
		})
	}
}
