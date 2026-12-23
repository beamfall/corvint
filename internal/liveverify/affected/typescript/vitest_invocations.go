// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// Every way this repository starts Vitest has to be a plain run of the config Vitest finds itself
// (TJAA-V0-1188). A run given another config, folder or project, or arguments from its own caller,
// reads files the graph does not know. The reader is an allow-list over command words: a word it
// does not know after `vitest` keeps the suite.

const vitestStarterWord = `vitest(?:\.(?:mjs|js|cmd|ps1|exe))?`

var (
	// vitestStarter matches a command word that is the Vitest binary.
	vitestStarter = regexp.MustCompile(`^(?:.*/)?` + vitestStarterWord + `(?:@\S+)?$|/vitest/dist/`)
	// vitestMention finds the binary's name in source text.
	vitestMention = regexp.MustCompile(`(^|[^\w.$@-])` + vitestStarterWord + `(?:@[\w.^~-]+)?($|[^\w./@-]|[./-]($|\W)|/dist/)`)
	// vitestStored matches a variable, an array or a shell alias that holds the binary.
	vitestStored = regexp.MustCompile(`(?m)[\w.-]+\s*[:?+]?=\s*(?:"[^"]*|'[^']*|\$?\([^)]*|[^\s"'(]*)\b` + vitestStarterWord + `(?:["'\s)};&|]|$)` +
		`|^[ \t]*[\w.-]+[ \t]*(?:[:?+]=|[ \t]=[ \t]).*\b` + vitestStarterWord + `(?:["'\s)]|$)` +
		`|^[ \t]*(?:-[ \t]+)?[A-Z][A-Z0-9_]*:[ \t].*\b` + vitestStarterWord + `(?:["'\s)]|$)` +
		`|^[ \t]*(?:ENV|ARG)[ \t].*\b` + vitestStarterWord + `(?:["'\s)]|$)`)
	// vitestPreload matches a Node option that loads a module before the run.
	vitestPreload = regexp.MustCompile(`NODE_OPTIONS.*(?:--import|--require|--loader|--experimental-loader|[\s"'=]-r[\s=])`)
	// vitestOtherExecutor matches build tools that start Vitest from options of their own.
	vitestOtherExecutor = regexp.MustCompile(`@(?:nx|nrwl)/vite|@angular/build|@analogjs/vitest|@vitest/browser`)

	vitestSegments    = regexp.MustCompile(`[;|&\n]+`)
	vitestPunctuation = strings.NewReplacer("'", " ", `"`, " ", "(", " ", ")", " ", "[", " ", "]", " ", "{", " ", "}", " ", ",", " ", `\`, " ")
	// vitestQuotedManager, vitestChoice and vitestPassed find, in a program, a package manager
	// started with a flag that chooses a config, or with the program's own arguments.
	vitestQuotedManager = regexp.MustCompile("['\"`](?:\\S*/)?(?:npm|pnpm|yarn|bun|nx|turbo|lerna|npm-run-all|run-s|run-p|nr)(?:\\.cmd)?['\"`\\s]")
	vitestChoice        = regexp.MustCompile("['\"`\\s](?:--(?:config|root|dir|workspace|project|configLoader|alias)|-c|-r)['\"`\\s=.]")
	vitestPassed        = regexp.MustCompile("['\"`\\s]--['\"`\\s]|argv|ARGV|os\\.Args|\\$@")
	// vitestArgumentKey matches a YAML key that holds arguments apart from their command.
	vitestArgumentKey = regexp.MustCompile(`(?mi)^\s*(?:-\s+)?["']?[\w-]*(?:args|arguments|options|flags|parameters)["']?\s*:`)
	// vitestPackageEntry is what stands before the name in a package's own entry, "@scope/package/vitest".
	vitestPackageEntry = regexp.MustCompile("['\"`]@?[A-Za-z0-9_-][A-Za-z0-9._/-]*/$")
	vitestTypeImport   = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+type\s*\{[^{}]*\}\s*from\s*["'][^"'\n]*["']`)
	vitestModulePlace  = regexp.MustCompile(`(?:\b(?:from|import|module)|\b(?:import|require|resolve|\w*[mM]ock|\w*Actual|\w*Mock\w*)\s*(?:<[^()]*(?:\([^()]*\))?[^()]*>)?\s*\(|\btypes\s*=)\s*$`)
	vitestIdentifier   = regexp.MustCompile(`^\s*(?:(?:as|from|in|of|instanceof)\b|[.,})\]:;=?!&|)(\[]|$)`)

	vitestManagers = stringSet([]string{"npm", "pnpm", "yarn", "bun", "nx", "turbo", "lerna", "npm-run-all", "run-s", "run-p", "nr"})
	// vitestDashManagers pass on only what follows a `--`.
	vitestDashManagers = stringSet([]string{"npm", "turbo", "lerna", "npm-run-all", "run-s", "run-p"})
	vitestInstallVerbs = stringSet([]string{"install", "i", "add", "uninstall", "remove", "rm", "update", "up", "upgrade", "why", "ls", "list", "info", "view", "outdated"})
	vitestPlainFlags   = stringSet([]string{
		"--run", "-w", "--watch", "--coverage", "--coverage.enabled", "--no-coverage", "--passWithNoTests", "--silent", "--maxWorkers", "--minWorkers",
		"--testTimeout", "--hookTimeout", "--bail", "--retry", "-t", "--testNamePattern", "--shard", "--changed", "--color", "--no-color", "--outputFile",
		"--isolate", "--no-isolate", "--fileParallelism", "--no-file-parallelism", "--no-fileParallelism", "--logHeapUsage", "--globals", "--allowOnly",
		"-u", "--update", "--hideSkippedTests", "--clearScreen", "--exclude", "--",
	})
	// vitestNamedFlags take a value that can be a file, so only the built-in names pass.
	vitestNamedFlags = map[string]map[string]bool{
		"--reporter": vitestReporters, "--coverage.reporter": vitestCoverageReporters, "--environment": vitestEnvironments, "--pool": vitestPools,
	}

	vitestScriptExtensions = stringSet([]string{
		".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd", ".yml", ".yaml", ".toml", ".mk", ".just",
	})
	vitestProgramExtensions = stringSet([]string{
		".py", ".rb", ".pl", ".php", ".lua", ".go", ".rs", ".java", ".kt", ".kts", ".swift", ".cs", ".groovy", ".gradle", ".scala", ".ex", ".exs",
	})
)

// vitestInvocations reads what starts Vitest in one repository.
type vitestInvocations struct {
	// scripts are the package scripts, of any package.json, that run Vitest, directly or through
	// another one.
	scripts map[string]bool
	configs map[string]bool
}

// vitestInvocationBlocker returns the first thing in the repository that starts Vitest, or defines a
// config for it, in a way this reader cannot show to be a plain run of the config Vitest finds
// (TJAA-V0-1188), or nil. The site is never an owned module, so no closure takes it for a seed.
func vitestInvocationBlocker(root *affected.Source, files []string, configs []config, bodies map[string]string) (*runnerBlocker, error) {
	read := vitestInvocations{scripts: map[string]bool{}, configs: map[string]bool{}}
	used := false
	for _, config := range configs {
		if config.runner == runnerVitest {
			read.configs[config.path], used = true, true
		}
	}
	commands := map[string][]string{}
	for _, name := range files {
		if path.Base(name) != "package.json" {
			continue
		}
		used = used || strings.Contains(bodies[name], "vitest")
		var manifest struct {
			Scripts map[string]any `json:"scripts"`
		}
		_ = json.Unmarshal([]byte(bodies[name]), &manifest)
		for script, command := range manifest.Scripts {
			if text, ok := command.(string); ok {
				commands[script] = append(commands[script], text)
			}
		}
	}
	if !used {
		return nil, nil
	}
	for grown := true; grown; {
		grown = false
		for script, texts := range commands {
			if !read.scripts[script] && slices.ContainsFunc(texts, read.runs) {
				read.scripts[script], grown = true, true
			}
		}
	}
	for _, name := range files { // package.json first, so the usual cause is the one named
		if path.Base(name) == "package.json" {
			if at, token := read.document(name, bodies[name]); token != "" {
				return &runnerBlocker{site: lineSite(name, bodies[name], at), token: token}, nil
			}
		}
	}
	for _, name := range files {
		if read.module(name, bodies[name]) {
			return &runnerBlocker{site: nearestManifest(name, bodies), token: name}, nil
		}
	}
	others, bounded, err := root.FilesIncluding(vitestCommandFile, vitestCommandDirectories...)
	if err != nil {
		return nil, err
	}
	if bounded {
		named := func(name string) bool { return vitestCommandFile(name, name) || hasSourceExtension(name) }
		complete, err := root.IncludedNamesComplete(named, vitestCommandFile, others, vitestCommandDirectories...)
		if err != nil {
			return nil, err
		}
		if !complete {
			return &runnerBlocker{site: "package.json", token: "directory over the walk bound"}, nil
		}
	}
	for _, name := range others {
		text, readable := bodies[name]
		if !readable {
			body, err := root.Read(name)
			switch {
			case errors.Is(err, affected.ErrWalkLimit) && vitestScriptExtensions[path.Ext(name)]:
				return &runnerBlocker{site: name, token: runnerVitest}, nil
			case errors.Is(err, affected.ErrWalkLimit):
				continue // data or a binary; a program this long is a stated limit
			case err != nil:
				return &runnerBlocker{site: name, token: runnerVitest}, nil
			case !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0:
				continue
			}
			text = string(body)
		}
		at, token := 0, ""
		switch extension := path.Ext(name); {
		case strings.HasPrefix(path.Base(name), "vitest.workspace.") || strings.HasPrefix(path.Base(name), "vitest.projects."):
			token = "workspace"
		case extension == ".json" || extension == ".jsonc" || extension == ".code-workspace":
			at, token = read.document(name, text)
		case hasSourceExtension(name): // below a hidden directory, where the module walk does not go
			if read.module(name, text) {
				token = runnerVitest
			}
		case vitestProgramExtensions[extension]:
			at, token = read.program(vitestWithoutLineComments(text), false)
		default:
			at, token = read.commandFile(text)
		}
		if token != "" {
			return &runnerBlocker{site: lineSite(name, text, at), token: token}, nil
		}
	}
	return nil, nil
}

// vitestCommandDirectories are walked beside the ordinary ones; the Go adapter asks for the same
// set, so the walk is shared. vitestHiddenDirectories are the hidden ones whose files start tests.
var (
	vitestCommandDirectories = []string{"build", "dist", "target", "."}
	vitestHiddenDirectories  = stringSet([]string{
		".github", ".gitlab", ".gitea", ".forgejo", ".circleci", ".buildkite", ".woodpecker", ".teamcity", ".azure", ".azure-pipelines",
		".husky", ".corvint", ".config", ".vscode", ".devcontainer", ".moon", ".mise", ".bin", ".scripts", ".ci",
	})
)

// vitestCommandFile reports whether a file can hold a command line that this reader reads and
// the module walk does not. Prose, logs, assets, lock files, build output and the other hidden
// directories are not read.
func vitestCommandFile(relative, name string) bool {
	hidden := false
	for _, directory := range strings.Split(path.Dir(relative), "/") {
		switch {
		case directory == "dist" || directory == "target":
			return false
		case strings.HasPrefix(directory, ".") && directory != ".":
			if hidden = true; !vitestHiddenDirectories[directory] {
				return false
			}
		}
	}
	extension := path.Ext(name)
	switch {
	case relative == ".corvint/test-inventory.json":
		return false
	case hasSourceExtension(name):
		return hidden || strings.HasPrefix(relative, "build/") || strings.Contains(relative, "/build/")
	case strings.HasPrefix(name, "vitest.workspace.") || strings.HasPrefix(name, "vitest.projects."):
		return true
	case name == "package.json" || name == "package-lock.json" || name == "npm-shrinkwrap.json" || typeScriptConfigName(name) || javaScriptConfigName(name),
		name == "pnpm-lock.yaml":
		return false
	case extension == ".json" || extension == ".jsonc" || extension == ".code-workspace":
		return true
	case strings.HasPrefix(name, "Dockerfile") || strings.HasPrefix(name, "Makefile") || strings.HasPrefix(name, ".env"):
		return true
	}
	return extension == "" || extension == name || vitestScriptExtensions[extension] || vitestProgramExtensions[extension]
}

// nearestManifest is the package.json beside name or in the closest directory above it.
func nearestManifest(name string, bodies map[string]string) string {
	for directory := path.Dir(name); ; directory = path.Dir(directory) {
		if manifest := path.Join(directory, "package.json"); directory == "." || bodies[manifest] != "" {
			return manifest
		}
	}
}

// runs reports whether a script text starts Vitest, directly or through a script known to.
func (read vitestInvocations) runs(text string) bool {
	for _, segment := range vitestSegments.Split(text, -1) {
		words := strings.Fields(vitestPunctuation.Replace(segment))
		if slices.ContainsFunc(words, vitestStarter.MatchString) {
			return true
		}
		if at, _ := read.forwarded(words); at >= 0 {
			return true
		}
	}
	return false
}

// forwarded returns where a package manager's call of a script that runs Vitest names the script,
// and whether that manager passes on only what follows `--`.
func (read vitestInvocations) forwarded(words []string) (int, bool) {
	manager := slices.IndexFunc(words, func(word string) bool { return vitestManagers[strings.TrimSuffix(path.Base(word), ".cmd")] })
	if manager < 0 {
		return -1, false
	}
	dashed := vitestDashManagers[strings.TrimSuffix(path.Base(words[manager]), ".cmd")]
	for at := manager + 1; at < len(words); at++ {
		word := words[at]
		if word == "--" { // what follows the script's name is passed on already
			dashed = false
			continue
		}
		if word == "t" || word == "tst" {
			word = "test"
		}
		// nx and turbo write project:target and package#task.
		if cut := strings.LastIndexAny(word, "#"); cut >= 0 {
			word = word[cut+1:]
		}
		_, target, _ := strings.Cut(word, ":")
		var pattern *regexp.Regexp
		if strings.Contains(word, "*") {
			pattern = regexp.MustCompile(`^` + strings.ReplaceAll(regexp.QuoteMeta(word), `\*`, ".*") + `$`)
		}
		for script := range read.scripts {
			if script == word || script == target || pattern != nil && pattern.MatchString(script) {
				return at, dashed
			}
		}
	}
	return -1, false
}

// command returns the first word of a command line that keeps a Vitest run in it from being a plain
// one, or "". directory is where a `--config` that names the found config may resolve, or "".
func (read vitestInvocations) command(text, directory string) string {
	if !strings.Contains(text, "vitest") && !read.mentions(text) {
		return ""
	}
	if vitestStored.MatchString(text) {
		return runnerVitest
	}
	for _, segment := range vitestSegments.Split(text, -1) {
		words := strings.Fields(vitestPunctuation.Replace(segment))
		start := slices.IndexFunc(words, vitestStarter.MatchString)
		dashed := false
		if start < 0 {
			if start, dashed = read.forwarded(words); start < 0 {
				continue
			}
		} else {
			before := words[:start]
			if words[0] == "for" || slices.Contains(before, "xargs") {
				return runnerVitest
			}
			if slices.ContainsFunc(before, func(word string) bool { return vitestManagers[path.Base(word)] }) &&
				slices.ContainsFunc(before, func(word string) bool { return vitestInstallVerbs[word] }) {
				continue
			}
			for _, word := range before {
				flag, _, _ := strings.Cut(word, "=")
				if flag == "--import" || flag == "--require" || flag == "--loader" || flag == "--experimental-loader" || flag == "-r" && slices.Contains(before, "node") {
					return flag
				}
			}
		}
		rest := words[start+1:]
		if dashed {
			from := slices.Index(rest, "--")
			if from < 0 {
				continue
			}
			rest = rest[from:]
		}
		if token := read.arguments(rest, directory); token != "" {
			return token
		}
	}
	return ""
}

// arguments returns the first word after `vitest` that is not a plain word or a flag known to change
// neither the config nor what a test loads.
func (read vitestInvocations) arguments(words []string, directory string) string {
	for at := 0; at < len(words); at++ {
		word := words[at]
		if strings.ContainsAny(word, "$`%") || word == "bench" || word == "typecheck" {
			return sourceToken(word)
		}
		if !strings.HasPrefix(word, "-") {
			continue
		}
		flag, value, joined := strings.Cut(word, "=")
		if !joined && at+1 < len(words) {
			value = words[at+1]
		}
		names, named := vitestNamedFlags[flag]
		switch {
		case vitestPlainFlags[flag] || strings.HasPrefix(flag, "--outputFile."):
		case named && names[value]:
		case (flag == "--config" || flag == "-c") && directory != "" && !path.IsAbs(value) && read.configs[path.Join(directory, value)] && path.Dir(path.Join(directory, value)) == path.Clean(directory):
		default:
			return flag
		}
	}
	return ""
}

