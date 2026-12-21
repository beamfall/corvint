package releasecandidate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type readinessFixture struct {
	candidate, source, evidence, commit, tree string
}

// newReadinessFixture binds a 1.0.0-rc.1 Core-only candidate to a one-commit
// source root carrying goMod, with the host toolchain probe pinned.
func newReadinessFixture(t *testing.T, goMod string) readinessFixture {
	t.Helper()
	return newReadinessFixtureVersion(t, goMod, firstStableCandidate)
}

// newReadinessFixtureVersion is newReadinessFixture for another version.
func newReadinessFixtureVersion(t *testing.T, goMod, version string) readinessFixture {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("host probe fixture requires a POSIX shell")
	}
	source := readinessSource(t, version, goMod)
	commit, tree := readinessGit(t, source, "rev-parse", "HEAD"), readinessGit(t, source, "rev-parse", "HEAD^{tree}")
	versionOutput := "Corvint " + version + " (build 1)"
	hostProgram := "#!/bin/sh\nprintf '%s\\n' '" + versionOutput + "'\n"
	isHost := func(target coreTarget) bool { return target.GOOS == runtime.GOOS && target.GOARCH == runtime.GOARCH }
	coreBinary := func(target coreTarget) []byte {
		if isHost(target) {
			return []byte(hostProgram)
		}
		return []byte("binary-" + target.GOOS + "-" + target.GOARCH)
	}
	hostArchive := coreScriptArchive(t, runtime.GOOS+"_"+runtime.GOARCH, hostProgram)
	coreArchive := func(target coreTarget) []byte {
		if isHost(target) {
			return hostArchive
		}
		return []byte("archive-" + target.ArchiveName)
	}
	previousCore, previousProbe := verifyCoreBinary, goToolchainProbe
	verifyCoreBinary = func(_ []byte, target coreTarget, _ string) ([]byte, error) { return coreBinary(target), nil }
	goToolchainProbe = func(context.Context, string) (string, error) { return pinnedToolchain, nil }
	t.Cleanup(func() { verifyCoreBinary, goToolchainProbe = previousCore, previousProbe })
	candidate := coreOnlyCandidateFixture(t, versionOutput, commit, tree, coreBinary, coreArchive, func(files map[string][]byte, _ map[string]string, manifest *Manifest, _ *Qualification) {
		manifest.Version, manifest.BuildNumber = version, "1"
		files["README.md"] = []byte(candidateReadme(version))
	})
	return readinessFixture{candidate: candidate, source: source, evidence: canonicalTemp(t), commit: commit, tree: tree}
}

func readinessSource(t *testing.T, version, goMod string) string {
	t.Helper()
	source := canonicalTemp(t)
	readinessGit(t, source, "init", "-q")
	for name, content := range map[string]string{"VERSION": version + "\n", "go.mod": goMod} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	readinessGit(t, source, "add", "VERSION", "go.mod")
	readinessGit(t, source, "commit", "-q", "-m", "fixture")
	return source
}

func readinessGit(t *testing.T, source string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-C", source}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", arguments, err, out)
	}
	return strings.TrimSpace(string(out))
}

const cleanGoMod = "module example.invalid/core\n\ngo 1.27.5\n"

func (f readinessFixture) build(t *testing.T, evidence map[string]ReadinessEvidence) (*ReadinessRecord, []byte) {
	t.Helper()
	record, raw, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: f.candidate, SourceRoot: f.source, Evidence: evidence})
	if err != nil {
		t.Fatalf("readiness record refused: %v", err)
	}
	return record, raw
}

func (f readinessFixture) file(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(f.evidence, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// unchangedDirectory pins directory's mtime to a fixed past time and returns a
// check that its listing and mtime are unchanged. A file created and removed
// there moves the mtime even when the test runs as root, which ignores modes.
func unchangedDirectory(t *testing.T, directory string) func() {
	t.Helper()
	past := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(directory, past, past); err != nil {
		t.Fatal(err)
	}
	listing := directoryListing(t, directory)
	return func() {
		t.Helper()
		info, err := os.Stat(directory)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(past) || directoryListing(t, directory) != listing {
			t.Fatalf("%s was written: its mtime or listing changed", directory)
		}
	}
}

func directoryListing(t *testing.T, directory string) string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names strings.Builder
	for _, entry := range entries {
		names.WriteString(entry.Name() + "\n")
	}
	return names.String()
}

// swapBeforeOpen runs swap after WriteReadinessRecord resolves the output
// directory and before it opens it.
func swapBeforeOpen(t *testing.T, swap func() error) {
	t.Helper()
	previous := openOutputDirectory
	t.Cleanup(func() { openOutputDirectory = previous })
	openOutputDirectory = func(directory string) (*os.Root, error) {
		if err := swap(); err != nil {
			return nil, err
		}
		return previous(directory)
	}
}

func readinessRowByID(record *ReadinessRecord, id string) ReadinessRow {
	for _, row := range record.Rows {
		if row.ID == id {
			return row
		}
	}
	return ReadinessRow{}
}

func index(record *ReadinessRecord, id string) int {
	for position, row := range record.Rows {
		if row.ID == id {
			return position
		}
	}
	return -1
}

func resealReadiness(t *testing.T, record ReadinessRecord, mutate func(*ReadinessRecord)) []byte {
	t.Helper()
	mutate(&record)
	raw, err := canonicalJSON(record)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSRRV1001CanonicalClosedRecord(t *testing.T) {
	t.Run("SRR-V1-001 record is one canonical closed document", testSRRV1001CanonicalClosedRecord)
}

func testSRRV1001CanonicalClosedRecord(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, raw := fixture.build(t, nil)
	if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, nil); err != nil || record.Profile != readinessProfile {
		t.Fatalf("canonical record refused: %v", err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		t.Fatal(err)
	}
	for name, mutated := range map[string][]byte{
		"non-canonical": compact.Bytes(),
		"unknown field": bytes.Replace(raw, []byte(`"profile"`), []byte(`"extra": 1, "profile"`), 1),
		"trailing":      append(append([]byte(nil), raw...), []byte("{}\n")...),
		"profile":       resealReadiness(t, *record, func(r *ReadinessRecord) { r.Profile = "corvint-stable-readiness-record/0" }),
	} {
		if _, err := VerifyReadinessRecord(t.Context(), mutated, fixture.candidate, nil); err == nil {
			t.Fatalf("%s record admitted", name)
		}
	}
}

func TestSRRV1002IdentityBindsSourceRoot(t *testing.T) {
	t.Run("SRR-V1-002 identity is re-derived from the verified candidate and source root", testSRRV1002IdentityBindsSourceRoot)
}

func testSRRV1002IdentityBindsSourceRoot(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	want := ReadinessIdentity{Version: firstStableCandidate, Tag: "v1.0.0-rc.1", BuildNumber: "1", GoVersion: pinnedToolchain, Commit: fixture.commit, Tree: fixture.tree}
	if record.Identity != want {
		t.Fatalf("identity = %#v, want %#v", record.Identity, want)
	}
	other := readinessSource(t, "1.0.0-rc.2", cleanGoMod)
	if _, _, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: other}); err == nil {
		t.Fatal("source root without the candidate commit admitted")
	}
	for name, mutate := range map[string]func(*ReadinessRecord){
		"build number": func(r *ReadinessRecord) { r.Identity.BuildNumber = "2" },
		"commit":       func(r *ReadinessRecord) { r.Identity.Commit = strings.Repeat("1", 40) },
		"tree":         func(r *ReadinessRecord) { r.Identity.Tree = strings.Repeat("2", 40) },
	} {
		if _, err := VerifyReadinessRecord(t.Context(), resealReadiness(t, *record, mutate), fixture.candidate, nil); err == nil {
			t.Fatalf("record with a foreign %s admitted", name)
		}
	}
}

