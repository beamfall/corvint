// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/testsupport"
)

// history commits count merged PRs one hour apart, the last at fixtureDate,
// after two PRs from before the 12-month window and one unnumbered commit.
func history(t *testing.T, count int) (root, pin string) {
	t.Helper()
	root = newRepository(t)
	old := fixtureDate.AddDate(-1, 0, 0).Add(-time.Second)
	commitAll(t, root, "Old change (#1)", old.Add(-time.Hour))
	commitAll(t, root, "Merge pull request #2 from fork/branch", old)
	commitAll(t, root, "A direct push", fixtureDate.AddDate(0, -6, 0))
	for n := range count {
		pin = commitAll(t, root, fmt.Sprintf("Change %d (#%d)", n, 100+n), fixtureDate.Add(-time.Duration(count-1-n)*time.Hour))
	}
	return root, pin
}

func buildFixtureList(t *testing.T, args ...string) (int, replayList, string) {
	t.Helper()
	code, stdout, stderr := tool(append([]string{"list", "--repository", "example/repo"}, args...)...)
	var list replayList
	if stdout != "" {
		if err := json.Unmarshal([]byte(stdout), &list); err != nil {
			t.Fatal(err)
		}
		if _, err := decodeList([]byte(stdout)); err != nil {
			t.Fatalf("the tool refuses its own list: %v", err)
		}
	}
	return code, list, stderr
}

func TestNMSV1005ReplayListIsTheTwelveMonthWindow(t *testing.T) {
	root, pin := history(t, 101)
	code, list, stderr := buildFixtureList(t, "--root", root, "--pin", pin)
	if code != 0 || list.Status != "OK" || list.Found != 101 || len(list.PullRequests) != 101 || list.Unnumbered != 1 {
		t.Fatalf("exit %d, %s, found %d, kept %d, unnumbered %d: %s", code, list.Status, list.Found, len(list.PullRequests), list.Unnumbered, stderr)
	}
	newest := list.PullRequests[0]
	parent := strings.TrimSpace(testsupport.RunGit(t, "git", root, "rev-parse", pin+"^"))
	if newest.Number != 200 || newest.HeadSHA != pin || newest.BaseSHA != parent || list.From != "2025-12-01T12:00:00Z" {
		t.Fatalf("newest PR is %+v, window from %s", newest, list.From)
	}
	code, list, _ = buildFixtureList(t, "--root", root, "--pin", pin, "--limit", "100")
	if code != 0 || list.Found != 101 || len(list.PullRequests) != 100 || list.PullRequests[0].Number != 200 {
		t.Fatalf("--limit 100: exit %d, found %d, kept %d", code, list.Found, len(list.PullRequests))
	}
	if code, _, _ := buildFixtureList(t, "--root", root, "--pin", pin, "--limit", "99"); code != 2 {
		t.Fatalf("--limit 99 exits %d, want 2", code)
	}
}

func TestNMSV1005TooFewMergedPRsIsInvalid(t *testing.T) {
	root, pin := history(t, 80)
	code, list, _ := buildFixtureList(t, "--root", root, "--pin", pin)
	if code != 1 || list.Status != statusInvalid || list.Reason != "replay-source-too-small" || list.Found != 80 {
		t.Fatalf("exit %d, %s %q, found %d", code, list.Status, list.Reason, list.Found)
	}
	report := measureFixture("go", list, evidence{}, goodProof())
	if report.Status == statusPass {
		t.Fatal("a list that is too small passed")
	}
}

func TestNMSV1005ShallowHistoryIsRefused(t *testing.T) {
	root, pin := history(t, 3)
	shallow := filepath.Join(t.TempDir(), "clone")
	testsupport.RunGit(t, "git", root, "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(root), shallow)
	code, _, stderr := buildFixtureList(t, "--root", shallow, "--pin", pin)
	if code != 1 || !strings.Contains(stderr, "history-shallow") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestNMSV1010HeldOutListFollowsTheDraw(t *testing.T) {
	root, pin := history(t, 60)
	records := newRepository(t)
	record := func(fixture bool) map[string]any {
		var drawn []map[string]any
		for _, slug := range []string{"a/go", "example/repo", "c/py", "d/rb"} {
			drawn = append(drawn, map[string]any{"slug": slug})
		}
		return map[string]any{"profile": drawProfile, "fixture": fixture, "families": drawn}
	}
	draw := writeJSON(t, filepath.Join(records, "draw.json"), record(false))
	rehearsal := writeJSON(t, filepath.Join(records, "rehearsal.json"), record(true))
	code, _, stderr := buildFixtureList(t, "--root", root, "--pin", pin, "--held-out-draw", draw)
	if code != 1 || !strings.Contains(stderr, "held-out-not-drawn") {
		t.Fatalf("an uncommitted draw exits %d: %s", code, stderr)
	}
	commitAll(t, records, "draw", fixtureDate)
	code, list, stderr := buildFixtureList(t, "--root", root, "--pin", pin, "--held-out-draw", draw)
	if code != 0 || list.Mode != modeHeldOut || len(list.PullRequests) != 50 || list.PullRequests[0].HeadSHA != pin {
		t.Fatalf("exit %d, mode %s, %d PRs: %s", code, list.Mode, len(list.PullRequests), stderr)
	}
	out := filepath.Join(t.TempDir(), "list.json")
	code, _, stderr = tool("list", "--root", root, "--repository", "other/repo", "--pin", pin, "--held-out-draw", draw, "--out", out)
	if _, err := os.Stat(out); code != 1 || !strings.Contains(stderr, "held-out-not-drawn") || !os.IsNotExist(err) {
		t.Fatalf("a repository the draw did not name: exit %d: %s", code, stderr)
	}
	code, _, stderr = buildFixtureList(t, "--root", root, "--pin", pin, "--held-out-draw", rehearsal)
	if code != 1 || !strings.Contains(stderr, "held-out-not-drawn") {
		t.Fatalf("a fixture draw: exit %d: %s", code, stderr)
	}
}
