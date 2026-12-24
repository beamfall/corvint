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
)

// TestReadsHarnessRun_PRR_V1_008 reads the record `fault-harness held-out-run`
// writes; that tool's test compares its output with the same file.
func TestReadsHarnessRun_PRR_V1_008(t *testing.T) {
	var r heldoutRun
	if err := readEvidence("testdata/harness-run.json", &r); err != nil {
		t.Fatal(err)
	}
	if err := r.validate(); err != nil || r.Fixture || len(r.Cases) != 3 || r.E2ETests != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

// heldoutScript runs held-out-run.sh with both tools replaced by a stub that
// logs its arguments and exits 1 for the command named in fail.
func heldoutScript(t *testing.T, fail string, inputs map[string]string) (calls []string, code int) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	dir := t.TempDir()
	in, work, log := filepath.Join(dir, "in"), filepath.Join(dir, "work"), filepath.Join(dir, "log")
	for _, d := range []string{in, work} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range inputs {
		if err := os.WriteFile(filepath.Join(in, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"harness", "proof"} {
		stub := "#!/usr/bin/env bash\necho \"" + name + " $*\" >>\"$LOG\"\n[[ \"" + name + " $1\" != \"$FAIL\" ]]\n"
		if err := execfile.WriteFile(filepath.Join(dir, name), []byte(stub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "held-out-run.sh", "python", firstHeldOutTag, "/checkout", in, work)
	cmd.Env = append(os.Environ(), "BOX=fixture", "LOG="+log, "FAIL="+fail, "HARNESS_ARGS=--unrunnable a",
		"FAULT_HARNESS="+filepath.Join(dir, "harness"), "PROOF_REPOSITORIES="+filepath.Join(dir, "proof"))
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatalf("%v %s", err, out)
	}
	body, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return strings.Split(strings.TrimSpace(string(body)), "\n"), cmd.ProcessState.ExitCode()
}

func commandsOf(calls []string) string {
	var names []string
	for _, c := range calls {
		names = append(names, strings.Join(strings.Fields(c)[:2], " "))
	}
	return strings.Join(names, ", ")
}

// TestHeldOutScript_PRR_V1_007_008_009 checks the order of the two runs, that
// the gate stops everything, and that only the last verdict decides.
func TestHeldOutScript_PRR_V1_007_008_009(t *testing.T) {
	const pass = "proof gate-heldout, harness run, harness verdict, harness held-out-run, harness run, harness verdict, harness held-out-run, proof verdict"
	none := map[string]string{"no-e2e-reason.txt": "no E2E suite\n"}
	for _, tc := range []struct {
		fail, want string
		code       int
	}{
		{"", pass, 0},
		{"harness verdict", pass, 0},
		{"proof verdict", pass, 1},
		{"proof gate-heldout", "proof gate-heldout", 1},
		{"harness run", "proof gate-heldout, harness run", 1},
	} {
		calls, code := heldoutScript(t, tc.fail, none)
		if got := commandsOf(calls); got != tc.want || code != tc.code {
			t.Errorf("fail %q: exit %d %s", tc.fail, code, got)
		}
	}
	calls, _ := heldoutScript(t, "", map[string]string{"e2e.txt": "a.spec\n"})
	if !strings.HasPrefix(calls[1], "proof plan-e2e ") || !strings.Contains(calls[4], " --e2e ") || !strings.Contains(calls[2], " --unrunnable a ") {
		t.Errorf("with an E2E inventory: %q", calls)
	}
	// Both runs check the host against the manifest's pins (FIH-V1-009).
	pinned := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "harness run ") && strings.Contains(c, "/in/manifest.json --manifest-hash ") {
			pinned++
		}
	}
	if pinned != 2 {
		t.Errorf("%d of 2 runs name the manifest: %q", pinned, calls)
	}
	// Every flag the script gives this tool is one the command has.
	flagName := regexp.MustCompile(`--[a-z][a-z0-9-]*`)
	for _, c := range calls {
		f := strings.Fields(c)
		if f[0] != "proof" {
			continue
		}
		_, help := cli(f[1], "--help")
		for _, name := range flagName.FindAllString(c, -1) {
			if !strings.Contains(help, "-"+strings.TrimLeft(name, "-")+" ") {
				t.Errorf("%s has no %s: %s", f[1], name, help)
			}
		}
	}
}
