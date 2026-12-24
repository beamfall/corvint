// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gokernel"
)

// object is a JSON object a test changes.
type object = map[string]any

// release is one Corvint release candidate that passes: a manifest, the Corvint checkout it was built
// from, a corvint-tasks repository with the v1.0.0 tag and the record made at that tag.
type release struct {
	t                *testing.T
	manifest, record object
	contract         contractCopy
	corvint, repo    string
	exempt           exemptions
	absent           string
}

func newRelease(t *testing.T) *release {
	t.Helper()
	r := &release{t: t, contract: copyContract(t), corvint: t.TempDir(), repo: t.TempDir()}
	r.manifest = object{"schema": manifestSchema, "binaries": object{"corvint": object{"version": "1.0.0-rc.5"}}, "compatibleTasks": "1.0.x"}
	r.gitIn(r.corvint, "init", "-q")
	for name, file := range callerTree() {
		r.writeIn(r.corvint, name, file.Data)
	}
	r.commitCorvint()
	r.git("init", "-q")
	r.git("config", "remote.origin.url", "git@github.com:Beamfall/corvint-tasks.git")
	for _, f := range vendoredContract(t).pin.Files {
		r.write(f.Source, r.contract.MapFS[f.File].Data)
	}
	commit := r.commit("v1.0.0")
	r.pinCommit(commit)

	// The record fixture is the producer's own, from internal/tasks/conformance/testdata/ of corvint-tasks.
	// It is marked "fixture": true with made-up values; the tests clear the mark in memory only.
	raw, err := os.ReadFile("testdata/taskman-conformance-v1.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &r.record); err != nil {
		t.Fatal(err)
	}
	r.record["fixture"] = false
	r.recordOf("1.0.0", commit)
	at(r.record, "binary")["sha256"] = strings.Repeat("a", 64)
	return r
}

// recordOf makes the record one of a version and its commit.
func (r *release) recordOf(version, commit string) {
	at(r.record, "tasks")["version"], at(r.record, "tasks")["commit"] = version, commit
	at(r.record, "binary")["version"] = version + ".dev+build.7"
}

// pending makes the record report that write stayed pending after a kill before each of points.
func (r *release) pending(write string, points ...string) {
	at(r.record, "recovery", "redoPendingUntilNextWrite")[write] = points
}

// killed makes the record report that write was killed before each of points, and nowhere else.
func (r *release) killed(write string, points ...string) {
	at(r.record, "recovery", "killedBefore")[write] = points
}

// pinCommit makes commit the one the contract pin names.
func (r *release) pinCommit(commit string) {
	r.contract.replace(pinFile, r.pinned().Commit, commit)
}

func (r *release) pinned() pinDocument {
	r.t.Helper()
	c, err := loadContract(r.contract)
	if err != nil {
		r.t.Fatal(err)
	}
	return c.pin
}

// commitCorvint commits the Corvint checkout and makes that commit the candidate's.
func (r *release) commitCorvint() {
	r.t.Helper()
	r.gitIn(r.corvint, "add", "-A")
	r.gitIn(r.corvint, "commit", "-q", "-m", "c")
	at(r.manifest, "binaries", "corvint")["sourceCommit"] = r.gitIn(r.corvint, "rev-parse", "HEAD")
}

func (r *release) write(name string, raw []byte) { r.t.Helper(); r.writeIn(r.repo, name, raw) }

func (r *release) writeIn(root, name string, raw []byte) {
	r.t.Helper()
	name = filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *release) git(args ...string) string { r.t.Helper(); return r.gitIn(r.repo, args...) }

func (r *release) gitIn(root string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	cmd.Env = gokernel.SanitizedGitEnvironment()
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit commits the repository's files, tags the commit when tag is not empty and returns its ID.
func (r *release) commit(tag string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "c")
	if tag != "" {
		r.git("tag", tag)
	}
	return r.git("rev-parse", "HEAD")
}