func TestSRRV1003CoreBindsVerifiedCandidate(t *testing.T) {
	t.Run("SRR-V1-003 core digests come from the verified candidate only", testSRRV1003CoreBindsVerifiedCandidate)
}

func testSRRV1003CoreBindsVerifiedCandidate(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	sums, err := os.ReadFile(filepath.Join(fixture.candidate, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if record.Core.CandidateProfile != coreManifestProfile || record.Core.ChecksumsSHA256 != digest(sums) || record.Core.Reproducibility != "PASS" || len(record.Core.Archives) != len(shippedCoreArchives) {
		t.Fatalf("unexpected core binding %#v", record.Core)
	}
	for _, archive := range record.Core.Archives {
		if archive.Role != "core-archive" || !strings.HasPrefix(archive.Path, "core/") {
			t.Fatalf("unexpected archive row %#v", archive)
		}
	}
	tampered := resealReadiness(t, *record, func(r *ReadinessRecord) {
		r.Core.Archives = append([]Asset(nil), r.Core.Archives...)
		r.Core.Archives[0].SHA256 = strings.Repeat("0", 64)
	})
	if _, err := VerifyReadinessRecord(t.Context(), tampered, fixture.candidate, nil); err == nil {
		t.Fatal("record with a foreign archive digest admitted")
	}
}

func TestSRRV1004StoreReleaseBothOrNeither(t *testing.T) {
	t.Run("SRR-V1-004 store release binding records both fields or neither", testSRRV1004StoreReleaseBothOrNeither)
}

func testSRRV1004StoreReleaseBothOrNeither(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	candidateSHA256 := strings.Repeat("a", 64)
	record, raw, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, StoreReleaseID: "v1-0", StoreCandidateSHA256: candidateSHA256})
	if err != nil || record.StoreRelease == nil || *record.StoreRelease != (ReadinessStoreRelease{ReleaseID: "v1-0", CandidateSHA256: candidateSHA256}) {
		t.Fatalf("store binding not recorded: %#v %v", record, err)
	}
	if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, nil); err != nil {
		t.Fatalf("store-bound record refused: %v", err)
	}
	empty := resealReadiness(t, *record, func(r *ReadinessRecord) { r.StoreRelease = &ReadinessStoreRelease{} })
	if _, err := VerifyReadinessRecord(t.Context(), empty, fixture.candidate, nil); err == nil {
		t.Fatal("empty non-null store binding admitted")
	}
	for _, options := range []ReadinessOptions{{StoreReleaseID: "v1-0"}, {StoreCandidateSHA256: candidateSHA256}, {StoreReleaseID: "V1 0", StoreCandidateSHA256: candidateSHA256}} {
		options.CandidateDirectory, options.SourceRoot = fixture.candidate, fixture.source
		if _, _, err := BuildReadinessRecord(t.Context(), options); err == nil {
			t.Fatalf("partial store binding %#v admitted", options)
		}
	}
}

func TestSRRV1005MissingEvidenceIsNotRun(t *testing.T) {
	t.Run("SRR-V1-005 closed row catalogue records missing evidence as NOT_RUN or FALLBACK", testSRRV1005MissingEvidenceIsNotRun)
}

