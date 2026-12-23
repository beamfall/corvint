// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// A run reads the config of the folder it starts in, or the one it is told to, for every test it
// runs, also for those below a folder with a found config of its own. So such a folder hides the
// configs above it only when nothing is seen to start the runner above it (TJAA-V0-1190). This file
// finds the folders that Vitest and Jest start in. Every other runner with a config keeps the suite.

var (
	jestWord    = runnerWord(`jest|jest-cli|@jest/core`)
	vitestWord  = runnerWord(`vitest`)
	viteConfig  = runnerWord(`vite\.config`)
	viteCommand = regexp.MustCompile(`(?:^|[\s/])vite(?:\s|$)`)

	// runnerNames report a text that names the runner, or a config of it that a script may be given.
	runnerNames = map[string]func(text string) bool{
		runnerJest: jestWord.MatchString,
		runnerVitest: func(text string) bool {
			return vitestWord.MatchString(text) || viteConfig.MatchString(text) && !viteCommand.MatchString(text)
		},
	}

	// entersFolder matches a command line that goes to a folder below and then runs one command there.
	entersFolder = regexp.MustCompile(`^\s*cd\s+((?:\./)?\w[\w.-]*(?:/\w[\w.-]*)*)/?\s*&&\s*([\w ./:,=@+-]+)$`)
	// harmlessPath matches a path outside the folder that decides nothing about the tests: where a
	// program is, or where output goes.
	harmlessPath = regexp.MustCompile(`(?:\.\./)+node_modules/(?:\.bin/)?(?:[\w@-][\w@.-]*/?)+|--(?:coverageDirectory|coverage\.reportsDirectory|outputFile(?:\.\w+)?|cacheDirectory)(?:=|\s+)[\w./-]+`)
	// leavesFolder matches what a text needs to name another folder: a way up, an absolute path or
	// something that a shell expands.
	leavesFolder = regexp.MustCompile("\\.\\.|[$`~%]|(?:^|[\\s=:,\"'])/")
	// managerElsewhere matches a manager, before the runner in one command, with a flag or a word
	// that can name another package.
	managerElsewhere = regexp.MustCompile(`\b(?:npm|pnpm|yarn|bun|npx|bunx|lerna|nx|turbo|rush)\s+(?:\S+\s+)*?(?:-\S+|workspaces?|foreach)\s`)
	managerQuiet     = regexp.MustCompile(`\s(?:--no-install|--no|--yes|-y|--silent|-s|--)(?:\s|$)`)

	jestPackages = stringSet([]string{"jest", "jest-cli", "@jest/core"})
	// startlessNames are settings that name a runner, or a plugin for it, and start nothing.
	startlessNames = stringSet([]string{
		".eslintrc", ".eslintrc.json", ".eslintrc.yml", ".eslintrc.yaml", ".babelrc", ".babelrc.json", "renovate.json", "dependabot.yml", "pnpm-workspace.yaml",
	})
)

