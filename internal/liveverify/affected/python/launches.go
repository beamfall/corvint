// SPDX-License-Identifier: Apache-2.0

package python

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// This file links a module to the files it may launch (AFP-V0-884). A string
// literal that names a program file or a module may start it, in the module
// itself or through a helper the literal is passed to, so no launching call is
// required: the edge can only widen a selection. The graph follows the edges
// from file to file, each unit once, so a chain and a cycle of launches need
// no bound here.

// maxLaunchedFiles bounds the files one unit is linked to. A unit over it is
// linked to every owned file; tests lower it.
var maxLaunchedFiles = affected.MaxPathsPerUnit

// programSuffixes are the file names an interpreter or a run tool takes as a
// program.
var programSuffixes = []string{
	".py", ".sh", ".bash", ".bats", ".zsh", ".ksh", ".js", ".mjs", ".cjs",
	".ts", ".mts", ".cts", ".go", ".rb", ".swift", ".java", ".kts",
}

// launchedModule matches a module name after an option that ends in `m`
// (`-m`, `-um`), in one literal or the next, or in a call that loads a module
// by name.
var launchedModule = regexp.MustCompile(`(?:-[A-Za-z]*m['"]?[\s,\\]*[bfrtuBFRTU]{0,2}['"]?|\b(?:run_module|import_module|find_spec|__import__)\(\s*[bfrtuBFRTU]{0,2}['"])([A-Za-z_]\w*)`)

// commandOption matches the option that takes program text, and
// packageInText the package of a `from` import such text holds, whatever it
// takes from it. importedInText matches the names an import statement lists, with
// the package of a `from` import, where they are plain names. An escaped line end
// (leadingGap) may stand before a statement and before each name.
var (
	commandOption  = regexp.MustCompile(`-[A-Za-z]*c['"\s]`)
	packageInText  = regexp.MustCompile(`(?:\b|\\[nrt])from\s+([A-Za-z_]\w*(?:\.\w+)*)`)
	importedInText = regexp.MustCompile(`(?:\b|\\[nrt])(?:from\s+([A-Za-z_]\w*(?:\.\w+)*)\s+)?import(?:\s+|\s*\(` + textGap + `)(` + importedName + `(?:` + textGap + `,` + textGap + importedName + `)*)`)
	leadingGap     = regexp.MustCompile(`^` + textGap)
)

// textGap matches the blanks and escaped line ends between two names.
const textGap = `(?:\s|\\[nrt])*`

// importedName matches one name an import statement lists, renamed or not.
const importedName = `[A-Za-z_]\w*(?:\.\w+)*(?:\s+as\s+\w+)?`

// goCommand matches a subcommand of the go tool that takes a file, after `go`
// or as a literal of its own (`[GO, 'run', 'main.go']`).
var goCommand = regexp.MustCompile(`\bgo\s+(?:run|build|test|vet|install|generate)\b|['"](?:run|build|test|vet|install|generate)['"]`)

// launchingText returns text without what nothing runs: comments, and string
// literals that are a statement of their own, as a docstring is. It is the
// whole text when its literals do not tokenize. A literal with a doctest
// example stays, for doctest runs it.
func launchingText(text string) string {
	var kept strings.Builder
	copied, depth := 0, 0
	drop := func(start, end int) {
		kept.WriteString(text[copied:start])
		copied = end
	}
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '#':
			end := lineEnd(text, index)
			drop(index, end)
			index = end
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '"', '\'':
			end, ok := literalEnd(text, index, 0)
			if !ok {
				return text
			}
			start := index - len(literalPrefix(text, index))
			if depth == 0 && isStatement(text, start, end) && !strings.Contains(text[start:end], ">>>") {
				drop(start, end)
			}
			index = end - 1
		}
	}
	kept.WriteString(text[copied:])
	return kept.String()
}

// isStatement reports that text[start:end], outside every bracket, has its
// logical line to itself.
func isStatement(text string, start, end int) bool {
	before := strings.TrimRight(text[:start], " \t\f")
	if before != "" && !strings.HasSuffix(before, "\n") {
		return false
	}
	before = strings.TrimSuffix(strings.TrimSuffix(before, "\n"), "\r")
	if strings.HasSuffix(before, "\\") {
		return false
	}
	after := strings.TrimLeft(text[end:], " \t\r\f")
	return after == "" || after[0] == '\n' || after[0] == '#'
}

