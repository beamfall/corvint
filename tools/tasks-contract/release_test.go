// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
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

// release is one Corvint release candidate that passes: a manifest, a corvint-tasks repository with
// the v1.0.0 tag and the record made at that tag.
type release struct {
	t                *testing.T
	manifest, record object
	contract         contractCopy
	corvint          fs.FS
	repo             string
	absent           string
}

func newRelease(t *testing.T) *release {
	t.Helper()
	r := &release{t: t, contract: copyContract(t), corvint: callerTree(), repo: t.TempDir()}
	r.manifest = object{"schema": manifestSchema, "binaries": object{"corvint": object{"version": "1.0.0-rc.5"}}, "compatibleTasks": "1.0.x"}
	r.git("init", "-q")
	for _, f := range vendoredContract(t).pin.Files {
		r.write(f.Source, r.contract.MapFS[f.File].Data)
	}
	commit := r.commit("v1.0.0")

	// The record fixture is the producer's own, corvint-tasks e0a57f1, internal/tasks/conformance/testdata/.
	// It is marked "fixture": true with made-up values; the tests clear the mark in memory only.
	raw, err := os.ReadFile("testdata/taskman-conformance-v1.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &r.record); err != nil {
		t.Fatal(err)
	}
	r.record["fixture"] = false
	r.record["tasks"].(object)["version"] = "1.0.0"
	r.record["tasks"].(object)["commit"] = commit
	return r
}

func (r *release) write(name string, raw []byte) {
	r.t.Helper()
	name = filepath.Join(r.repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *release) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", r.repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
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
	in := releaseInputs{contract: r.contract, corvint: r.corvint, tasksRepo: r.repo}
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
	at(rc.record, "tasks")["version"], at(rc.record, "tasks")["commit"] = "1.0.1-rc.2", commit
	if found := rc.check(); len(found) != 0 {
		t.Fatalf("a candidate paired with the newest candidate is refused: %v", found)
	}
}

// TestTINV1013ReleaseCheckNamesExemptions: a passing release check names each exempted use.
func TestTINV1013ReleaseCheckNamesExemptions(t *testing.T) {
	r := newRelease(t)
	tree := callerTree()
	tree["docs/A.md"].Data = []byte("`corvint-tasks queue snapshot`")
	r.corvint = tree
	in := r.inputs()
	in.exempt = map[string][]string{"docs/A.md": {"queue snapshot"}}
	var stdout, stderr bytes.Buffer
	if code := runReleaseCheck(t.Context(), in, &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), `EXEMPT docs/A.md calls the unlisted "corvint-tasks queue snapshot"`) {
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

		"record of another commit": {func(r *release) { at(r.record, "tasks")["commit"] = strings.Repeat("0", 40) },
			"the paired tag is v1.0.0", []string{reasonRecordStale}},
		"record of an older tag": {func(r *release) { r.commit("v1.0.1") }, "the paired tag is v1.0.1", []string{reasonRecordStale}},

		"record of another line": {func(r *release) { at(r.record, "tasks")["version"] = "1.1.0" }, `"1.1.0"`, []string{reasonVersionPair}},
		"another corvint line":   {func(r *release) { at(r.manifest, "binaries", "corvint")["version"] = "1.1.0" }, "corvint 1.1.0", []string{reasonVersionPair}},
		"another tasks line":     {func(r *release) { r.manifest["compatibleTasks"] = "1.1.x" }, `"1.1.x"`, []string{reasonVersionPair}},
		"unpaired manifest":      {func(r *release) { delete(r.manifest, "compatibleTasks") }, `corvint-tasks ""`, []string{reasonVersionPair}},

		"no tag": {func(r *release) { r.git("tag", "-d", "v1.0.0") }, "tag corvint-tasks before", []string{reasonTagMissing}},
		"stable corvint, candidate tag": {func(r *release) {
			at(r.manifest, "binaries", "corvint")["version"] = "1.0.0"
			r.git("tag", "-d", "v1.0.0")
			r.git("tag", "v1.0.0-rc.1")
		}, "tag corvint-tasks before", []string{reasonTagMissing}},
		"no repository": {func(r *release) { r.repo = filepath.Join(r.repo, "absent") }, "git tag", []string{reasonRepository}},

		"no manifest":      {func(r *release) { r.absent = "manifest" }, "manifest", []string{reasonManifestInvalid}},
		"another manifest": {func(r *release) { r.manifest["schema"] = "other/1" }, "want schema", []string{reasonManifestInvalid}},

		"record of other schemas": {func(r *release) { first(r.record, "contract")["sha256"] = strings.Repeat("0", 64) },
			"taskman-ticket-v1.schema.json is", []string{reasonSchemaMismatch}},
		"tag with other schemas": {func(r *release) {
			r.write(vendoredContract(r.t).pin.Files[0].Source, []byte("{}"))
			at(r.record, "tasks")["version"], at(r.record, "tasks")["commit"] = "1.0.1", r.commit("v1.0.1")
		}, "in corvint-tasks v1.0.1", []string{reasonSchemaMismatch}},
		"tag without a schema": {func(r *release) {
			r.git("rm", "-q", vendoredContract(r.t).pin.Files[0].Source)
			at(r.record, "tasks")["version"], at(r.record, "tasks")["commit"] = "1.0.1", r.commit("v1.0.1")
		}, "is not in corvint-tasks v1.0.1", []string{reasonSchemaMismatch}},
		"changed vendored copy": {func(r *release) { r.contract.replace(commandsFile, "{", "{ ") },
			"does not verify", []string{reasonSchemaMismatch}},

		"unlisted command": {func(r *release) {
			tree := callerTree()
			tree["README.md"].Data = []byte("`corvint-tasks queue snapshot`")
			r.corvint = tree
		}, "queue snapshot", []string{reasonCommandUnlisted}},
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