func testSRRV1005MissingEvidenceIsNotRun(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	if len(record.Rows) != len(readinessCatalogue) {
		t.Fatalf("rows = %d, want %d", len(record.Rows), len(readinessCatalogue))
	}
	for index, row := range record.Rows {
		if row.ID != readinessCatalogue[index].id || row.SHA256 != "" || (row.Status != "NOT_RUN" && row.Status != "FALLBACK") || (row.Decision == "" && row.Reason == "") {
			t.Fatalf("row without evidence is not an explained NOT_RUN/FALLBACK: %#v", row)
		}
	}
	for name, mutate := range map[string]func(*ReadinessRecord){
		"reordered":  func(r *ReadinessRecord) { r.Rows = append([]ReadinessRow{r.Rows[1], r.Rows[0]}, r.Rows[2:]...) },
		"duplicated": func(r *ReadinessRecord) { r.Rows = append([]ReadinessRow{r.Rows[0], r.Rows[0]}, r.Rows[2:]...) },
		"truncated":  func(r *ReadinessRecord) { r.Rows = r.Rows[1:] },
	} {
		if _, err := VerifyReadinessRecord(t.Context(), resealReadiness(t, *record, mutate), fixture.candidate, nil); err == nil {
			t.Fatalf("%s row catalogue admitted", name)
		}
	}
	for _, id := range []string{"gate/unknown", "owner/tag"} {
		if _, _, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: map[string]ReadinessEvidence{id: {Status: "NOT_RUN", Reason: "operator"}}}); err == nil {
			t.Fatalf("operator evidence for %s admitted", id)
		}
	}
}

func TestSRRV1006EvidenceDigestsReverified(t *testing.T) {
	t.Run("SRR-V1-006 status grammar and evidence digests are recomputed from operator files", testSRRV1006EvidenceDigestsReverified)
}

func testSRRV1006EvidenceDigestsReverified(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	log := fixture.file(t, "full-gate.log", "make gate: ok\n")
	record, raw := fixture.build(t, map[string]ReadinessEvidence{"gate/full-gate": {Status: "PASS", Path: log}})
	if row := readinessRowByID(record, "gate/full-gate"); row.Status != "PASS" || row.SHA256 != digest([]byte("make gate: ok\n")) {
		t.Fatalf("full-gate row = %#v", row)
	}
	if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, map[string]string{"gate/full-gate": log}); err != nil {
		t.Fatalf("reproducible evidence refused: %v", err)
	}
	extra := fixture.file(t, "extra.log", "extra\n")
	for name, evidence := range map[string]map[string]string{
		"missing": nil,
		"extra":   {"gate/full-gate": log, "gate/interop-gate": extra},
		"changed": {"gate/full-gate": extra},
	} {
		if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, evidence); err == nil {
			t.Fatalf("%s evidence admitted", name)
		}
	}
	for name, supplied := range map[string]ReadinessEvidence{
		"PASS without file":     {Status: "PASS"},
		"NOT_RUN with file":     {Status: "NOT_RUN", Path: log, Reason: "operator"},
		"unexplained NOT_RUN":   {Status: "NOT_RUN"},
		"FALLBACK on gate row":  {Status: "FALLBACK", Reason: "operator"},
		"malformed decision id": {Status: "NOT_RUN", Decision: "420"},
		"unknown status":        {Status: "SKIPPED", Reason: "operator"},
	} {
		if _, _, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: map[string]ReadinessEvidence{"gate/interop-gate": supplied}}); err == nil {
			t.Fatalf("%s admitted", name)
		}
	}
}

func TestSRRV1007PlatformRowsFallBackWithoutNativeEvidence(t *testing.T) {
	t.Run("SRR-V1-007 platform rows stay FALLBACK until native lifecycle evidence is supplied", testSRRV1007PlatformRowsFallBackWithoutNativeEvidence)
}

func testSRRV1007PlatformRowsFallBackWithoutNativeEvidence(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	for id, decision := range map[string]string{"platform/darwin-arm64/lifecycle": "", "platform/darwin-arm64/host-lifecycle": "", "platform/linux-amd64/lifecycle": readinessDecision, "platform/linux-amd64/host-lifecycle": readinessDecision} {
		if row := readinessRowByID(record, id); row.Status != "FALLBACK" || row.Decision != decision {
			t.Fatalf("%s = %#v", id, row)
		}
	}
	for name, supplied := range map[string]map[string]ReadinessEvidence{
		"platform NOT_RUN":              {"platform/darwin-arm64/lifecycle": {Status: "NOT_RUN", Reason: "operator"}},
		"linux FALLBACK without 0420":   {"platform/linux-amd64/lifecycle": {Status: "FALLBACK", Reason: "operator"}},
		"linux FALLBACK other decision": {"platform/linux-amd64/lifecycle": {Status: "FALLBACK", Decision: "0419"}},
	} {
		if _, _, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: supplied}); err == nil {
			t.Fatalf("builder admitted %s", name)
		}
	}
	for name, mutate := range map[string]func(*ReadinessRecord){
		"platform NOT_RUN":            func(r *ReadinessRecord) { r.Rows[index(r, "platform/darwin-arm64/lifecycle")].Status = "NOT_RUN" },
		"linux FALLBACK without 0420": func(r *ReadinessRecord) { r.Rows[index(r, "platform/linux-amd64/lifecycle")].Decision = "" },
	} {
		forged := resealReadiness(t, *record, func(r *ReadinessRecord) {
			r.Rows = append([]ReadinessRow(nil), r.Rows...)
			mutate(r)
		})
		if _, err := VerifyReadinessRecord(t.Context(), forged, fixture.candidate, nil); err == nil {
			t.Fatalf("verifier admitted %s", name)
		}
	}
	hosted := fixture.file(t, "linux-amd64-host-lifecycle.json", "{\"runner\":\"ubuntu-24.04\"}\n")
	record, raw := fixture.build(t, map[string]ReadinessEvidence{"platform/linux-amd64/host-lifecycle": {Status: "PASS", Path: hosted}})
	if row := readinessRowByID(record, "platform/linux-amd64/host-lifecycle"); row.Status != "PASS" {
		t.Fatalf("hosted evidence not recorded: %#v", row)
	}
	if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, map[string]string{"platform/linux-amd64/host-lifecycle": hosted}); err != nil {
		t.Fatalf("hosted platform evidence refused: %v", err)
	}
}

func TestSRRV1008VulnerabilityRuleIsRequireFreeAndPinnedToolchain(t *testing.T) {
	t.Run("SRR-V1-008 vulnerability rule is require-free go.mod plus the pinned toolchain", testSRRV1008VulnerabilityRuleIsRequireFreeAndPinnedToolchain)
}

