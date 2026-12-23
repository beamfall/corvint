//go:build darwin || linux

// SPDX-License-Identifier: Apache-2.0
package jstestprovider

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// selectedRunNpx stands in for npx: it logs the words after the report flags and
// writes filtered.json when it was given a file filter, full.json when not. A
// missing document leaves no report, and a <kind>.exit file sets the exit status. With a
// thresholds file, a filtered run that measures coverage fails as Vitest does below a threshold.
const selectedRunNpx = `#!/bin/sh
out=; words=; kind=full; nocov=
for word; do
  case $word in
    --outputFile=*) out=${word#--outputFile=} ;;
    vitest|run|--reporter=json) ;;
    --coverage.enabled=false) nocov=1 ;;
    *) words="$words $word"; kind=filtered ;;
  esac
done
echo "$kind$words" >> "$SELECTED_FAKE/log"
[ -f "$SELECTED_FAKE/$kind.sleep" ] && exec /bin/sleep 30
[ -f "$SELECTED_FAKE/$kind.json" ] && /bin/cat "$SELECTED_FAKE/$kind.json" > "$out"
[ -f "$SELECTED_FAKE/$kind.exit" ] && exit 1
[ -f "$SELECTED_FAKE/thresholds" ] && [ "$kind$nocov" = filtered ] && exit 1
exit 0
`

// selectedRunFixture installs the stand-in and returns the project directory and
// the directory that holds its documents and log.
func selectedRunFixture(t *testing.T) (dir, fake string) {
	t.Helper()
	dir, fake = t.TempDir(), t.TempDir()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "npx"), selectedRunNpx)
	if err := os.Chmod(filepath.Join(bin, "npx"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("SELECTED_FAKE", fake)
	for _, name := range []string{"src/a.test.ts", "src/b.test.ts", "src/data.test.ts"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name), "// "+name+"\n")
	}
	return dir, fake
}

// selectedReport is a Vitest report with one test per file; a name that starts
// with "!" is a file whose test failed.
func selectedReport(dir string, names ...string) string {
	type assertion map[string]any
	report := map[string]any{}
	files := []map[string]any{}
	for _, name := range names {
		name, failed := strings.CutPrefix(name, "!")
		test := assertion{"title": "works", "fullName": name + " works", "status": "passed", "duration": 2}
		status := "passed"
		if failed {
			status = "failed"
			test["status"], test["failureMessages"] = "failed", []string{"Error: no\n    at " + filepath.Join(dir, name) + ":3:1"}
		}
		files = append(files, map[string]any{"name": filepath.Join(dir, name), "status": status, "assertionResults": []any{test}})
	}
	report["testResults"] = files
	encoded, _ := json.Marshal(report)
	return string(encoded)
}

