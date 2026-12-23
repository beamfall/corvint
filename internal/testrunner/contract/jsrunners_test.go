// SPDX-License-Identifier: Apache-2.0
package contract

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/testid"
)

// V1-5852: when a Jest or Vitest JSON report carries numTotalTests and that
// total disagrees with the number of assertion results listed in the report,
// Parse returns no passing result and a run-level *ReportError.
func TestJSTotalMismatchReturnsReportError(t *testing.T) {
	cases := []struct {
		name   string
		report string
	}{
		{
			name: "total larger than listed",
			report: `{"numTotalTests":2,"numPassedTests":2,"success":true,"testResults":[` +
				`{"name":"/r/a.test.js","status":"passed","assertionResults":[` +
				`{"ancestorTitles":[],"title":"one","status":"passed","duration":1}]}]}`,
		},
		{
			name: "total smaller than listed",
			report: `{"numTotalTests":1,"numPassedTests":1,"success":true,"testResults":[` +
				`{"name":"/r/a.test.js","status":"passed","assertionResults":[` +
				`{"ancestorTitles":[],"title":"one","status":"passed","duration":1},` +
				`{"ancestorTitles":[],"title":"two","status":"passed","duration":1}]}]}`,
		},
		{
			name: "zero total with listed test",
			report: `{"numTotalTests":0,"numPassedTests":0,"success":true,"testResults":[` +
				`{"name":"/r/a.test.js","status":"passed","assertionResults":[` +
				`{"ancestorTitles":[],"title":"one","status":"passed","duration":1}]}]}`,
		},
		{
			name:   "total present with zero listed files",
			report: `{"numTotalTests":2,"numPassedTests":2,"success":true,"testResults":[]}`,
		},
		{
			name: "total present with zero listed assertions",
			report: `{"numTotalTests":1,"numPassedTests":1,"success":true,"testResults":[` +
				`{"name":"/r/a.test.js","status":"passed","assertionResults":[]}]}`,
		},
	}

	for _, runnerName := range []string{testid.Jest, testid.Vitest} {
		runner, ok := For(runnerName)
		if !ok {
			t.Fatalf("For(%q) not found", runnerName)
		}
		for _, tc := range cases {
			t.Run(runnerName+"/"+tc.name, func(t *testing.T) {
				results, err := runner.Parse(ParseRequest{
					Instance: Instance{Runner: runnerName, Root: "."},
					Root:     "/r",
					Report:   []byte(tc.report),
				})
				var partial *ReportError
				if !errors.As(err, &partial) || len(partial.Failures) == 0 {
					t.Fatalf("err = %v, want *ReportError with a run-level failure", err)
				}
				if len(results) != 0 {
					t.Fatalf("results = %+v, want no results on total mismatch", results)
				}
				if run := ReconcileParsed(nil, results, err); !run.Failed || !run.Incomplete || len(run.Results) != 0 {
					t.Fatalf("full ReconcileParsed = %+v, want failed, incomplete, and empty", run)
				}
				selected := []string{runnerName + ":a.test.js::one"}
				if run := ReconcileParsed(selected, results, err); !run.Failed || !run.Incomplete || !slices.Equal(run.NotRun, selected) {
					t.Fatalf("selected ReconcileParsed = %+v, want failed, incomplete, and NOT_RUN", run)
				}
			})
		}
	}
}

// V1-5852: a total mismatch drops every pass but keeps an observed failure.
func TestJSTotalMismatchKeepsObservedFailures(t *testing.T) {
	const report = `{"numTotalTests":3,"success":false,"testResults":[` +
		`{"name":"/r/a.test.js","status":"failed","assertionResults":[` +
		`{"ancestorTitles":[],"title":"one","status":"passed","duration":1},` +
		`{"ancestorTitles":[],"title":"two","status":"failed","duration":1}]}]}`
	for _, name := range []string{testid.Jest, testid.Vitest} {
		runner, ok := For(name)
		if !ok {
			t.Fatalf("For(%q) not found", name)
		}
		results, err := runner.Parse(ParseRequest{Instance: Instance{Runner: name, Root: "."}, Root: "/r", Report: []byte(report)})
		var partial *ReportError
		if !errors.As(err, &partial) || len(partial.Failures) == 0 {
			t.Fatalf("%s: err = %v, want *ReportError with a run-level failure", name, err)
		}
		if len(results) != 1 || results[0].ID != name+":a.test.js::two" || results[0].Outcome != OutcomeFail {
			t.Fatalf("%s: results = %+v, want only the failed test", name, results)
		}
		if run := ReconcileParsed(nil, results, err); !run.Failed || !run.Incomplete {
			t.Fatalf("%s: run = %+v, want failed and incomplete", name, run)
		}
	}
}