// mentions is a cheap test for a text that could call a script that runs Vitest.
func (read vitestInvocations) mentions(text string) bool {
	if len(read.scripts) == 0 {
		return false
	}
	for manager := range vitestManagers {
		if strings.Contains(text, manager) {
			return true
		}
	}
	return false
}

// document reads the strings of a JSON document as command lines: each one alone, the words of an
// array together, and an array with the strings beside it, as in {"command": "x", "args": []}.
func (read vitestInvocations) document(name, body string) (int, string) {
	if !strings.Contains(body, "vitest") && !strings.Contains(body, `\u`) && !vitestOtherExecutor.MatchString(body) && !read.mentions(body) {
		return 0, ""
	}
	directory, manifest := "", path.Base(name) == "package.json"
	if manifest {
		directory = path.Dir(name)
	}
	fallback := max(strings.Index(body, "vitest"), 0)
	found, foundAt := "", 0
	check := func(at int, text string) {
		if found == "" {
			switch {
			case vitestPreload.MatchString(text):
				found, foundAt = "NODE_OPTIONS", at
			case vitestOtherExecutor.MatchString(text):
				found, foundAt = sourceToken(strconv.Quote(text)), at
			default:
				if token := read.command(text, directory); token != "" {
					found, foundAt = token, at
				}
			}
		}
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	var value func(key string) (text string, list []string, err error)
	value = func(key string) (string, []string, error) {
		token, err := decoder.Token()
		if err != nil {
			return "", nil, err
		}
		// The offset is the end of the token just read, which is on the line it is named by.
		at := max(int(decoder.InputOffset())-1, 0)
		switch token := token.(type) {
		case string:
			check(at, key+token)
			return token, nil, nil
		case json.Delim:
			if token == '[' {
				var list []string
				joined := false
				for decoder.More() {
					text, _, err := value("")
					if err != nil {
						return "", nil, err
					}
					if text != "" {
						list = append(list, text)
						joined = joined || len(list) > 1 && strings.HasPrefix(strings.TrimSpace(text), "-") || strings.HasPrefix(text, "$")
					}
				}
				if joined {
					check(at, strings.Join(list, " "))
				}
				_, err := decoder.Token()
				return "", list, err
			}
			var texts []string
			var lists [][]string
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return "", nil, err
				}
				prefix := ""
				if name, _ := key.(string); name == "NODE_OPTIONS" {
					prefix = "NODE_OPTIONS="
				}
				text, list, err := value(prefix)
				if err != nil {
					return "", nil, err
				}
				if text != "" {
					texts = append(texts, text)
				}
				if len(list) != 0 {
					lists = append(lists, list)
				}
			}
			for _, list := range lists {
				for _, text := range texts {
					check(at, text+" "+strings.Join(list, " "))
				}
			}
			_, err := decoder.Token()
			return "", nil, err
		}
		return "", nil, nil
	}
	_, _, err := value("")
	if err == nil {
		_, err = decoder.Token()
	}
	if found == "" && !errors.Is(err, io.EOF) && strings.Contains(body, "vitest") {
		return fallback, runnerVitest // comments, or not JSON
	}
	return foundAt, found
}