func selectedRunLog(t *testing.T, fake string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fake, "log"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func selectedConfig(dir string, files ...string) UnitConfig {
	cfg := UnitConfig{Config: Config{Dir: dir, RunnerName: "vitest", Timeout: 20 * time.Second}, OnlyTestFiles: true}
	for _, file := range files {
		if !filepath.IsAbs(file) {
			file = filepath.Join(dir, file)
		}
		cfg.TestFiles = append(cfg.TestFiles, file)
	}
	return cfg
}

// STR-V0-8760, STR-V0-8761, STR-V0-8763: the run gets the named files as filters, and the
// receipt says which files were asked for and which ran.
func TestSTRV08760RunsOnlyTheNamedFiles(t *testing.T) {
	dir, fake := selectedRunFixture(t)
	writeFile(t, filepath.Join(fake, "filtered.json"), selectedReport(dir, "src/b.test.ts", "src/a.test.ts", "src/a.test.ts"))
	receipt, err := RunUnit(context.Background(), selectedConfig(dir, "src/b.test.ts", "src/a.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := selectedRunLog(t, fake), []string{"filtered src/a.test.ts src/b.test.ts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("runs %q, want %q", got, want)
	}
	files := []string{"src/a.test.ts", "src/b.test.ts"}
	if want := (&FileSelection{Requested: files, Ran: files, Exact: true, Coverage: "NOT_MEASURED"}); !reflect.DeepEqual(receipt.Selection, want) {
		t.Fatalf("selection %+v, want %+v", receipt.Selection, want)
	}
	if receipt.Infrastructure != nil || len(receipt.Tests) != 3 || len(receipt.Identity.TestFileDigests) != 2 {
		t.Fatalf("receipt %+v", receipt)
	}
	if argv := receipt.Identity.Argv; !reflect.DeepEqual(argv[len(argv)-2:], files) {
		t.Fatalf("identity argv %q does not name the files", argv)
	}
}

// STR-V0-8760: a project reached through a symbolic link reports real paths, which are the same files.
func TestSTRV08760SymlinkedProjectIsTheSameFile(t *testing.T) {
	dir, fake := selectedRunFixture(t)
	writeFile(t, filepath.Join(fake, "filtered.json"), selectedReport(dir, "src/a.test.ts"))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	receipt, err := RunUnit(context.Background(), selectedConfig(link, "src/a.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Selection == nil || !receipt.Selection.Exact || !reflect.DeepEqual(receipt.Selection.Ran, []string{"src/a.test.ts"}) {
		t.Fatalf("selection %+v", receipt.Selection)
	}
}

// STR-V0-8762: the repository's coverage thresholds are for the whole suite, so the filtered run
// measures no coverage and the full command still does.
func TestSTRV08762FilteredRunMeasuresNoCoverage(t *testing.T) {
	dir, fake := selectedRunFixture(t)
	writeFile(t, filepath.Join(fake, "thresholds"), "")
	writeFile(t, filepath.Join(fake, "filtered.json"), selectedReport(dir, "src/a.test.ts"))
	receipt, err := RunUnit(context.Background(), selectedConfig(dir, "src/a.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Infrastructure != nil || receipt.Selection == nil || !receipt.Selection.Exact {
		t.Fatalf("infrastructure %+v, selection %+v; want none and exact", receipt.Infrastructure, receipt.Selection)
	}
	if !slices.Contains(receipt.Identity.Argv, "--coverage.enabled=false") {
		t.Errorf("identity argv %q does not turn coverage off", receipt.Identity.Argv)
	}
	if receipt.Selection.Coverage != "NOT_MEASURED" {
		t.Errorf("selection coverage %q, want NOT_MEASURED", receipt.Selection.Coverage)
	}
	if full := vitestArgv("out.json", nil); slices.ContainsFunc(full, func(word string) bool { return strings.Contains(word, "coverage") }) {
		t.Errorf("full argv %q changes coverage", full)
	}
}

// STR-V0-8762: whatever cannot be shown to have run exactly the named files runs the
// full command, and the receipt says why.
func TestSTRV08762UnprovenSelectionRunsTheFullCommand(t *testing.T) {
	all := []string{"src/a.test.ts", "src/b.test.ts", "src/data.test.ts"}
	filtered := "filtered src/a.test.ts"
	for name, test := range map[string]struct {
		files    []string
		filtered []string // nil leaves no report
		body     string   // a raw filtered report
		runs     []string
		reason   string
	}{
		"the filter also matched another file": {
			files: []string{"src/a.test.ts"}, filtered: []string{"src/a.test.ts", "src/data.test.ts"},
			runs: []string{filtered, "full"}, reason: "the file filters ran src/data.test.ts, which was not named",
		},
		"a named file did not run": {
			files: []string{"src/a.test.ts", "src/b.test.ts"}, filtered: []string{"src/a.test.ts"},
			runs: []string{"filtered src/a.test.ts src/b.test.ts", "full"}, reason: "the file filters did not run src/b.test.ts",
		},
		"no report": { // the provider's own temporary report file stays, empty
			files: []string{"src/a.test.ts"},
			runs:  []string{filtered, "full"}, reason: "the filtered run proved nothing: report-unparseable",
		},
		"an unreadable report": {
			files: []string{"src/a.test.ts"}, body: "{",
			runs: []string{filtered, "full"}, reason: "the filtered run proved nothing: report-unparseable",
		},
		"no test file collected": {
			files: []string{"src/a.test.ts"}, filtered: []string{},
			runs: []string{filtered, "full"}, reason: "the filtered run proved nothing: no-suites-collected",
		},
		"no file named": {
			runs: []string{"full"}, reason: "no test file was named",
		},
		"a file outside the directory": {
			files: []string{"src/a.test.ts", "../other.test.ts"},
			runs:  []string{"full"}, reason: "other.test.ts is outside the run directory",
		},
		"a name Vitest reads as a line": {
			files: []string{"src/a:3.test.ts"},
			runs:  []string{"full"}, reason: "Vitest cannot take src/a:3.test.ts as a file filter",
		},
		"a name Vitest reads as an option": {
			files: []string{"-a.test.ts"},
			runs:  []string{"full"}, reason: "Vitest cannot take -a.test.ts as a file filter",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, fake := selectedRunFixture(t)
			writeFile(t, filepath.Join(fake, "full.json"), selectedReport(dir, all...))
			if test.filtered != nil {
				test.body = selectedReport(dir, test.filtered...)
			}
			if test.body != "" {
				writeFile(t, filepath.Join(fake, "filtered.json"), test.body)
			}
			cfg := selectedConfig(dir, test.files...)
			for _, file := range cfg.TestFiles {
				writeFile(t, file, "// bound\n")
			}
			receipt, err := RunUnit(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := selectedRunLog(t, fake); !reflect.DeepEqual(got, test.runs) {
				t.Fatalf("runs %q, want %q", got, test.runs)
			}
			selection := receipt.Selection
			if selection == nil || selection.Exact || !strings.Contains(selection.Reason, test.reason) || !reflect.DeepEqual(selection.Ran, all) {
				t.Fatalf("selection %+v, want the full suite and the reason %q", selection, test.reason)
			}
			if receipt.Infrastructure != nil || len(receipt.Tests) != len(all) {
				t.Fatalf("receipt %+v", receipt)
			}
			if argv := receipt.Identity.Argv; !strings.HasPrefix(argv[len(argv)-1], "--outputFile=") {
				t.Fatalf("identity argv %q names a filter on the full run", argv)
			}
		})
	}
}

// STR-V0-8762: a file list too long for one command line runs the full command.
func TestSTRV08762OversizedSelectionRunsTheFullCommand(t *testing.T) {
	cfg := UnitConfig{Config: Config{Dir: "/project"}}
	for range 3000 {
		cfg.TestFiles = append(cfg.TestFiles, "/project/"+strings.Repeat("x", 100)+"/"+time.Duration(len(cfg.TestFiles)).String()+".test.ts")
	}
	if files, reason := cfg.fileFilters("/tmp/report.json"); len(files) != 3000 || reason != "the named files do not fit one command line" {
		t.Fatalf("%d files, reason %q", len(files), reason)
	}
}

// STR-V0-8762: a failure the filtered run observed survives a full run that does not repeat it.
func TestSTRV08762FullRunKeepsFilteredFailures(t *testing.T) {
	dir, fake := selectedRunFixture(t)
	writeFile(t, filepath.Join(fake, "filtered.json"), selectedReport(dir, "!src/a.test.ts", "src/data.test.ts"))
	writeFile(t, filepath.Join(fake, "filtered.exit"), "")
	writeFile(t, filepath.Join(fake, "full.json"), selectedReport(dir, "src/a.test.ts", "src/b.test.ts", "src/data.test.ts"))
	receipt, err := RunUnit(context.Background(), selectedConfig(dir, "src/a.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, test := range receipt.Tests {
		if test.State == StateFailed {
			failed++
		}
	}
	if failed != 1 || len(receipt.Tests) != 4 {
		t.Fatalf("tests %+v, want the full run's three and the filtered failure", receipt.Tests)
	}

	// The same failure in both runs is reported once.
	writeFile(t, filepath.Join(fake, "full.json"), selectedReport(dir, "!src/a.test.ts", "src/b.test.ts", "src/data.test.ts"))
	writeFile(t, filepath.Join(fake, "full.exit"), "")
	if receipt, err = RunUnit(context.Background(), selectedConfig(dir, "src/a.test.ts")); err != nil || len(receipt.Tests) != 3 {
		t.Fatalf("tests %+v, error %v", receipt.Tests, err)
	}
}

// STR-V0-8762: a filtered run that failed as a run is reported as that failure, never rerun.
func TestSTRV08762RunFailureIsNotRerun(t *testing.T) {
	for name, test := range map[string]struct{ file, reason string }{
		"unexplained exit": {"filtered.exit", "exit-status-unexplained"},
		"timeout":          {"filtered.sleep", "timeout"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, fake := selectedRunFixture(t)
			writeFile(t, filepath.Join(fake, "filtered.json"), selectedReport(dir, "src/a.test.ts"))
			writeFile(t, filepath.Join(fake, "full.json"), selectedReport(dir, "src/a.test.ts"))
			writeFile(t, filepath.Join(fake, test.file), "")
			cfg := selectedConfig(dir, "src/a.test.ts")
			cfg.Timeout = 3 * time.Second
			receipt, err := RunUnit(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := selectedRunLog(t, fake); len(got) != 1 {
				t.Fatalf("runs %q, want only the filtered run", got)
			}
			if receipt.Infrastructure == nil || receipt.Infrastructure.Reason != test.reason || receipt.Selection == nil || receipt.Selection.Exact {
				t.Fatalf("infrastructure %+v selection %+v", receipt.Infrastructure, receipt.Selection)
			}
		})
	}
}

// STR-V0-8760: without the flag the command and the receipt bytes stay as they were.
func TestSTRV08760WithoutTheFlagRunsTheSuite(t *testing.T) {
	dir, fake := selectedRunFixture(t)
	writeFile(t, filepath.Join(fake, "full.json"), selectedReport(dir, "src/a.test.ts", "src/b.test.ts"))
	cfg := selectedConfig(dir, "src/a.test.ts")
	cfg.OnlyTestFiles = false
	receipt, err := RunUnit(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if got := selectedRunLog(t, fake); !reflect.DeepEqual(got, []string{"full"}) || receipt.Selection != nil || strings.Contains(string(encoded), `"selection"`) {
		t.Fatalf("runs %q, receipt %s", got, encoded)
	}
}
