// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/runevidence"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testduration"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
	"github.com/Beamfall/corvint/internal/testsupport"
)

// stubEnv makes the test binary answer as `fault-harness verdict`: it copies
// the named verdict to --out, or prints a refusal when the name is "refuse".
const stubEnv = "NARROWING_MEASURE_STUB_VERDICT"

// TestMain detaches every git the tests spawn from the account's global and
// system configuration (testsupport.IsolateGit, V1-2635).
func TestMain(m *testing.M) {
	if name := os.Getenv(stubEnv); name != "" {
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Println("refused: results-digest-mismatch: stub")
			os.Exit(1)
		}
		if os.WriteFile(os.Args[len(os.Args)-1], data, 0o600) != nil {
			os.Exit(2)
		}
		os.Exit(1)
	}
	testsupport.IsolateGit()
	os.Exit(m.Run())
}

const (
	measuredCommit = "cccccccccccccccccccccccccccccccccccccccc"
	pinnedCommit   = "dddddddddddddddddddddddddddddddddddddddd"
)

// fixtureBarHash is the bar hash of every fixture report.
var fixtureBarHash = strings.Repeat("a", 64)

func ms(n int64) *int64 { return &n }

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func writeJSON(t *testing.T, name string, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, name, data)
}

// commitAll commits the whole tree at when. It writes the commit object
// itself, which fixes the committer date without an environment.
func commitAll(t *testing.T, root, subject string, when time.Time) string {
	t.Helper()
	git := func(args ...string) string {
		return strings.TrimSpace(testsupport.RunGit(t, "git", root, args...))
	}
	git("add", "-A")
	raw := "tree " + git("write-tree") + "\n"
	if parent := git("for-each-ref", "--format=%(objectname)", "refs/heads/main"); parent != "" {
		raw += "parent " + parent + "\n"
	}
	stamp := fmt.Sprintf("Fixture <fixture@example.invalid> %d +0000", when.Unix())
	raw += "author " + stamp + "\ncommitter " + stamp + "\n\n" + subject + "\n"
	head := git("hash-object", "-t", "commit", "-w", writeFile(t, filepath.Join(t.TempDir(), "commit"), []byte(raw)))
	git("update-ref", "refs/heads/main", head)
	return head
}

func newRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	testsupport.RunGit(t, "git", root, "init", "-q", "-b", "main")
	return root
}

func fixtureThresholds() thresholds {
	return thresholds{NarrowedPercent: 60, CostRatioPercent: 50, ExcludedPercent: 5, MinimumPullRequests: 100}
}

func fixtureList(count int) replayList {
	list := replayList{Profile: listProfile, Mode: modeWindow, Repository: "example/repo", PinSHA: pinnedCommit, Status: "OK", Found: count}
	for n := 1; n <= count; n++ {
		list.PullRequests = append(list.PullRequests, pullRequest{Number: n, BaseSHA: fmt.Sprintf("%040x", n), HeadSHA: fmt.Sprintf("%040x", 1000+n)})
	}
	return list
}

func goodProof() faultProof {
	return faultProof{Status: proofZeroMiss, Misses: []string{}, SuiteTests: 100, ExcludedTests: 1, PreregistrationSHA256: strings.Repeat("b", 64), FaultSetSHA256: strings.Repeat("f", 64)}
}

// fixtureUnit is one unit a fixture run executes.
type fixtureUnit struct {
	id   string
	time *int64
	tier string
}

