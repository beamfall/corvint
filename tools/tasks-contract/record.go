// SPDX-License-Identifier: Apache-2.0
package main

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const (
	recordProfile = "taskman-conformance/1"
	// minimumProcesses is the least number of concurrent agents (TIN-V1-002, and requirement 6 of
	// change tasks-conformance).
	minimumProcesses = 8

	passed = "PASSED"
	failed = "FAILED"
	notRun = "NOT_RUN"
)

// recordChecks are the checks a record holds, one each (requirements 4 to 8 of change
// tasks-conformance).
var recordChecks = []string{"release-commit", "trace", "command-output", "concurrency", "recovery", "receipt-audit", "read-times"}

// recoveryPoints are the writes the recovery run interrupts (requirement 7 of change
// tasks-conformance), each with every file it publishes, in order: the run kills the write before
// each one. The list equals the producer's own. It is fixed here, so that a record cannot choose what
// it is measured against.
var recoveryPoints = map[string][]string{
	"ticket create": {"RECEIPT", "POST", "POST", "POST", "HEAD", cacheRead, cacheBase, cacheWriter},
	"claim":         {cacheRead, cacheBase, cacheWriter, "RECEIPT", "POST", "POST", "POST", "HEAD"},
	"gate run":      {cacheRead, cacheBase, cacheWriter, "POST", "POST", "RECEIPT", "POST", "POST", "HEAD"},
	"complete":      {cacheRead, cacheBase, cacheWriter, "POST", "RECEIPT", "POST", "POST", "POST", "POST", "HEAD"},
}

// The caches of a store, which a later write rebuilds.
const (
	cacheRead   = "DERIVED .checkpoint.json"
	cacheBase   = "DERIVED .writer-checkpoint.base"
	cacheWriter = "DERIVED .writer-checkpoint"
)