// inputs writes the manifest and the record and returns what the release check reads.
func (r *release) inputs() releaseInputs {
	r.t.Helper()
	in := releaseInputs{contract: r.contract, corvint: r.corvint, exempt: r.exempt, tasksRepo: r.repo}
	directory := r.t.TempDir()
	for name, document := range map[string]object{"manifest": r.manifest, "record": r.record} {
		raw, err := json.Marshal(document)
		if err != nil {
			r.t.Fatal(err)
		}
		if name != r.absent {
			if err := os.WriteFile(filepath.Join(directory, name), raw, 0o600); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	in.manifest, in.record = filepath.Join(directory, "manifest"), filepath.Join(directory, "record")
	return in
}

// check runs the release check and returns its refusals by code.
func (r *release) check() map[string]string {
	r.t.Helper()
	refusals, err := checkRelease(r.t.Context(), r.inputs())
	if err != nil {
		r.t.Fatal(err)
	}
	found := map[string]string{}
	for _, f := range refusals {
		found[f.code] += f.detail + "\n"
	}
	return found
}

// at is the object under path.
func at(o object, path ...string) object {
	for _, name := range path {
		o = o[name].(object)
	}
	return o
}

func first(o object, list string) object { return o[list].([]any)[0].(object) }

// dropFirst removes the first item of a list.
func dropFirst(o object, list string) { o[list] = o[list].([]any)[1:] }

func TestTINV1001PassingReleaseIsAccepted(t *testing.T) {
	if found := newRelease(t).check(); len(found) != 0 {
		t.Fatalf("refused: %v", found)
	}
	rc := newRelease(t)
	commit := rc.commit("v1.0.1-rc.2")
	rc.git("tag", "v1.0.1-rc.1")
	rc.git("tag", "v1.0.x-junk")
	rc.recordOf("1.0.1-rc.2", commit)
	if found := rc.check(); len(found) != 0 {
		t.Fatalf("a candidate paired with the newest candidate is refused: %v", found)
	}
	// Each interrupted write may stay pending before every file after its receipt, up to the head.
	pending := newRelease(t)
	pending.pending("ticket create", "POST", "POST", "POST", "HEAD")
	pending.pending("claim", "HEAD", "POST", "POST", "POST")
	pending.pending("gate run", "POST", "POST", "HEAD")
	pending.pending("complete", "POST", "POST", "POST", "POST", "HEAD")
	if found := pending.check(); len(found) != 0 {
		t.Fatalf("a record with allowed pending writes is refused: %v", found)
	}
}

// TestTINV1013ReleaseCheckNamesExemptions: a passing release check names each exempted use.
func TestTINV1013ReleaseCheckNamesExemptions(t *testing.T) {
	r := newRelease(t)
	r.writeIn(r.corvint, "docs/A.md", []byte("`corvint-tasks queue snapshot`"))
	r.commitCorvint()
	r.exempt = exemptions{"docs/A.md": {"queue snapshot": 1}}
	var stdout, stderr bytes.Buffer
	if code := runReleaseCheck(t.Context(), r.inputs(), &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), `EXEMPT docs/A.md: 1 use(s) of "corvint-tasks queue snapshot"`) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}

// TestTINV1001ReleaseCheckFailsClosed holds one case per refusal; each must give exactly its codes.
func TestTINV1001ReleaseCheckFailsClosed(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*release)
		detail string
		codes  []string
	}{
		"no record":      {func(r *release) { r.absent = "record" }, "no corvint-tasks conformance record", []string{reasonRecordMissing}},
		"fixture record": {func(r *release) { r.record["fixture"] = true }, "is a fixture", []string{reasonRecordFixture}},
		"unmarked record": {func(r *release) { delete(r.record, "fixture") },
			"whether it is a fixture", []string{reasonRecordInvalid}},
		"unknown member":  {func(r *release) { r.record["note"] = 1 }, "note", []string{reasonRecordInvalid}},
		"another profile": {func(r *release) { r.record["profile"] = "taskman-conformance/2" }, "profile is", []string{reasonRecordInvalid}},
		"unknown status": {func(r *release) { first(r.record, "checks")["status"] = "OK" },
			`unknown status "OK"`, []string{reasonRecordInvalid}},
		"repeated check": {func(r *release) { r.record["checks"] = append(r.record["checks"].([]any), first(r.record, "checks")) },
			`check "release-commit" is unknown or repeated`, []string{reasonRecordInvalid}},
		"repeated file": {func(r *release) {
			r.record["contract"] = append(r.record["contract"].([]any), first(r.record, "contract"))
		},
			"is repeated", []string{reasonRecordInvalid}},
		"empty measurement": {func(r *release) { first(at(r.record, "readTimes"), "commands")["runs"] = 0 },
			"is not a measurement", []string{reasonRecordInvalid}},

		"outcome not run":     {func(r *release) { r.record["outcome"] = notRun }, "outcome did not run", []string{reasonRecordPartial}},
		"check not run":       {func(r *release) { first(r.record, "checks")["status"] = notRun }, "check release-commit did not run", []string{reasonRecordPartial}},
		"check missing":       {func(r *release) { dropFirst(r.record, "checks") }, `check "release-commit" is missing`, []string{reasonRecordPartial}},
		"requirement missing": {func(r *release) { dropFirst(r.record, "trace") }, `"PROD-TASK-001" is missing`, []string{reasonRecordPartial}},
		"requirement without a test": {func(r *release) { first(r.record, "trace")["tests"] = []any{} },
			"PROD-TASK-001 names no test", []string{reasonRecordPartial}},
		"unnamed test":    {func(r *release) { first(first(r.record, "trace"), "tests")["name"] = "" }, "without a name", []string{reasonRecordPartial}},
		"command missing": {func(r *release) { dropFirst(r.record, "commands") }, `listed command "init" is missing`, []string{reasonRecordPartial}},
		"no read times":   {func(r *release) { at(r.record, "readTimes")["commands"] = []any{} }, "no read-command time", []string{reasonRecordPartial}},
		"no concurrency run": {func(r *release) { r.record["concurrency"] = nil },
			"concurrency run is missing", []string{reasonRecordPartial}},
		"no double-claim result": {func(r *release) { delete(at(r.record, "concurrency"), "doubleClaims") },
			"double claims are not reported", []string{reasonRecordPartial}},
		"no recovery run": {func(r *release) { r.record["recovery"] = nil }, "recovery run is missing", []string{reasonRecordPartial}},
		"write not killed": {func(r *release) { delete(at(r.record, "recovery", "killedBefore"), "claim") },
			`did not kill "claim"`, []string{reasonRecordPartial}},
		"no audit":         {func(r *release) { r.record["receiptAudit"] = nil }, "receipt audit is missing", []string{reasonRecordPartial}},
		"no file digest":   {func(r *release) { dropFirst(r.record, "contract") }, "no SHA-256 for", []string{reasonRecordPartial}},
		"record off a tag": {func(r *release) { at(r.record, "tasks")["version"] = nil }, "not made at a tag", []string{reasonRecordPartial}},
		"changed worktree": {func(r *release) { at(r.record, "tasks")["tree"] = "MODIFIED" }, "not CLEAN", []string{reasonRecordPartial}},

		"outcome failed": {func(r *release) { r.record["outcome"] = failed }, "outcome failed", []string{reasonCheckFailed}},
		"check failed": {func(r *release) {
			first(r.record, "checks")["status"], first(r.record, "checks")["reasons"] = failed, []string{"why"}
		}, "check release-commit; why failed", []string{reasonCheckFailed}},
		"requirement failed": {func(r *release) { first(r.record, "trace")["status"] = failed }, "PROD-TASK-001 failed", []string{reasonCheckFailed}},
		"test failed": {func(r *release) { first(first(r.record, "trace"), "tests")["status"] = failed },
			"PROD-TASK-001 test TestTCFV1004", []string{reasonCheckFailed}},
		"command failed": {func(r *release) { first(r.record, "commands")["status"] = failed }, "command init test", []string{reasonCheckFailed}},
		"double claim": {func(r *release) { at(r.record, "concurrency")["doubleClaims"] = []string{"V1-1 twice"} },
			"V1-1 twice", []string{reasonCheckFailed}},
		"another signal": {func(r *release) { at(r.record, "recovery")["signal"] = "SIGTERM" }, "SIGTERM", []string{reasonCheckFailed}},
		"inconsistent store": {func(r *release) { at(r.record, "receiptAudit")["structuralConsistency"] = "INCONSISTENT" },
			"INCONSISTENT", []string{reasonCheckFailed}},
		"audit failure": {func(r *release) { at(r.record, "receiptAudit")["codes"] = []string{"PROJECTION_DRIFT"} },
			"PROJECTION_DRIFT", []string{reasonCheckFailed}},

		"seven agents": {func(r *release) { at(r.record, "concurrency")["processes"] = 7 },
			"used 7 agents, want at least 8", []string{reasonConcurrency}},

		"no rounds":   {func(r *release) { at(r.record, "concurrency")["rounds"] = 0 }, "0 rounds", []string{reasonRecordPartial}},
		"no claim":    {func(r *release) { at(r.record, "concurrency")["admitted"] = 0 }, "0 admitted claims", []string{reasonRecordPartial}},
		"no receipts": {func(r *release) { at(r.record, "concurrency")["receipts"] = 0 }, "0 receipts", []string{reasonRecordPartial}},
		"no refused claim": {func(r *release) { at(r.record, "concurrency")["refused"] = object{} },
			"refused no claim", []string{reasonRecordPartial}},
		"no refusals member": {func(r *release) { delete(at(r.record, "concurrency"), "refused") },
			"refused no claim", []string{reasonRecordPartial}},
		"refusal code without a refusal": {func(r *release) { at(r.record, "concurrency", "refused")["RESOURCE_COLLISION"] = 0 },
			`0 refusals with the code "RESOURCE_COLLISION"`, []string{reasonRecordInvalid}},
		"refusal without a code": {func(r *release) { at(r.record, "concurrency", "refused")[""] = 1 },
			`1 refusals with the code ""`, []string{reasonRecordInvalid}},
		"audit of no receipt": {func(r *release) { at(r.record, "receiptAudit")["headSeq"] = "0" },
			"so it read no receipt", []string{reasonRecordPartial}},
		"audit without a sequence": {func(r *release) { at(r.record, "receiptAudit")["headSeq"] = "" },
			"so it read no receipt", []string{reasonRecordPartial}},
		"no read-time budget": {func(r *release) { at(r.record, "readTimes")["budgetMicros"] = nil }, "no budget", []string{reasonRecordPartial}},
		"empty budget":        {func(r *release) { at(r.record, "readTimes")["budgetMicros"] = 0 }, "no budget", []string{reasonRecordPartial}},
		"over the budget": {func(r *release) { at(r.record, "readTimes")["budgetMicros"] = 8999 },
			"over the budget of 8999", []string{reasonCheckFailed}},
		"median over the most": {func(r *release) { first(at(r.record, "readTimes"), "commands")["maxMicros"] = 1 },
			"is not a measurement", []string{reasonRecordInvalid}},
		"zero median": {func(r *release) { first(at(r.record, "readTimes"), "commands")["medianMicros"] = 0 },
			"is not a measurement", []string{reasonRecordInvalid}},

		"no binary": {func(r *release) { r.record["binary"] = nil }, "does not identify", []string{reasonRecordPartial}},
		"binary without a digest": {func(r *release) { at(r.record, "binary")["sha256"] = "" },
			"needs a SHA-256", []string{reasonRecordInvalid}},
		"binary without a Go version": {func(r *release) { at(r.record, "binary")["goVersion"] = "" },
			"needs a SHA-256", []string{reasonRecordInvalid}},
		"binary without an OS": {func(r *release) { at(r.record, "binary")["os"] = "" }, "needs a SHA-256", []string{reasonRecordInvalid}},
		"binary without an architecture": {func(r *release) { at(r.record, "binary")["arch"] = "" },
			"needs a SHA-256", []string{reasonRecordInvalid}},
		"fixture binary": {func(r *release) { at(r.record, "binary")["sha256"] = strings.Repeat("0", 64) },
			"value of the fixture", []string{reasonRecordFixture}},
		"binary of another version": {func(r *release) { at(r.record, "binary")["version"] = "1.0.1.dev+build.7" },
			`version "1.0.1.dev+build.7"`, []string{reasonRecordStale}},
		"unknown binary member": {func(r *release) { at(r.record, "binary")["note"] = 1 }, "note", []string{reasonRecordInvalid}},

		"arguments not reported": {func(r *release) { delete(first(r.record, "commands"), "argumentsNotRun") },
			"command init does not say which arguments did not run", []string{reasonRecordPartial}},
		"unknown argument not run": {func(r *release) { first(r.record, "commands")["argumentsNotRun"] = []string{"--nope"} },
			`argument "--nope"`, []string{reasonRecordInvalid}},
		"repeated argument not run": {func(r *release) {
			for _, c := range r.record["commands"].([]any) {
				if c := c.(object); c["command"] == "gate run" {
					c["argumentsNotRun"] = []string{"--ci-run", "--ci-run"}
				}
			}
		}, `argument "--ci-run"`, []string{reasonRecordInvalid}},
		"read time of an unknown command": {func(r *release) { first(at(r.record, "readTimes"), "commands")["command"] = "widen" },
			`"widen" is unknown or repeated`, []string{reasonRecordInvalid, reasonRecordPartial}},
		"writes not interrupted unreported": {func(r *release) { delete(r.record, "writesNotInterrupted") },
			"were not interrupted are not reported", []string{reasonRecordPartial}},
		"write dropped": {func(r *release) { dropFirst(r.record, "writesNotInterrupted") },
			"write not interrupted", []string{reasonRecordPartial}},
		"unknown write not interrupted": {func(r *release) {
			r.record["writesNotInterrupted"] = append(r.record["writesNotInterrupted"].([]any), "widen")
		}, `"widen" is unknown or repeated`, []string{reasonRecordInvalid}},
		"killed write not interrupted": {func(r *release) {
			r.record["writesNotInterrupted"] = append(r.record["writesNotInterrupted"].([]any), "claim")
		}, `"claim" is unknown or repeated`, []string{reasonRecordInvalid}},
		"no recovery writer": {func(r *release) { delete(at(r.record, "recovery"), "writer") },
			"does not name its writer", []string{reasonRecordPartial}},
		"pending write": {func(r *release) { r.pending("claim", "x") },
			"until the next write: claim", []string{reasonCheckFailed}},
		"pending before the receipt": {func(r *release) { r.pending("claim", "POST", "RECEIPT") },
			"claim before RECEIPT", []string{reasonCheckFailed}},
		"pending at a cache after the head": {func(r *release) { r.pending("ticket create", "HEAD", "DERIVED .checkpoint.json") },
			"ticket create before DERIVED .checkpoint.json", []string{reasonCheckFailed}},
		"pending at a cache before the head": {func(r *release) {
			r.killed("claim", "RECEIPT", "DERIVED .checkpoint.json", "HEAD")
			r.pending("claim", "DERIVED .checkpoint.json")
		}, "claim before DERIVED .checkpoint.json", []string{reasonCheckFailed, reasonRecordPartial}},
		"pending at a file before the receipt": {func(r *release) { r.pending("gate run", "POST", "POST", "POST") },
			"gate run before POST", []string{reasonCheckFailed}},
		"pending at the head twice": {func(r *release) { r.pending("complete", "HEAD", "HEAD") },
			"complete before HEAD", []string{reasonCheckFailed}},
		"pending past the head": {func(r *release) {
			r.killed("claim", "RECEIPT", "HEAD", "POST")
			r.pending("claim", "POST", "POST", "POST", "POST")
		}, "claim before POST", []string{reasonCheckFailed, reasonRecordPartial}},
		"pending with no head": {func(r *release) {
			r.killed("claim", "RECEIPT", "POST")
			r.pending("claim", "POST")
		}, `did not kill "claim" before DERIVED .checkpoint.json, DERIVED .writer-checkpoint.base, DERIVED .writer-checkpoint, POST, POST, HEAD`,
			[]string{reasonRecordPartial}},
		"pending write that was not killed": {func(r *release) {
			r.killed("release", "RECEIPT", "POST", "HEAD")
			r.pending("release", "POST")
		}, "release before POST", []string{reasonCheckFailed, reasonRecordInvalid}},
		"killed only before the receipt": {func(r *release) {
			for _, write := range []string{"ticket create", "claim", "gate run", "complete"} {
				r.killed(write, "RECEIPT")
			}
		}, `did not kill "ticket create" before POST, POST, POST, HEAD, DERIVED`, []string{reasonRecordPartial}},
		"files after the receipt not killed": {func(r *release) {
			r.killed("claim", "RECEIPT", "HEAD")
			r.pending("claim", "HEAD")
		}, `did not kill "claim" before DERIVED`, []string{reasonRecordPartial}},
		"cache not killed": {func(r *release) {
			r.killed("claim", "DERIVED .checkpoint.json", "DERIVED .writer-checkpoint", "RECEIPT", "POST", "POST", "POST", "HEAD")
		}, `did not kill "claim" before DERIVED .writer-checkpoint.base`, []string{reasonRecordPartial}},
		"more files killed than the write has": {func(r *release) {
			points := at(r.record, "recovery", "killedBefore")
			points["claim"] = append(points["claim"].([]any), "POST", "POST")
			r.pending("claim", "POST", "POST", "POST", "POST", "POST")
		}, "claim before POST, POST", []string{reasonCheckFailed, reasonRecordInvalid}},
		"invented point": {func(r *release) {
			points := at(r.record, "recovery", "killedBefore")
			points["complete"] = append(points["complete"].([]any), "LOCK")
		}, `"complete" has no point LOCK`, []string{reasonRecordInvalid}},
		"kill of another write": {func(r *release) { r.killed("release", "RECEIPT") },
			`"release" is not a write the recovery run kills`, []string{reasonRecordInvalid}},
		"another write without a point": {func(r *release) { r.killed("release") },
			`"release" is not a write the recovery run kills`, []string{reasonRecordInvalid}},
		"pending writes unreported": {func(r *release) { delete(at(r.record, "recovery"), "redoPendingUntilNextWrite") },
			"which writes stayed pending", []string{reasonRecordPartial}},

		"record of another commit": {func(r *release) { at(r.record, "tasks")["commit"] = strings.Repeat("0", 40) },
			"the paired tag is v1.0.0", []string{reasonRecordStale}},
		"record of an older tag": {func(r *release) { r.commit("v1.0.1") }, "the paired tag is v1.0.1", []string{reasonRecordStale}},

		"record of another line": {func(r *release) {
			at(r.record, "tasks")["version"] = "1.1.0"
			at(r.record, "binary")["version"] = "1.1.0.dev+build.7"
		}, `"1.1.0"`, []string{reasonVersionPair}},
		"another corvint line": {func(r *release) { at(r.manifest, "binaries", "corvint")["version"] = "1.1.0" }, "corvint 1.1.0", []string{reasonVersionPair}},
		"another tasks line":   {func(r *release) { r.manifest["compatibleTasks"] = "1.1.x" }, `"1.1.x"`, []string{reasonVersionPair}},
		"unpaired manifest":    {func(r *release) { delete(r.manifest, "compatibleTasks") }, `corvint-tasks ""`, []string{reasonVersionPair}},

		"no tag": {func(r *release) { r.git("tag", "-d", "v1.0.0") }, "tag corvint-tasks before", []string{reasonTagMissing}},
		"stable corvint, candidate tag": {func(r *release) {
			at(r.manifest, "binaries", "corvint")["version"] = "1.0.0"
			r.git("tag", "-d", "v1.0.0")
			r.git("tag", "v1.0.0-rc.1")
		}, "tag corvint-tasks before", []string{reasonTagMissing}},
		"no repository": {func(r *release) { r.repo = filepath.Join(r.repo, "absent") }, "names no origin", []string{reasonOrigin, reasonRepository}},
		"no origin":     {func(r *release) { r.git("config", "--unset", "remote.origin.url") }, "names no origin", []string{reasonOrigin}},
		"another origin": {func(r *release) { r.git("config", "remote.origin.url", "https://github.com/someone/corvint-tasks") },
			"is not beamfall/corvint-tasks", []string{reasonOrigin}},

		"unknown pinned commit": {func(r *release) { r.pinCommit(strings.Repeat("1", 40)) },
			"does not hold the pinned commit", []string{reasonPinCommit}},
		"pinned commit outside the tag": {func(r *release) {
			r.git("checkout", "-q", "--orphan", "other")
			r.write("other.md", []byte("other"))
			r.pinCommit(r.commit(""))
		}, "is not part of v1.0.0", []string{reasonPinCommit}},
		"pinned commit with other schemas": {func(r *release) {
			source := r.pinned().Files[0].Source
			raw, err := os.ReadFile(filepath.Join(r.repo, filepath.FromSlash(source)))
			if err != nil {
				r.t.Fatal(err)
			}
			r.write(source, []byte("{}"))
			r.pinCommit(r.commit(""))
			r.write(source, raw)
			r.recordOf("1.0.1", r.commit("v1.0.1"))
		}, "at the pinned commit", []string{reasonSchemaMismatch}},

		"no manifest":      {func(r *release) { r.absent = "manifest" }, "manifest", []string{reasonManifestInvalid}},
		"another manifest": {func(r *release) { r.manifest["schema"] = "other/1" }, "want schema", []string{reasonManifestInvalid}},
		"manifest without a commit": {func(r *release) { delete(at(r.manifest, "binaries", "corvint"), "sourceCommit") },
			"source commit", []string{reasonManifestInvalid}},
		"checkout of another commit": {func(r *release) {
			r.writeIn(r.corvint, "docs/A.md", []byte("later"))
			r.gitIn(r.corvint, "commit", "-q", "-a", "-m", "later")
		}, "check out the candidate's commit", []string{reasonCheckout}},
		"changed checkout": {func(r *release) { r.writeIn(r.corvint, "docs/A.md", []byte("changed")) },
			"changed tracked files", []string{reasonCheckout}},

		"record of other schemas": {func(r *release) { first(r.record, "contract")["sha256"] = strings.Repeat("0", 64) },
			"taskman-ticket-v1.schema.json is", []string{reasonSchemaMismatch}},
		"tag with other schemas": {func(r *release) {
			r.write(vendoredContract(r.t).pin.Files[0].Source, []byte("{}"))
			r.recordOf("1.0.1", r.commit("v1.0.1"))
		}, "in corvint-tasks v1.0.1", []string{reasonSchemaMismatch}},
		"tag without a schema": {func(r *release) {
			r.git("rm", "-q", vendoredContract(r.t).pin.Files[0].Source)
			r.recordOf("1.0.1", r.commit("v1.0.1"))
		}, "is not in corvint-tasks v1.0.1", []string{reasonSchemaMismatch}},
		"changed vendored copy": {func(r *release) { r.contract.replace(commandsFile, "{", "{ ") },
			"does not verify", []string{reasonSchemaMismatch}},

		"unlisted command": {func(r *release) {
			r.writeIn(r.corvint, "README.md", []byte("`corvint-tasks queue snapshot`"))
			r.commitCorvint()
		}, "queue snapshot", []string{reasonCommandUnlisted}},
		"unreadable command": {func(r *release) {
			r.writeIn(r.corvint, "examples/run.sh", []byte("corvint-tasks $X"))
			r.commitCorvint()
		}, "examples/run.sh:1", []string{reasonCommandUnread}},
		"no command list": {func(r *release) { r.contract.drop(commandsFile) }, "did not run", []string{reasonCommandListMissing, reasonRecordInvalid}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			test.change(r)
			found := r.check()
			if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, test.codes) {
				t.Fatalf("want exactly %v, got %v", test.codes, found)
			}
			if !strings.Contains(found[test.codes[0]], test.detail) {
				t.Errorf("want a detail with %q, got %v", test.detail, found)
			}
		})
	}
}

