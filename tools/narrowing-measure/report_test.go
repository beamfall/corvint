// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testinventory"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

const (
	fixtureClone  = "/clone"
	fixtureObject = "3333333333333333333333333333333333333333"
)

// reportCase is one full run's evidence before it is written. Its three suite
// files take 100, 300 and 600 ms, and the PR's plan selects the first.
type reportCase struct {
	entry     barRunner
	report    string
	inventory testinventory.Inventory
	run       reportRun
	selected  []fixtureUnit
	fullTime  bool
	// tamper changes the written evidence.
	tamper func(t *testing.T, dir string)
}

func caseFor(runner string) *reportCase {
	extension := map[string]string{testid.Vitest: ".test.ts", testid.Jest: ".test.js", testid.Pytest: ".py"}[runner]
	files := []string{"tests/test_a" + extension, "tests/test_b" + extension, "tests/test_c" + extension}
	entry := barRunner{Runner: runner, BaselineForm: formCommandReport, Report: &reportPin{Path: "out/report", Format: reportFormats[runner]}}
	c := &reportCase{entry: entry, inventory: suiteInventory(runner, files...), selected: []fixtureUnit{{id: runner + ":" + files[0], time: ms(1)}}}
	c.run = reportRun{Profile: reportRunProfile, Runner: runner, Report: *entry.Report, Root: fixtureClone, State: reportRecorded}
	c.report = jsReport(files[0], "40,60", files[1], "300", files[2], "600")
	if runner == testid.Pytest {
		c.report = junitReport(files[0], "0.04,0.06", files[1], "0.3", files[2], "0.6")
	}
	return c
}

// suiteInventory lists one test in each file, beside a candidate file with none.
func suiteInventory(runner string, files ...string) testinventory.Inventory {
	instance := testinventory.Instance{
		Key: testinventory.Key(runner, "."), Runner: runner, Root: ".", Config: "config", ConfigDigest: fixtureObject, Files: []testinventory.File{{Path: "aaa", Blob: fixtureObject}},
		Lister: testinventory.Lister{Name: "fixture", Version: "1", Kind: "static"}, Tests: []testinventory.Test{},
	}
	for _, file := range files {
		instance.Files = append(instance.Files, testinventory.File{Path: file, Blob: fixtureObject})
		instance.Tests = append(instance.Tests, testinventory.Test{ID: runner + ":" + file + "::t0", File: file})
	}
	return testinventory.Inventory{Profile: testinventory.Profile, Instances: []testinventory.Instance{instance}, Failures: []testinventory.Failure{}}
}

// jsReport is a Vitest or Jest report of FILE, "MS,MS" pairs; the time "-" is absent.
func jsReport(pairs ...string) string {
	files := []string{}
	for at := 0; at < len(pairs); at += 2 {
		tests := []string{}
		for n, time := range strings.Split(pairs[at+1], ",") {
			duration := `,"duration":` + time
			if time == "-" {
				duration = ""
			}
			tests = append(tests, fmt.Sprintf(`{"ancestorTitles":[],"title":"t%d","fullName":"t%d","status":"passed"%s}`, n, n, duration))
		}
		name := pairs[at]
		if !strings.HasPrefix(name, "/") {
			name = fixtureClone + "/" + name
		}
		files = append(files, fmt.Sprintf(`{"name":%q,"status":"passed","message":"","assertionResults":[%s]}`, name, strings.Join(tests, ",")))
	}
	return `{"success":true,"testResults":[` + strings.Join(files, ",") + `]}`
}

func junitReport(pairs ...string) string {
	cases := ""
	for at := 0; at < len(pairs); at += 2 {
		class := strings.ReplaceAll(strings.TrimSuffix(pairs[at], ".py"), "/", ".")
		for n, time := range strings.Split(pairs[at+1], ",") {
			attribute := fmt.Sprintf(` time=%q`, time)
			if time == "-" {
				attribute = ""
			}
			cases += fmt.Sprintf(`<testcase classname=%q name="t%d" file=%q%s/>`, class, n, pairs[at], attribute)
		}
	}
	return `<?xml version="1.0"?><testsuites><testsuite name="pytest">` + cases + `</testsuite></testsuites>`
}