// V1-5852, RNC-V1-006: a file-level failure answers a selected test of a file
// with no test result, so dropping the pass beside it must not make the run
// look complete.
func TestJSTotalMismatchWithFileFailureIsIncomplete(t *testing.T) {
	const report = `{"numTotalTests":2,"success":false,"testResults":[` +
		`{"name":"/r/a.test.js","status":"failed","assertionResults":[` +
		`{"ancestorTitles":[],"title":"one","status":"passed","duration":1}]}]}`
	for _, name := range []string{testid.Jest, testid.Vitest} {
		runner, ok := For(name)
		if !ok {
			t.Fatalf("For(%q) not found", name)
		}
		results, err := runner.Parse(ParseRequest{Instance: Instance{Runner: name, Root: "."}, Root: "/r", Report: []byte(report)})
		selected := []string{name + ":a.test.js::one", name + ":a.test.js::two"}
		if run := ReconcileParsed(selected, results, err); !run.Failed || !run.Incomplete {
			t.Fatalf("%s: run = %+v, want failed and incomplete", name, run)
		}
	}
}

// V1-5852: reports with matching numTotalTests (including skipped, pending,
// and todo tests, failed-to-load files with zero assertions, and failing
// file hooks), as well as reports without numTotalTests, continue to parse.
func TestJSTotalMatchingAndAbsentReportsParse(t *testing.T) {
	fixture, err := os.ReadFile("testdata/jest-nested.json")
	if err != nil {
		t.Fatal(err)
	}

	mixedReport := `{"numTotalTests":5,"numPassedTests":1,"numFailedTests":1,"numPendingTests":2,"numTodoTests":1,"success":false,"testResults":[` +
		`{"name":"/r/a.test.js","status":"failed","assertionResults":[` +
		`{"ancestorTitles":["math"],"title":"passes","status":"passed","duration":2},` +
		`{"ancestorTitles":["math"],"title":"fails","status":"failed","duration":3},` +
		`{"ancestorTitles":["math"],"title":"skips","status":"skipped","duration":null},` +
		`{"ancestorTitles":["math"],"title":"pends","status":"pending","duration":null},` +
		`{"ancestorTitles":["math"],"title":"later","status":"todo","duration":null}]}]}`

	brokenFileReport := `{"numTotalTests":0,"numPassedTests":0,"numFailedTests":0,"numPendingTests":0,"numTodoTests":0,"success":false,"testResults":[` +
		`{"name":"/r/broken.test.js","status":"failed","message":"SyntaxError: Unexpected token","assertionResults":[]}]}`

	afterAllHookReport := `{"numTotalTests":1,"numPassedTests":1,"numFailedTests":0,"numPendingTests":0,"numTodoTests":0,"success":false,"testResults":[` +
		`{"name":"/r/hook.test.js","status":"failed","message":"teardown exploded","assertionResults":[` +
		`{"ancestorTitles":[],"title":"passes","status":"passed","duration":1}]}]}`

	noTotalReport := `{"success":true,"testResults":[` +
		`{"name":"/r/a.test.js","status":"passed","assertionResults":[` +
		`{"ancestorTitles":[],"title":"one","status":"passed","duration":1}]}]}`

	for _, runnerName := range []string{testid.Jest, testid.Vitest} {
		runner, ok := For(runnerName)
		if !ok {
			t.Fatalf("For(%q) not found", runnerName)
		}
		t.Run(runnerName+"/skipped and todo", func(t *testing.T) {
			results, err := runner.Parse(ParseRequest{
				Instance: Instance{Runner: runnerName, Root: "."},
				Root:     "/r",
				Report:   []byte(mixedReport),
			})
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if len(results) != 5 {
				t.Fatalf("len(results) = %d, want 5: %+v", len(results), results)
			}
			wantPending := OutcomeSkip
			if runnerName == testid.Vitest {
				wantPending = OutcomeNotRun
			}
			for title, want := range map[string]string{
				"passes": OutcomePass,
				"fails":  OutcomeFail,
				"skips":  OutcomeSkip,
				"pends":  wantPending,
				"later":  OutcomeSkip,
			} {
				id := runnerName + ":a.test.js::math::" + title
				if got := outcomeOf(results, id); got != want {
					t.Errorf("%s outcome = %q, want %q", id, got, want)
				}
			}
		})

		t.Run(runnerName+"/fixture jest-nested", func(t *testing.T) {
			results, err := runner.Parse(ParseRequest{
				Instance: Instance{Runner: runnerName, Root: "apps/web"},
				Root:     "/repo",
				Report:   fixture,
			})
			if err != nil || len(results) != 4 {
				t.Fatalf("fixture parse = %d results, err %v", len(results), err)
			}
		})

		t.Run(runnerName+"/failed-to-load file with zero total", func(t *testing.T) {
			results, err := runner.Parse(ParseRequest{
				Instance: Instance{Runner: runnerName, Root: "."},
				Root:     "/r",
				Report:   []byte(brokenFileReport),
			})
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			wantID := runnerName + ":broken.test.js"
			if len(results) != 1 || results[0].ID != wantID || results[0].Outcome != OutcomeFail || results[0].Granularity != testid.GranularityFile || !results[0].DurationMissing {
				t.Fatalf("results = %+v, want one file-level fail for %s", results, wantID)
			}
		})

		t.Run(runnerName+"/afterAll hook failure keeps assertion count", func(t *testing.T) {
			results, err := runner.Parse(ParseRequest{
				Instance: Instance{Runner: runnerName, Root: "."},
				Root:     "/r",
				Report:   []byte(afterAllHookReport),
			})
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if len(results) != 2 || outcomeOf(results, runnerName+":hook.test.js::passes") != OutcomePass || outcomeOf(results, runnerName+":hook.test.js") != OutcomeFail {
				t.Fatalf("results = %+v, want test pass plus file-level fail", results)
			}
		})

		t.Run(runnerName+"/absent numTotalTests", func(t *testing.T) {
			results, err := runner.Parse(ParseRequest{
				Instance: Instance{Runner: runnerName, Root: "."},
				Root:     "/r",
				Report:   []byte(noTotalReport),
			})
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if len(results) != 1 || outcomeOf(results, runnerName+":a.test.js::one") != OutcomePass {
				t.Fatalf("results = %+v, want one pass", results)
			}
		})
	}
}