// conformanceRecord is the taskman-conformance/1 record that the corvint-tasks development command
// tasks-conformance writes (requirement 8 of the change of that name). A member this check does not know is refused, so a record of
// another shape never passes.
type conformanceRecord struct {
	Profile     string `json:"profile"`
	Fixture     *bool  `json:"fixture"`
	Description string `json:"description"`
	GeneratedAt string `json:"generatedAt"`
	Tasks       struct {
		// Version is null unless the commit carries that version's tag.
		Version *string `json:"version"`
		Commit  string  `json:"commit"`
		Tree    string  `json:"tree"`
	} `json:"tasks"`
	// Binary is null when the tested binary was not identified.
	Binary *struct {
		SHA256    string `json:"sha256"`
		Version   string `json:"version"`
		GoVersion string `json:"goVersion"`
		OS        string `json:"os"`
		Arch      string `json:"arch"`
	} `json:"binary"`
	Outcome string `json:"outcome"`
	Checks  []struct {
		Check       string   `json:"check"`
		Requirement string   `json:"requirement"`
		Status      string   `json:"status"`
		Reasons     []string `json:"reasons"`
	} `json:"checks"`
	Trace []struct {
		Requirement string       `json:"requirement"`
		Status      string       `json:"status"`
		Tests       []testResult `json:"tests"`
	} `json:"trace"`
	Commands []struct {
		Command string `json:"command"`
		Output  string `json:"output"`
		// NotRun names the listed flags no successful run of the command gave.
		NotRun  *[]string `json:"argumentsNotRun"`
		Package string    `json:"package"`
		Name    string    `json:"name"`
		Status  string    `json:"status"`
	} `json:"commands"`
	Concurrency *struct {
		Processes    int            `json:"processes"`
		Rounds       int            `json:"rounds"`
		Admitted     int            `json:"admitted"`
		Refused      map[string]int `json:"refused"`
		Receipts     uint64         `json:"receipts"`
		DoubleClaims *[]string      `json:"doubleClaims"`
	} `json:"concurrency"`
	Recovery *struct {
		Signal       string               `json:"signal"`
		Writer       string               `json:"writer"`
		KilledBefore map[string][]string  `json:"killedBefore"`
		RedoPending  *map[string][]string `json:"redoPendingUntilNextWrite"`
	} `json:"recovery"`
	// NotInterrupted names the listed writes the recovery run did not interrupt.
	NotInterrupted *[]string `json:"writesNotInterrupted"`
	Audit          *struct {
		HeadSeq               string    `json:"headSeq"`
		StructuralConsistency string    `json:"structuralConsistency"`
		ProjectionAgreement   string    `json:"projectionAgreement"`
		Codes                 *[]string `json:"codes"`
	} `json:"receiptAudit"`
	ReadTimes struct {
		// Budget is null until the qualification candidate sets one.
		Budget   *int64 `json:"budgetMicros"`
		Commands []struct {
			Command      string `json:"command"`
			Runs         int    `json:"runs"`
			MedianMicros int64  `json:"medianMicros"`
			MaxMicros    int64  `json:"maxMicros"`
		} `json:"commands"`
	} `json:"readTimes"`
	Contract []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"contract"`
	// Separate names evidence other records carry, such as the trial (requirement 9 of change
	// tasks-conformance).
	Separate []struct {
		Requirement string `json:"requirement"`
		Status      string `json:"status"`
		Reason      string `json:"reason"`
	} `json:"separateEvidence"`
}

type testResult struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	Status  string `json:"status"`
}

func readRecord(name string) (conformanceRecord, *refusal) {
	var r conformanceRecord
	raw, err := readInput(name)
	if errors.Is(err, fs.ErrNotExist) {
		return r, &refusal{reasonRecordMissing, "no corvint-tasks conformance record at " + name}
	}
	if err != nil {
		return r, &refusal{reasonRecordInvalid, err.Error()}
	}
	if err := json.Unmarshal(raw, &r, json.RejectUnknownMembers(true)); err != nil {
		return r, &refusal{reasonRecordInvalid, err.Error()}
	}
	if r.Profile != recordProfile {
		return r, &refusal{reasonRecordInvalid, fmt.Sprintf("profile is %q, want %s", r.Profile, recordProfile)}
	}
	return r, nil
}

// recordCheck collects the refusals of one record.
type recordCheck struct{ refusals []refusal }

func (c *recordCheck) refuse(code, format string, args ...any) {
	c.refusals = append(c.refusals, refusal{code, fmt.Sprintf(format, args...)})
}

// status refuses anything but PASSED. A check that did not run is never read as passed.
func (c *recordCheck) status(check, got string) {
	switch got {
	case passed:
	case failed:
		c.refuse(reasonCheckFailed, "%s failed", check)
	case notRun, "":
		c.refuse(reasonRecordPartial, "%s did not run", check)
	default:
		c.refuse(reasonRecordInvalid, "%s has the unknown status %q", check, got)
	}
}

// empty refuses a list of findings that is absent or not empty.
func (c *recordCheck) empty(what string, findings *[]string) {
	if findings == nil {
		c.refuse(reasonRecordPartial, "%s are not reported", what)
	} else if len(*findings) > 0 {
		c.refuse(reasonCheckFailed, "%s: %s", what, strings.Join(*findings, "; "))
	}
}

// each refuses a wanted name that is absent, and one that is unknown or repeated.
func (c *recordCheck) each(what string, want, got []string) {
	seen := map[string]bool{}
	for _, name := range got {
		if !slices.Contains(want, name) || seen[name] {
			c.refuse(reasonRecordInvalid, "%s %q is unknown or repeated", what, name)
		}
		seen[name] = true
	}
	for _, name := range want {
		if !seen[name] {
			c.refuse(reasonRecordPartial, "%s %q is missing", what, name)
		}
	}
}

// checkRecord applies TIN-V1-001 and 002 to a well-formed record. It reads the measured values as well
// as the record's own verdicts. tag is empty when the paired tag is unknown, which is refused on its own.
func checkRecord(r conformanceRecord, contract contract, tag tasksTag) []refusal {
	var c recordCheck
	if r.Fixture == nil {
		c.refuse(reasonRecordInvalid, "the record does not say whether it is a fixture")
	} else if *r.Fixture {
		c.refuse(reasonRecordFixture, "the record says it is a fixture")
	}
	c.source(r, tag)
	c.binary(r)
	c.status("the record's outcome", r.Outcome)
	var names []string
	for _, x := range r.Checks {
		names = append(names, x.Check)
		c.status(strings.Join(append([]string{"check " + x.Check}, x.Reasons...), "; "), x.Status)
	}
	c.each("check", recordChecks, names)
	c.trace(r)
	c.commands(r, contract.commands)
	c.runs(r)
	c.files(r, contract.pin)
	return c.refusals
}

// source checks that the record was made from the paired tag's commit.
func (c *recordCheck) source(r conformanceRecord, tag tasksTag) {
	if r.Tasks.Tree != "CLEAN" {
		c.refuse(reasonRecordPartial, "the tested worktree is %q, not CLEAN", r.Tasks.Tree)
	}
	if r.Tasks.Version == nil {
		c.refuse(reasonRecordPartial, "the record names no version, so it was not made at a tag")
		return
	}
	text := *r.Tasks.Version
	if v, ok := parseVersion(text); !ok || v.minor != 0 {
		c.refuse(reasonVersionPair, "the record is for corvint-tasks %q, want %s", text, compatibleTasks)
	} else if tag.name != "" && (text != tag.version || r.Tasks.Commit != tag.commit) {
		c.refuse(reasonRecordStale, "the record is for corvint-tasks %s at %q, but the paired tag is %s at %s", text, r.Tasks.Commit, tag.name, tag.commit)
	}
}

// binary checks that the record identifies the binary it tested, built as the version it names.
func (c *recordCheck) binary(r conformanceRecord) {
	b := r.Binary
	if b == nil {
		c.refuse(reasonRecordPartial, "the record does not identify the tested binary")
		return
	}
	if !fullDigest.MatchString(b.SHA256) || b.GoVersion == "" || b.OS == "" || b.Arch == "" {
		c.refuse(reasonRecordInvalid, "the tested binary needs a SHA-256, a Go version, an OS and an architecture")
	} else if strings.Trim(b.SHA256, "0") == "" {
		c.refuse(reasonRecordFixture, "the tested binary's SHA-256 is the all-zero value of the fixture")
	}
	line, _, _ := strings.Cut(b.Version, "+build.")
	if r.Tasks.Version != nil && strings.TrimSuffix(line, ".dev") != *r.Tasks.Version {
		c.refuse(reasonRecordStale, "the tested binary is version %q, but the record is for corvint-tasks %s", b.Version, *r.Tasks.Version)
	}
}

// trace checks that PROD-TASK-001 to 009 are each traced to passing tests.
func (c *recordCheck) trace(r conformanceRecord) {
	var want, got []string
	for n := 1; n <= 9; n++ {
		want = append(want, fmt.Sprintf("PROD-TASK-%03d", n))
	}
	for _, q := range r.Trace {
		got = append(got, q.Requirement)
		c.status(q.Requirement, q.Status)
		if len(q.Tests) == 0 {
			c.refuse(reasonRecordPartial, "%s names no test", q.Requirement)
		}
		for _, t := range q.Tests {
			c.test(q.Requirement, t)
		}
	}
	c.each("requirement", want, got)
}

func (c *recordCheck) test(owner string, t testResult) {
	if t.Name == "" {
		c.refuse(reasonRecordPartial, "%s has a test without a name", owner)
		return
	}
	c.status(owner+" test "+t.Name, t.Status)
}

func (c *recordCheck) commands(r conformanceRecord, list []supportedCommand) {
	var want, got []string
	flags := map[string][]string{}
	for _, l := range list {
		want = append(want, l.Command)
		flags[l.Command] = l.flags()
	}
	for _, x := range r.Commands {
		got = append(got, x.Command)
		c.test("command "+x.Command, testResult{x.Package, x.Name, x.Status})
		if x.NotRun == nil {
			c.refuse(reasonRecordPartial, "command %s does not say which arguments did not run", x.Command)
			continue
		}
		for i, flag := range *x.NotRun {
			if !slices.Contains(flags[x.Command], flag) || slices.Contains((*x.NotRun)[:i], flag) {
				c.refuse(reasonRecordInvalid, "argument %q that did not run is not a listed flag of %q, or is repeated", flag, x.Command)
			}
		}
	}
	c.each("listed command", want, got)
	c.readTimes(r)
	c.accounted(r, want)
}

// accounted checks that each listed command is a timed read, an interrupted write or a write the
// record says was not interrupted, so that no command drops out of the record unnamed.
func (c *recordCheck) accounted(r conformanceRecord, want []string) {
	if r.NotInterrupted == nil {
		c.refuse(reasonRecordPartial, "the writes that were not interrupted are not reported")
		return
	}
	got := slices.Clone(*r.NotInterrupted)
	got = slices.AppendSeq(got, maps.Keys(recoveryPoints))
	for _, t := range r.ReadTimes.Commands {
		got = append(got, t.Command)
	}
	c.each("timed read, interrupted write or write not interrupted", want, got)
}

func (c *recordCheck) readTimes(r conformanceRecord) {
	budget := r.ReadTimes.Budget
	if budget == nil || *budget <= 0 {
		c.refuse(reasonRecordPartial, "the read times have no budget")
	}
	if len(r.ReadTimes.Commands) == 0 {
		c.refuse(reasonRecordPartial, "no read-command time is reported")
	}
	for _, t := range r.ReadTimes.Commands {
		if t.Runs <= 0 || t.MedianMicros <= 0 || t.MaxMicros < t.MedianMicros {
			c.refuse(reasonRecordInvalid, "the read time of %q (%d runs, median %d, most %d microseconds) is not a measurement", t.Command, t.Runs, t.MedianMicros, t.MaxMicros)
		} else if budget != nil && *budget > 0 && t.MedianMicros > *budget {
			c.refuse(reasonCheckFailed, "the median read time of %q is %d microseconds, over the budget of %d", t.Command, t.MedianMicros, *budget)
		}
	}
}

// runs checks the values the concurrency run, the kill -9 run and the receipt audit measured.
func (c *recordCheck) runs(r conformanceRecord) {
	if r.Concurrency == nil {
		c.refuse(reasonRecordPartial, "the concurrency run is missing")
	} else {
		if r.Concurrency.Processes < minimumProcesses {
			c.refuse(reasonConcurrency, "the concurrency run used %d agents, want at least %d", r.Concurrency.Processes, minimumProcesses)
		}
		if x := r.Concurrency; x.Rounds < 1 || x.Admitted < 1 || x.Receipts < 1 {
			c.refuse(reasonRecordPartial, "the concurrency run reports %d rounds, %d admitted claims and %d receipts, want at least 1 of each", x.Rounds, x.Admitted, x.Receipts)
		}
		if len(r.Concurrency.Refused) == 0 {
			c.refuse(reasonRecordPartial, "the concurrency run refused no claim, so its agents never competed")
		}
		for _, code := range slices.Sorted(maps.Keys(r.Concurrency.Refused)) {
			if n := r.Concurrency.Refused[code]; code == "" || n < 1 {
				c.refuse(reasonRecordInvalid, "the concurrency run reports %d refusals with the code %q", n, code)
			}
		}
		c.empty("double claims", r.Concurrency.DoubleClaims)
	}
	if r.Recovery == nil {
		c.refuse(reasonRecordPartial, "the kill -9 recovery run is missing")
	} else {
		if r.Recovery.Signal != "SIGKILL" {
			c.refuse(reasonCheckFailed, "the recovery run stopped its writers with %q, not SIGKILL", r.Recovery.Signal)
		}
		if r.Recovery.Writer == "" {
			c.refuse(reasonRecordPartial, "the recovery run does not name its writer")
		}
		if r.Recovery.RedoPending == nil {
			c.refuse(reasonRecordPartial, "the recovery run does not say which writes stayed pending")
		} else {
			for _, write := range slices.Sorted(maps.Keys(*r.Recovery.RedoPending)) {
				if points := pendingNotAllowed(write, (*r.Recovery.RedoPending)[write]); len(points) > 0 {
					c.refuse(reasonCheckFailed, "after a kill these writes stayed pending until the next write: %s before %s", write, strings.Join(points, ", "))
				}
			}
		}
		for _, write := range slices.Sorted(maps.Keys(recoveryPoints)) {
			points, killed := recoveryPoints[write], r.Recovery.KilledBefore[write]
			if missing := without(points, killed); len(missing) > 0 {
				c.refuse(reasonRecordPartial, "the recovery run did not kill %q before %s", write, strings.Join(missing, ", "))
			}
			if invented := without(killed, points); len(invented) > 0 {
				c.refuse(reasonRecordInvalid, "%q has no point %s to be killed before", write, strings.Join(invented, ", "))
			}
		}
		for _, write := range slices.Sorted(maps.Keys(r.Recovery.KilledBefore)) {
			if recoveryPoints[write] == nil {
				c.refuse(reasonRecordInvalid, "%q is not a write the recovery run kills", write)
			}
		}
	}
	if r.Audit == nil {
		c.refuse(reasonRecordPartial, "the receipt audit is missing")
	} else {
		if r.Audit.StructuralConsistency != "CONSISTENT" || r.Audit.ProjectionAgreement != "AGREES" {
			c.refuse(reasonCheckFailed, "the receipt audit reports %q, %q", r.Audit.StructuralConsistency, r.Audit.ProjectionAgreement)
		}
		if n, err := strconv.ParseUint(r.Audit.HeadSeq, 10, 64); err != nil || n < 1 {
			c.refuse(reasonRecordPartial, "the receipt audit read up to sequence %q, so it read no receipt", r.Audit.HeadSeq)
		}
		c.empty("receipt audit failures", r.Audit.Codes)
	}
}

// pendingNotAllowed returns the points at which write may not stay pending after a kill.
// Requirement 7 of change tasks-conformance lets an interrupted write report REDO_PENDING once its receipt is committed: before each file
// published after RECEIPT, up to HEAD. A point is only the role of a file, so a write left pending
// before a POST ahead of its receipt looks like an allowed one until there are too many of them.
func pendingNotAllowed(write string, pending []string) []string {
	points := recoveryPoints[write]
	return without(pending, points[slices.Index(points, "RECEIPT")+1:slices.Index(points, "HEAD")+1])
}

// without returns the items of list that remove does not match, each as often as it is left over.
func without(list, remove []string) (rest []string) {
	left := map[string]int{}
	for _, item := range remove {
		left[item]++
	}
	for _, item := range list {
		if left[item]--; left[item] < 0 {
			rest = append(rest, item)
		}
	}
	return rest
}

// files compares the digests in the record with the vendored pins (requirement 8 of change
// tasks-conformance). A file this repository does not pin is not compared.
func (c *recordCheck) files(r conformanceRecord, pin pinDocument) {
	reported := map[string]string{}
	for _, f := range r.Contract {
		if _, dup := reported[f.Path]; dup {
			c.refuse(reasonRecordInvalid, "file %q is repeated", f.Path)
		}
		reported[f.Path] = f.SHA256
	}
	for _, p := range pin.Files {
		got, ok := reported[p.Source]
		if !ok {
			c.refuse(reasonRecordPartial, "the record has no SHA-256 for %s", p.Source)
		} else if got != p.SHA256 {
			c.refuse(reasonSchemaMismatch, "%s is %q in the record, but this repository pins %s", p.File, got, p.SHA256)
		}
	}
}
