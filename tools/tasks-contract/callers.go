// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// shippedTrees reach a user, so even their tests are read, and nothing in them can be exempt except
// by name in outsideList.
var shippedTrees = []string{"examples/", "integrations/", ".claude/skills/"}

// recordTrees hold tickets, evidence, benchmark data, decisions, plans, specs and build-log entries,
// which record what was run at the time and call nothing. This tool names the program it looks for.
var recordTrees = []string{".agent-evidence/", ".corvint/changes/", ".taskman/releases/", ".taskman/tickets/",
	"benchmarks/results/", "benchmarks/untouched-repository-v1/*/", "docs/agent-memory/", "docs/build-log/",
	"docs/decisions/", "docs/experiments/", "docs/plans/", "docs/specs/", "docs/RELEASE-NOTES", "tools/tasks-contract/"}

// testFile matches tests, which run a stub in place of corvint-tasks.
var testFile = regexp.MustCompile(`(?:_test\.[a-z]+|\.test\.[a-z]+|(?:^|/)test_[^/]*\.py)$|(?:^|/)testdata/`)

// unread is the command of a place where no command can be read. outsideList names such a place by
// unreadLine and the digest of its line, so that another use cannot take its entry.
const (
	unread     = ""
	unreadLine = "line "
)

// exemptions counts, for each file, the uses of each command the Tasks list does not contain.
type exemptions map[string]map[string]int

// outsideList names the uses outside the Tasks list, in files that drive this repository's own lanes
// with a development build of corvint-tasks and are no part of the 1.0 contract. An unread entry is a
// place where the name stands alone: a variable that holds it, a wrapper that passes its arguments on,
// or a value that names the product and starts nothing. The check cannot see what such a variable or
// wrapper runs later. The list only shrinks: one use more is refused, and so is an entry that counts
// more uses than there are. An edited line needs its new digest, which the refusal prints.
var outsideList = exemptions{
	".claude/skills/corvint-lane-flow/SKILL.md": {"ticket delivery-screen": 1},
	"ROADMAP.md": {"release list": 1},
	"docs/LANE-ORCHESTRATION.md": {"dispatch": 1, "queue parity": 1, "queue snapshot": 2, "ticket delivery-screen": 2,
		"ticket digest": 2, "ticket orphan-lanes": 1, "ticket recur": 1, "ticket similar": 1, "widen": 1,
		"work deliver": 1, "work start": 1, "line 541ca6ba1ae4": 1},
	"docs/SELF-DEVELOPMENT.md":          {"criterion-binding capture": 1},
	"examples/parity/sync.py":           {"line d0ea22ee62c6": 1},
	"internal/capcatalog/catalog.json":  {"line 52865fa2576d": 1, "line b8361e439c78": 1},
	"internal/capcatalog/mcp.go":        {"line 2859b204230a": 1, "line 5ba9818d62a5": 1},
	"internal/update/update.go":         {"line 5f8ea8f4fbc9": 1},
	"script/agent-preflight.sh":         {"line 40c1bfcdfe2c": 1},
	"script/lane-dispatch-check.sh":     {"ticket orphan-lanes": 2},
	"script/lane-dispatch.sh":           {"queue snapshot": 2, "ticket delivery-screen": 2},
	"script/lane-host-tt-verify.sh":     {"line 965229ec9cf0": 1},
	"script/lane-stage-inputs.sh":       {"queue snapshot": 1, "line ff4813a72e26": 1},
	"script/lane-transcript-metrics.py": {"line 830ddec92080": 1},
	"script/pr-landing-watch.sh":        {"ticket closeout-debt": 1},
	"script/ticket-gate.sh":             {"ticket recur": 1, "ticket reopen": 1},
}

// use is one place where a caller starts corvint-tasks. fault says why the file itself cannot be read.
type use struct {
	file string
	call
	fault string
	text  string // the line the use begins on
}

// key is how outsideList names the use in its file.
func (u use) key() string {
	if u.command != unread {
		return u.command
	}
	return unreadLine + digest([]byte(strings.TrimSpace(u.text)))[:12]
}

// trackedFile is one entry of the Git index.
type trackedFile struct {
	name    string
	regular bool
}

// trackedFiles lists the files Git tracks under root.
func trackedFiles(ctx context.Context, root string) ([]trackedFile, error) {
	out, err := git(ctx, root, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	var list []trackedFile
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		state, name, ok := strings.Cut(entry, "\t")
		if !ok {
			return nil, fmt.Errorf("git ls-files: unexpected entry %q", entry)
		}
		list = append(list, trackedFile{name, strings.HasPrefix(state, "100")})
	}
	return list, nil
}