func TestTINV1002ArgumentOfAnotherFormIsKnown(t *testing.T) {
	r := newRelease(t)
	for _, c := range r.record["commands"].([]any) {
		if c := c.(object); c["command"] == "plan preview" {
			c["argumentsNotRun"] = []string{"--limit", "--selected-only", "--with-expiry"}
		}
	}
	if found := r.check(); len(found) > 0 {
		t.Fatal(found)
	}
}

func TestTINV1003VersionsAreOrdered(t *testing.T) {
	order := []string{"1.0.0-rc.2", "1.0.0-rc.10", "1.0.0", "1.0.1-rc.1", "1.0.1"}
	for i, a := range order {
		for j, b := range order {
			x, okX := parseVersion(a)
			y, okY := parseVersion(b)
			if !okX || !okY || x.newer(y) != (i > j) {
				t.Errorf("%s newer than %s is %v", a, b, x.newer(y))
			}
		}
	}
	for _, bad := range []string{"", "v1.0.0", "2.0.0", "1.0", "1.0.0-beta.1", "1.00.0", "1.0.0 "} {
		if _, ok := parseVersion(bad); ok {
			t.Errorf("%q was read as a version", bad)
		}
	}
}

func TestTINV1001CommandLine(t *testing.T) {
	for _, test := range []struct {
		arguments []string
		exit      int
		stderr    string
	}{
		{nil, exitRefused, "usage:"},
		{[]string{"help"}, exitOK, ""},
		{[]string{"sign"}, exitRefused, "unknown command"},
		{[]string{"callers", "stray"}, exitRefused, "unexpected arguments"},
		{[]string{"callers", "--root", "testdata"}, exitRefused, "tasks-contract callers: REFUSE"},
		{[]string{"cite", "--ticket", "V1-1", "--commit", "HEAD"}, exitRefused, "at least one citation"},
		{[]string{"cite", "--commit", "HEAD", "checkout"}, exitRefused, "pass --ticket"},
		{[]string{"cite", "--root", t.TempDir(), "--ticket", "V1-1", "--commit", "HEAD", "checkout"}, exitRefused, "tasks-contract cite: REFUSE"},
		{[]string{"release-check"}, exitRefused, "pass --record"},
		{[]string{"release-check", "--root", "../..", "--manifest", "testdata/none", "--record", "testdata/taskman-conformance-v1.fixture.json", "--tasks-repo", "testdata/none"},
			exitRefused, "tasks-contract release-check: REFUSE " + reasonRecordFixture},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), test.arguments, &stdout, &stderr); code != test.exit || !strings.Contains(stderr.String(), test.stderr) {
			t.Errorf("%v: exit %d, stderr %q", test.arguments, code, &stderr)
		}
	}
}