// measure stores the case's runs and evidence and measures its one PR.
func (c *reportCase) measure(t *testing.T) (runnerReport, pullResult) {
	t.Helper()
	list, d := fixtureList(1), newEvidenceDir(t)
	c.store(t, d, list.PullRequests[0], sessiontest.ScopeNarrowed)
	entry := c.entry
	entry.Repository, entry.PinSHA = list.Repository, list.PinSHA
	bar := loadedBar{barFile: frozenBar(), SHA256: fixtureBarHash, FreezeCommit: "freeze"}
	report := measureRunner(bar, entry, list, d.load(t), goodProof(), measuredCommit)
	if len(report.PullRequests) != 1 {
		t.Fatalf("not measured: %+v %+v %q", report.NotRunPullRequests, report.ExcludedPullRequests, report.InputProblems)
	}
	return report, report.PullRequests[0]
}

func (c *reportCase) store(t *testing.T, d evidenceDir, pull pullRequest, scope string) {
	t.Helper()
	unit := fixtureUnit{id: "declared:" + languages[c.entry.Runner]}
	if c.fullTime {
		unit.time = ms(1000)
	}
	full := pair(fixtureRun(t, c.entry.Runner, pull, sessiontest.ScopeFull, "full", []fixtureUnit{unit}))
	d.add(t, full)
	d.add(t, pair(fixtureRun(t, c.entry.Runner, pull, scope, "", c.selected)))
	id, err := sessiontest.Digest(full.manifest)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(d.manifests, id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	for at := range c.inventory.Instances {
		if c.inventory.Instances[at].Commit == "" {
			c.inventory.Instances[at].Commit = pull.HeadSHA
		}
	}
	inventory, err := testinventory.Encode(c.inventory)
	if err != nil {
		t.Fatal(err)
	}
	run := c.run
	run.HeadSHA, run.ManifestSHA256, run.ReportSHA256, run.InventorySHA256 = pull.HeadSHA, digest(manifest), digest([]byte(c.report)), digest(inventory)
	record, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(d.manifests, id+".report")
	writeFile(t, filepath.Join(dir, "run.json"), record)
	writeFile(t, filepath.Join(dir, "report"), []byte(c.report))
	writeFile(t, filepath.Join(dir, "inventory.json"), inventory)
	if c.tamper != nil {
		c.tamper(t, dir)
	}
}

func TestNMSV1002CommandReportGivesBothSums(t *testing.T) {
	for _, runner := range []string{testid.Vitest, testid.Jest, testid.Pytest} {
		t.Run(runner, func(t *testing.T) {
			c := caseFor(runner)
			// Two tests of one file: it is charged whole, and once.
			c.selected = []fixtureUnit{{id: c.selected[0].id + "::t0"}, {id: c.selected[0].id + "::t1"}}
			_, pull := c.measure(t)
			if pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 100 || pull.Cost.FullMs != 1000 || *pull.Cost.Ratio != 0.1 {
				t.Fatalf("%q %+v", pull.CostReason, pull.Cost)
			}
			if pull.SelectedUnits != 1 || pull.SuiteUnits != 3 || pull.ReportSHA256 != digest([]byte(c.report)) {
				t.Fatalf("%d of %d units, report %q", pull.SelectedUnits, pull.SuiteUnits, pull.ReportSHA256)
			}
		})
	}
}

// Only the report is a baseline: a time in the run evidence is not one.
func TestNMSV1002UnusableReportGivesNoRatio(t *testing.T) {
	js, py := testid.Vitest, testid.Pytest
	a, b, d := "tests/test_a.test.ts", "tests/test_b.test.ts", "tests/test_c.test.ts"
	edit := func(name, content string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { writeFile(t, filepath.Join(dir, name), []byte(content)) }
	}
	remove := func(name string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, test := range []struct {
		name, runner, want string
		change             func(*reportCase)
	}{
		{"no record", js, reasonReportMissing, func(c *reportCase) { c.tamper = remove("") }},
		{"no report file", js, reasonReportMissing, func(c *reportCase) { c.tamper = remove("report") }},
		{"the command wrote none", js, reasonReportMissing, func(c *reportCase) { c.run.State = reportAbsent }},
		{"it existed before", js, reasonReportPreexisting, func(c *reportCase) { c.run.State = reportPreexisting }},
		{"an unknown state", js, reasonReportUnreadable, func(c *reportCase) { c.run.State = "fine" }},
		{"a file outside the suite", js, reasonReportOutsideSuite, func(c *reportCase) { c.report = jsReport(a, "100", b, "300", d, "600", "tests/other.test.ts", "1") }},
		{"a candidate file without tests", js, reasonReportOutsideSuite, func(c *reportCase) { c.report = jsReport(a, "100", b, "300", d, "600", "aaa", "1") }},
		{"a selected file it lacks", js, reasonReportSelected, func(c *reportCase) { c.report = jsReport(b, "300", d, "600") }},
		{"a suite file it lacks", js, reasonReportIncomplete, func(c *reportCase) { c.report = jsReport(a, "100", b, "300") }},
		{"a pytest test it lacks", py, reasonReportMissingTest, func(c *reportCase) {
			c.inventory.Instances[0].Tests = append(c.inventory.Instances[0].Tests, testinventory.Test{ID: "pytest:tests/test_a.py::t2", File: "tests/test_a.py"})
		}},
		{"a file named twice", js, reasonReportRepeated, func(c *reportCase) { c.report = jsReport(a, "100", b, "300", d, "600", b, "300") }},
		{"a file named twice by two spellings", js, reasonReportRepeated, func(c *reportCase) {
			c.report = strings.Replace(jsReport(a, "100", b, "300", d, "600", b, "300"), fixtureClone+"/"+b, b, 1)
		}},
		{"a test named twice", py, reasonReportRepeated, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "0.3", "tests/test_c.py", "0.6", "tests/test_a.py", "0.1")
		}},
		{"an absolute path elsewhere", js, reasonReportPath, func(c *reportCase) { c.report = jsReport("/other/"+a, "100", b, "300", d, "600") }},
		{"a path that leaves the clone", js, reasonReportPath, func(c *reportCase) { c.report = jsReport("../clone/"+a, "100", b, "300", d, "600") }},
		{"an absolute pytest path", py, reasonReportPath, func(c *reportCase) { c.report = junitReport("/clone/tests/test_a.py", "0.1") }},
		{"a pytest path that leaves", py, reasonReportPath, func(c *reportCase) { c.report = junitReport("../tests/test_a.py", "0.1") }},
		{"a negative time", js, reasonReportBadTime, func(c *reportCase) { c.report = jsReport(a, "100", b, "300,-1", d, "600") }},
		{"a negative pytest time", py, reasonReportBadTime, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "-0.3", "tests/test_c.py", "0.6")
		}},
		{"a NaN pytest time", py, reasonReportBadTime, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "NaN", "tests/test_c.py", "0.6")
		}},
		{"an infinite pytest time", py, reasonReportBadTime, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "Inf", "tests/test_c.py", "0.6")
		}},
		{"a text pytest time", py, reasonReportBadTime, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "fast", "tests/test_c.py", "0.6")
		}},
		{"a missing time", js, reasonReportNoTime, func(c *reportCase) { c.report = jsReport(a, "100", b, "300,-", d, "600") }},
		{"a null time", js, reasonReportNoTime, func(c *reportCase) { c.report = jsReport(a, "100", b, "null", d, "600") }},
		{"a text time", js, reasonReportUnreadable, func(c *reportCase) { c.report = jsReport(a, "100", b, `"fast"`, d, "600") }},
		{"a missing pytest time", py, reasonReportNoTime, func(c *reportCase) {
			c.report = junitReport("tests/test_a.py", "0.1", "tests/test_b.py", "-", "tests/test_c.py", "0.6")
		}},
		{"a file without tests", js, reasonReportNoTime, func(c *reportCase) {
			c.report = strings.Replace(c.report, "]}", `]},{"name":"/clone/tests/x","status":"passed","assertionResults":[]}`, 1)
			c.inventory = suiteInventory(js, a, b, d, "tests/x")
		}},
		{"a file outside the suite without tests", js, reasonReportOutsideSuite, func(c *reportCase) {
			c.report = strings.Replace(c.report, "]}]}", `]},{"name":"/clone/tests/x","status":"passed","assertionResults":[]}]}`, 1)
		}},
		{"only zero times", js, reasonReportNoTime, func(c *reportCase) { c.report = jsReport(a, "0", b, "0", d, "0") }},
		{"another report", js, reasonReportHash, func(c *reportCase) { c.tamper = edit("report", jsReport(a, "1", b, "300", d, "600")) }},
		{"another suite list", js, reasonReportHash, func(c *reportCase) { c.tamper = edit("inventory.json", "{}") }},
		{"no suite list", js, reasonReportNoSuite, func(c *reportCase) { c.tamper = remove("inventory.json") }},
		{"a suite list of another commit", js, reasonReportNoSuite, func(c *reportCase) { c.inventory.Instances[0].Commit = pinnedCommit }},
		{"a lister that failed", js, reasonReportNoSuite, func(c *reportCase) {
			c.inventory.Failures = append(c.inventory.Failures, testinventory.Failure{Key: "vitest@web", Runner: js, Root: "web", Config: "web/config", Lister: testinventory.Lister{Name: "fixture", Version: "1", Kind: "static"}, Error: "no node_modules"})
		}},
		{"another runner's suite list", js, reasonReportNoSuite, func(c *reportCase) { c.inventory = suiteInventory(testid.Jest, a) }},
		{"a record of another run", js, reasonReportUnbound, func(c *reportCase) {
			c.tamper = func(t *testing.T, dir string) {
				data, err := os.ReadFile(filepath.Join(dir, "run.json"))
				if err != nil {
					t.Fatal(err)
				}
				var run reportRun
				if err := json.Unmarshal(data, &run); err != nil {
					t.Fatal(err)
				}
				run.ManifestSHA256 = digest(nil)
				writeFile(t, filepath.Join(dir, "run.json"), []byte(encoded(t, run)))
			}
		}},
		{"a record of another runner", js, reasonReportUnbound, func(c *reportCase) { c.run.Runner = testid.Jest }},
		{"another path than the bar's", js, reasonReportUnbound, func(c *reportCase) { c.run.Report.Path = "out/other" }},
		{"a relative root", js, reasonReportUnbound, func(c *reportCase) { c.run.Root = "clone" }},
		{"not a report", js, reasonReportUnreadable, func(c *reportCase) { c.report = "passed" }},
		{"a member given twice", js, reasonReportUnreadable, func(c *reportCase) {
			c.report = strings.Replace(c.report, `{"success"`, `{"testResults":[],"success"`, 1)
		}},
		{"a run that broke", js, reasonReportUnreadable, func(c *reportCase) { c.report = strings.Replace(c.report, "true", "false", 1) }},
		{"pytest-json-report", py, reasonReportUnreadable, func(c *reportCase) { c.report = `{"exitcode":0,"tests":[]}` }},
		{"a testcase without a file", py, reasonReportUnreadable, func(c *reportCase) { c.report = strings.Replace(c.report, ` file="tests/test_b.py"`, "", 1) }},
		{"JSON nested too deep", js, reasonReportTooLarge, func(c *reportCase) {
			c.report = strings.Replace(c.report, "{", `{"x":`+strings.Repeat("[", maxReportDepth)+strings.Repeat("]", maxReportDepth)+",", 1)
		}},
		{"XML nested too deep", py, reasonReportTooLarge, func(c *reportCase) {
			c.report = strings.Repeat("<testsuite>", maxReportDepth+1) + strings.Repeat("</testsuite>", maxReportDepth+1)
		}},
		{"too many tests", py, reasonReportTooLarge, func(c *reportCase) {
			c.report = "<testsuite>" + strings.Repeat(`<testcase file="tests/test_a.py"/>`, maxReportTests+1) + "</testsuite>"
		}},
		{"too many bytes", js, reasonReportTooLarge, func(c *reportCase) { c.report += strings.Repeat(" ", maxReportBytes) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := caseFor(test.runner)
			c.fullTime = true
			test.change(c)
			report, pull := c.measure(t)
			if pull.CostReason != test.want || pull.Cost.Ratio != nil || pull.ReportSHA256 != "" {
				t.Fatalf("reason %q, want %q; %+v", pull.CostReason, test.want, pull.Cost)
			}
			if report.CostStatus != costNotMeasured || report.CostNotMeasured != 1 || report.CostRatioMedian != nil || report.Status == statusPass {
				t.Fatalf("%s: %+v", report.Status, report)
			}
			if problem := report.contradiction(); strings.Contains(problem, "cost") || strings.Contains(problem, "totals") {
				t.Fatalf("release refuses the report of measure: %s", problem)
			}
		})
	}
}