// fixtureRun builds one manifest and its finished receipt.
func fixtureRun(t *testing.T, runner string, pull pullRequest, scope, kill string, units []fixtureUnit) (sessiontest.Manifest, sessiontest.Receipt) {
	t.Helper()
	source := sessiontest.SourceIdentity{Head: pull.HeadSHA, Paths: []sessiontest.PathDigest{}, Tree: pull.HeadSHA}
	sourceDigest, err := sessiontest.Digest(source)
	if err != nil {
		t.Fatal(err)
	}
	m := sessiontest.Manifest{
		Profile: sessiontest.ManifestProfile, RunnerProfile: sessiontest.ProfileLocal, Base: pull.BaseSHA, Checks: []string{}, Incomplete: []string{}, NoSuite: []string{},
		Producer: &sessiontest.Producer{Commit: measuredCommit, CommitState: "clean"}, Scope: scope, ShardCount: 1, Source: source, SourceDigest: sourceDigest,
		Units: []sessiontest.Unit{}, Reason: map[bool]string{true: "fixture-full"}[scope == sessiontest.ScopeFull],
	}
	if kill != "" {
		selection, err := killswitch.Parse(kill)
		if err != nil {
			t.Fatal(err)
		}
		m.KillSwitch = selection.Describe()
	}
	invocation := sessiontest.Invocation{Argv: []string{}, Env: []string{}, AdapterManifest: sessiontest.AdapterManifestProfile, ElapsedMilliseconds: 9999}
	for _, unit := range units {
		entry := sessiontest.Unit{Adapter: sessiontest.AdapterGo, Slice: sessiontest.SliceWhole, Unit: unit.id}
		if runner != testid.Go {
			entry.Adapter, entry.Slice = sessiontest.AdapterContract, runner+"@."
			invocation.Instance, invocation.Tier = runner+"@.", contract.TierFile
			if unit.tier != "" {
				invocation.Tier = unit.tier
			}
		}
		if strings.HasPrefix(unit.id, "declared:") {
			entry.Adapter, entry.Slice = sessiontest.AdapterDeclared, sessiontest.SliceWhole
			invocation.Instance, invocation.Tier = "", ""
		}
		invocation.Adapter = entry.Adapter
		m.Units = append(m.Units, entry)
		outcome := sessiontest.Outcome{Unit: entry.Unit, Slice: entry.Slice, Outcome: sessiontest.OutcomePass, DurationMs: unit.time}
		if unit.time != nil {
			outcome.DurationSource = testduration.SourceGo
		}
		invocation.Outcomes = append(invocation.Outcomes, outcome)
	}
	id, err := sessiontest.Digest(m)
	if err != nil {
		t.Fatal(err)
	}
	receipt := sessiontest.NewReceipt(m, id, 0, "fixture")
	receipt.Invocations = append(receipt.Invocations, invocation)
	return m, sessiontest.Finish(receipt, m)
}

// suiteUnits is ten units of 100 ms each.
func suiteUnits(runner string) []fixtureUnit {
	units := []fixtureUnit{}
	for n := range 10 {
		id := fmt.Sprintf("go:p%d", n)
		if runner != testid.Go {
			id = fmt.Sprintf("%s:tests/f%d", runner, n)
		}
		units = append(units, fixtureUnit{id: id, time: ms(100)})
	}
	return units
}

type evidenceDir struct {
	store     runevidence.Store
	manifests string
}

func newEvidenceDir(t *testing.T) evidenceDir {
	root := t.TempDir()
	return evidenceDir{store: runevidence.Store{Dir: filepath.Join(root, "evidence"), Keep: 10000}, manifests: filepath.Join(root, "manifests")}
}

type runPair struct {
	manifest sessiontest.Manifest
	receipt  sessiontest.Receipt
}

func pair(m sessiontest.Manifest, receipt sessiontest.Receipt) runPair { return runPair{m, receipt} }

func (d evidenceDir) add(t *testing.T, stored runPair) {
	t.Helper()
	m, receipt := stored.manifest, stored.receipt
	data, err := sessiontest.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	id, err := sessiontest.Digest(m)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(d.manifests, id+".json"), data)
	if data, err = sessiontest.Encode(receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := d.store.Append(data); err != nil {
		t.Fatal(err)
	}
}

func (d evidenceDir) load(t *testing.T) evidence {
	t.Helper()
	found, err := loadEvidence([]string{d.store.Dir}, []string{d.manifests}, measuredCommit)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// inMemory builds the evidence of a list where the first narrowed PRs select
// pick of the ten units and the rest run in full.
func inMemory(t *testing.T, runner string, list replayList, narrowed, pick int, change func(plan, full []fixtureUnit)) evidence {
	t.Helper()
	found := evidence{byHead: map[string][]recordedRun{}}
	add := func(m sessiontest.Manifest, receipt sessiontest.Receipt) {
		found.byHead[m.Source.Head] = append(found.byHead[m.Source.Head], recordedRun{manifest: m, receipts: []sessiontest.Receipt{receipt}, result: receipt.Result})
	}
	for at, pull := range list.PullRequests {
		plan, full, scope := suiteUnits(runner), suiteUnits(runner), sessiontest.ScopeFull
		if at < narrowed {
			plan, scope = plan[:pick], sessiontest.ScopeNarrowed
		}
		if change != nil {
			change(plan, full)
		}
		add(fixtureRun(t, runner, pull, sessiontest.ScopeFull, "full", full))
		add(fixtureRun(t, runner, pull, scope, "", plan))
	}
	return found
}

func measureFixture(runner string, list replayList, found evidence, proof faultProof) runnerReport {
	bar := loadedBar{barFile: barFile{Profile: barProfile, Status: statusFrozen, Thresholds: fixtureThresholds()}, SHA256: fixtureBarHash, FreezeCommit: "freeze"}
	return measureRunner(bar, barRunner{Runner: runner, Repository: list.Repository, PinSHA: list.PinSHA}, list, found, proof, measuredCommit)
}

func tool(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