// launchedNames adds to into the module names text launches that its path
// tokens do not hold: a name without a dot, and one program text imports.
func launchedNames(text string, into map[string]bool) {
	for _, match := range launchedModule.FindAllStringSubmatch(text, -1) {
		into[match[1]] = true
	}
	if !commandOption.MatchString(text) {
		return
	}
	for _, match := range packageInText.FindAllStringSubmatch(text, -1) {
		into[match[1]] = true
	}
	for _, match := range importedInText.FindAllStringSubmatch(text, -1) {
		within := ""
		if match[1] != "" {
			within = match[1] + "."
		}
		for _, name := range strings.Split(match[2], ",") {
			into[within+strings.Fields(leadingGap.ReplaceAllString(name, ""))[0]] = true
		}
	}
}

// linkLaunches adds to each unit an edge to the owner of every program file
// its tokens name and to every module its tokens or names name (AFP-V0-884).
// Each is a path import, which keeps it apart from what the unit imports: a
// name is no proof of a launch. runsGo tells which units name a go command:
// without one, a Go file name with no directory is a file of a fixture, unless
// it names a file beside the module.
func linkLaunches(units []affected.Unit, tokens, names []map[string]bool, runsGo []bool, listed []string, moduleNames map[string][]string) {
	programs := make(map[string][]string)
	for _, unitTokens := range tokens {
		for token := range unitTokens {
			for _, name := range programNames(token) {
				programs[name] = nil
			}
		}
	}
	for _, relative := range listed {
		for name, more := relative, true; more; _, name, more = strings.Cut(name, "/") {
			if files, wanted := programs[name]; wanted {
				programs[name] = append(files, relative)
			}
		}
	}
	source := make(map[string]string, len(units))
	for _, unit := range units {
		source[unit.ID] = slices.Concat(unit.Sources, unit.Tests)[0]
	}
	for index := range units {
		unit := &units[index]
		files := make(map[string]bool)
		module := func(name string) {
			for _, name := range []string{name, name + ".__main__"} {
				for _, target := range moduleNames[name] {
					if target != unit.ID && !slices.Contains(unit.Imports, target) {
						files[source[target]] = true
					}
				}
			}
		}
		directory := path.Dir(source[unit.ID])
		for token := range tokens[index] {
			for _, name := range programNames(token) {
				if len(programs[name]) == 0 {
					continue
				}
				for _, file := range programs[name] {
					// Go fixtures call their files `main.go`, as commands do.
					if !strings.HasSuffix(name, ".go") || strings.Contains(name, "/") || runsGo[index] || path.Dir(file) == directory {
						files[file] = true
					}
				}
				break
			}
			// `-mtool.gen` holds its option.
			_, attached, _ := strings.Cut(token, "m")
			module(token)
			if strings.HasPrefix(token, "-") {
				module(attached)
			}
		}
		for name := range names[index] {
			module(name)
		}
		switch {
		case len(files) > maxLaunchedFiles:
			unit.PathImports = []string{"..."}
		case len(files) != 0:
			unit.PathImports = sortedKeys(files)
		}
	}
}

// programNames lists the trailing path components of the program files token
// may name, the longest first: a token may start with a directory the
// repository lies in (`/work/lib/y.py`), and only an absolute one with nothing
// but that directory (`/work/gen.py`). A token without an extension names a
// program or a directory Python runs (`__main__.py`). An `__init__.py` alone
// is a file every package has, and a Makefile is run by make, which other
// plugins read. A Go test file without a directory is a name in a fixture:
// `go run` refuses it.
func programNames(token string) []string {
	name := trailingComponents(token)
	base := path.Base(name)
	if !slices.ContainsFunc(programSuffixes, func(suffix string) bool { return strings.HasSuffix(base, suffix) }) {
		if !strings.Contains(token, "/") || name == "" || base == "Makefile" || strings.Contains(base, ".") {
			return nil
		}
		return []string{name, name + "/__main__.py"}
	}
	if name == "__init__.py" || !strings.Contains(token, "/") && strings.HasSuffix(name, "_test.go") {
		return nil
	}
	names := []string{name}
	_, name, more := strings.Cut(name, "/")
	for ; more && name != "__init__.py"; _, name, more = strings.Cut(name, "/") {
		if strings.Contains(name, "/") || strings.HasPrefix(token, "/") {
			names = append(names, name)
		}
	}
	return names
}