// A PR that is not narrowed counts as 100 percent and needs no report.
func TestNMSV1002FullPlanNeedsNoReport(t *testing.T) {
	c := caseFor(testid.Vitest)
	c.selected[0].tier = contract.TierFull
	c.run.State = reportAbsent
	if _, pull := c.measure(t); pull.Cost.Ratio == nil || *pull.Cost.Ratio != 1 || pull.CostReason != "" {
		t.Fatalf("%q %+v", pull.CostReason, pull.Cost)
	}
}

// TestNMSV1002OneMissingReportNeverPasses runs 100 PRs through measure's own
// judgement and then through release.
func TestNMSV1002OneMissingReportNeverPasses(t *testing.T) {
	for _, missing := range []bool{false, true} {
		list, d := fixtureList(100), newEvidenceDir(t)
		var entry barRunner
		for at, pull := range list.PullRequests {
			c := caseFor(testid.Vitest)
			if missing && at == 7 {
				c.run.State = reportAbsent
			}
			c.store(t, d, pull, sessiontest.ScopeNarrowed)
			entry = c.entry
		}
		entry.Repository, entry.PinSHA = list.Repository, list.PinSHA
		bar := loadedBar{barFile: frozenBar(), SHA256: fixtureBarHash, FreezeCommit: "freeze"}
		report := measureRunner(bar, entry, list, d.load(t), goodProof(), measuredCommit)
		if problem := report.contradiction(); problem != "" {
			t.Fatalf("missing %t: %s", missing, problem)
		}
		if !missing {
			wantStatus(t, report, statusPass)
			continue
		}
		wantStatus(t, report, statusFail, reasonCostMissing)
		report.Status, report.Reasons = statusPass, []string{}
		if report.contradiction() == "" {
			t.Fatal("release takes a PASS over a PR without a cost ratio")
		}
	}
}

