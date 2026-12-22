// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package ciplan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
)

// recipeStep is one `run: |` step of the workflow in docs/AUTOMATION.md: its
// script and the lines of the step before it.
type recipeStep struct{ head, script string }

// recipeStepAfter reads the first `run: |` block after marker in the
// documented workflow, so these tests run the text a reader copies.
func recipeStepAfter(t *testing.T, marker string) recipeStep {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("..", "..", "docs", "AUTOMATION.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, workflow, found := strings.Cut(string(document), "```yaml\non: pull_request\n")
	if !found {
		t.Fatal("docs/AUTOMATION.md has no pull request workflow")
	}
	workflow, _, _ = strings.Cut(workflow, "\n```")
	_, rest, found := strings.Cut(workflow, marker)
	if !found {
		t.Fatalf("the workflow has no %q", marker)
	}
	head, block, found := strings.Cut(rest, "        run: |\n")
	if !found {
		t.Fatalf("no script follows %q", marker)
	}
	const indent = "          "
	var script strings.Builder
	for line := range strings.Lines(block) {
		body, inside := strings.CutPrefix(line, indent)
		if !inside {
			break
		}
		_, _ = script.WriteString(body)
	}
	return recipeStep{head: head, script: script.String()}
}

// runRecipe runs script as the hosted runner does, with corvint and git
// replaced by stubs first on PATH, and returns its exit code, its output and
// the corvint commands it ran.
func runRecipe(t *testing.T, script, corvint string, env map[string]string) (int, string, string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	if err := exec.CommandContext(t.Context(), bash, "-c", "declare -A probe").Run(); err != nil {
		t.Skip("bash has no associative arrays; the hosted Linux runners do")
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	bin, temp := t.TempDir(), t.TempDir()
	log := filepath.Join(bin, "log")
	for name, body := range map[string]string{
		"corvint": "#!/bin/sh\necho \"$*\" >>'" + log + "'\n" + corvint,
		"git":     "#!/bin/sh\ncase $1 in merge-base) echo base ;; esac\n",
	} {
		if err := execfile.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(temp, "corvint"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", script)
	command.Dir = temp
	command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RUNNER_TEMP="+temp,
		"GITHUB_OUTPUT="+filepath.Join(temp, "output"), "GITHUB_STEP_SUMMARY="+filepath.Join(temp, "summary"))
	for name, value := range env {
		command.Env = append(command.Env, name+"="+value)
	}
	output, _ := command.CombinedOutput()
	ran, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return command.ProcessState.ExitCode(), string(output), string(ran)
}

// GHA-V1-010: the documented required job is green only when it verified a
// receipt for every planned job, or when the plan has none. A matrix it
// cannot read, a count that differs and a run that did not succeed fail it.
func TestGHAV1010RecipeResultJobFailsClosed(t *testing.T) {
	step := recipeStepAfter(t, "\n  corvint:")
	for _, line := range []string{"JOBS: ${{ needs.plan.outputs.jobs }}", "RUN_RESULT: ${{ needs.run.result }}", "PLAN_RESULT: ${{ needs.plan.result }}", "MATRIX: ${{ needs.plan.outputs.matrix }}"} {
		if !strings.Contains(step.head, line) {
			t.Errorf("the step does not set %q", line)
		}
	}
	const (
		three = `{"include":[{"runner":"go","shard":"0/2"},{"runner":"go","shard":"1/2"},{"runner":"vitest","shard":"0/1"}]}`
		empty = `{"include":[]}`
	)
	for name, test := range map[string]struct {
		plan, run, jobs, matrix string
		corvint                 string
		ok                      bool
		verified                int
	}{
		"good":                 {"success", "success", "3", three, "", true, 2},
		"no job":               {"success", "skipped", "0", empty, "", true, 0},
		"no job, run green":    {"success", "success", "0", empty, "", true, 0},
		"empty matrix text":    {"success", "success", "3", "", "", false, 0},
		"null matrix":          {"success", "success", "3", "null", "", false, 0},
		"null matrix, no job":  {"success", "skipped", "0", "null", "", false, 0},
		"no include":           {"success", "success", "3", "{}", "", false, 0},
		"truncated matrix":     {"success", "success", "3", three[:60], "", false, 0},
		"empty include":        {"success", "success", "3", empty, "", false, 0},
		"count too high":       {"success", "success", "4", three, "", false, 0},
		"count too low":        {"success", "success", "2", three, "", false, 0},
		"no count":             {"success", "success", "", three, "", false, 0},
		"no count, no matrix":  {"success", "success", "", "", "", false, 0},
		"count null":           {"success", "success", "null", three, "", false, 0},
		"entry with no runner": {"success", "success", "1", `{"include":[{"shard":"0/1"}]}`, "", false, 0},
		"run failed":           {"success", "failure", "3", three, "", false, 0},
		"run cancelled":        {"success", "cancelled", "3", three, "", false, 0},
		"run skipped":          {"success", "skipped", "3", three, "", false, 0},
		"no run result":        {"success", "", "3", three, "", false, 0},
		"run failed, no job":   {"success", "failure", "0", empty, "", false, 0},
		"plan failed":          {"failure", "skipped", "", "", "", false, 0},
		"a shard fails":        {"success", "success", "3", three, "[ \"$1\" = ci ]\n", false, 1},
		"manifest fails":       {"success", "success", "3", three, "[ \"$1\" != ci ]\n", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			code, output, ran := runRecipe(t, step.script, test.corvint, map[string]string{"PLAN_RESULT": test.plan, "RUN_RESULT": test.run, "JOBS": test.jobs, "MATRIX": test.matrix, "DIGEST": "sha256:d"})
			if (code == 0) != test.ok || strings.Count(ran, "test verify-shards") != test.verified {
				t.Errorf("exit %d, output %q, ran:\n%s", code, output, ran)
			}
			if name == "good" && (!strings.Contains(ran, "manifest.json corvint-receipt-0/receipt.json corvint-receipt-1/receipt.json\n") || !strings.Contains(ran, "manifest.json corvint-receipt-2/receipt.json\n")) {
				t.Errorf("the receipts are not each verified once:\n%s", ran)
			}
		})
	}
}

// GHA-V1-004: the documented plan step fails when the plan's output lacks a
// value a later job needs, instead of publishing an empty or null one.
func TestGHAV1004RecipePlanStepFailsClosed(t *testing.T) {
	step := recipeStepAfter(t, "- id: plan\n")
	env := map[string]string{"BASE_REF": "main", "HEAD_REPO": "o/r", "GITHUB_REPOSITORY": "o/r"}
	for name, test := range map[string]struct {
		output string
		ok     bool
	}{
		"good":      {`{"planDigest":"sha256:d","jobs":1,"matrix":{"include":[{"runner":"go","shard":"0/1"}]}}`, true},
		"no job":    {`{"planDigest":"sha256:d","jobs":0,"matrix":{"include":[]}}`, true},
		"no digest": {`{"jobs":1,"matrix":{"include":[]}}`, false},
		"no jobs":   {`{"planDigest":"sha256:d","matrix":{"include":[]}}`, false},
		"no matrix": {`{"planDigest":"sha256:d","jobs":1}`, false},
		"not JSON":  {`plan`, false},
		"empty":     {``, false},
	} {
		t.Run(name, func(t *testing.T) {
			code, output, ran := runRecipe(t, step.script, "[ \"$2\" != plan ] || echo '"+test.output+"'\n", env)
			if (code == 0) != test.ok || strings.Contains(ran, "ci summary") != test.ok {
				t.Errorf("exit %d, output %q, ran:\n%s", code, output, ran)
			}
		})
	}
}
