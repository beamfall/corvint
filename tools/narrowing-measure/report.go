// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testinventory"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
)

// The baseline forms of NMS-V1-002.
const (
	formTestDurations = "test-durations"
	formCommandReport = "command-report"
)

// reportFormats is the one report format read for each runner that has one.
var reportFormats = map[string]string{testid.Vitest: "vitest-json", testid.Jest: "jest-json", testid.Pytest: "pytest-junit"}

// reportPin is the report the runner's full command writes: a path inside the
// repository and its format.
type reportPin struct {
	Path   string `json:"path"`
	Format string `json:"format"`
}

const (
	reportRunProfile = "narrowing-command-report/0"

	reportRecorded    = "recorded"
	reportAbsent      = "missing"
	reportPreexisting = "preexisting"

	maxReportBytes = 64 << 20
	maxReportDepth = 256
	maxReportTests = 200_000
	maxReportFiles = 20_000
)

// Reasons that a command report gives no cost ratio (NMS-V1-002).
const (
	reasonReportMissing      = "report-missing"
	reasonReportPreexisting  = "report-existed-before-run"
	reasonReportOutsideSuite = "report-file-outside-suite"
	reasonReportSelected     = "report-lacks-selected-file"
	reasonReportIncomplete   = "report-lacks-suite-file"
	reasonReportMissingTest  = "report-lacks-suite-test"
	reasonReportNoSuite      = "suite-list-not-usable"
	reasonReportUnbound      = "report-not-of-this-run"
	reasonReportHash         = "report-hash-mismatch"
	reasonReportTooLarge     = "report-over-limit"
	reasonReportUnreadable   = "report-unreadable"
	reasonReportPath         = "report-path-outside-repository"
	reasonReportRepeated     = "report-file-repeated"
	reasonReportNoTime       = "report-time-missing"
	reasonReportBadTime      = "report-time-invalid"
)

var costReasons = []string{
	reasonReportMissing, reasonReportPreexisting, reasonReportOutsideSuite, reasonReportSelected, reasonReportIncomplete,
	reasonReportMissingTest, reasonReportNoSuite, reasonReportUnbound, reasonReportHash, reasonReportTooLarge,
	reasonReportUnreadable, reasonReportPath, reasonReportRepeated, reasonReportNoTime, reasonReportBadTime,
}

// reportRun is the record replay.sh keeps beside a full run's manifest: what
// the declared command reported and the suite Corvint listed at that commit.
type reportRun struct {
	Profile string    `json:"profile"`
	Runner  string    `json:"runner"`
	Report  reportPin `json:"report"`
	HeadSHA string    `json:"headSha"`
	// Root is the absolute path of the clone the command ran in.
	Root string `json:"root"`
	// ManifestSHA256 is the hash of the manifest file's bytes.
	ManifestSHA256 string `json:"manifestSha256"`
	// State is recorded, missing or preexisting.
	State           string `json:"state"`
	ReportSHA256    string `json:"reportSha256"`
	InventorySHA256 string `json:"inventorySha256"`
}

// suiteTimes is one command report that may be charged: an unrounded time in
// milliseconds for every file of the runner's suite and for nothing else.
type suiteTimes struct {
	sha256 string
	files  map[string]float64
}

// suiteListing is the runner's test files from inventory.json, the test-level
// IDs it lists, and the instances' shared root.
type suiteListing struct {
	files map[string]bool
	tests map[string]bool
	root  string
}

// chargeReport charges the selected files, each once and whole, from the full
// run's one report. Without a usable report the ratio stays null with a reason.
func (p *pullResult) chargeReport(entry barRunner, pull pullRequest, full recordedRun, units []runnerUnit) {
	chosen := []string{}
	for _, unit := range units {
		name := unit.id
		if id, err := testid.Parse(unit.id); err == nil {
			name = id.File
		}
		if !slices.Contains(chosen, name) {
			chosen = append(chosen, name)
		}
	}
	p.SelectedUnits, p.unitsOutsideSuite = len(chosen), 0
	times, reason := readSuiteTimes(entry, pull, full, chosen)
	if reason != "" {
		// The declared command is one unit, not a count of files.
		p.CostReason, p.SuiteUnits = reason, 0
		p.Cost = testduration.Cost(make([]*int64, len(chosen)), nil)
		return
	}
	var selectedSum, fullSum float64
	for _, file := range chosen {
		selectedSum += times.files[file]
	}
	allFiles := make([]string, 0, len(times.files))
	for file := range times.files {
		allFiles = append(allFiles, file)
	}
	slices.Sort(allFiles)
	for _, file := range allFiles {
		fullSum += times.files[file]
	}
	selectedMs, okSelected := roundMillis(selectedSum)
	fullMs, okFull := roundMillis(fullSum)
	if !okSelected || !okFull {
		p.CostReason, p.SuiteUnits = reasonReportBadTime, 0
		p.Cost = testduration.Cost(make([]*int64, len(chosen)), nil)
		return
	}
	p.SuiteUnits, p.Cost = len(times.files), testduration.Cost([]*int64{&selectedMs}, []*int64{&fullMs})
	if p.Cost.Ratio == nil {
		// Every time is 0 ms, so there is no share of it.
		p.CostReason = reasonReportNoTime
		return
	}
	p.ReportSHA256 = times.sha256
}

