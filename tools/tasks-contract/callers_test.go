// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// repositoryUses reads this repository's own callers.
func repositoryUses(t *testing.T) []use {
	t.Helper()
	list, err := trackedFiles(t.Context(), "../..")
	if err != nil {
		t.Fatal(err)
	}
	uses, err := callerUses(os.DirFS("../.."), list)
	if err != nil {
		t.Fatal(err)
	}
	return uses
}

// TestTINV1013CallersUseListedCommands checks this repository's own callers.
func TestTINV1013CallersUseListedCommands(t *testing.T) {
	uses := repositoryUses(t)
	if len(uses) == 0 {
		t.Fatal("no caller was found")
	}
	for _, failure := range checkCallers(vendoredContract(t).commands, outsideList, uses) {
		t.Error(failure)
	}
	// What ships to users calls listed commands only. The one entry is a wrapper that passes its
	// caller's arguments on, so no command stands in it to be read.
	shipped := map[string][]string{"examples/parity/sync.py": {unread}}
	for file, commands := range outsideList {
		if inTree(file, []string{"examples/", "integrations/"}) && !slices.Equal(slices.Sorted(maps.Keys(commands)), shipped[file]) {
			t.Errorf("%s ships to users, so it cannot be exempt", file)
		}
	}
}

func callerTree() fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range []string{"README.md", "AGENTS.md", "docs/A.md", "examples/tasks-gate/policy.json",
		"integrations/a/skills/b/SKILL.md", ".claude/skills/c/SKILL.md"} {
		files[name] = &fstest.MapFile{}
	}
	return files
}

// treeUses reads the callers of a tree in which Git tracks every file.
func treeUses(tree fstest.MapFS) ([]use, error) {
	var list []trackedFile
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		list = append(list, trackedFile{name, true})
	}
	return callerUses(tree, list)
}

func TestTINV1013UnlistedCommandIsNamed(t *testing.T) {
	commands := vendoredContract(t).commands
	const markdown, shell = "Run `corvint-tasks queue snapshot`.\n", "corvint-tasks queue snapshot\n"
	for name, test := range map[string]struct {
		text    string
		counted bool
	}{
		"README.md":                        {markdown, true},
		"docs/A.md":                        {markdown, true},
		"llms.txt":                         {markdown, true},
		"benchmarks/run.sh":                {shell, true},
		"benchmarks/results/a.sh":          {shell, false},
		"integrations/a/skills/b/SKILL.md": {markdown, true},
		".claude/skills/c/SKILL.md":        {markdown, true},
		"Makefile":                         {"x:\n\t" + shell, true},
		"script/run":                       {shell, true},
		"script/run.sh":                    {shell, true},
		"script/run.py":                    {`subprocess.run(["corvint-tasks", "queue", "snapshot"])`, true},
		"web/run.mjs":                      {`spawn("corvint-tasks", ["queue", "snapshot"])`, true},
		"web/run.js":                       {`spawn("corvint-tasks", ["queue", "snapshot"])`, true},
		"web/run.ts":                       {`spawn("corvint-tasks", ["queue", "snapshot"])`, true},
		"internal/a/a.go":                  {"package a\n\nvar x = \"" + strings.TrimSpace(shell) + "\"\n", true},
		"examples/a_test.go":               {"package a\n\nvar x = \"" + strings.TrimSpace(shell) + "\"\n", true},
		"examples/test_a.py":               {`run(["corvint-tasks", "queue", "snapshot"])`, true},
		".github/workflows/a.yml":          {"  - run: " + shell, true},
		"docs/specs/s.md":                  {markdown, false},
		"docs/RELEASE-NOTES.md":            {markdown, false},
		".agent-evidence/a.md":             {markdown, false},
		".taskman/policy.json":             {`{"argv":["corvint-tasks","queue","snapshot"]}`, true},
		".taskman/tickets/V1-1.json":       {`{"argv":["corvint-tasks","queue","snapshot"]}`, false},
		".gitignore":                       {"/corvint-tasks\n", false},
		"internal/a/a_test.go":             {"package a\n\nvar x = \"" + strings.TrimSpace(shell) + "\"\n", false},
		"internal/a/testdata/a.sh":         {shell, false},
	} {
		tree := callerTree()
		tree[name] = &fstest.MapFile{Data: []byte(test.text)}
		uses, err := treeUses(tree)
		if err != nil {
			t.Fatal(err)
		}
		failures := checkCallers(commands, nil, uses)
		if !test.counted && len(failures) > 0 {
			t.Errorf("%s is not a caller: %v", name, failures)
		}
		if test.counted && (len(failures) != 1 || !strings.HasPrefix(failures[0], reasonCommandUnlisted+": "+name+":") ||
			!strings.Contains(failures[0], `"corvint-tasks queue snapshot"`)) {
			t.Errorf("%s: want one failure naming the file and the command, got %v", name, failures)
		}
	}
	for _, name := range []string{"README.md", "AGENTS.md", "docs/A.md", "examples/tasks-gate/policy.json",
		"integrations/a/skills/b/SKILL.md", ".claude/skills/c/SKILL.md"} {
		tree := callerTree()
		delete(tree, name)
		if _, err := treeUses(tree); err == nil {
			t.Errorf("a root without %s was accepted", name)
		}
	}
}

