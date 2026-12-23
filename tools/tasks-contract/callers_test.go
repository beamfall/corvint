// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// TestTINV1013CallersUseListedCommands checks this repository's own callers.
func TestTINV1013CallersUseListedCommands(t *testing.T) {
	uses, err := callerUses(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) == 0 {
		t.Fatal("no caller was found")
	}
	for _, failure := range checkCallers(vendoredContract(t).commands, outsideList, uses) {
		t.Error(failure)
	}
	for file := range outsideList {
		if strings.HasPrefix(file, "examples/") || strings.HasPrefix(file, "integrations/") {
			t.Errorf("%s ships to users, so it cannot be exempt", file)
		}
	}
}

func callerTree() fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range []string{"README.md", "AGENTS.md", "CONTRIBUTING.md", "ROADMAP.md", "docs/A.md", "docs/specs/s.md", "docs/RELEASE-NOTES.md",
		"examples/tasks-gate/policy.json", "integrations/a/skills/b/SKILL.md", ".claude/skills/c/SKILL.md", "examples/run.go"} {
		files[name] = &fstest.MapFile{}
	}
	return files
}

func TestTINV1013UnlistedCommandIsNamed(t *testing.T) {
	commands := vendoredContract(t).commands
	for name, counted := range map[string]bool{
		"README.md": true, "docs/A.md": true, "integrations/a/skills/b/SKILL.md": true, ".claude/skills/c/SKILL.md": true,
		"docs/specs/s.md": false, "docs/RELEASE-NOTES.md": false, "examples/run.go": false,
	} {
		tree := callerTree()
		tree[name] = &fstest.MapFile{Data: []byte("Run `corvint-tasks queue snapshot`.\n")}
		uses, err := callerUses(tree)
		if err != nil {
			t.Fatal(err)
		}
		failures := checkCallers(commands, nil, uses)
		if !counted && len(failures) > 0 {
			t.Errorf("%s is not a caller: %v", name, failures)
		}
		if counted && (len(failures) != 1 || !strings.HasPrefix(failures[0], reasonCommandUnlisted+": ") ||
			!strings.Contains(failures[0], name) || !strings.Contains(failures[0], `"corvint-tasks queue snapshot"`)) {
			t.Errorf("%s: want one failure naming the file and the command, got %v", name, failures)
		}
	}
	tree := callerTree()
	delete(tree, "README.md")
	if _, err := callerUses(tree); err == nil {
		t.Error("a root without the callers was accepted")
	}
}

func TestTINV1013ExemptionsOnlyShrink(t *testing.T) {
	exempt := map[string][]string{"docs/A.md": {"queue snapshot"}}
	uses := []use{{"docs/A.md", "queue snapshot"}}
	if failures := checkCallers(vendoredContract(t).commands, exempt, uses); len(failures) != 0 {
		t.Errorf("exempt use refused: %v", failures)
	}
	if failures := checkCallers(vendoredContract(t).commands, exempt, nil); len(failures) != 1 || !strings.HasPrefix(failures[0], "stale-exemption: docs/A.md") {
		t.Errorf("want a stale exemption, got %v", failures)
	}
}

// TestTINV1013ExemptionsAreVisible: a passing check names each exempted document and command.
func TestTINV1013ExemptionsAreVisible(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"callers", "--root", "../.."}, &stdout, &stderr); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, &stderr)
	}
	for file, commands := range outsideList {
		for _, command := range commands {
			if want := "EXEMPT " + file + ` calls the unlisted "corvint-tasks ` + command + `"`; !strings.Contains(stdout.String(), want) {
				t.Errorf("no line %q in %s", want, &stdout)
			}
		}
	}
}

func TestTINV1013CommandsAreRead(t *testing.T) {
	for _, test := range []struct{ name, text, want string }{
		{"a.md", "prose about corvint-tasks queue status", ""},
		{"a.md", "`corvint-tasks` and `corvint-tasks-old queue status`", ""},
		{"a.md", "`corvint-tasks --root DIR ticket show V1-1`", "ticket show"},
		{"a.md", "wrapped `corvint-tasks ticket\nshow V1-1`", "ticket show"},
		{"a.md", "```sh\ncorvint-tasks receipt \\\n  put FILE | corvint-tasks widen\n```", "receipt put,widen"},
		{"a.md", "`corvint-tasks claim --next`", "claim"},
		{"a.json", `{"argv":["corvint-tasks","receipt","audit","--witness-receipts"]}`, "receipt audit"},
		{"a.sh", "# corvint-tasks work deliver\ncorvint-tasks receipt put \"$1\"", "receipt put"},
	} {
		if got := strings.Join(commandsIn(test.name, test.text), ","); got != test.want {
			t.Errorf("%s %q: got %q, want %q", test.name, test.text, got, test.want)
		}
	}
	commands := []supportedCommand{{Command: "claim", Arguments: "<TICKET-ID|local>"}, {Command: "release"}, {Command: "ticket show"}}
	for command, want := range map[string]bool{"claim": true, "claim local": true, "release list": false, "ticket show": true, "ticket": false, "claim other": false} {
		if listed(commands, command) != want {
			t.Errorf("listed(%q) is not %v", command, want)
		}
	}
}

func TestTINV1013NoListIsNotRun(t *testing.T) {
	files := copyContract(t)
	files.drop(commandsFile)
	c, err := loadContract(files)
	if err != nil {
		t.Fatal(err)
	}
	refusals, err := callerRefusals(c, callerTree(), nil)
	if err != nil || len(refusals) != 1 || refusals[0].code != reasonCommandListMissing {
		t.Fatalf("got %v %v", refusals, err)
	}
	var stdout, stderr bytes.Buffer
	if code := reportCallers(refusals, &stdout, &stderr); code != exitNotRun || !strings.Contains(stderr.String(), "NOT_RUN "+reasonCommandListMissing) || stdout.Len() > 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, &stderr, &stdout)
	}
}