// runnerWord matches a name as a word of its own. A `:` beside it makes it the name of a script or a
// key, and a `\n` written before it is no part of it.
func runnerWord(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\w@.:-]|\\[nrt])(?:` + name + `)(?:[^\w:-]|$)`)
}

// markRunnerStarts sets startedAbove on each found config that hides another one of its runner.
// Nothing is read in a repository without such a config.
func markRunnerStarts(root *affected.Source, files []string, configs []config, bodies map[string]string) {
	for _, runner := range []string{runnerVitest, runnerJest} {
		hides := func(below config) bool {
			return below.runner == runner && defaultConfigNames[runner][path.Base(below.path)] && slices.ContainsFunc(configs, func(above config) bool {
				return above.runner == runner && startsAbove(above.directory, below)
			})
		}
		if !slices.ContainsFunc(configs, hides) {
			continue
		}
		folders := runnerStartFolders(root, files, bodies, runner)
		for index := range configs {
			if hides(configs[index]) {
				configs[index].startedAbove = slices.ContainsFunc(folders, func(folder string) bool { return startsAbove(folder, configs[index]) })
			}
		}
	}
}

// startsAbove reports a folder strictly above that of the config. Every folder is inside the root, the
// root too.
func startsAbove(folder string, below config) bool {
	return folder != below.directory && inside(below.directory, folder)
}

// runnerStartFolders returns the folders in which a text of the repository starts the runner. A
// package script starts in the folder of its package.json, and any other file at the root, as does a
// text that can leave its folder and a file that cannot be read.
func runnerStartFolders(root *affected.Source, files []string, bodies map[string]string, runner string) []string {
	named := runnerNames[runner]
	var folders []string
	for _, name := range files {
		switch {
		case path.Base(name) == "package.json":
			folders = append(folders, jsonStarts(named, name, bodies[name])...)
		case moduleStartsRunner(named, runner, name, bodies[name]):
			return []string{"."}
		}
	}
	others, complete, err := commandFiles(root)
	if err != nil || !complete {
		return []string{"."}
	}
	for _, name := range others {
		if startlessNames[path.Base(name)] {
			continue
		}
		text, read, blocked := commandText(root, name, bodies)
		if _, config := configRunner(name, text); config && !blocked {
			continue
		}
		switch extension := path.Ext(name); {
		case blocked:
			return []string{"."}
		case !read || !named(text):
		case extension == ".json" || extension == ".jsonc" || extension == ".code-workspace":
			folders = append(folders, jsonStarts(named, name, text)...)
		case hasSourceExtension(name):
			if moduleStartsRunner(named, runner, name, text) {
				return []string{"."}
			}
		case vitestProgramExtensions[extension]:
			if code := programCode(text); named(code) && programStarts.MatchString(code) {
				return []string{"."}
			}
		default:
			folders = append(folders, commandFileStarts(named, name, text)...)
		}
	}
	return folders
}

// startFolder returns the folder that a command line, read in folder, starts the runner in, or the
// root when it can be any other one.
func startFolder(named func(string) bool, text, folder string) string {
	if entered := entersFolder.FindStringSubmatch(text); entered != nil {
		folder, text = path.Join(folder, entered[1]), entered[2]
	}
	if leavesFolder.MatchString(harmlessPath.ReplaceAllString(text, " ")) {
		return "."
	}
	for _, command := range strings.FieldsFunc(text, func(character rune) bool { return strings.ContainsRune(";&|\n", character) }) {
		for managerQuiet.MatchString(command) {
			command = managerQuiet.ReplaceAllString(command, " ")
		}
		if found := managerElsewhere.FindStringIndex(command); found != nil && !named(command[:found[1]]) && named(command[found[1]-1:]) {
			return "."
		}
	}
	return folder
}

// jsonStarts reads the strings of a JSON file: of a package.json its scripts and the fields of
// tools, and of any other file every value. Only a package.json tells the folder it starts in.
func jsonStarts(named func(string) bool, name, body string) []string {
	if !named(body) {
		return nil
	}
	manifest := path.Base(name) == "package.json"
	texts, err := jsonTexts(body)
	if err != nil {
		return []string{"."}
	}
	var folders []string
	for _, text := range texts {
		if text.key || !named(text.text) || manifest && manifestData[text.field] {
			continue
		}
		if !manifest {
			return []string{"."}
		}
		folders = append(folders, startFolder(named, text.text, path.Dir(name)))
	}
	return folders
}

// commandFileStarts reads a shell, YAML, Make, Docker, TOML or other file line by line, without the
// comments and the lines that only name something. Another line or a setting may have changed the
// folder before, so a command counts as a start at the root, also behind a cd of its own.
func commandFileStarts(named func(string) bool, name, body string) []string {
	kind := commandFileKind(name, body)
	lines := withoutComments(kind, name, strings.Split(body, "\n"))
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " \t\r")
	}
	for index, line := range lines {
		if !named(line) {
			continue
		}
		command := true
		switch kind {
		case yamlText:
			_, command = yamlCommand(lines, index)
		case makeText:
			command = line != strings.TrimLeft(line, " \t") || !makeLabel.MatchString(line)
		}
		if command {
			return []string{"."}
		}
	}
	return nil
}

// moduleStartsRunner reports a module that names the runner in a string and starts programs, or that
// imports the interface Jest is started through. That of Vitest keeps the suite (TJAA-V0-1188).
func moduleStartsRunner(named func(string) bool, runner, name, body string) bool {
	if !hasSourceExtension(name) || strings.HasSuffix(name, ".d.ts") || !strings.Contains(body, runner) {
		return false
	}
	if _, config := configRunner(name, body); config {
		return false
	}
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) {
		return named(body)
	}
	starts := moduleStarts.MatchString(clean)
	for _, span := range moduleStrings(clean) {
		text, before := clean[span[0]:span[1]], clean[max(0, span[0]-401):max(0, span[0]-1)]
		switch {
		case importPlace.MatchString(before):
			if runner == runnerJest && jestPackages[text] && !typeImportPlace.MatchString(before) {
				return true
			}
		case starts && named(text):
			return true
		}
	}
	return false
}