// TestTINV1013UnreadableFileIsRefused: a file the check cannot read fails instead of passing unread.
func TestTINV1013UnreadableFileIsRefused(t *testing.T) {
	commands := vendoredContract(t).commands
	for name, test := range map[string]struct {
		file   trackedFile
		text   string
		detail string
	}{
		"unknown kind":  {trackedFile{"script/run.fish", true}, "corvint-tasks claim", "cannot read this kind of file"},
		"broken Go":     {trackedFile{"internal/a.go", true}, "corvint-tasks claim", "cannot read this kind of file"},
		"link":          {trackedFile{"script/run.sh", false}, "corvint-tasks claim", "is a link"},
		"unknown clean": {trackedFile{"script/run.fish", true}, "echo hello", ""},
		"repository":    {trackedFile{"script/a.txt", true}, "the spec in beamfall/corvint-tasks", ""},
	} {
		tree := callerTree()
		var list []trackedFile
		for file := range tree {
			list = append(list, trackedFile{file, true})
		}
		tree[test.file.name] = &fstest.MapFile{Data: []byte(test.text)}
		uses, err := callerUses(tree, append(list, test.file))
		if err != nil {
			t.Fatal(err)
		}
		var failures []string
		for _, f := range checkCallers(commands, nil, uses) {
			if strings.HasPrefix(f, reasonCommandUnread+": "+test.file.name) && strings.Contains(f, test.detail) {
				failures = append(failures, f)
			} else if test.detail == "" || !strings.Contains(f, "unreadable") {
				t.Errorf("%s: unexpected %s", name, f)
			}
		}
		if (len(failures) == 1) != (test.detail != "") {
			t.Errorf("%s: got %v", name, failures)
		}
	}
}

func TestTINV1013ExemptionsOnlyShrink(t *testing.T) {
	commands := vendoredContract(t).commands
	snapshot, unreadable := use{file: "docs/A.md", call: call{1, "queue snapshot"}}, use{file: "docs/A.md", call: call{2, unread}}
	exempt := exemptions{"docs/A.md": {"queue snapshot": 1, unread: 1}}
	for name, test := range map[string]struct {
		uses []use
		want []string
	}{
		"exact":              {[]use{snapshot, unreadable}, nil},
		"one use more":       {[]use{snapshot, unreadable, snapshot}, []string{reasonCommandUnlisted + ": docs/A.md:1"}},
		"one unread more":    {[]use{snapshot, unreadable, unreadable}, []string{reasonCommandUnread + ": docs/A.md:2"}},
		"another file":       {[]use{snapshot, unreadable, {file: "docs/B.md", call: call{3, "queue snapshot"}}}, []string{reasonCommandUnlisted + ": docs/B.md:3"}},
		"one use fewer":      {[]use{unreadable}, []string{"stale-exemption: docs/A.md"}},
		"no use of anything": {nil, []string{"stale-exemption: docs/A.md", "stale-exemption: docs/A.md"}},
	} {
		failures := checkCallers(commands, exempt, test.uses)
		if !slices.EqualFunc(failures, test.want, strings.HasPrefix) {
			t.Errorf("%s: got %q, want %q", name, failures, test.want)
		}
	}
}

