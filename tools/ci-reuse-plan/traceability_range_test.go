// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/testplatform"
)

const traceRangeStep = "Refuse a requirement whose last test citation the change removes (CIN-V0-5841)"

func traceRangeBlock(t *testing.T) string {
	t.Helper()
	return stepBlock(t, jobBlock(t, readWorkflow(t, "ci.yml"), "doc-gates"), traceRangeStep)
}

// CIN-V0-5841 (V1-5332): the step follows the trailer check, waits on the REUSE decision and takes
// the event's base from its environment. Only a push, which has no base, leaves the range empty.
func TestCINV05841RangeStepWiring(t *testing.T) {
	step := traceRangeBlock(t)
	job := jobBlock(t, readWorkflow(t, "ci.yml"), "doc-gates")
	if strings.Index(job, traceRangeStep) < strings.Index(job, "(CIN-V0-006)") {
		t.Error("the range step must follow the trailer check")
	}
	wantLine(t, "the range step", step, "        if: needs.doc-gates-reuse.outputs.mode != 'REUSE'")
	wantLine(t, "the range step", step, "          TRACE_RANGE: ${{ github.event_name != 'push' && format('{0}..HEAD', github.event.pull_request.base.sha || github.event.merge_group.base_sha) || '' }}")
	// The run line holds no event text; batch-precheck mirrors a plain make target (ASD-V0-036).
	wantLine(t, "the range step", step, "        run: make -s traceability-tests-check")
}

// CIN-V0-5841: the step's own command and environment, run through the repository's Makefile and
// check script over a fixture change. TTG-V0-962 and TTG-V0-963 state the rule it applies.
func TestCINV05841RangeStepRefusesALostLastCitation(t *testing.T) {
	testplatform.SkipPOSIXShell(t, "the make target runs a sh script")
	step := traceRangeBlock(t)
	run := regexp.MustCompile(`(?m)^        run: (.+)$`).FindStringSubmatch(step)
	if run == nil {
		t.Fatalf("no one-line run in the step:\n%s", step)
	}
	makefile, err := filepath.Abs("../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	command := strings.Replace(run[1], "make ", "make -f \"$FIXTURE_MAKEFILE\" ", 1)
	check, err := os.ReadFile("../../script/check-traceability-tests.sh")
	if err != nil {
		t.Fatal(err)
	}
	const spec, test = "docs/specs/fixture.md", "internal/demo/demo_test.go"
	const cited = "# Fixture\n\n- `FIX-V0-001`: The fixture SHALL hold.\n\n## Traceability\n\n| Requirement | Evidence |\n|---|---|\n"
	const baseTests = "package demo\n\nfunc TestKept() {}\n\nfunc TestOnlyWitness() {}\n"
	for _, tc := range []struct {
		name    string
		files   map[string]string
		event   string
		noBase  bool
		wantErr bool
		want    string
	}{
		{"the only cited test deleted and its row edited", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | reviewed by hand |\n"}, "pull_request", false, true, "FIX-V0-001: last test citation removed"},
		{"the same change in the merge queue", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | reviewed by hand |\n"}, "merge_group", false, true, "FIX-V0-001: last test citation removed"},
		{"a push runs the index form only", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | reviewed by hand |\n"}, "push", true, false, ""},
		{"the same change with a stated reason", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | (untested: the witness needs a host the gate has not) |\n"}, "pull_request", false, false, "1 requirements cited at BASE, 1 untested"},
		{"the same change with an empty reason", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | (untested: ) |\n"}, "pull_request", false, true, "FIX-V0-001: last test citation removed"},
		{"another test cited instead", map[string]string{
			test: "package demo\n\nfunc TestKept() {}\n", spec: cited + "| FIX-V0-001 | `TestKept` |\n"}, "pull_request", false, false, ""},
		{"no spec or test touched", map[string]string{"README.md": "changed\n"}, "pull_request", false, false, ""},
		{"no event base", map[string]string{"README.md": "changed\n"}, "pull_request", true, true, "is not a commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(files map[string]string) {
				for name, body := range files {
					path := filepath.Join(dir, filepath.FromSlash(name))
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			git := func(args ...string) string {
				cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			git("init", "-q", "-b", "main")
			write(map[string]string{test: baseTests, spec: cited + "| FIX-V0-001 | `TestOnlyWitness` |\n", "README.md": "base\n"})
			if err := os.MkdirAll(filepath.Join(dir, "script"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := execfile.WriteFile(filepath.Join(dir, "script", "check-traceability-tests.sh"), check, 0o755); err != nil {
				t.Fatal(err)
			}
			git("add", "-A")
			git("commit", "-q", "-m", "base")
			base := git("rev-parse", "HEAD")
			// The pull_request checkout is the synthetic two-parent merge of the head onto the base.
			git("checkout", "-q", "-b", "change")
			write(tc.files)
			git("add", "-A")
			git("commit", "-q", "-m", "change")
			git("checkout", "-q", "--detach", base)
			git("merge", "-q", "--no-ff", "-m", "merge", "change")
			if tc.noBase {
				base = ""
			}
			// The value TestCINV05841RangeStepWiring pins, for this event.
			traceRange := base + "..HEAD"
			if tc.event == "push" {
				traceRange = ""
			}
			cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-c", command)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "FIXTURE_MAKEFILE="+makefile, "TRACE_RANGE="+traceRange)
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantErr || !strings.Contains(string(out), tc.want) {
				t.Errorf("error %v, want error %v and %q:\n%s", err, tc.wantErr, tc.want, out)
			}
			// The range form alone reports the last citations it compared.
			if compared := strings.Contains(string(out), "traceability last citations:"); !tc.wantErr && compared != (tc.event != "push") {
				t.Errorf("last citations reported: %v, for event %s:\n%s", compared, tc.event, out)
			}
		})
	}
}