// TestTINV1002PendingWritesAreBounded refuses one file more than each write publishes after its receipt.
func TestTINV1002PendingWritesAreBounded(t *testing.T) {
	for write, posts := range map[string]int{"ticket create": 3, "claim": 3, "gate run": 2, "complete": 4} {
		if found := pendingNotAllowed(write, slices.Repeat([]string{"POST"}, posts)); len(found) != 0 {
			t.Errorf("%s: %d pending files are refused: %q", write, posts, found)
		}
		if found := pendingNotAllowed(write, slices.Repeat([]string{"POST"}, posts+1)); !slices.Equal(found, []string{"POST"}) {
			t.Errorf("%s: %d pending files are not refused once: %q", write, posts+1, found)
		}
	}
}

// TestTINV1007CiteCommandAcceptsAnyRoot: cite passes a citation that resolves, from the default root, a
// relative one and an absolute one, and refuses an unknown citation from the same roots.
func TestTINV1007CiteCommandAcceptsAnyRoot(t *testing.T) {
	r := &release{t: t}
	root := filepath.Join(t.TempDir(), "repo")
	r.writeIn(root, ".corvint/flows.json", []byte(`{"profile":"corvint-flows/0","flows":"flows"}`))
	r.writeIn(root, "flows/checkout.json", []byte(`{"schema":"application-flow-intent/1","flow_id":"checkout","revision":1,
		"kind":"ui","actor":"shopper","preconditions":[],"steps":[{"step_id":"pay","action":"press pay"}],
		"outcomes":[{"outcome_id":"paid","behavior":"order confirmed","matcher":"toHaveText","locator":"#status","value":"paid"}],
		"variations":[{"variation_id":"checkout.happy","preconditions":[],"steps":["pay"],"observable_facts":["paid"],
			"outcomes":["paid"],"projects":["chromium"]}],"links":[]}`))
	r.gitIn(root, "init", "-q")
	r.gitIn(root, "add", "-A")
	r.gitIn(root, "commit", "-q", "-m", "c")
	commit := r.gitIn(root, "rev-parse", "HEAD")
	for name, test := range map[string]struct {
		directory string
		flags     []string
	}{
		"default root":  {root, nil},
		"relative root": {filepath.Dir(root), []string{"--root", "repo"}},
		"unclean root":  {root, []string{"--root", "../repo/"}},
		"absolute root": {t.TempDir(), []string{"--root", root}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(test.directory)
			arguments := slices.Concat([]string{"cite", "--ticket", "V1-1", "--commit", commit}, test.flags, []string{"checkout"})
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), append(arguments, "checkout/checkout.happy"), &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), "PASS ticket V1-1, 2 citation(s)") {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
			}
			stderr.Reset()
			if code := run(t.Context(), append(arguments, "checkout/none"), &stdout, &stderr); code != exitRefused || !strings.Contains(stderr.String(), "flow-citation-unknown: ticket V1-1 cites checkout/none") {
				t.Fatalf("exit %d, stderr %q", code, &stderr)
			}
		})
	}
}

