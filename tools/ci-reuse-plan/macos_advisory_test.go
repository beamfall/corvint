// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/testplatform"
)

// CIN-V0-5840 (V1-5212): the aggregate step of the workflow, run as the hosted runner runs it, never
// fails for a shard outcome, names every shard that failed, and never reports an outcome it could
// not read as passed. Run 51101161871 is the `one failed shard` case: its matrix result was success.
func TestCINV05840AdvisoryAggregateNeverFailsForAShard(t *testing.T) {
	testplatform.SkipPOSIXShell(t, "the aggregate step runs under bash")
	job := jobBlock(t, readWorkflow(t, "go-macos.yml"), "go-macos")
	script := runScript(t, stepBlock(t, job, "Check all four advisory shard outcomes"))
	const ok, bad = "success\n", "failure\n"
	const absent = "\x00absent"
	const failed, unread = "FAILED", "NOT_OBSERVED"
	for _, tc := range []struct {
		name, matrix string
		files        [4]string
		want         map[string]string // shard number, or "matrix", to the state that must name it
	}{
		{"all four passed", "success", [4]string{ok, ok, ok, ok}, nil},
		{"one failed shard", "success", [4]string{ok, ok, bad, ok}, map[string]string{"2": failed}},
		{"every shard failed", "failure", [4]string{bad, bad, bad, bad}, map[string]string{"0": failed, "1": failed, "2": failed, "3": failed, "matrix": unread}},
		{"a missing result", "success", [4]string{ok, absent, ok, ok}, map[string]string{"1": unread}},
		{"a failed and a missing result", "success", [4]string{bad, ok, ok, absent}, map[string]string{"0": failed, "3": unread}},
		{"no artifact at all", "success", [4]string{absent, absent, absent, absent}, map[string]string{"0": unread, "1": unread, "2": unread, "3": unread}},
		{"an empty result", "success", [4]string{"", ok, ok, ok}, map[string]string{"0": unread}},
		{"an unknown result", "success", [4]string{ok, ok, ok, "::error::injected\n"}, map[string]string{"3": unread}},
		{"success followed by more text", "success", [4]string{ok, ok, ok, "success\n\n\nfailure\n"}, map[string]string{"3": unread}},
		{"a cancelled matrix", "cancelled", [4]string{ok, ok, absent, absent}, map[string]string{"2": unread, "3": unread, "matrix": unread}},
		{"a skipped matrix", "skipped", [4]string{absent, absent, absent, absent}, map[string]string{"0": unread, "1": unread, "2": unread, "3": unread, "matrix": unread}},
		{"an empty matrix result", "", [4]string{ok, ok, ok, ok}, map[string]string{"matrix": unread}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for i, content := range tc.files {
				if content == absent {
					continue
				}
				shard := filepath.Join(dir, "macos-shards", "macos-selection-shard-"+string(rune('0'+i)))
				if err := os.MkdirAll(shard, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(shard, "result.txt"), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			step, summary := filepath.Join(dir, "step.sh"), filepath.Join(dir, "summary.md")
			if err := execfile.WriteFile(step, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", step)
			cmd.Env = append(os.Environ(), "RUNNER_TEMP="+dir, "GITHUB_STEP_SUMMARY="+summary, "SHARD_RESULT="+tc.matrix)
			raw, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("an advisory outcome failed the aggregate step: %v\n%s", err, raw)
			}
			read, err := os.ReadFile(summary)
			if err != nil {
				t.Fatalf("no step summary: %v", err)
			}
			out, sum := string(raw), string(read)
			if strings.Contains(out+sum, "injected") {
				t.Errorf("artifact content reached the output:\n%s\n%s", out, sum)
			}
			if got := strings.Count("\n"+out, "\n::warning "); got != len(tc.want) {
				t.Errorf("%d warnings, want %d:\n%s", got, len(tc.want), out)
			}
			if passed := strings.Contains(sum, "All four advisory macOS shards passed"); passed != (len(tc.want) == 0) {
				t.Errorf("summary claims a full pass: %v, want %v:\n%s", passed, len(tc.want) == 0, sum)
			}
			for who, state := range tc.want {
				name := "go-macos-shard (" + who + ") " + state
				if who == "matrix" {
					name = "go-macos-shard matrix result " + state
				}
				if !strings.Contains(out, name) || !strings.Contains(sum, name) {
					t.Errorf("want %q in the warnings and in the summary:\n%s\n%s", name, out, sum)
				}
			}
		})
	}
}

// CIN-V0-5840: a download that fails leaves the outcomes unread, which the next step reports; it
// must not fail the job first.
func TestCINV05840ShardDownloadFailureReachesTheReport(t *testing.T) {
	job := jobBlock(t, readWorkflow(t, "go-macos.yml"), "go-macos")
	_, download, found := strings.Cut(job, "      - uses: actions/download-artifact@")
	if !found {
		t.Fatal("go-macos downloads no shard artifact")
	}
	download, _, _ = strings.Cut(download, "\n      - ")
	wantLine(t, "the shard download", download+"\n", "        continue-on-error: true")
}

// CIN-V0-5840: the matrix result hides a failed shard, so the retained result is the only evidence.
// The outcome is recorded after every other step and its upload is the last step: a step that fails
// earlier turns the outcome into a failure, and a failed upload leaves it missing.
func TestCINV05840ShardOutcomeIsRetainedLast(t *testing.T) {
	job := jobBlock(t, readWorkflow(t, "go-macos.yml"), "go-macos-shard")
	steps := strings.Split(job, "\n      - ")
	if len(steps) < 3 {
		t.Fatalf("go-macos-shard has %d steps", len(steps)-1)
	}
	record, upload := steps[len(steps)-2], steps[len(steps)-1]
	if !strings.HasPrefix(record, "name: Record the shard outcome\n") {
		t.Errorf("the step before the last must record the shard outcome:\n%s", record)
	}
	wantLine(t, "the outcome step", record, "          JOB_RESULT: ${{ job.status }}")
	if !strings.HasPrefix(upload, "name: Retain each shard's execution evidence\n") {
		t.Errorf("the last step must upload the shard outcome:\n%s", upload)
	}
	for _, step := range []string{record, upload} {
		wantLine(t, "the outcome or its upload", step, "        if: always()")
		if strings.Contains(step, "continue-on-error") {
			t.Errorf("a failure of the outcome or its upload must stay visible:\n%s", step)
		}
	}
}