func testSRRV1008VulnerabilityRuleIsRequireFreeAndPinnedToolchain(t *testing.T) {
	if got := requireDirectives("module m\n// require x v1\nrequire y v1.0.0 // single\nrequire (\n\tz v1.0.0\n)\n"); got != 2 {
		t.Fatalf("require directives = %d, want 2", got)
	}
	if got := requireDirectives("module m\r\n\rrequire y v1.0.0\r\n"); got != 1 {
		t.Fatalf("carriage-return require directives = %d, want 1", got)
	}
	t.Setenv("GOTOOLCHAIN", "go1.99.0+path")
	if toolchain, err := probeLocalToolchain(t.Context(), t.TempDir()); err != nil || !strings.HasPrefix(toolchain, "go1.") {
		t.Fatalf("probe did not force the local toolchain: %q %v", toolchain, err)
	}
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	if record.Vulnerability != (ReadinessVulnerability{Decision: readinessDecision, RequireDirectives: 0, Toolchain: pinnedToolchain, Status: "PASS"}) {
		t.Fatalf("clean vulnerability = %#v", record.Vulnerability)
	}
	goToolchainProbe = func(context.Context, string) (string, error) { return "go1.27.2", nil }
	drifted, _ := fixture.build(t, nil)
	if drifted.Vulnerability.Status != "FAIL" || drifted.Vulnerability.Toolchain != "go1.27.2" {
		t.Fatalf("toolchain drift not FAIL: %#v", drifted.Vulnerability)
	}
	forged := resealReadiness(t, *drifted, func(r *ReadinessRecord) { r.Vulnerability.Status = "PASS" })
	if _, err := VerifyReadinessRecord(t.Context(), forged, fixture.candidate, nil); err == nil {
		t.Fatal("inconsistent vulnerability PASS admitted")
	}
	for _, admitted := range []string{"go1.27.5"} { // stage C, decision 0602
		goToolchainProbe = func(context.Context, string) (string, error) { return admitted, nil }
		if record, _ := fixture.build(t, nil); record.Vulnerability.Status != "PASS" || record.Vulnerability.Toolchain != admitted {
			t.Fatalf("admitted toolchain %s not PASS: %#v", admitted, record.Vulnerability)
		}
	}
	if vulnerabilityStatus(0, "go1.27.5", "go1.27.6") != "FAIL" || vulnerabilityStatus(0, "go1.27.5", "go1.27.5") != "PASS" || vulnerabilityStatus(0, "go1.27.4", "go1.27.4") != "FAIL" {
		t.Fatal("vulnerability rule does not bind the candidate toolchain to the admitted set")
	}
	goToolchainProbe = func(context.Context, string) (string, error) { return pinnedToolchain, nil }
	required := newReadinessFixture(t, cleanGoMod+"\nrequire example.invalid/dep v1.0.0\n")
	record, _ = required.build(t, nil)
	if record.Vulnerability.Status != "FAIL" || record.Vulnerability.RequireDirectives != 1 {
		t.Fatalf("require directive not FAIL: %#v", record.Vulnerability)
	}
}

func TestSRRV1009PolicyRowsFollowDecision0420(t *testing.T) {
	t.Run("SRR-V1-009 rc.1, rc.2 and 1.0.0 signing and native performance rows are fixed by decisions 0420 and 0433", testSRRV1009PolicyRowsFollowDecision0420)
}

func testSRRV1009PolicyRowsFollowDecision0420(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	signing, performance := readinessRowByID(record, "policy/signing"), readinessRowByID(record, "policy/native-performance")
	if signing.Status != "NOT_RUN" || signing.Decision != readinessDecision || !strings.HasPrefix(signing.Reason, "No signing") || performance.Status != "NOT_RUN" || performance.Decision != readinessDecision {
		t.Fatalf("policy rows = %#v %#v", signing, performance)
	}
	if _, _, err := BuildReadinessRecord(t.Context(), ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: map[string]ReadinessEvidence{"policy/signing": {Status: "PASS", Path: fixture.file(t, "sig", "sig\n")}}}); err == nil {
		t.Fatal("rc.1 signing override admitted")
	}
	for _, version := range []string{"1.0.0-rc.2", "1.0.0"} {
		rows, err := readinessRows(readinessRules(version), nil)
		if err != nil || rows[12].ID != "policy/signing" || rows[12].Status != "NOT_RUN" || rows[12].Decision != "0433" || !strings.HasPrefix(rows[12].Reason, "No signing") {
			t.Fatalf("%s signing row not fixed by decision 0433: %#v %v", version, rows, err)
		}
		if _, err := readinessRows(readinessRules(version), map[string]ReadinessEvidence{"policy/signing": {Status: "NOT_RUN", Decision: "0421", Reason: "selection pending"}}); err == nil {
			t.Fatalf("%s signing override admitted", version)
		}
	}
	later, err := readinessRows(readinessRules("1.0.1"), map[string]ReadinessEvidence{"policy/signing": {Status: "NOT_RUN", Decision: "0421", Reason: "selection pending"}})
	if err != nil || later[12].ID != "policy/signing" || later[12].Decision != "0421" {
		t.Fatalf("later signing selection not operator-owned: %#v %v", later, err)
	}
}

func TestSRRV1010OwnerActionsStayNotRun(t *testing.T) {
	t.Run("SRR-V1-010 tag, publication and promotion stay NOT_RUN subsequent owner actions", testSRRV1010OwnerActionsStayNotRun)
}