// readSuiteTimes checks the report against its run, the bar and the suite.
func readSuiteTimes(entry barRunner, pull pullRequest, full recordedRun, chosen []string) (suiteTimes, string) {
	run, reason := readReportRun(entry, pull, full)
	if reason != "" {
		return suiteTimes{}, reason
	}
	report, reason := readHashed(filepath.Join(full.reportDir, "report"), run.ReportSHA256, maxReportBytes, reasonReportMissing)
	if reason != "" {
		return suiteTimes{}, reason
	}
	suite, reason := readSuite(filepath.Join(full.reportDir, "inventory.json"), run)
	if reason != "" {
		return suiteTimes{}, reason
	}
	named, reason := scanReport(run.Report.Format, run.Root, suite.root, report)
	if reason != "" {
		return suiteTimes{}, reason
	}
	for _, file := range chosen {
		if !named[file] {
			return suiteTimes{}, reasonReportSelected
		}
	}
	for file := range named {
		if !suite.files[file] {
			return suiteTimes{}, reasonReportOutsideSuite
		}
	}
	for file := range suite.files {
		if !named[file] {
			return suiteTimes{}, reasonReportIncomplete
		}
	}
	files, reason := sumReport(entry.Runner, run.Root, suite, report)
	return suiteTimes{run.ReportSHA256, files}, reason
}

// readReportRun reads the record and binds it to the run, its head and the bar.
func readReportRun(entry barRunner, pull pullRequest, full recordedRun) (run reportRun, reason string) {
	if entry.Report == nil {
		return run, reasonReportUnbound
	}
	data, err := readBounded(filepath.Join(full.reportDir, "run.json"), maxInputBytes)
	if errors.Is(err, os.ErrNotExist) {
		return run, reasonReportMissing
	}
	if err != nil || decodeStrict(data, &run) != nil {
		return run, reasonReportUnreadable
	}
	manifest, err := readBounded(strings.TrimSuffix(full.reportDir, ".report")+".json", maxReportBytes)
	if err != nil || run.Profile != reportRunProfile || run.ManifestSHA256 != digest(manifest) || run.HeadSHA != pull.HeadSHA ||
		run.HeadSHA != full.manifest.Source.Head || run.Runner != entry.Runner || run.Report != *entry.Report ||
		!filepath.IsAbs(run.Root) || filepath.Clean(run.Root) != run.Root {
		return run, reasonReportUnbound
	}
	switch run.State {
	case reportRecorded:
		return run, ""
	case reportAbsent:
		return run, reasonReportMissing
	case reportPreexisting:
		return run, reasonReportPreexisting
	}
	return run, reasonReportUnreadable
}

var errOverLimit = errors.New("over the size limit")

// readBounded reads one regular file, not a link, of at most limit bytes.
func readBounded(name string, limit int64) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	file, err := os.Open(name) //nolint:gosec // G304: evidence under a directory the operator names, regular and bounded
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errOverLimit
	}
	return data, err
}

func readHashed(name, want string, limit int64, absent string) ([]byte, string) {
	data, err := readBounded(name, limit)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, absent
	case errors.Is(err, errOverLimit):
		return nil, reasonReportTooLarge
	case err != nil:
		return nil, reasonReportUnreadable
	case digest(data) != want:
		return nil, reasonReportHash
	}
	return data, ""
}

// readSuite lists the runner's test files and test-level IDs from the
// inventory Corvint wrote at the run's commit. A lister that failed for the
// runner leaves the suite unknown.
func readSuite(name string, run reportRun) (suiteListing, string) {
	if run.InventorySHA256 == "" {
		return suiteListing{}, reasonReportNoSuite
	}
	data, reason := readHashed(name, run.InventorySHA256, testinventory.MaxBytes, reasonReportNoSuite)
	if reason != "" {
		return suiteListing{}, reason
	}
	inventory, err := testinventory.Decode(data)
	if err != nil {
		return suiteListing{}, reasonReportNoSuite
	}
	if slices.ContainsFunc(inventory.Failures, func(f testinventory.Failure) bool { return f.Runner == run.Runner }) {
		return suiteListing{}, reasonReportNoSuite
	}
	files, tests, roots := map[string]bool{}, map[string]bool{}, []string{}
	for _, instance := range inventory.Instances {
		if instance.Runner != run.Runner {
			continue
		}
		if instance.Commit != run.HeadSHA {
			return suiteListing{}, reasonReportNoSuite
		}
		if !slices.Contains(roots, instance.Root) {
			roots = append(roots, instance.Root)
		}
		for _, test := range instance.Tests {
			files[test.File] = true
			if id, err := testid.Parse(test.ID); err == nil && !id.IsFileLevel() {
				tests[test.ID] = true
			}
		}
	}
	if len(files) == 0 {
		return suiteListing{}, reasonReportNoSuite
	}
	root := "."
	if len(roots) == 1 {
		root = roots[0]
	}
	return suiteListing{files: files, tests: tests, root: root}, ""
}