// V1-5852: Jest may list no test of a file it skipped whole and still count its
// tests as pending. Only a difference of exactly those tests is accepted, and
// the skipped file's selected tests stay without a result.
func TestJSTotalMismatchOfFilesSkippedWhole(t *testing.T) {
	const passed = `{"name":"/r/a.test.js","status":"passed","assertionResults":[` +
		`{"ancestorTitles":[],"title":"one","status":"passed","duration":1}]}`
	const skipped = `{"name":"/r/b.test.js","status":"skipped","assertionResults":[]}`
	const empty = `{"name":"/r/b.test.js","status":"passed","assertionResults":[]}`
	cases := []struct {
		name, counts, files string
		explained           bool
	}{
		{"pending tests of the skipped file", `"numTotalTests":3,"numPendingTests":2`, passed + "," + skipped, true},
		{"more lost than pending", `"numTotalTests":4,"numPendingTests":2`, passed + "," + skipped, false},
		{"no file skipped whole", `"numTotalTests":3,"numPendingTests":2`, passed + "," + empty, false},
		{"fewer counted than listed", `"numTotalTests":0,"numPendingTests":0`, passed + "," + skipped, false},
	}
	for _, name := range []string{testid.Jest, testid.Vitest} {
		runner, ok := For(name)
		if !ok {
			t.Fatalf("For(%q) not found", name)
		}
		pass := name + ":a.test.js::one"
		for _, test := range cases {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				report := `{` + test.counts + `,"success":true,"testResults":[` + test.files + `]}`
				results, err := runner.Parse(ParseRequest{Instance: Instance{Runner: name, Root: "."}, Root: "/r", Report: []byte(report)})
				if !test.explained {
					if run := ReconcileParsed([]string{pass}, results, err); err == nil || !run.Incomplete {
						t.Fatalf("run = %+v, err = %v, want an incomplete run", run, err)
					}
					return
				}
				if err != nil || len(results) != 1 || results[0].ID != pass || results[0].Outcome != OutcomePass {
					t.Fatalf("results = %+v, err = %v, want the pass", results, err)
				}
				lost := name + ":b.test.js::two"
				run := ReconcileParsed([]string{pass, lost}, results, err)
				if !run.Incomplete || !slices.Contains(run.NotRun, lost) {
					t.Fatalf("run = %+v, want %s not run and the run incomplete", run, lost)
				}
			})
		}
	}
}