// TestTINV1001HelpExampleWorks runs the example of the help text from the repository root.
func TestTINV1001HelpExampleWorks(t *testing.T) {
	_, text, _ := strings.Cut(usage, "example:\n  go run ./tools/tasks-contract ")
	example, _, ok := strings.Cut(text, "\n")
	if !ok {
		t.Fatal("the help text has no example")
	}
	t.Chdir("../..")
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), strings.Fields(example), &stdout, &stderr); code != exitOK {
		t.Fatalf("%s: exit %d, stderr %q", example, code, &stderr)
	}
}

func TestTINV1004PinnedCommitIsCompared(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*release)
		exit   int
		output string
	}{
		"match":     {func(*release) {}, exitOK, "PASS"},
		"no commit": {func(r *release) { r.pinCommit(strings.Repeat("1", 40)) }, exitNotRun, "NOT_RUN " + reasonPinCommit},
		"no checkout": {func(r *release) { r.repo = filepath.Join(r.repo, "absent") },
			exitNotRun, "NOT_RUN " + reasonPinCommit},
		"another origin": {func(r *release) { r.git("config", "remote.origin.url", "../corvint-tasks") },
			exitRefused, "REFUSE " + reasonOrigin},
		"other bytes": {func(r *release) {
			r.write(r.pinned().Files[0].Source, []byte("{}"))
			r.pinCommit(r.commit(""))
		}, exitRefused, "REFUSE " + reasonSchemaMismatch},
		"broken pin": {func(r *release) { r.contract.replace(pinFile, tasksRepository, "someone/corvint-tasks") },
			exitRefused, "REFUSE " + pinFile},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRelease(t)
			test.change(r)
			var stdout, stderr bytes.Buffer
			code := runPin(t.Context(), r.contract, r.repo, &stdout, &stderr)
			if code != test.exit || !strings.Contains(stdout.String()+stderr.String(), test.output) || (stdout.Len() > 0) != (code == exitOK) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
			}
		})
	}
}

func TestTINV1001OfficialOrigin(t *testing.T) {
	for origin, want := range map[string]bool{
		"git@github.com:Beamfall/corvint-tasks.git":               true,
		"ssh://git@github.com/beamfall/corvint-tasks.git":         true,
		"https://github.com/Beamfall/corvint-tasks":               true,
		"https://user@github.com/beamfall/corvint-tasks.git/":     true,
		"https://github.com/beamfall/corvint-tasks-fork":          false,
		"https://github.com/other/beamfall/corvint-tasks":         false,
		"https://github.com.example.test/beamfall/corvint-tasks":  false,
		"https://example.test/github.com/beamfall/corvint-tasks":  false,
		"https://example.test/@github.com/beamfall/corvint-tasks": false,
		"https://gist.github.com/beamfall/corvint-tasks":          false,
		"http://github.com/beamfall/corvint-tasks":                false,
		"/srv/beamfall/corvint-tasks":                             false,
		"":                                                        false,
	} {
		if officialOrigin.MatchString(origin) != want {
			t.Errorf("%q: official is not %v", origin, want)
		}
	}
}