func testSRRV1010OwnerActionsStayNotRun(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	record, _ := fixture.build(t, nil)
	for _, id := range []string{"owner/tag", "owner/publication", "owner/promotion", "owner/toolchain-security-review"} {
		if row := readinessRowByID(record, id); row.Status != "NOT_RUN" || !strings.HasPrefix(row.Reason, "subsequent owner action") {
			t.Fatalf("%s = %#v", id, row)
		}
	}
	tag := fixture.file(t, "tag.log", "tagged\n")
	forged := resealReadiness(t, *record, func(r *ReadinessRecord) {
		r.Rows = append([]ReadinessRow(nil), r.Rows...)
		r.Rows[len(r.Rows)-3] = ReadinessRow{ID: "owner/tag", Status: "PASS", SHA256: digest([]byte("tagged\n"))}
	})
	if _, err := VerifyReadinessRecord(t.Context(), forged, fixture.candidate, map[string]string{"owner/tag": tag}); err == nil {
		t.Fatal("record claiming a tag admitted")
	}
}

func TestSRRV1011BuildAndVerifyWriteNothing(t *testing.T) {
	t.Run("SRR-V1-011 building and verifying leave candidate, source and evidence unchanged", testSRRV1011BuildAndVerifyWriteNothing)
}

func TestSRRV1011SourceGitHasNoCredentialHelperOrTransport(t *testing.T) {
	t.Run("SRR-V1-011 source-root git reads run with no credential helper and no transport", testSRRV1011SourceGitHasNoCredentialHelperOrTransport)
}

func testSRRV1011SourceGitHasNoCredentialHelperOrTransport(t *testing.T) {
	source := readinessSource(t, firstStableCandidate, cleanGoMod)
	readinessGit(t, source, "config", "credential.helper", "store")
	options := Options{SourceRoot: source, Scratch: t.TempDir()}
	if helper, err := runSourceGit(t.Context(), options, "config", "--get", "credential.helper"); err != nil || helper != "" {
		t.Fatalf("effective credential helper %q, %v; want empty", helper, err)
	}
	if _, err := runSourceGit(t.Context(), options, "ls-remote", "file://"+source); err == nil {
		t.Fatal("source-root git read reached a file transport")
	}
}