// TestTINV1013ExemptionsAreVisible: a passing check names each exempted file, command and count.
func TestTINV1013ExemptionsAreVisible(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"callers", "--root", "../.."}, &stdout, &stderr); code != exitOK {
		t.Fatalf("exit %d, stderr %q", code, &stderr)
	}
	for file, commands := range outsideList {
		for command, n := range commands {
			if want := fmt.Sprintf("EXEMPT %s: %d use(s) of ", file, n) + shown(command); !strings.Contains(stdout.String(), want) {
				t.Errorf("no line %q in %s", want, &stdout)
			}
		}
	}
}

func TestTINV1013CommandsAreRead(t *testing.T) {
	const none = "(none)" // a use whose command cannot be read
	for _, test := range []struct{ name, text, want string }{
		// Mentions, which start nothing.
		{"a.md", "prose about corvint-tasks queue status", ""},
		{"a.md", "`corvint-tasks` and `corvint-tasks-old queue status`", ""},
		{"a.md", "the repository `beamfall/corvint-tasks` and `/opt/corvint-tasks`", ""},
		{"a.md", "- item\n\n  prose of corvint-tasks widen in the item", ""},
		{"a.sh", `echo "no checkout of corvint-tasks here"`, ""},
		{"a.sh", "cat corvint-tasks.json corvint-tasks/README", ""},
		{"a.sh", "true # corvint-tasks widen", ""},
		{"a.js", "f() // corvint-tasks widen", ""},
		{"a.js", "/* corvint-tasks widen */", ""},
		{"a.js", "/**\n * corvint-tasks widen\n */", ""},
		{"a.py", "\"\"\"Read a file\nfrom corvint-tasks widen.\n\"\"\"", ""},
		{"a.go", "package a\n\n// corvint-tasks widen\nvar x = \"read by corvint-tasks widen\"", ""},
		{"a.go", "package a\n\nvar x = `is an item for a\ncorvint-tasks widen; it`", ""},
		{"a.json", "{\"a\": \"`corvint-tasks` widen\"}", ""},
		{"a.json", `{"a": "corvint-tasks widens its own list."}`, ""},
		{"a.go", "package a\n\nvar x = y == \"corvint-tasks\"", ""},
		{"a.go", "package a\n\nfunc f() {\n\tswitch y {\n\tcase \"corvint-tasks\":\n\t}\n}", ""},

		// Listed or not, the command is read.
		{"a.md", "`corvint-tasks --root DIR ticket show V1-1`", "1 ticket show"},
		{"a.md", "wrapped `corvint-tasks ticket\nshow V1-1`", "1 ticket show"},
		{"a.md", "```sh\ncorvint-tasks receipt \\\n  put FILE | corvint-tasks widen\n```", "2 receipt put,2 widen"},
		{"a.md", "`corvint-tasks claim --next`", "1 claim"},
		{"a.md", "text\n\n    corvint-tasks widen", "3 widen"},
		{"a.md", "text\n\n\tcorvint-tasks widen", "3 widen"},
		{"a.md", "- item\n\n      corvint-tasks widen", "3 widen"},
		{"a.md", "<code>corvint-tasks widen</code>", "1 widen"},
		{"a.md", "> ```\n> corvint-tasks widen\n> ```", "2 widen"},
		{"a.md", "```\n~~~\n```\n`corvint-tasks widen`", "4 widen"},
		{"a.md", "~~~\n```\ncorvint-tasks widen\n~~~", "3 widen"},
		{"a.md", "````\n```\ncorvint-tasks widen\n````", "3 widen"},
		{"a.json", `{"argv":["corvint-tasks","receipt","audit","--witness-receipts"]}`, "1 receipt audit"},
		{"a.json", "{\"argv\":[\n\"corvint-tasks\",\n\"ticket\",\n\"widen\"]}", "2 ticket widen"},
		{"a.json", "{\"argv\":[\"corvint-tasks\", \"--root\",\n\".\", \"widen\"]}", "1 widen"},
		{"a.json", `{"a": "corvint-tasks widen"}`, "1 widen"},
		{"a.json", `{"a": "corvint-tasks export ."}`, "1 export"},
		{"a.json", `{"a": "Run corvint-tasks widen first."}`, "1 widen"},
		{"a.sh", "# corvint-tasks work deliver\ncorvint-tasks receipt put \"$1\"", "2 receipt put"},
		{"a.sh", "corvint-tasks --lock-wait 5 widen", "1 widen"},
		{"a.sh", "corvint-tasks --json --root . widen", "1 widen"},
		{"a.sh", "corvint-tasks --root store widen", "1 widen"},
		{"a.sh", "#!/usr/bin/env corvint-tasks widen", "1 widen"},
		{"a.js", "/* note */ exec(\"corvint-tasks widen\")", "1 widen"},
		{"a.sh", "corvint-tasks.exe widen", "1 widen"},
		{"a.sh", "/opt/bin/corvint-tasks widen", "1 widen"},
		{"a.sh", `echo "a # b"; corvint-tasks widen`, "1 widen"},
		{"a.sh", `echo 'a # b'; corvint-tasks widen`, "1 widen"},
		{"a.sh", "bash -c \"corvint-tasks widen\"", "1 widen"},
		{"a.js", "exec(\"http://x // y\"); exec(\"corvint-tasks widen\")", "1 widen"},
		{"a.js", "exec(`corvint-tasks widen`)", "1 widen"},
		{"a.py", "run([\n    \"corvint-tasks\",\n    \"widen\",\n])", "2 widen"},
		{"a.py", "\"\"\"One line.\"\"\"\nrun(\"corvint-tasks widen\")", "2 widen"},
		{"Makefile", "x:\n\t@corvint-tasks widen", "2 widen"},
		{"a.go", "package a\n\nvar c = exec.Command(\"corvint-tasks\", \"ticket\",\n\t\"widen\")", "3 ticket widen"},
		{"a.go", "package a\n\nvar c = []string{\"corvint-tasks\", \"widen\"}", "3 widen"},
		{"a.go", "package a\n\nvar c = `\ncorvint-tasks widen`", "4 widen"},
		{"a.sh", "${CORVINT_TASKS:-corvint-tasks} widen", "1 widen"},
		{"a.sh", "${CORVINT_TASKS-corvint-tasks} widen", "1 widen"},
		{"a.sh", "`corvint-tasks` widen", "1 widen"},

		// The name is a command, but no command word can be read after it.
		{"a.sh", "T=corvint-tasks\n$T widen", "1 " + none},
		{"a.json", "{\"command\": \"corvint-tasks\",\n\"args\": [\"widen\"]}", "1 " + none},
		{"a.sh", `corvint-tasks "$cmd"`, "1 " + none},
		{"a.sh", `corvint-tasks --root . $cmd`, "1 " + none},
		{"a.sh", "corvint-tasks", "1 " + none},
		{"a.md", "```\ncorvint-tasks $X\n```", "2 " + none},
		{"a.md", "`T=corvint-tasks`", "1 " + none},
		{"a.yml", "command:\n  - corvint-tasks\n  - widen", "2 " + none},
		{"a.py", "run([\"corvint-tasks\", *args])", "1 " + none},
		{"a.py", "TOOL = \"corvint-tasks\"", "1 " + none},
		{"a.js", "const tool = 'corvint-tasks'", "1 " + none},
		{"a.go", "package a\n\nvar c = exec.Command(\"corvint-tasks\", args...)", "3 " + none},
		{"a.go", "package a\n\nconst tool = \"corvint-tasks\"", "3 " + none},
	} {
		calls, ok := readCalls(test.name, test.text)
		if !ok {
			t.Errorf("%s %q cannot be read", test.name, test.text)
		}
		var got []string
		for _, c := range calls {
			if c.command == unread {
				c.command = none
			}
			got = append(got, fmt.Sprintf("%d %s", c.line, c.command))
		}
		if got := strings.Join(got, ","); got != test.want {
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
	refusals, err := callerRefusals(t.Context(), c, t.TempDir(), nil)
	if err != nil || len(refusals) != 1 || refusals[0].code != reasonCommandListMissing {
		t.Fatalf("got %v %v", refusals, err)
	}
	var stdout, stderr bytes.Buffer
	if code := reportCallers(refusals, &stdout, &stderr); code != exitNotRun || !strings.Contains(stderr.String(), "NOT_RUN "+reasonCommandListMissing) || stdout.Len() > 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, &stderr, &stdout)
	}
}