// commandFile reads a shell, YAML, Make, Docker or similar file line by line. A line that ends in a
// backslash, and one followed by lines that start with `-` or hold one word, continues.
func (read vitestInvocations) commandFile(body string) (int, string) {
	if !strings.Contains(body, "vitest") && !read.mentions(body) {
		return 0, ""
	}
	if found := vitestPreload.FindStringIndex(body); found != nil {
		return found[0], "NODE_OPTIONS"
	}
	var kept []string // the lines without comments, as long as the body's
	for _, line := range strings.Split(body, "\n") {
		if at := hashComment(line); at >= 0 {
			line = line[:at]
		}
		kept = append(kept, strings.TrimSuffix(line, "\r"))
	}
	clean := strings.Join(kept, "\n")
	if found := vitestStored.FindStringIndex(clean); found != nil {
		return max(strings.Index(body, "vitest"), 0), runnerVitest
	}
	if strings.Contains(clean, "vitest") && vitestArgumentKey.MatchString(clean) && vitestChoice.MatchString(clean+" ") {
		return strings.Index(body, "vitest"), runnerVitest
	}
	offset := 0
	offsets := make([]int, len(kept))
	for index, line := range strings.Split(body, "\n") {
		offsets[index] = offset
		offset += len(line) + 1
	}
	for index := 0; index < len(kept); index++ {
		first, text := index, kept[index]
		for index+1 < len(kept) && strings.HasSuffix(strings.TrimSpace(text), `\`) {
			index++
			text = strings.TrimSuffix(strings.TrimSpace(text), `\`) + " " + strings.TrimSpace(kept[index])
		}
		if !strings.Contains(text, "vitest") && !read.mentions(text) {
			continue
		}
		for next := index + 1; next < len(kept); next++ {
			bare := strings.Trim(strings.TrimPrefix(strings.TrimSpace(kept[next]), "- "), `"', `)
			if bare != "" && !strings.HasPrefix(bare, "-") && (len(strings.Fields(bare)) != 1 || strings.HasSuffix(bare, ":")) {
				break
			}
			text += " " + strings.TrimSuffix(bare, `\`)
		}
		if token := read.command(text, ""); token != "" {
			return offsets[first], token
		}
	}
	return 0, ""
}

// hashComment returns where a `#` comment starts in line, or -1.
func hashComment(line string) int {
	quote := byte(0)
	for index := range len(line) {
		switch character := line[index]; {
		case quote != 0:
			if character == quote {
				quote = 0
			}
		case character == '\'' || character == '"':
			quote = character
		case character == '#' && (index == 0 || line[index-1] == ' ' || line[index-1] == '\t'):
			return index
		}
	}
	return -1
}

// module reports whether a TypeScript or JavaScript module starts Vitest. A config Vitest finds, and a declaration file, start nothing.
func (read vitestInvocations) module(name, body string) bool {
	if !hasSourceExtension(name) || strings.HasSuffix(name, ".d.ts") || !strings.Contains(body, "vitest") && !read.mentions(body) {
		return false
	}
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) {
		clean = body
	}
	base := path.Base(name)
	if !prefixedConfig(base, "vitest.config") && !prefixedConfig(base, "vite.config") {
		running := vitestTypeImport.ReplaceAllString(clean, "")
		if strings.Contains(running, "vitest/config") || strings.Contains(running, "vitest/node") {
			return true
		}
	}
	_, token := read.program(clean, true)
	return token != ""
}

// program looks for text in a program that starts Vitest: the binary's name in a string that is not
// a module specifier, or a package manager, a script that runs Vitest and a flag or arguments for it.
func (read vitestInvocations) program(text string, modules bool) (int, string) {
	for _, found := range vitestMention.FindAllStringSubmatchIndex(text, -1) {
		start, end := found[3], found[4]
		before, after := text[:start], text[end:]
		if entry := vitestPackageEntry.FindStringIndex(before); modules && entry != nil && after != "" && after[0] == before[entry[0]] &&
			!strings.Contains(before[entry[0]:], "node_modules") && vitestModulePlace.MatchString(before[max(0, entry[0]-160):entry[0]]) {
			continue
		}
		quoted := before != "" && strings.ContainsRune("'\"`", rune(before[len(before)-1])) && after != "" && after[0] == before[len(before)-1]
		if quoted && modules && vitestModulePlace.MatchString(before[max(0, len(before)-161):len(before)-1]) {
			continue
		}
		if !quoted && !strings.HasSuffix(before, "/") && vitestIdentifier.MatchString(after) {
			continue
		}
		return start, runnerVitest
	}
	if read.mentions(text) && vitestQuotedManager.MatchString(text) && (vitestChoice.MatchString(text) || vitestPassed.MatchString(text)) {
		for script := range read.scripts {
			if at := regexp.MustCompile("['\"`\\s:]" + regexp.QuoteMeta(script) + "['\"`\\s]").FindStringIndex(text); at != nil {
				return at[0], script
			}
		}
	}
	return 0, ""
}

// vitestWithoutLineComments blanks the lines of a program that only hold a comment.
func vitestWithoutLineComments(body string) string {
	if !strings.Contains(body, "vitest") {
		return body
	}
	lines := strings.Split(body, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "* ") {
			lines[index] = strings.Repeat(" ", len(line))
		}
	}
	return strings.Join(lines, "\n")
}
