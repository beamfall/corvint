// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/plansnapshot"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/selectionpolicy"
	"github.com/Beamfall/corvint/internal/sessiontest"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// missPolicy is a selection policy holding one confirmed miss per runner.
func missPolicy(runners ...string) string {
	policy := selectionpolicy.Policy{Profile: selectionpolicy.Profile}
	for _, runner := range runners {
		policy.Misses = append(policy.Misses, selectionpolicy.Miss{
			ID: "seeded-" + runner, Runner: runner, Test: "example.test/m/b", Base: strings.Repeat("a", 40), Head: strings.Repeat("b", 40),
			Evidence: "seeded by this test", Reason: "the narrowed plan left out a test that fails at the head",
		})
	}
	raw, err := json.Marshal(policy)
	if err != nil {
		panic(err)
	}
	return string(raw) + "\n"
}

// commitPolicy commits body as the selection policy, or its removal when body
// is empty, and returns the new head.
func commitPolicy(t *testing.T, root, body string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
	if body == "" {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	affectedGit(t, root, "add", "-A")
	affectedGit(t, root, "commit", "-qm", "selection policy")
	return strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
}

// missFixture is a repository whose base commit holds policy and whose head
// changes package a, so only a is selected unless the policy widens the plan.
func missFixture(t *testing.T, policy string) (root, base, log string) {
	t.Helper()
	unsetSelection(t)
	root, _, log = sessionFixture(t, "pass")
	base = strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	if policy != "" {
		base = commitPolicy(t, root, policy)
	}
	if err := os.WriteFile(filepath.Join(root, "a/a.go"), []byte("package a\n\nfunc A() int { return 4 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	affectedGit(t, root, "commit", "-qam", "change a again")
	return root, base, log
}

func dryRunManifest(t *testing.T, root, base string) sessiontest.Manifest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "manifest.json")
	code, _, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--manifest", path)
	if code != 0 && code != 3 {
		t.Fatalf("test --dry-run: exit %d stderr %s", code, stderr)
	}
	return readManifest(t, path)
}

func readManifest(t *testing.T, path string) sessiontest.Manifest {
	t.Helper()
	manifest, _, err := sessiontest.ReadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func goUnits(manifest sessiontest.Manifest) []string {
	var units []string
	for _, unit := range manifest.Units {
		if strings.HasPrefix(unit.Unit, "go:") {
			units = append(units, unit.Unit)
		}
	}
	slices.Sort(units)
	return slices.Compact(units)
}

// RSP-V0-037, RSP-V0-015: a confirmed Go miss makes `corvint test` run every
// Go package. A miss of another runner, an owner rate alone and a repository
// without a policy leave the narrowed selection as it was.
func TestRSPV0037ConfirmedMissRunsEveryTestOfItsRunner(t *testing.T) {
	one, all := []string{"go:example.test/m/a"}, []string{"go:example.test/m/a", "go:example.test/m/b"}
	for name, c := range map[string]struct {
		policy string
		want   []string
		kill   string
	}{
		"no policy":   {"", one, ""},
		"rate only":   {`{"profile":"corvint-selection-policy/0","samplingRate":"0.1"}`, one, ""},
		"go miss":     {missPolicy(testid.Go), all, "confirmed miss seeded-go "},
		"jest miss":   {missPolicy(testid.Jest), one, "confirmed miss seeded-jest "},
		"unreadable":  {`{"profile":"corvint-selection-policy/0","mises":[]}`, all, selectionpolicy.Path + " cannot be read"},
		"not a file":  {"{", all, selectionpolicy.Path + " cannot be read"},
		"two runners": {missPolicy(testid.Go, testid.Vitest), all, "confirmed miss seeded-vitest "},
	} {
		t.Run(name, func(t *testing.T) {
			root, base, _ := missFixture(t, c.policy)
			manifest := dryRunManifest(t, root, base)
			if got := goUnits(manifest); !slices.Equal(got, c.want) {
				t.Errorf("Go units %v, want %v (reason %q)", got, c.want, manifest.Reason)
			}
			if (manifest.KillSwitch == "") != (c.kill == "") || !strings.Contains(manifest.KillSwitch, c.kill) {
				t.Errorf("killSwitch %q, want it to contain %q", manifest.KillSwitch, c.kill)
			}
		})
	}
}

// RSP-V0-037: a change can add a block and is widened by it, and cannot take
// away a block its base holds. The change after the removal narrows again.
func TestRSPV0037AChangeCannotClearItsOwnMiss(t *testing.T) {
	root, base, _ := missFixture(t, missPolicy(testid.Go))
	cleared := commitPolicy(t, root, "")
	if got := goUnits(dryRunManifest(t, root, base)); len(got) != 2 {
		t.Errorf("the change that removes the record narrowed itself: %v", got)
	}
	if err := os.WriteFile(filepath.Join(root, "a/a.go"), []byte("package a\n\nfunc A() int { return 5 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	affectedGit(t, root, "commit", "-qam", "later change")
	if got := goUnits(dryRunManifest(t, root, cleared)); len(got) != 1 {
		t.Errorf("the change after the removal is still widened: %v", got)
	}

	root, base, _ = missFixture(t, "")
	path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
	if err := os.WriteFile(path, []byte(missPolicy(testid.Go)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := goUnits(dryRunManifest(t, root, base)); len(got) != 2 {
		t.Errorf("an uncommitted record did not widen the plan: %v", got)
	}
}

// RSP-V0-038: every form of `corvint affected`, the review check and the path
// brief state the block, so no local reader is narrower than the plan CI runs.
func TestRSPV0038ConfirmedMissReachesEveryPlan(t *testing.T) {
	root, base, _ := missFixture(t, missPolicy(testid.Go))
	head := strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD"))
	for name, args := range map[string][]string{
		"compact": {"affected", "--base", base}, "full": {"affected", "--base", base, "--full"},
		"summary": {"affected", "--base", base, "--summary"}, "head": {"affected", "--base", base, "--head", head, "--full"},
		"by-path":    {"affected", "--by-path", "--path", "a/a.go"},
		"path brief": {"context", "--path", "a/a.go"},
	} {
		code, stdout, stderr := runCLI(t, append([]string{"--root", root}, args...)...)
		if code != 0 || !strings.Contains(stdout, killswitch.Reason) {
			t.Errorf("%s: exit %d, no block stated: %s\n%s", name, code, stdout, stderr)
		}
	}
	// No receipt covers the full set, so the review is INCOMPLETE and selects both packages.
	if code, body, stderr := review(t, root, base); code != 3 || body.Totals.Selected != 2 ||
		!strings.Contains(reviewInput(body, reviewcheck.InputPlan), "full-set-not-covered") || !strings.Contains(reviewInput(body, reviewcheck.InputPlan), killswitch.Reason) {
		t.Errorf("review: exit %d, no block stated: %+v\n%s", code, body, stderr)
	}
	code, stdout, stderr := runCLI(t, "--root", root, "affected", "--base", base, "--full")
	if code != 0 || !strings.Contains(stdout, `"scope":"UNKNOWN"`) || !strings.Contains(stdout, "example.test/m/b") ||
		!strings.Contains(stdout, selectionpolicy.Path+" turns its selection off") || strings.Contains(stdout, killswitch.Env+" turns") {
		t.Errorf("affected --full: exit %d %s %s", code, stdout, stderr)
	}
	code, stdout, stderr = runCLI(t, "--root", root, "watch", "--index", filepath.Join(t.TempDir(), "absent.idx"), "--once")
	if code != 2 || stdout != "" || !strings.Contains(stderr, killswitch.CodeActive) || !strings.Contains(stderr, "seeded-go") {
		t.Errorf("watch: exit %d stdout %s stderr %s", code, stdout, stderr)
	}
}

// RSP-V0-038, GHA-V1-009: CI's plan and the shard that runs it state the same
// block, and a shard refuses a plan that leaves it out.
func TestRSPV0038CIPlanAndShardHonourTheMiss(t *testing.T) {
	root, base, _ := missFixture(t, missPolicy(testid.Go))
	output, _ := ciPlanned(t, root, base)
	plan := ciDecoded(t, output)
	run, ok := plan.Find(testid.Go)
	if !ok || !run.Full || run.Selected != 2 || !strings.Contains(plan.KillSwitch, "seeded-go") {
		t.Fatalf("plan %+v", plan)
	}
	job := ciJob(root, base, output, output.Matrix.Include[0], filepath.Join(t.TempDir(), "receipt.json"))
	if code, _, stderr := runCLI(t, job...); code != 0 {
		t.Fatalf("shard of the widened plan: exit %d %s", code, stderr)
	}
	t.Setenv(killswitch.Env, "full:jest")
	if code, _, stderr := runCLI(t, job...); code != 2 || ciRefusal(t, stderr).Code != ciCodeKillSwitchMismatch {
		t.Fatalf("shard under a later switch: exit %d %s", code, stderr)
	}

	unsetSelection(t)
	root, base, _ = missFixture(t, "")
	output, _ = ciPlanned(t, root, base)
	path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
	if err := os.WriteFile(path, []byte(missPolicy(testid.Go)), 0o644); err != nil {
		t.Fatal(err)
	}
	job = ciJob(root, base, output, output.Matrix.Include[0], filepath.Join(t.TempDir(), "receipt.json"))
	if code, _, stderr := runCLI(t, job...); code != 2 {
		t.Fatalf("shard with an unplanned record: exit %d %s", code, stderr)
	}
}

// savesAfterPlan is a watch's input of two saves; the second comes only after
// the first plan was printed and between has run.
type savesAfterPlan struct {
	planned chan struct{}
	between func()
	reads   int
}

func (s *savesAfterPlan) Read(into []byte) (int, error) {
	switch s.reads++; s.reads {
	case 1:
		return copy(into, "save\n"), nil
	case 2:
		<-s.planned
		s.between()
		return copy(into, "save\n"), nil
	}
	return 0, io.EOF
}

type planNotice struct {
	text    bytes.Buffer
	planned chan struct{}
}

func (p *planNotice) Write(raw []byte) (int, error) {
	if p.text.Len() == 0 {
		close(p.planned)
	}
	return p.text.Write(raw)
}

// RSP-V0-037: a miss recorded while watch runs ends the session at the next
// save, before another narrowed plan.
func TestRSPV0037ConfirmedMissEndsARunningWatch(t *testing.T) {
	root, index := watchModule(t)
	planned := make(chan struct{})
	path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
	saves := &savesAfterPlan{planned: planned, between: func() {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(path, []byte(missPolicy(testid.Go)), 0o644); err != nil {
			t.Error(err)
		}
	}}
	stdout, stderr := &planNotice{planned: planned}, bytes.Buffer{}
	code := runContext(t.Context(), []string{"--root", root, "watch", "--index", index, "--events-stdin", "--dry-run", "--packages", "p"}, saves, stdout, &stderr)
	got := watchEvents(t, stdout.text.String())
	if code != 2 || len(got) != 2 || got[0].Kind != "plan" || got[1].Kind != "error" || !strings.Contains(stderr.String(), killswitch.CodeActive) || !strings.Contains(stderr.String(), "confirmed miss seeded-go") {
		t.Fatalf("exit %d events %+v stderr %s", code, got, stderr.String())
	}
}

// RSP-V0-037: a base this repository lacks keeps the planner's own answer. The
// affected refusal stays the one document on stderr, and test runs everything
// for its own reason; neither hides a miss the checkout holds.
func TestRSPV0037AbsentBaseKeepsThePlannersAnswer(t *testing.T) {
	absent := strings.Repeat("0", 40)
	for name, policy := range map[string]string{"no policy": "", "go miss": missPolicy(testid.Go)} {
		t.Run(name, func(t *testing.T) {
			root, _, _ := missFixture(t, policy)
			code, stdout, stderr := runCLI(t, "--root", root, "affected", "--base", absent)
			var refusal struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal([]byte(stderr), &refusal); err != nil || code != 2 || stdout != "" || refusal.Code != "unsupported-affected-revision" {
				t.Errorf("affected: exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			manifest := dryRunManifest(t, root, absent)
			if manifest.Scope != sessiontest.ScopeFull || strings.Contains(manifest.KillSwitch, "cannot be read") ||
				strings.Contains(manifest.KillSwitch, "seeded-go") != (policy != "") {
				t.Errorf("test: scope %s killSwitch %q reason %q", manifest.Scope, manifest.KillSwitch, manifest.Reason)
			}
		})
	}
}

// RSP-V0-037: a snapshot plan reads the policy at the base the snapshot pins,
// so the change that removes a record does not narrow its own plan.
func TestRSPV0037SnapshotReadsThePolicyAtItsBase(t *testing.T) {
	root, base, _ := missFixture(t, missPolicy(testid.Go))
	head := commitPolicy(t, root, "")
	paths := []string{selectionpolicy.Path, "a/a.go"}
	raw, err := json.Marshal(plansnapshot.Receipt{Schema: plansnapshot.Schema, Base: base, Commit: head,
		Tree: strings.TrimSpace(affectedGit(t, root, "rev-parse", "HEAD^{tree}")), Paths: paths, Digest: plansnapshot.PathDigest(paths)})
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(name, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCLI(t, "--root", root, "affected", "--snapshot", name, "--full")
	if code != 0 || !strings.Contains(stdout, "confirmed miss seeded-go") || !strings.Contains(stderr, "KILL-SWITCH") {
		t.Fatalf("exit %d stdout %s stderr %s", code, stdout, stderr)
	}
}