func TestNMSV1007CostReasonIsOneOfMeasure(t *testing.T) {
	c := caseFor(testid.Vitest)
	c.run.State = reportAbsent
	_, pull := c.measure(t)
	if !pull.costAgrees() {
		t.Fatalf("release refuses %+v", pull)
	}
	if pull.CostReason = "made-up"; pull.costAgrees() {
		t.Fatal("release takes a cost reason measure does not write")
	}
}

// The reports of the installed versions named by the files, with the clone's
// path and the host name replaced.
func TestNMSV1002RealReportsAreRead(t *testing.T) {
	for _, test := range []struct {
		runner, file string
		suite        []string
		tests        []string
		selected     int64
		full         int64
	}{
		{testid.Vitest, "vitest-4.1.12.json", []string{"tests/a.test.ts", "tests/b.test.ts"}, nil, 57, 197},
		{testid.Pytest, "pytest-8.4.2.xml", []string{"tests/test_a.py", "tests/test_b.py"}, []string{
			"pytest:tests/test_a.py::test_one",
			"pytest:tests/test_a.py::TestB::test_two",
			"pytest:tests/test_b.py::test_no",
			"pytest:tests/test_b.py::test_slow",
		}, 56, 111},
	} {
		data, err := os.ReadFile(filepath.Join("testdata", test.file))
		if err != nil {
			t.Fatal(err)
		}
		c := caseFor(test.runner)
		c.report = string(data)
		if len(test.tests) != 0 {
			c.inventory = suiteInventoryTests(t, test.runner, test.tests...)
		} else {
			c.inventory = suiteInventory(test.runner, test.suite...)
		}
		c.selected = []fixtureUnit{{id: test.runner + ":" + test.suite[0]}}
		_, pull := c.measure(t)
		if pull.Cost.Ratio == nil || pull.Cost.SelectedMs != test.selected || pull.Cost.FullMs != test.full {
			t.Errorf("%s: %q %+v", test.file, pull.CostReason, pull.Cost)
		}
	}
}