// scanReport bounds the report before a parser holds it whole, and returns the
// repository-relative test files it names. A Vitest or Jest file named twice
// would count twice.
func scanReport(format, clone, root string, data []byte) (map[string]bool, string) {
	if format == reportFormats[testid.Pytest] {
		return scanJUnit(root, data)
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(data)) // refuses a repeated member
	for {
		_, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, reasonReportUnreadable
		}
		if decoder.StackDepth() > maxReportDepth {
			return nil, reasonReportTooLarge
		}
	}
	var report struct {
		Files []struct {
			Name  string           `json:"name"`
			Tests []jsontext.Value `json:"assertionResults"`
		} `json:"testResults"`
	}
	if json.Unmarshal(data, &report) != nil {
		return nil, reasonReportUnreadable
	}
	named, tests := map[string]bool{}, 0
	for _, file := range report.Files {
		name := strings.TrimPrefix(file.Name, clone+"/")
		if !testid.CleanFile(name) || name == "." {
			return nil, reasonReportPath
		}
		if named[name] {
			return nil, reasonReportRepeated
		}
		named[name] = true
		tests += len(file.Tests)
	}
	if len(named) > maxReportFiles || tests > maxReportTests {
		return nil, reasonReportTooLarge
	}
	return named, ""
}

func scanJUnit(root string, data []byte) (map[string]bool, string) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	named, depth, tests, roots := map[string]bool{}, 0, 0, 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, reasonReportUnreadable
		}
		if _, ok := token.(xml.EndElement); ok {
			depth--
		}
		element, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if depth == 0 {
			roots++
		}
		if depth++; depth > maxReportDepth {
			return nil, reasonReportTooLarge
		}
		if element.Name.Local != "testcase" {
			continue
		}
		if tests++; tests > maxReportTests {
			return nil, reasonReportTooLarge
		}
		at := slices.IndexFunc(element.Attr, func(a xml.Attr) bool { return a.Name.Local == "file" })
		if at < 0 || element.Attr[at].Value == "" {
			return nil, reasonReportUnreadable
		}
		file := strings.TrimPrefix(element.Attr[at].Value, "./")
		if !testid.CleanFile(file) {
			return nil, reasonReportPath
		}
		named[inRoot(root, file)] = true
	}
	if roots != 1 {
		return nil, reasonReportUnreadable
	}
	if len(named) > maxReportFiles {
		return nil, reasonReportTooLarge
	}
	return named, ""
}

func inRoot(root, file string) string { return filepath.ToSlash(filepath.Join(root, file)) }

// sumReport adds up the unrounded times of each file's tests. One test without
// a usable time leaves its file, and so the report, without one. For pytest,
// every test-level ID the suite listing holds must appear in the report.
func sumReport(runner, clone string, suite suiteListing, data []byte) (map[string]float64, string) {
	parser, ok := contract.For(runner)
	if !ok {
		return nil, reasonReportUnreadable
	}
	files := make([]string, 0, len(suite.files))
	for file := range suite.files {
		files = append(files, file)
	}
	slices.Sort(files)
	results, err := parser.Parse(contract.ParseRequest{Instance: contract.Instance{Root: suite.root}, Report: data, Root: clone, Files: files, ExactDurations: true})
	if err != nil {
		return nil, reasonReportUnreadable
	}
	times, seen := map[string]float64{}, map[string]bool{}
	for _, result := range results {
		id, err := testid.Parse(result.ID)
		switch {
		case err != nil || !suite.files[id.File]:
			return nil, reasonReportOutsideSuite
		case runner == testid.Pytest && seen[result.ID]:
			return nil, reasonReportRepeated
		case result.DurationInvalid:
			return nil, reasonReportBadTime
		case result.DurationMissing:
			return nil, reasonReportNoTime
		}
		seen[result.ID] = true
		next := times[id.File] + result.DurationExactMillis
		if math.IsNaN(next) || math.IsInf(next, 0) || next < 0 {
			return nil, reasonReportBadTime
		}
		times[id.File] = next
	}
	if runner == testid.Pytest {
		for id := range suite.tests {
			if !seen[id] {
				return nil, reasonReportMissingTest
			}
		}
	}
	if len(times) != len(suite.files) {
		return nil, reasonReportNoTime
	}
	return times, ""
}

func roundMillis(total float64) (int64, bool) {
	if math.IsNaN(total) || math.IsInf(total, 0) || total < 0 {
		return 0, false
	}
	rounded := math.Round(total)
	if math.IsInf(rounded, 0) || rounded >= math.Exp2(63) {
		return 0, false
	}
	return int64(rounded), true
}
