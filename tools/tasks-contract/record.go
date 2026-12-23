// SPDX-License-Identifier: Apache-2.0
package main

import (
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

const (
	recordProfile = "taskman-conformance/1"
	// minimumProcesses is the least number of concurrent agents (TIN-V1-002, TCF-V1-006).
	minimumProcesses = 8

	passed = "PASSED"
	failed = "FAILED"
	notRun = "NOT_RUN"
)

// recordChecks are the checks a record holds, one each (TCF-V1-004 to 008).
var recordChecks = []string{"release-commit", "trace", "command-output", "concurrency", "recovery", "receipt-audit", "read-times"}

// recoveryWrites are the writes the recovery run interrupts (TCF-V1-007).
var recoveryWrites = []string{"ticket create", "claim", "gate run", "complete"}

// conformanceRecord is the taskman-conformance/1 record that the corvint-tasks development command
// tasks-conformance writes (TCF-V1-008). A member this check does not know is refused, so a record of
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
		Package string `json:"package"`
		Name    string `json:"name"`
		Status  string `json:"status"`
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
		Signal       string              `json:"signal"`
		KilledBefore map[string][]string `json:"killedBefore"`
		RedoPending  map[string][]string `json:"redoPendingUntilNextWrite"`
	} `json:"recovery"`
	Audit *struct {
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
	// Separate names evidence other records carry, such as the trial (TCF-V1-009).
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
	for _, l := range list {
		want = append(want, l.Command)
	}
	for _, x := range r.Commands {
		got = append(got, x.Command)
		c.test("command "+x.Command, testResult{x.Package, x.Name, x.Status})
	}
	c.each("listed command", want, got)
	if len(r.ReadTimes.Commands) == 0 {
		c.refuse(reasonRecordPartial, "no read-command time is reported")
	}
	for _, t := range r.ReadTimes.Commands {
		if !slices.Contains(want, t.Command) || t.Runs <= 0 || t.MedianMicros <= 0 {
			c.refuse(reasonRecordInvalid, "the read time of %q (%d runs, median %d microseconds) is not a measurement of a listed command", t.Command, t.Runs, t.MedianMicros)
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
		c.empty("double claims", r.Concurrency.DoubleClaims)
	}
	if r.Recovery == nil {
		c.refuse(reasonRecordPartial, "the kill -9 recovery run is missing")
	} else {
		if r.Recovery.Signal != "SIGKILL" {
			c.refuse(reasonCheckFailed, "the recovery run stopped its writers with %q, not SIGKILL", r.Recovery.Signal)
		}
		for _, write := range recoveryWrites {
			if !slices.Contains(r.Recovery.KilledBefore[write], "RECEIPT") {
				c.refuse(reasonRecordPartial, "the recovery run did not kill %q before its receipt", write)
			}
		}
	}
	if r.Audit == nil {
		c.refuse(reasonRecordPartial, "the receipt audit is missing")
	} else {
		if r.Audit.StructuralConsistency != "CONSISTENT" || r.Audit.ProjectionAgreement != "AGREES" {
			c.refuse(reasonCheckFailed, "the receipt audit reports %q, %q", r.Audit.StructuralConsistency, r.Audit.ProjectionAgreement)
		}
		c.empty("receipt audit failures", r.Audit.Codes)
	}
}

// files compares the digests in the record with the vendored pins (TCF-V1-008). A file this
// repository does not pin is not compared.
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