func TestNMSV1005BaselineFormIsRequired(t *testing.T) {
	list := fixtureList(1)
	for name, change := range map[string]func(*barRunner){
		"no form":                           func(e *barRunner) { e.BaselineForm = "" },
		"an unknown form":                   func(e *barRunner) { e.BaselineForm = "estimate" },
		"command-report without a report":   func(e *barRunner) { e.Report = nil },
		"test-durations with a report":      func(e *barRunner) { e.BaselineForm = formTestDurations },
		"another format":                    func(e *barRunner) { e.Report = &reportPin{"out/report", "jest-json"} },
		"no format":                         func(e *barRunner) { e.Report = &reportPin{"out/report", ""} },
		"no path":                           func(e *barRunner) { e.Report = &reportPin{"", "vitest-json"} },
		"the repository itself":             func(e *barRunner) { e.Report = &reportPin{".", "vitest-json"} },
		"an absolute path":                  func(e *barRunner) { e.Report = &reportPin{"/out/report", "vitest-json"} },
		"a path that leaves the repository": func(e *barRunner) { e.Report = &reportPin{"../report", "vitest-json"} },
		"a path that is not clean":          func(e *barRunner) { e.Report = &reportPin{"out//report", "vitest-json"} },
		"a path of two lines":               func(e *barRunner) { e.Report = &reportPin{"out\nreport", "vitest-json"} },
	} {
		for _, status := range []string{statusProposed, statusFrozen} {
			bar := barFile{Profile: barProfile, Status: status, Thresholds: fixtureThresholds()}
			for _, runner := range testid.Runners {
				entry := barRunner{Runner: runner, Repository: list.Repository, PinSHA: list.PinSHA, PullRequests: &listPin{Path: "pulls.json", SHA256: fixtureBarHash}, BaselineForm: formTestDurations}
				if runner == testid.Vitest {
					entry.BaselineForm, entry.Report = formCommandReport, &reportPin{"out/report", "vitest-json"}
				}
				bar.Runners = append(bar.Runners, entry)
			}
			if err := bar.validate(); err != nil {
				t.Fatal(err)
			}
			for at := range bar.Runners {
				if bar.Runners[at].Runner == testid.Vitest {
					change(&bar.Runners[at])
				}
			}
			if err := bar.validate(); refusalCode(err) != "bar-file-invalid" {
				t.Errorf("%s in a %s bar: %v", name, status, err)
			}
		}
	}
	if (barRunner{Runner: testid.RSpec, BaselineForm: formCommandReport, Report: &reportPin{"out/report", "rspec-json"}}).baselineProblem() == "" {
		t.Error("a runner without a report format takes command-report")
	}
}