func testSRRV1011BuildAndVerifyWriteNothing(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	log := fixture.file(t, "full-gate.log", "ok\n")
	snapshot := func() string {
		var listing strings.Builder
		for _, root := range []string{fixture.candidate, fixture.source, fixture.evidence} {
			err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				listing.WriteString(path + " " + info.Mode().String() + " " + info.ModTime().String() + "\n")
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		return listing.String()
	}
	before := snapshot()
	_, raw := fixture.build(t, map[string]ReadinessEvidence{"gate/full-gate": {Status: "PASS", Path: log}})
	if _, err := VerifyReadinessRecord(t.Context(), raw, fixture.candidate, map[string]string{"gate/full-gate": log}); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(); after != before {
		t.Fatalf("readiness build or verify wrote state:\n%s\n---\n%s", before, after)
	}
}

func TestSRRV1012EvidenceFileAndNoReplaceRecord(t *testing.T) {
	t.Run("SRR-V1-012 evidence file names each row, build refuses an existing output, verify refuses relabelled rows", testSRRV1012EvidenceFileAndNoReplaceRecord)
}

func testSRRV1012EvidenceFileAndNoReplaceRecord(t *testing.T) {
	fixture := newReadinessFixture(t, cleanGoMod)
	full := fixture.file(t, "full-gate.log", "make gate: ok\n")
	fixture.file(t, "interop.log", "interop: FAIL\n")
	tsv := fixture.file(t, "evidence.tsv", "gate/full-gate\tPASS\t"+full+"\t\t\ngate/interop-gate\tFAIL\tinterop.log\t\t\npolicy/rollback-exercise\tNOT_RUN\t\t\tscheduled after tagging\n")
	evidence, err := ReadReadinessEvidence(tsv)
	if err != nil {
		t.Fatal(err)
	}
	if got := evidence["gate/interop-gate"]; got.Status != "FAIL" || got.Path != filepath.Join(fixture.evidence, "interop.log") {
		t.Fatalf("relative evidence path not resolved against the evidence file: %#v", got)
	}
	for name, content := range map[string]string{
		"four fields":   "gate/full-gate\tPASS\t" + full + "\t\n",
		"duplicate row": "gate/full-gate\tPASS\t" + full + "\t\t\ngate/full-gate\tPASS\t" + full + "\t\t\n",
	} {
		if _, err := ReadReadinessEvidence(fixture.file(t, "bad.tsv", content)); err == nil {
			t.Fatalf("%s evidence file admitted", name)
		}
	}
	if empty, err := ReadReadinessEvidence(fixture.file(t, "empty.tsv", "")); err != nil || len(empty) != 0 {
		t.Fatalf("empty evidence file = %v, %v", empty, err)
	}
	crlf, err := ReadReadinessEvidence(fixture.file(t, "crlf.tsv", "policy/rollback-exercise\tNOT_RUN\t\t\tscheduled after tagging\r\n"))
	if err != nil || crlf["policy/rollback-exercise"].Reason != "scheduled after tagging" {
		t.Fatalf("CRLF line ending kept in the reason: %#v, %v", crlf, err)
	}
	for name, content := range map[string]string{
		"CRLF empty reason":     "policy/rollback-exercise\tNOT_RUN\t\t\t\r\n",
		"whitespace reason":     "policy/rollback-exercise\tNOT_RUN\t\t\t \n",
		"CRLF fallback no text": "platform/darwin-arm64/lifecycle\tFALLBACK\t\t\t\r\n",
		"zero-width reason":     "policy/rollback-exercise\tNOT_RUN\t\t\t\u200b\n",
		"NUL reason":            "policy/rollback-exercise\tNOT_RUN\t\t\t\x00\n",
		"escape reason":         "policy/rollback-exercise\tNOT_RUN\t\t\t\x1b[0m\n",
		"hangul filler reason":  "policy/rollback-exercise\tNOT_RUN\t\t\t\u3164\n",
		"PASS terminal title":   "gate/full-gate\tPASS\t" + full + "\t\tok\x1b]0;x\x07\n",
		"decided override":      "platform/darwin-arm64/lifecycle\tFALLBACK\t\t0420\t\u202eevil\n",
		"invalid UTF-8":         "policy/rollback-exercise\tNOT_RUN\t\t\tdeferred \xff\n",
		"line separator":        "policy/rollback-exercise\tNOT_RUN\t\t\tlater\u2028now\n",
		"private use":           "policy/rollback-exercise\tNOT_RUN\t\t\tlater\ue000\n",
		"noncharacter":          "policy/rollback-exercise\tNOT_RUN\t\t\tlater\ufffe\n",
		"variation selectors":   "policy/rollback-exercise\tNOT_RUN\t\t\thidden\U000E0100\U000E0101\n",
		"Persian non-joiner":    "policy/rollback-exercise\tNOT_RUN\t\t\t\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645\n",
	} {
		unexplained, err := ReadReadinessEvidence(fixture.file(t, "unexplained.tsv", content))
		if err != nil {
			t.Fatal(err)
		}
		options := ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: unexplained}
		if _, _, err := BuildReadinessRecord(t.Context(), options); err == nil {
			t.Fatalf("%s reason admitted", name)
		}
	}
	t.Run("relative PATH through a symlinked directory resolves .. as the kernel opens it", func(t *testing.T) {
		base := canonicalTemp(t)
		for directory, content := range map[string]string{filepath.Join(base, "runs", "shared"): "kernel\n", filepath.Join(base, "home", "shared"): "lexical\n"} {
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, "gate.log"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run, latest := filepath.Join(base, "runs", "run1"), filepath.Join(base, "home", "latest")
		if err := os.Mkdir(run, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(run, latest); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(run, "evidence.tsv"), []byte("gate/full-gate\tPASS\t../shared/gate.log\t\t\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		separator := string(filepath.Separator)
		built, err := ReadReadinessEvidence(filepath.Join(latest, "evidence.tsv"))
		if err != nil {
			t.Fatal(err)
		}
		verified, err := ReadReadinessEvidence(latest + separator + ".." + separator + "run1" + separator + "evidence.tsv")
		if err != nil {
			t.Fatal(err)
		}
		record, raw := fixture.build(t, built)
		if got := readinessRowByID(record, "gate/full-gate").SHA256; got != digest([]byte("kernel\n")) {
			t.Fatalf("evidence digest %s is not the file the kernel opens at %s", got, built["gate/full-gate"].Path)
		}
		recordPath := filepath.Join(base, "readiness.json")
		if err := os.WriteFile(recordPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyReadinessFile(t.Context(), recordPath, fixture.candidate, verified); err != nil {
			t.Fatalf("verify resolved %s differently from build: %v", verified["gate/full-gate"].Path, err)
		}
	})

	output := filepath.Join(canonicalTemp(t), "readiness.json")
	options := ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: fixture.source, Evidence: evidence}
	alias := filepath.Join(canonicalTemp(t), "alias")
	if err := os.Symlink(fixture.candidate, alias); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(canonicalTemp(t), "below")
	if err := os.Symlink(filepath.Join(fixture.source, ".git"), below); err != nil {
		t.Fatal(err)
	}
	upThroughLink := below + string(filepath.Separator) + ".." + string(filepath.Separator) + "readiness.json"
	for _, inside := range []string{filepath.Join(fixture.candidate, "readiness.json"), filepath.Join(fixture.source, "readiness.json"), filepath.Join(alias, "readiness.json"), upThroughLink} {
		if _, err := WriteReadinessRecord(t.Context(), options, inside); err == nil || !strings.Contains(err.Error(), "which build must not write") {
			t.Fatalf("output %s inside the candidate or source root admitted", inside)
		}
		if _, err := os.Lstat(inside); !os.IsNotExist(err) {
			t.Fatalf("refused output %s was written: %v", inside, err)
		}
	}
	t.Run("relative output from a symlinked working directory", func(t *testing.T) {
		t.Chdir(below)
		for _, inside := range []string{"readiness.json", filepath.Join("..", "readiness.json")} {
			if _, err := WriteReadinessRecord(t.Context(), options, inside); err == nil || !strings.Contains(err.Error(), "which build must not write") {
				t.Fatalf("output %s from a working directory below the source root admitted", inside)
			}
		}
		for _, written := range []string{filepath.Join(fixture.source, ".git", "readiness.json"), filepath.Join(fixture.source, "readiness.json")} {
			if _, err := os.Lstat(written); !os.IsNotExist(err) {
				t.Fatalf("refused output %s was written: %v", written, err)
			}
		}
	})
	t.Run("root spelled through a link or a case alias still guards it", func(t *testing.T) {
		linked := filepath.Join(canonicalTemp(t), "source")
		if err := os.Symlink(fixture.source, linked); err != nil {
			t.Fatal(err)
		}
		inside := filepath.Join(fixture.source, "readiness.json")
		cases := [][2]string{{linked, inside}}
		if upper := strings.ToUpper(fixture.source); upper != fixture.source {
			if _, err := os.Stat(upper); err == nil {
				cases = append(cases, [2]string{upper, inside}, [2]string{fixture.source, filepath.Join(upper, "readiness.json")})
			}
		}
		for _, c := range cases {
			spelled := ReadinessOptions{CandidateDirectory: fixture.candidate, SourceRoot: c[0], Evidence: evidence}
			if _, err := WriteReadinessRecord(t.Context(), spelled, c[1]); err == nil || !strings.Contains(err.Error(), "which build must not write") {
				t.Fatalf("output %s with the source root spelled %s = %v, want it refused as inside", c[1], c[0], err)
			}
			if _, err := os.Lstat(inside); !os.IsNotExist(err) {
				t.Fatalf("refused output %s was written: %v", inside, err)
			}
		}
	})
	t.Run("output leaving the source root through a link writes nothing there", func(t *testing.T) {
		outside := filepath.Join(canonicalTemp(t), "outside")
		if err := os.MkdirAll(filepath.Join(outside, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitDirectory := filepath.Join(fixture.source, ".git")
		escape := filepath.Join(gitDirectory, "escape")
		if err := os.Symlink(filepath.Join(outside, "sub"), escape); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Remove(escape) })
		t.Chdir(gitDirectory)
		unchanged := unchangedDirectory(t, gitDirectory)
		up := string(filepath.Separator) + ".." + string(filepath.Separator)
		for _, through := range []string{escape + up + "absolute.json", "escape" + up + "relative.json"} {
			if _, err := WriteReadinessRecord(t.Context(), options, through); err != nil {
				t.Fatalf("output %s outside both roots refused: %v", through, err)
			}
			if _, err := os.Stat(filepath.Join(outside, filepath.Base(through))); err != nil {
				t.Fatalf("record %s not written where the link leads: %v", through, err)
			}
		}
		unchanged()
	})
	t.Run("output through more links than the kernel follows is refused", func(t *testing.T) {
		base := canonicalTemp(t)
		target := filepath.Join(base, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		chain := target
		for number := range 64 {
			link := filepath.Join(base, "link"+strconv.Itoa(number))
			if err := os.Symlink(chain, link); err != nil {
				t.Fatal(err)
			}
			chain = link
		}
		if _, err := WriteReadinessRecord(t.Context(), options, filepath.Join(chain, "readiness.json")); !errors.Is(err, errOutputDirectory) {
			t.Fatalf("output through a 64-link chain = %v, want %v", err, errOutputDirectory)
		}
		if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
			t.Fatalf("refused output left %d entries where the chain leads: %v", len(entries), err)
		}
	})
	t.Run("directory swapped for a link into the source root during the build is not followed", func(t *testing.T) {
		base := canonicalTemp(t)
		swapped, moved := filepath.Join(base, "swapped"), filepath.Join(base, "moved")
		if err := os.Mkdir(swapped, 0o755); err != nil {
			t.Fatal(err)
		}
		unchanged := unchangedDirectory(t, fixture.source)
		previous := goToolchainProbe
		t.Cleanup(func() { goToolchainProbe = previous })
		goToolchainProbe = func(ctx context.Context, directory string) (string, error) {
			if err := os.Rename(swapped, moved); err != nil {
				return "", err
			}
			if err := os.Symlink(fixture.source, swapped); err != nil {
				return "", err
			}
			return previous(ctx, directory)
		}
		if _, err := WriteReadinessRecord(t.Context(), options, filepath.Join(swapped, "readiness.json")); err != nil {
			t.Fatalf("output checked outside both roots refused: %v", err)
		}
		if _, err := os.Stat(filepath.Join(moved, "readiness.json")); err != nil {
			t.Fatalf("record not written in the directory that was checked: %v", err)
		}
		unchanged()
	})
	t.Run("deep output directory is resolved without growing its path", func(t *testing.T) {
		deep := filepath.Join(append([]string{canonicalTemp(t)}, slices.Repeat([]string{"d"}, 400)...)...)
		if err := os.MkdirAll(deep, 0o755); err != nil {
			t.Fatal(err)
		}
		directory, err := physical(deep)
		if err != nil {
			t.Fatal(err)
		}
		if inside, err := within(directory, fixture.source); inside || err != nil {
			t.Fatalf("deep directory within the source root = %v, %v", inside, err)
		}
	})
	t.Run("output directory that does not resolve is named as spelled", func(t *testing.T) {
		base := canonicalTemp(t)
		file := filepath.Join(base, "file")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		separator := string(filepath.Separator)
		for spelled, cause := range map[string]string{filepath.Join(base, "missing") + separator: "does not resolve: ", file + separator: "does not resolve as a directory: it passes through a file"} {
			_, err := WriteReadinessRecord(t.Context(), ReadinessOptions{}, spelled+"readiness.json")
			if err == nil || !strings.Contains(err.Error(), "readiness record directory "+spelled+" "+cause) {
				t.Fatalf("unresolved output directory %s = %v, want it named with %q", spelled, err, cause)
			}
		}
	})
	t.Run("spelled link retargeted between resolving and opening is refused", func(t *testing.T) {
		base := canonicalTemp(t)
		checked, elsewhere, alias := filepath.Join(base, "checked"), filepath.Join(base, "elsewhere"), filepath.Join(base, "alias")
		for _, directory := range []string{checked, elsewhere} {
			if err := os.Mkdir(directory, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(checked, alias); err != nil {
			t.Fatal(err)
		}
		swapBeforeOpen(t, func() error { return errors.Join(os.Remove(alias), os.Symlink(elsewhere, alias)) })
		if _, err := WriteReadinessRecord(t.Context(), options, filepath.Join(alias, "readiness.json")); !errors.Is(err, errOutputDirectory) {
			t.Fatalf("output whose spelled link moved before opening = %v, want %v", err, errOutputDirectory)
		}
		for _, directory := range []string{checked, elsewhere} {
			if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
				t.Fatalf("refused output left %d entries in %s: %v", len(entries), directory, err)
			}
		}
	})
	t.Run("resolved directory swapped for a link below the source root before opening is refused", func(t *testing.T) {
		checked := filepath.Join(canonicalTemp(t), "checked")
		if err := os.Mkdir(checked, 0o755); err != nil {
			t.Fatal(err)
		}
		below := filepath.Join(fixture.source, ".git")
		swapBeforeOpen(t, func() error { return errors.Join(os.Rename(checked, checked+".moved"), os.Symlink(below, checked)) })
		if _, err := WriteReadinessRecord(t.Context(), options, filepath.Join(checked, "readiness.json")); !errors.Is(err, errOutputDirectory) {
			t.Fatalf("output directory swapped for a link before opening = %v, want %v", err, errOutputDirectory)
		}
		for _, written := range []string{filepath.Join(below, "readiness.json"), filepath.Join(checked+".moved", "readiness.json")} {
			if _, err := os.Lstat(written); !os.IsNotExist(err) {
				t.Fatalf("refused output %s was written: %v", written, err)
			}
		}
	})
	t.Run("ancestor swapped for a link into the source root before opening is refused", func(t *testing.T) {
		ancestor := filepath.Join(canonicalTemp(t), "ancestor")
		if err := os.MkdirAll(filepath.Join(ancestor, "objects"), 0o755); err != nil {
			t.Fatal(err)
		}
		gitDirectory := filepath.Join(fixture.source, ".git")
		swapBeforeOpen(t, func() error {
			return errors.Join(os.Rename(ancestor, ancestor+".moved"), os.Symlink(gitDirectory, ancestor))
		})
		if _, err := WriteReadinessRecord(t.Context(), options, filepath.Join(ancestor, "objects", "readiness.json")); err == nil || !strings.Contains(err.Error(), "which build must not write") {
			t.Fatalf("output whose ancestor was swapped for a link into the source root = %v, want it refused as inside", err)
		}
		for _, written := range []string{filepath.Join(gitDirectory, "objects", "readiness.json"), filepath.Join(ancestor+".moved", "objects", "readiness.json")} {
			if _, err := os.Lstat(written); !os.IsNotExist(err) {
				t.Fatalf("refused output %s was written: %v", written, err)
			}
		}
	})
	t.Run("temporary name already taken is skipped, not truncated", func(t *testing.T) {
		base := canonicalTemp(t)
		handle, err := os.OpenRoot(base)
		if err != nil {
			t.Fatal(err)
		}
		defer handle.Close()
		taken := filepath.Join(base, ".readiness.json.TAKEN")
		if err := os.WriteFile(taken, []byte("not ours\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		texts := []string{"TAKEN", "FRESH"}
		previous := temporaryText
		t.Cleanup(func() { temporaryText = previous })
		temporaryText = func() string {
			text := texts[0]
			texts = texts[1:]
			return text
		}
		if err := publishNoReplace(handle, "readiness.json", []byte("{}\n")); err != nil {
			t.Fatal(err)
		}
		if kept, err := os.ReadFile(taken); err != nil || string(kept) != "not ours\n" {
			t.Fatalf("file at a taken temporary name was used: %q, %v", kept, err)
		}
		if listing := directoryListing(t, base); listing != ".readiness.json.TAKEN\nreadiness.json\n" {
			t.Fatalf("directory holds %q, want the taken file and the record only", listing)
		}
	})
	t.Run("output name that cannot be published is refused before building", func(t *testing.T) {
		base := canonicalTemp(t)
		separator := string(filepath.Separator)
		longest := strings.Repeat("n", maxNameBytes-len(temporaryName("")))
		for _, output := range []string{"", base + separator, base + separator + ".", base + separator + "..", filepath.Join(base, longest+"n")} {
			if _, err := WriteReadinessRecord(t.Context(), ReadinessOptions{}, output); err == nil || !strings.Contains(err.Error(), "readiness record file name") {
				t.Fatalf("output %q = %v, want its file name refused before building", output, err)
			}
		}
		handle, err := os.OpenRoot(base)
		if err != nil {
			t.Fatal(err)
		}
		defer handle.Close()
		if err := errors.Join(outputName(longest), publishNoReplace(handle, longest, []byte("{}\n"))); err != nil {
			t.Fatalf("name whose temporary name is %d bytes refused: %v", maxNameBytes, err)
		}
		if err := linkFailure("readiness.json", syscall.ENOTSUP); errors.Is(err, os.ErrExist) || strings.Contains(err.Error(), "already exists") {
			t.Fatalf("link failure other than an existing file worded as one: %v", err)
		}
	})
	if _, err := VerifyContext(t.Context(), fixture.candidate); err != nil {
		t.Fatalf("refused output disturbed the candidate: %v", err)
	}
	if _, err := WriteReadinessRecord(t.Context(), options, output); err != nil {
		t.Fatal(err)
	}
	_, want := fixture.build(t, evidence)
	if written, err := os.ReadFile(output); err != nil || !bytes.Equal(written, want) {
		t.Fatalf("written record is not the canonical build: %v", err)
	}
	if _, err := WriteReadinessRecord(t.Context(), options, output); !errors.Is(err, os.ErrExist) || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("existing output = %v, want it refused as existing", err)
	}
	if entries, err := os.ReadDir(filepath.Dir(output)); err != nil || len(entries) != 1 {
		t.Fatalf("output directory holds %d entries, want only the record: %v", len(entries), err)
	}
	if written, err := os.ReadFile(output); err != nil || !bytes.Equal(written, want) {
		t.Fatalf("refused write changed the existing record: %v", err)
	}

	if _, err := VerifyReadinessFile(t.Context(), output, fixture.candidate, evidence); err != nil {
		t.Fatalf("record refused against its own evidence file: %v", err)
	}
	var record ReadinessRecord
	if err := json.Unmarshal(want, &record); err != nil {
		t.Fatal(err)
	}
	relabelled := resealReadiness(t, record, func(r *ReadinessRecord) { r.Rows[index(r, "gate/interop-gate")].Status = "PASS" })
	paths := map[string]string{"gate/full-gate": full, "gate/interop-gate": filepath.Join(fixture.evidence, "interop.log")}
	if _, err := VerifyReadinessRecord(t.Context(), relabelled, fixture.candidate, paths); err != nil {
		t.Fatalf("digest-only verification should admit the relabel this test guards: %v", err)
	}
	relabelledPath := filepath.Join(filepath.Dir(output), "relabelled.json")
	if err := os.WriteFile(relabelledPath, relabelled, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyReadinessFile(t.Context(), relabelledPath, fixture.candidate, evidence); err == nil {
		t.Fatal("FAIL evidence relabelled PASS was admitted")
	}
}