// isCaller reports whether a tracked file may call corvint-tasks for this repository or its users.
func isCaller(name string) bool {
	for _, tree := range recordTrees {
		parent, nested := strings.CutSuffix(tree, "*/")
		if rest, ok := strings.CutPrefix(name, parent); ok && (!nested || strings.Contains(rest, "/")) {
			return false
		}
	}
	if path.Base(name) == ".gitignore" {
		return false
	}
	return inTree(name, shippedTrees) || !testFile.MatchString(name)
}

func inTree(name string, trees []string) bool {
	return slices.ContainsFunc(trees, func(tree string) bool { return strings.HasPrefix(name, tree) })
}

// callerUses lists every place where a tracked caller starts corvint-tasks. A list without the
// documented callers is an error: a wrong root never passes as clean.
func callerUses(files fs.FS, list []trackedFile) ([]use, error) {
	for _, want := range append([]string{"README.md", "AGENTS.md", "docs/"}, shippedTrees...) {
		if !slices.ContainsFunc(list, func(f trackedFile) bool { return strings.HasPrefix(f.name, want) }) {
			return nil, fmt.Errorf("no tracked %s: --root is not a Corvint repository", want)
		}
	}
	var uses []use
	for _, f := range list {
		if !isCaller(f.name) {
			continue
		}
		if !f.regular {
			uses = append(uses, use{file: f.name, fault: "is a link, which the check does not follow"})
			continue
		}
		raw, err := fs.ReadFile(files, f.name)
		if err != nil {
			return nil, err
		}
		text := string(raw)
		if !tasksName.MatchString(text) {
			continue
		}
		calls, ok := readCalls(f.name, text)
		if !ok {
			uses = append(uses, use{file: f.name, fault: "names corvint-tasks, but the check cannot read this kind of file"})
		}
		lines := strings.Split(text, "\n")
		for _, c := range calls {
			uses = append(uses, use{file: f.name, call: c, text: lines[c.line-1]})
		}
	}
	return uses, nil
}

// checkCallers returns one failure for each use that is unlisted or cannot be read (TIN-V1-013), and
// for each stale exemption.
func checkCallers(commands []supportedCommand, exempt exemptions, uses []use) []string {
	var failures []string
	counted := exemptions{}
	for _, u := range uses {
		at := fmt.Sprintf("%s:%d", u.file, u.line)
		switch {
		case u.fault != "":
			failures = append(failures, fmt.Sprintf("%s: %s %s", reasonCommandUnread, u.file, u.fault))
			continue
		case u.command != unread && listed(commands, u.command):
			continue
		}
		if counted[u.file] == nil {
			counted[u.file] = map[string]int{}
		}
		key := u.key()
		counted[u.file][key]++
		switch {
		case counted[u.file][key] <= exempt[u.file][key]:
		case u.command == unread:
			failures = append(failures, fmt.Sprintf("%s: %s starts corvint-tasks, but no command can be read there (%s)", reasonCommandUnread, at, key))
		default:
			failures = append(failures, fmt.Sprintf("%s: %s calls %q, which %s does not list", reasonCommandUnlisted, at, "corvint-tasks "+u.command, commandsFile))
		}
	}
	for file, list := range exempt {
		for command, allowed := range list {
			if got := counted[file][command]; got < allowed {
				failures = append(failures, fmt.Sprintf("stale-exemption: %s has %d use(s) of %s, but outsideList allows %d; lower it", file, got, shown(command), allowed))
			}
		}
	}
	slices.Sort(failures)
	return failures
}

func shown(command string) string {
	if strings.HasPrefix(command, unreadLine) {
		return "corvint-tasks without a readable command, " + command
	}
	return strconv.Quote("corvint-tasks " + command)
}

// reportExemptions names every exempted use, so that a pass never hides one.
func reportExemptions(command string, exempt exemptions, stdout io.Writer) {
	for _, file := range slices.Sorted(maps.Keys(exempt)) {
		for _, name := range slices.Sorted(maps.Keys(exempt[file])) {
			fmt.Fprintf(stdout, "tasks-contract %s: EXEMPT %s: %d use(s) of %s\n", command, file, exempt[file][name], shown(name))
		}
	}
}

// listed accepts a listed command, and a one-word command followed by a word its arguments offer:
// "claim local" is a claim, "release list" is not a release.
func listed(commands []supportedCommand, command string) bool {
	first, second, _ := strings.Cut(command, " ")
	return slices.ContainsFunc(commands, func(c supportedCommand) bool {
		return c.Command == command || c.Command == first && strings.Contains(c.Arguments, "|"+second+">")
	})
}
