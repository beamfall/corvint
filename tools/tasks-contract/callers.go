// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// callerGlobs are the Corvint-side callers of TIN-V1-013: the I1 gate example, the agent packages and
// skills, and the documentation a user or contributor follows. Specs, decisions, plans, build-log
// entries and release notes record what was run at the time, so they are not callers.
var callerGlobs = []string{
	"README.md", "AGENTS.md", "CONTRIBUTING.md", "ROADMAP.md", "docs/*.md",
	"examples/**", "integrations/**", ".claude/skills/**",
}

var callerKinds = []string{".md", ".json", ".sh", ".toml", ".yml", ".yaml"}

// outsideList names the commands contributor documentation uses today that the Tasks list does not
// contain. They drive this repository's own lanes with a development build of corvint-tasks and are
// no part of the 1.0 contract. The list only shrinks: an entry no caller needs fails the check.
var outsideList = map[string][]string{
	".claude/skills/corvint-lane-flow/SKILL.md": {"ticket delivery-screen"},
	"ROADMAP.md": {"release list"},
	"docs/LANE-ORCHESTRATION.md": {
		"dispatch", "queue parity", "queue snapshot", "ticket delivery-screen", "ticket digest",
		"ticket orphan-lanes", "ticket recur", "ticket similar", "widen", "work deliver", "work start",
	},
	"docs/SELF-DEVELOPMENT.md": {"criterion-binding capture"},
}

// use is one corvint-tasks command a caller names.
type use struct{ file, command string }

var (
	tasksCall = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])corvint-tasks((?:[ ]+[^ ]+)*)`)
	// commandWord is a word of a command name; anything else ends the command.
	commandWord = regexp.MustCompile(`^[a-z][a-z-]*$`)
	fenceLine   = regexp.MustCompile("^\\s*(?:```|~~~)")
	codeSpan    = regexp.MustCompile("`([^`]+)`")
	argvMarks   = strings.NewReplacer(`"`, " ", `'`, " ", ",", " ", "[", " ", "]", " ", "(", " ", ")", " ")
	callEnd     = regexp.MustCompile(`[|;&<>]`)
	comment     = regexp.MustCompile(`(?m)(^|\s)#.*$`)
)

// callerUses lists every corvint-tasks command the callers under root name. It opens no directory
// outside callerGlobs, and a missing one is an error: a wrong root never passes as clean.
func callerUses(root fs.FS) ([]use, error) {
	var uses []use
	read := func(name string) error {
		if !slices.Contains(callerKinds, path.Ext(name)) || strings.HasPrefix(name, "docs/RELEASE-NOTES") {
			return nil
		}
		raw, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		for _, command := range commandsIn(name, string(raw)) {
			uses = append(uses, use{name, command})
		}
		return nil
	}
	for _, glob := range callerGlobs {
		base, tree := strings.CutSuffix(glob, "/**")
		if !tree {
			base = path.Dir(glob)
		}
		if base == "." {
			if err := read(glob); err != nil {
				return nil, err
			}
			continue
		}
		err := fs.WalkDir(root, base, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && !tree && name != base {
				return fs.SkipDir
			}
			if matched, _ := path.Match(glob, name); !d.Type().IsRegular() || !tree && !matched {
				return nil
			}
			return read(name)
		})
		if err != nil {
			return nil, err
		}
	}
	return uses, nil
}

// commandsIn returns the commands text names. Markdown names one only inside a code span or a fenced
// block; prose about corvint-tasks is not a call.
func commandsIn(name, text string) []string {
	var code []string
	if path.Ext(name) != ".md" {
		code = shellLines(text)
	} else {
		var prose strings.Builder
		var block []string
		fenced := false
		for line := range strings.Lines(text) {
			switch {
			case fenceLine.MatchString(line):
				fenced = !fenced
				prose.WriteString("\n")
			case fenced:
				block = append(block, line)
			default:
				prose.WriteString(line)
			}
		}
		code = shellLines(strings.Join(block, ""))
		for _, span := range codeSpan.FindAllStringSubmatch(prose.String(), -1) {
			code = append(code, strings.Join(strings.Fields(span[1]), " "))
		}
	}
	var out []string
	for _, line := range code {
		for _, part := range callEnd.Split(line, -1) {
			words := strings.Join(strings.Fields(argvMarks.Replace(part)), " ")
			for _, call := range tasksCall.FindAllStringSubmatch(words, -1) {
				if command := commandName(strings.Fields(call[1])); command != "" {
					out = append(out, command)
				}
			}
		}
	}
	return out
}

// shellLines drops comments and joins continued lines.
func shellLines(text string) []string {
	return strings.Split(strings.ReplaceAll(comment.ReplaceAllString(text, ""), "\\\n", " "), "\n")
}

// commandName skips the global arguments and returns the one or two command words, or "".
func commandName(words []string) string {
	for len(words) > 0 && strings.HasPrefix(words[0], "--") {
		if words[0] == "--root" && len(words) > 1 {
			words = words[1:]
		}
		words = words[1:]
	}
	n := 0
	for n < len(words) && n < 2 && commandWord.MatchString(words[n]) {
		n++
	}
	return strings.Join(words[:n], " ")
}

// checkCallers returns one failure per unlisted command (TIN-V1-013) and per stale exemption.
func checkCallers(commands []supportedCommand, exempt map[string][]string, uses []use) []string {
	var failures []string
	needed := map[use]bool{}
	for _, u := range uses {
		if listed(commands, u.command) {
			continue
		}
		if slices.Contains(exempt[u.file], u.command) {
			needed[u] = true
			continue
		}
		failures = append(failures, fmt.Sprintf("%s: %s calls %q, which %s does not list", reasonCommandUnlisted, u.file, "corvint-tasks "+u.command, commandsFile))
	}
	for file, list := range exempt {
		for _, command := range list {
			if !needed[use{file, command}] {
				failures = append(failures, fmt.Sprintf("stale-exemption: %s no longer needs %q; remove it from outsideList", file, command))
			}
		}
	}
	slices.Sort(failures)
	return slices.Compact(failures)
}

// reportExemptions names every exempted use, so that a pass never hides one.
func reportExemptions(command string, exempt map[string][]string, stdout io.Writer) {
	for _, file := range slices.Sorted(maps.Keys(exempt)) {
		for _, name := range exempt[file] {
			fmt.Fprintf(stdout, "tasks-contract %s: EXEMPT %s calls the unlisted \"corvint-tasks %s\"\n", command, file, name)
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
