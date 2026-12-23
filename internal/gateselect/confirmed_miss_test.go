// SPDX-License-Identifier: Apache-2.0
package gateselect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/selectionpolicy"
	"github.com/Beamfall/corvint/internal/testid"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

// TestRSPV0037ConfirmedMissFallsBack selects a change of one package in a
// repository whose base holds a confirmed Go miss. The receipt comes from a
// planner that never read the policy, so the selector itself must refuse to
// narrow, at the base, at HEAD and in the working tree; a miss of another
// runner and a rate leave the selection as it was.
func TestRSPV0037ConfirmedMissFallsBack(t *testing.T) {
	miss := func(runner string) string {
		return `{"profile":"corvint-selection-policy/0","misses":[{"id":"seeded","runner":"` + runner + `","test":"` + fixtureModule + `/b","base":"` +
			strings.Repeat("a", 40) + `","head":"` + strings.Repeat("b", 40) + `","evidence":"seeded","reason":"seeded"}]}`
	}
	for name, c := range map[string]struct {
		base, head, tree string
		want             string
	}{
		"no policy":        {"", "", "", "run"},
		"miss at base":     {miss("go"), "", "", "FALLBACK"},
		"miss at head":     {"", miss("go"), "", "FALLBACK"},
		"miss uncommitted": {"", "", miss("go"), "FALLBACK"},
		"other runner":     {miss("jest"), miss("jest"), miss("jest"), "run"},
		"rate only":        {`{"profile":"corvint-selection-policy/0","samplingRate":"0.1"}`, "", "", "run"},
		"unreadable":       {"{", "", "", "FALLBACK"},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{
				"go.mod":      "module " + fixtureModule + "\n\ngo 1.27.0\n",
				"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
				"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { _ = A() }\n",
				"b/b.go":      "package b\n\nfunc B() int { return 1 }\n",
				"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { _ = B() }\n",
			}
			root := writeFixture(t, files)
			policy := func(body string) {
				path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
				if body == "" {
					if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
						t.Fatal(err)
					}
					return
				}
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			commit := func(message string) string {
				fixtureGit(t, root, "add", "-A")
				fixtureGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", message)
				return strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
			}
			fixtureGit(t, root, "init", "-q")
			policy(c.base)
			base := commit("base")
			policy(c.head)
			if err := os.WriteFile(filepath.Join(root, "a", "a.go"), []byte("package a\n\nfunc A() int { return 2 }\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			head := commit("change a")
			policy(c.tree)

			var plan Receipt
			plan.Provider.Go.State = "RUNNABLE"
			plan.Provider.Go.Packages = []string{fixtureModule + "/a"}
			plan.Plan.Scope = "BOUNDED"
			plan.Plan.Dirty = []string{"a/a.go"}
			plan.Range.Base, plan.Revision = base, head
			lines := SelectQualified(plan, fixtureModule, root)
			last := lines[len(lines)-1]
			if !strings.HasPrefix(last, c.want+" ") {
				t.Fatalf("verdict %q, want %s (%v)", last, c.want, lines)
			}
			if c.want == "FALLBACK" && !strings.Contains(last, selectionpolicy.Path) {
				t.Errorf("the fallback does not name the policy: %q", last)
			}
		})
	}
}

// RSP-V0-038: the entry a policy-reading planner writes for another runner's
// miss leaves Go narrowed, as `corvint test` does; an entry the environment
// variable wrote, or had a part in, still runs everything.
func TestRSPV0038OnlyTheExactOtherRunnerMissIsDropped(t *testing.T) {
	miss := killswitch.Switch{}.Force("confirmed miss seeded", testid.Jest)
	environment, err := killswitch.Parse("full:jest")
	if err != nil {
		t.Fatal(err)
	}
	goMiss := killswitch.Switch{}.Force("confirmed miss seeded", testid.Go)
	for name, c := range map[string]struct {
		misses, planned killswitch.Switch
		extra           bool
		scope           string
		unknown         int
	}{
		"same miss":              {miss, miss, false, "BOUNDED", 0},
		"same miss, other entry": {miss, miss, true, "UNKNOWN", 1},
		"environment":            {miss, environment, false, "UNKNOWN", 1},
		"both":                   {miss, environment.Force("confirmed miss seeded", testid.Jest), false, "UNKNOWN", 1},
		"no policy read":         {killswitch.Switch{}, miss, false, "UNKNOWN", 1},
		"Go miss":                {goMiss, goMiss, false, "UNKNOWN", 1},
	} {
		var plan Receipt
		plan.Plan.Scope = "UNKNOWN"
		entry := plan.Plan.Unknown
		entry = append(entry, struct {
			Reason string `json:"reason"`
			Detail string `json:"detail"`
		}{killswitch.Reason, c.planned.Describe()})
		if c.extra {
			entry = append(entry, struct {
				Reason string `json:"reason"`
				Detail string `json:"detail"`
			}{"UNOWNED_DIRTY_PATH", "x"})
		}
		plan.Plan.Unknown = entry
		got := withoutOtherRunnersMisses(plan, c.misses)
		if got.Plan.Scope != c.scope || len(got.Plan.Unknown) != c.unknown {
			t.Errorf("%s: scope %s, unknown %v", name, got.Plan.Scope, got.Plan.Unknown)
		}
		if len(plan.Plan.Unknown) != len(entry) || plan.Plan.Unknown[0].Reason != killswitch.Reason {
			t.Errorf("%s: the plan was edited: %v", name, plan.Plan.Unknown)
		}
	}
}