// suiteInventoryTests lists explicit canonical test IDs (test-level or
// file-level) beside a candidate file with none.
func suiteInventoryTests(t *testing.T, runner string, ids ...string) testinventory.Inventory {
	t.Helper()
	instance := testinventory.Instance{
		Key: testinventory.Key(runner, "."), Runner: runner, Root: ".", Config: "config", ConfigDigest: fixtureObject, Files: []testinventory.File{{Path: "aaa", Blob: fixtureObject}},
		Lister: testinventory.Lister{Name: "fixture", Version: "1", Kind: "static"}, Tests: []testinventory.Test{},
	}
	seenFiles := map[string]bool{}
	for _, raw := range ids {
		id, err := testid.Parse(raw)
		if err != nil {
			t.Fatalf("parse %q: %v", raw, err)
		}
		if !seenFiles[id.File] {
			seenFiles[id.File] = true
			instance.Files = append(instance.Files, testinventory.File{Path: id.File, Blob: fixtureObject})
		}
		entry := testinventory.Test{ID: id.String(), File: id.File}
		if id.IsFileLevel() {
			entry.Reason = testid.ReasonUnmapped
		}
		instance.Tests = append(instance.Tests, entry)
	}
	return testinventory.Inventory{Profile: testinventory.Profile, Instances: []testinventory.Instance{instance}, Failures: []testinventory.Failure{}}
}

type junitTest struct {
	class, name, file, time string
}

