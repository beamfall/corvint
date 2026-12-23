// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/selectionpolicy"
)

func tool(arguments ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(arguments, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func fixtureGit(t *testing.T, root string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, arguments...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", arguments, err, out)
	}
	return strings.TrimSpace(string(out))
}

// policyAt commits body as the policy (none when empty) and returns the commit.
func policyAt(t *testing.T, body string) (root, commit string) {
	t.Helper()
	root = t.TempDir()
	fixtureGit(t, root, "init", "-q")
	if body != "" {
		writePolicy(t, root, body)
		fixtureGit(t, root, "add", "-A")
	}
	fixtureGit(t, root, "commit", "-q", "--allow-empty", "-m", "base")
	return root, fixtureGit(t, root, "rev-parse", "HEAD")
}

func writePolicy(t *testing.T, root, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// RSP-V0-037: the rate comes from the compared base alone, an unset one is
// refused rather than defaulted, and one pair of commits always decides alike.
func TestRSPV0037SamplingNeedsTheOwnersRate(t *testing.T) {
	head := strings.Repeat("b", 40)
	for name, c := range map[string]struct {
		body, want string
		code       int
	}{
		"no policy":  {"", "sampling-rate-unset", 2},
		"no rate":    {`{"profile":"corvint-selection-policy/0"}`, "sampling-rate-unset", 2},
		"unreadable": {`{"profile":"corvint-selection-policy/0","samplingRate":0.5}`, "policy-unreadable", 2},
		"zero":       {`{"profile":"corvint-selection-policy/0","samplingRate":"0"}`, `"sampled": false`, 0},
		"one":        {`{"profile":"corvint-selection-policy/0","samplingRate":"1"}`, `"sampled": true`, 0},
	} {
		t.Run(name, func(t *testing.T) {
			root, base := policyAt(t, c.body)
			// The working tree's rate must not count.
			writePolicy(t, root, `{"profile":"corvint-selection-policy/0","samplingRate":"0.5"}`)
			code, stdout, stderr := tool("sampled", "--root", root, "--base", base, "--head", head)
			if code != c.code || !strings.Contains(stdout+stderr, c.want) || (code == 0) != (stderr == "") || (code == 0) != (stdout != "") {
				t.Fatalf("exit %d stdout %s stderr %s", code, stdout, stderr)
			}
		})
	}
	root, _ := policyAt(t, "")
	for _, base := range []string{"HEAD", strings.Repeat("c", 40)} {
		if code, _, stderr := tool("sampled", "--root", root, "--base", base, "--head", head); code != 2 || !strings.Contains(stderr, "commit-invalid") {
			t.Errorf("base %s: exit %d %s", base, code, stderr)
		}
	}
	hits := 0
	for index := range 10000 {
		if draw(strings.Repeat("a", 40), fmt.Sprintf("%040x", index)) < 0.1 {
			hits++
		}
	}
	if hits < 850 || hits > 1150 {
		t.Errorf("a rate of 0.1 sampled %d of 10000 heads", hits)
	}
}

const confirmedCheck = `{"profile":"corvint-main-miss-check/0","runId":7,"sha":"` + sha + `","epoch":3,"results":[
{"pr":11,"merge":"` + sha + `","base":"` + base + `","verdict":"CONFIRMED","packages":[{"package":"example.test/m/a","verdict":"flake"},{"package":"example.test/m/b","verdict":"confirmed"}]},
{"pr":12,"merge":"` + sha + `","base":"` + base + `","verdict":"FLAKE","packages":[{"package":"example.test/m/c","verdict":"flake"}]},
{"pr":13,"merge":null,"base":null,"verdict":"UNCONFIRMED","packages":[{"package":"example.test/m/d","verdict":"unconfirmed"}]}]}`

const (
	sha  = "dddddddddddddddddddddddddddddddddddddddd"
	base = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
)

// RSP-V0-057: only a confirmed package becomes a record; a flake or an
// unconfirmed suspicion never does. The rate and earlier records are kept, the
// same document adds nothing twice, and no file is written.
func TestRSPV0057OnlyAConfirmedMissIsRecorded(t *testing.T) {
	root := t.TempDir()
	check := filepath.Join(t.TempDir(), "check.json")
	write := func(body string) {
		if err := os.WriteFile(check, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(confirmedCheck)
	code, stdout, stderr := tool("record", "--root", root, "--check", check)
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	policy, err := selectionpolicy.Decode([]byte(stdout))
	if err != nil || len(policy.Misses) != 1 || policy.SamplingRate != nil {
		t.Fatalf("policy %+v: %v", policy, err)
	}
	if miss := policy.Misses[0]; miss.ID != "run7-pr11-1" || miss.Runner != "go" || miss.Test != "example.test/m/b" || miss.Base != base || miss.Head != sha {
		t.Errorf("miss %+v", miss)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Errorf("record wrote into the repository: %v %v", entries, err)
	}

	writePolicy(t, root, strings.Replace(stdout, `"misses"`, `"samplingRate": "0.1", "misses"`, 1))
	code, again, stderr := tool("record", "--root", root, "--check", check)
	policy, err = selectionpolicy.Decode([]byte(again))
	if code != 0 || err != nil || len(policy.Misses) != 1 || policy.SamplingRate == nil || *policy.SamplingRate != "0.1" {
		t.Errorf("second record: exit %d %s %+v %v", code, stderr, policy, err)
	}

	for name, body := range map[string]string{
		"other profile":        strings.Replace(confirmedCheck, "main-miss-check/0", "other/0", 1),
		"confirmed, no commit": strings.Replace(confirmedCheck, `"merge":"`+sha+`"`, `"merge":null`, 1),
		"confirmed, no package": strings.Replace(confirmedCheck, `"verdict":"confirmed"`,
			`"verdict":"flake"`, 1),
		"not JSON": "{",
	} {
		write(body)
		if code, stdout, stderr := tool("record", "--root", root, "--check", check); code != 2 || stdout != "" || !strings.Contains(stderr, "check-unreadable") {
			t.Errorf("%s: exit %d %s %s", name, code, stdout, stderr)
		}
	}
	writePolicy(t, root, "{")
	write(confirmedCheck)
	if code, _, stderr := tool("record", "--root", root, "--check", check); code != 2 || !strings.Contains(stderr, "policy-unreadable") {
		t.Errorf("unreadable policy: exit %d %s", code, stderr)
	}
	writePolicy(t, root, stdout+strings.Repeat(" ", selectionpolicy.MaxBytes))
	if code, _, stderr := tool("record", "--root", root, "--check", check); code != 2 || !strings.Contains(stderr, "policy-unreadable") {
		t.Errorf("oversize policy: exit %d %s", code, stderr)
	}
}

// RSP-V0-037, RSP-V0-038: a manifest is usable only when it states every Go
// block found in the working tree, at HEAD and at its base. A miss is stated by
// its id together with its runner.
func TestRSPV0037StatedNamesTheFirstUnstatedBlock(t *testing.T) {
	record := func(id, runner string) string {
		return `{"profile":"corvint-selection-policy/0","misses":[{"id":"` + id + `","runner":"` + runner + `","test":"t","base":"` + base + `","head":"` + sha + `","evidence":"e","reason":"r"}]}`
	}
	cause := func(id, runner string) string {
		return "kill-switch: confirmed miss " + id + " in " + selectionpolicy.Path + " makes " + runner + " run the full command on every instance"
	}
	unreadable := "kill-switch: " + selectionpolicy.Path + " cannot be read (x), which makes every runner run its full command"
	for name, c := range map[string]struct {
		committed, tree, base, scope, causes, want string
	}{
		"no policy":                      {"", "", "HEAD", "NARROWED", "", "stated"},
		"unstated at HEAD":               {record("m1", "go"), "", "", "NARROWED", "", "at HEAD records confirmed miss m1"},
		"unstated in the tree":           {"", record("m1", "go"), "", "NARROWED", "", "in the working tree records confirmed miss m1"},
		"stated":                         {record("m1", "go"), "", "HEAD", "NARROWED", cause("m1", "go"), "stated"},
		"stated for another runner":      {record("m1", "go"), "", "", "NARROWED", cause("m1", "jest"), "records confirmed miss m1"},
		"stated for a longer id":         {record("m1", "go"), "", "", "NARROWED", cause("am1", "go"), "records confirmed miss m1"},
		"jest miss":                      {record("m1", "jest"), "", "", "NARROWED", "", "stated"},
		"FULL":                           {record("m1", "go"), "{", "", "FULL", "", "stated"},
		"unreadable":                     {"", "{", "", "NARROWED", "", "in the working tree cannot be read here"},
		"unreadable, a miss is stated":   {"", "{", "", "NARROWED", cause("m1", "go"), "in the working tree cannot be read here"},
		"unreadable, stated":             {"", "{", "", "NARROWED", unreadable, "stated"},
		"a miss under a stated bad file": {record("m1", "go"), "{", "", "NARROWED", unreadable, "at HEAD records confirmed miss m1"},
		"absent base":                    {"", "", strings.Repeat("c", 40), "NARROWED", "", "at base cccccccccccc cannot be read here"},
		"malformed base":                 {"", "", "main", "NARROWED", "", "at base main cannot be read here"},
	} {
		t.Run(name, func(t *testing.T) {
			root, head := policyAt(t, c.committed)
			if c.committed != "" {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(selectionpolicy.Path))); err != nil {
					t.Fatal(err)
				}
			}
			if c.tree != "" {
				writePolicy(t, root, c.tree)
			}
			manifest := map[string]any{"scope": c.scope, "killSwitch": c.causes}
			switch c.base {
			case "":
			case "HEAD":
				manifest["base"] = head
			default:
				manifest["base"] = c.base
			}
			raw, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(t.TempDir(), "m.json")
			if err := os.WriteFile(name, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := tool("stated", "--root", root, "--manifest", name)
			passes := c.want == "stated"
			if (code == 0) != passes || (stdout == "stated\n") != passes || !strings.Contains(stdout, c.want) || strings.Count(stdout, "\n") != 1 || stderr != "" {
				t.Errorf("exit %d stdout %q stderr %q, want %q", code, stdout, stderr, c.want)
			}
		})
	}
	if code, stdout, _ := tool("stated", "--root", t.TempDir(), "--manifest", filepath.Join(t.TempDir(), "absent")); code != 2 || stdout != "" {
		t.Errorf("absent manifest: exit %d %q", code, stdout)
	}
}