func junitCasesReport(tests ...junitTest) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><testsuites><testsuite name="pytest">`)
	for _, tc := range tests {
		attr := ""
		if tc.time != "-" {
			attr = fmt.Sprintf(` time=%q`, tc.time)
		}
		fmt.Fprintf(&b, `<testcase classname=%q name=%q file=%q%s/>`, tc.class, tc.name, tc.file, attr)
	}
	b.WriteString(`</testsuite></testsuites>`)
	return b.String()
}

func measureHundred(t *testing.T, build func(at int) *reportCase) runnerReport {
	t.Helper()
	list, d := fixtureList(100), newEvidenceDir(t)
	var entry barRunner
	for at, pull := range list.PullRequests {
		c := build(at)
		c.store(t, d, pull, sessiontest.ScopeNarrowed)
		entry = c.entry
	}
	entry.Repository, entry.PinSHA = list.Repository, list.PinSHA
	bar := loadedBar{barFile: frozenBar(), SHA256: fixtureBarHash, FreezeCommit: "freeze"}
	return measureRunner(bar, entry, list, d.load(t), goodProof(), measuredCommit)
}

// V1-5828: a pytest report that names every file but omits two of three listed
// tests of the selected file (as pytest -x can) must not measure or PASS; the
// same suite with the whole report gives the true ratio.
func TestNMSV1002PytestMissingListedTestNotMeasured(t *testing.T) {
	suiteIDs := []string{
		"pytest:tests/test_a.py::test_1",
		"pytest:tests/test_a.py::test_2",
		"pytest:tests/test_a.py::test_3",
		"pytest:tests/test_b.py::test_b",
		"pytest:tests/test_c.py::test_c",
	}
	partialReport := junitCasesReport(
		junitTest{"tests.test_a", "test_1", "tests/test_a.py", "0.006"},
		junitTest{"tests.test_b", "test_b", "tests/test_b.py", "0.150"},
		junitTest{"tests.test_c", "test_c", "tests/test_c.py", "0.150"},
	)
	wholeReport := junitCasesReport(
		junitTest{"tests.test_a", "test_1", "tests/test_a.py", "0.006"},
		junitTest{"tests.test_a", "test_2", "tests/test_a.py", "0.300"},
		junitTest{"tests.test_a", "test_3", "tests/test_a.py", "0.338"},
		junitTest{"tests.test_b", "test_b", "tests/test_b.py", "0.150"},
		junitTest{"tests.test_c", "test_c", "tests/test_c.py", "0.150"},
	)
	partial := measureHundred(t, func(int) *reportCase {
		c := caseFor(testid.Pytest)
		c.inventory = suiteInventoryTests(t, testid.Pytest, suiteIDs...)
		c.report = partialReport
		return c
	})
	if problem := partial.contradiction(); problem != "" {
		t.Fatalf("partial contradiction: %s", problem)
	}
	wantStatus(t, partial, statusFail, reasonCostMissing)
	if partial.CostStatus != costNotMeasured || partial.CostRatioMedian != nil || partial.CostNotMeasured != 100 {
		t.Fatalf("partial cost: %+v", partial)
	}
	for _, pull := range partial.PullRequests {
		if pull.Cost.Ratio != nil || pull.CostReason != reasonReportMissingTest || pull.ReportSHA256 != "" {
			t.Fatalf("PR %d: reason %q, cost %+v", pull.Number, pull.CostReason, pull.Cost)
		}
	}

	whole := measureHundred(t, func(int) *reportCase {
		c := caseFor(testid.Pytest)
		c.inventory = suiteInventoryTests(t, testid.Pytest, suiteIDs...)
		c.report = wholeReport
		return c
	})
	if problem := whole.contradiction(); problem != "" {
		t.Fatalf("whole contradiction: %s", problem)
	}
	wantStatus(t, whole, statusFail, reasonCostHigh)
	wantRatio := float64(644) / float64(944)
	if whole.CostStatus != costMeasured || whole.CostRatioMedian == nil || *whole.CostRatioMedian != wantRatio {
		t.Fatalf("whole median %v, want %v", whole.CostRatioMedian, wantRatio)
	}
	if pull := whole.PullRequests[0]; pull.CostReason != "" || pull.Cost.SelectedMs != 644 || pull.Cost.FullMs != 944 {
		t.Fatalf("whole PR 1: %q %+v", pull.CostReason, pull.Cost)
	}

	// File-level-only inventory entry for a file keeps the file check.
	fileLevel := caseFor(testid.Pytest)
	fileLevel.inventory = suiteInventoryTests(t, testid.Pytest,
		"pytest:tests/test_a.py",
		"pytest:tests/test_b.py::test_b",
		"pytest:tests/test_c.py::test_c",
	)
	fileLevel.report = partialReport
	if _, pull := fileLevel.measure(t); pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 6 || pull.Cost.FullMs != 306 {
		t.Fatalf("file-level pytest entry: %q %+v", pull.CostReason, pull.Cost)
	}
}

// V1-5828: pytest parametrised and class-method IDs match between inventory and
// JUnit report; dropping any listed parametrised or class-method test leaves the
// PR unmeasured, while Jest and Vitest keep the file check.
func TestNMSV1002PytestParametrisedAndClassMethodIDs(t *testing.T) {
	nodeIDs := []string{
		"tests/test_a.py::test_x[a-b]",
		"tests/test_a.py::test_x[c::d]",
		"tests/test_a.py::TestC::test_m",
		"tests/test_a.py::TestC::test_p[1-2]",
		"tests/test_b.py::test_other",
	}
	listed := make([]string, 0, len(nodeIDs))
	for _, node := range nodeIDs {
		id, err := testid.PytestNodeID(".", node)
		if err != nil {
			t.Fatalf("PytestNodeID(%q): %v", node, err)
		}
		listed = append(listed, id.String())
	}
	allCases := []junitTest{
		{"tests.test_a", "test_x[a-b]", "tests/test_a.py", "0.02"},
		{"tests.test_a", "test_x[c::d]", "tests/test_a.py", "0.03"},
		{"tests.test_a.TestC", "test_m", "tests/test_a.py", "0.04"},
		{"tests.test_a.TestC", "test_p[1-2]", "tests/test_a.py", "0.01"},
		{"tests.test_b", "test_other", "tests/test_b.py", "0.40"},
	}

	whole := caseFor(testid.Pytest)
	whole.inventory = suiteInventoryTests(t, testid.Pytest, listed...)
	whole.report = junitCasesReport(allCases...)
	if _, pull := whole.measure(t); pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 100 || pull.Cost.FullMs != 500 || *pull.Cost.Ratio != 0.2 {
		t.Fatalf("whole parametrised/class report: %q %+v", pull.CostReason, pull.Cost)
	}

	for _, drop := range []struct {
		name string
		idx  int
	}{
		{"missing parametrised test", 0},
		{"missing class method", 2},
	} {
		t.Run(drop.name, func(t *testing.T) {
			subset := append(append([]junitTest{}, allCases[:drop.idx]...), allCases[drop.idx+1:]...)
			c := caseFor(testid.Pytest)
			c.inventory = suiteInventoryTests(t, testid.Pytest, listed...)
			c.report = junitCasesReport(subset...)
			if _, pull := c.measure(t); pull.CostReason != reasonReportMissingTest || pull.Cost.Ratio != nil {
				t.Fatalf("%s: %q %+v", drop.name, pull.CostReason, pull.Cost)
			}
		})
	}

	// Jest and Vitest keep the file check even when a listed test is absent.
	for _, runner := range []string{testid.Vitest, testid.Jest} {
		c := caseFor(runner)
		file := c.inventory.Instances[0].Tests[0].File
		c.inventory.Instances[0].Tests = append(c.inventory.Instances[0].Tests, testinventory.Test{ID: runner + ":" + file + "::missing", File: file})
		if _, pull := c.measure(t); pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 100 || pull.Cost.FullMs != 1000 {
			t.Fatalf("%s file check: %q %+v", runner, pull.CostReason, pull.Cost)
		}
	}
}

// V1-5829: 1000 Vitest tests of 0.45 ms sum to 450 ms before rounding, giving
// ratio 450/550 (~0.818) and FAIL over 100 PRs rather than 0 PASS.
func TestNMSV1002VitestSubMillisecondSumOverHundredPRs(t *testing.T) {
	a, b, d := "tests/test_a.test.ts", "tests/test_b.test.ts", "tests/test_c.test.ts"
	timesA := strings.Repeat("0.45,", 999) + "0.45"
	vitestReport := jsReport(a, timesA, b, "50", d, "50")

	report := measureHundred(t, func(int) *reportCase {
		c := caseFor(testid.Vitest)
		c.report = vitestReport
		return c
	})
	if problem := report.contradiction(); problem != "" {
		t.Fatalf("contradiction: %s", problem)
	}
	wantStatus(t, report, statusFail, reasonCostHigh)
	wantRatio := float64(450) / float64(550)
	if report.CostStatus != costMeasured || report.CostRatioMedian == nil || math.Abs(*report.CostRatioMedian-0.818) >= 0.001 || *report.CostRatioMedian != wantRatio {
		t.Fatalf("median %v, want %v (~0.818)", report.CostRatioMedian, wantRatio)
	}
	if pull := report.PullRequests[0]; pull.CostReason != "" || pull.Cost.SelectedMs != 450 || pull.Cost.FullMs != 550 {
		t.Fatalf("PR 1: %q %+v", pull.CostReason, pull.Cost)
	}
}

// V1-5829: summing unrounded durations avoids inflating 0.5 ms tests to 1 ms
// each, both within a file and across files, across Vitest, Jest and pytest.
func TestNMSV1002HalfMillisecondSumNotInflated(t *testing.T) {
	for _, runner := range []string{testid.Vitest, testid.Jest, testid.Pytest} {
		t.Run(runner, func(t *testing.T) {
			c := caseFor(runner)
			ext := map[string]string{testid.Vitest: ".test.ts", testid.Jest: ".test.js", testid.Pytest: ".py"}[runner]
			a, b, d := "tests/test_a"+ext, "tests/test_b"+ext, "tests/test_c"+ext
			if runner == testid.Pytest {
				timesA := strings.Repeat("0.0005,", 99) + "0.0005"
				c.report = junitReport(a, timesA, b, "0.075", d, "0.075")
			} else {
				timesA := strings.Repeat("0.5,", 99) + "0.5"
				c.report = jsReport(a, timesA, b, "75", d, "75")
			}
			_, pull := c.measure(t)
			if pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 50 || pull.Cost.FullMs != 200 || *pull.Cost.Ratio != 0.25 {
				t.Fatalf("%s: %q %+v", runner, pull.CostReason, pull.Cost)
			}
		})
	}

	// Across files: two 0.5 ms files plus one 99 ms file sum to 100 ms full,
	// not 101 ms as per-file rounding would give.
	c := caseFor(testid.Vitest)
	c.report = jsReport("tests/test_a.test.ts", "0.5", "tests/test_b.test.ts", "0.5", "tests/test_c.test.ts", "99")
	_, pull := c.measure(t)
	if pull.CostReason != "" || pull.Cost.Ratio == nil || pull.Cost.SelectedMs != 1 || pull.Cost.FullMs != 100 || *pull.Cost.Ratio != 0.01 {
		t.Fatalf("cross-file half-ms: %q %+v", pull.CostReason, pull.Cost)
	}
}
