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
	"strings"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// Every way this repository starts Vitest has to be a plain run of the config Vitest finds itself
// (TJAA-V0-1188). A run given another config, folder or project, or arguments from its own caller,
// reads files the graph does not know. This file finds the texts that name Vitest or a package
// script that reaches it; vitest_commands.go holds the closed grammar each of them must match.

var (
	// nodeOptions matches a setting that can load a module into every Node process, or run package
	// scripts with another program; moduleNodeOptions is the same in source, where nodeOptions is
	// an ordinary name.
	nodeOptions       = regexp.MustCompile(`(?i)node[_-]?options|script[_-]?shell`)
	moduleNodeOptions = regexp.MustCompile(`(?i)node[_-]options|script[_-]shell`)
	// vitestOtherExecutor matches build tools that start Vitest from options of their own.
	vitestOtherExecutor = regexp.MustCompile(`@(?:nx|nrwl)/vite|@angular/build|@analogjs/vitest|@vitest/browser`)
	// passedOn matches what a document needs to give a run an argument: a flag, or an expansion.
	passedOn = regexp.MustCompile("(?:^|[\\s\"'=,(\\[])--?[A-Za-z]|[$%`{\\\\]")

	yamlKey   = regexp.MustCompile(`^(\s*(?:-\s+)*)["']?([\w./-]+)["']?\s*:(?:\s+(.*))?$`)
	yamlItem  = regexp.MustCompile(`^(\s*)-\s+(.*)$`)
	yamlBlock = regexp.MustCompile(`^\|[+-]?$`)
	// yamlEmpty matches a value that is in the lines below: none, or an anchor or a tag alone.
	yamlEmpty = regexp.MustCompile(`^(?:[&!]\S*\s*)*$`)
	// managerNamed matches a file that may tell a program to run a package script.
	managerNamed = regexp.MustCompile(`\b(?:npm|pnpm|yarn|bun|npx|bunx)\b|--run\b`)
	// yamlCommands are the keys whose text a CI service gives to a shell; the text of yamlLabels names things.
	yamlCommands = stringSet([]string{"run", "script", "before_script", "after_script"})
	yamlLabels   = stringSet([]string{"name", "description", "title", "needs", "stage", "stages", "group"})
	// yamlArguments matches a key that holds arguments apart from their command.
	yamlArguments = regexp.MustCompile(`(?mi)^\s*(?:-\s+)?["']?[\w-]*(?:args|arguments|options|flags|parameters)["']?\s*:`)
	makeLabel     = regexp.MustCompile(`^[\w./ -]+:[\w./ -]*$`)
	tomlHeader    = regexp.MustCompile(`^\s*\[+[\w.:" -]+\]+\s*$`)
	shellBang     = regexp.MustCompile(`^#!\s*\S*(?:/|\s)(?:sh|bash|zsh|dash|ksh)\b`)

	// programStarts and moduleStarts match what a program or module needs to start another one.
	programStarts = regexp.MustCompile(`(?i)exec|subprocess|popen|system|spawn|process|command|shell|open3|%x|runtime`)
	moduleStarts  = regexp.MustCompile("(?i)child_process|exec[af]|execsync|cross-spawn|tinyexec|nano-?(?:spawn|exec)|shelljs|\\bzx\\b|\\bDeno\\b|\\bBun\\b|spawn|concurrently|npm-run-all|run-script|foreground-child|['\"`](?:\\S*/)?(?:npm|pnpm|yarn|bun|npx|nx|turbo|lerna)(?:\\.cmd)?['\"`\\s]")
	programText   = regexp.MustCompile("(?s)\"\"\".*?\"\"\"|'''.*?'''|\"(?:[^\"\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\n]|\\\\.)*'|`[^`]*`")
	builderCall   = regexp.MustCompile(`"(?:go|cargo)"\s*,\s*"(?:test|build|vet)"`)

	importPlace = regexp.MustCompile(`(?:\b(?:from|import|module)\s*|\b(?:import|require)\s*(?:<[^()]*(?:\([^()]*\))?[^()]*>)?\s*\(\s*)$`)
	// typeImportPlace matches one whole clause of an import or export of types, up to its specifier.
	typeImportPlace = regexp.MustCompile(`(?:\bimport\s+type(?:\s*\{[\w$\s,]*\}\s*|\s+(?:\*\s*as\s+)?[\w$]+\s+)from\s*|\bexport\s+type\s*(?:\{[\w$\s,]*\}|\*(?:\s*as\s+[\w$]+\s)?)\s*from\s*|\btypeof\s+import\s*\(\s*)$`)
	packageName     = regexp.MustCompile(`^@?[A-Za-z0-9][\w.-]*(?:/[\w.-]+)*$`)
	localModule     = regexp.MustCompile(`^(?:\.{1,2}|[@~#])/[\w./@-]+$`)

	vitestScriptExtensions = stringSet([]string{
		".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd", ".yml", ".yaml", ".toml", ".mk", ".just",
	})
	vitestProgramExtensions = stringSet([]string{
		".py", ".rb", ".pl", ".php", ".lua", ".go", ".rs", ".java", ".kt", ".kts", ".swift", ".cs", ".groovy", ".gradle", ".scala", ".ex", ".exs",
	})
	// vitestUnreadExtensions and vitestUnreadNames are prose, media, styles, markup, locks and data
	// that no tool reads as a command. Every other file is read.
	vitestUnreadExtensions = stringSet([]string{
		".md", ".mdx", ".markdown", ".txt", ".rst", ".adoc", ".log", ".html", ".htm", ".css", ".scss", ".sass", ".less", ".svg", ".pdf",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".ico", ".bmp", ".tiff", ".mp3", ".mp4", ".m4a", ".m4v", ".mov", ".mkv", ".webm", ".wav",
		".flac", ".ogg", ".opus", ".aac", ".vtt", ".srt", ".woff", ".woff2", ".ttf", ".otf", ".eot", ".wasm", ".zip", ".gz", ".tgz", ".bz2", ".xz",
		".zst", ".tar", ".br", ".bin", ".so", ".dylib", ".dll", ".a", ".o", ".class", ".jar", ".db", ".sqlite", ".lock", ".sum", ".map", ".snap",
		".patch", ".diff", ".csv", ".tsv", ".sql", ".graphql", ".proto", ".pem", ".crt", ".key", ".pub", ".vue", ".svelte", ".astro", ".c", ".h",
		".cc", ".cpp", ".hpp", ".m", ".mm", ".tmLanguage", ".golden", ".jsonl", ".ndjson", ".parquet", ".strings", ".po", ".pot",
	})
	vitestUnreadNames = stringSet([]string{
		"LICENSE", "LICENCE", "NOTICE", "COPYING", "AUTHORS", "CONTRIBUTORS", "MAINTAINERS", "CODEOWNERS", "README", "CHANGELOG", "VERSION",
		".gitignore", ".gitattributes", ".gitmodules", ".gitkeep", ".dockerignore", ".npmignore", ".prettierignore", ".eslintignore",
		".editorconfig", ".nvmrc", ".node-version", ".git-blame-ignore-revs", ".mailmap", ".DS_Store",
		"package.json", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml",
	})
	// manifestData are the fields of a package.json that describe the package and start nothing.
	manifestData = stringSet([]string{
		"name", "version", "description", "keywords", "homepage", "bugs", "license", "author", "contributors", "funding", "files", "main",
		"module", "browser", "types", "typings", "typesVersions", "exports", "imports", "man", "repository", "type", "sideEffects",
		"dependencies", "devDependencies", "peerDependencies", "peerDependenciesMeta", "optionalDependencies", "bundledDependencies",
		"bundleDependencies", "overrides", "resolutions", "engines", "os", "cpu", "private", "publishConfig", "workspaces", "packageManager",
		"browserslist", "eslintConfig", "eslintIgnore", "prettier", "stylelint",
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
		used = used || vitestWorkspaceName(path.Base(name))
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
			if !read.scripts[script] && slices.ContainsFunc(texts, read.reaches) {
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
		if vitestWorkspaceName(path.Base(name)) || read.module(name, bodies[name]) {
			return &runnerBlocker{site: nearestManifest(name, bodies), token: name}, nil
		}
	}
	others, complete, err := commandFiles(root)
	if err != nil {
		return nil, err
	}
	if !complete {
		return &runnerBlocker{site: "package.json", token: "directory over the walk bound"}, nil
	}
	for _, name := range others {
		if vitestWorkspaceName(path.Base(name)) {
			return &runnerBlocker{site: nearestManifest(name, bodies), token: name}, nil
		}
		text, readable, blocked := commandText(root, name, bodies)
		if blocked {
			return &runnerBlocker{site: name, token: runnerVitest}, nil
		}
		if !readable {
			continue
		}
		at, token := 0, ""
		switch extension := path.Ext(name); {
		case extension == ".json" || extension == ".jsonc" || extension == ".code-workspace":
			at, token = read.document(name, text)
		case hasSourceExtension(name): // below a hidden directory, where the module walk does not go
			if read.module(name, text) {
				token = runnerVitest
			}
		case vitestProgramExtensions[extension]:
			at, token = read.program(text)
		default:
			at, token = read.commandFile(name, text)
		}
		if token != "" {
			return &runnerBlocker{site: lineSite(name, text, at), token: token}, nil
		}
	}
	return nil, nil
}

// commandFiles returns the files that vitestCommandFile accepts, and whether the walk saw them all.
func commandFiles(root *affected.Source) (names []string, complete bool, err error) {
	names, bounded, err := root.FilesIncluding(vitestCommandFile, vitestCommandDirectories...)
	if err != nil || !bounded {
		return names, err == nil, err
	}
	named := func(name string) bool { return vitestCommandFile(name, name) || hasSourceExtension(name) }
	complete, err = root.IncludedNamesComplete(named, vitestCommandFile, names, vitestCommandDirectories...)
	return names, complete, err
}

// commandText returns the text of a command file. A file that is not text, or data over the bound,
// is not readable. One that may hold a command all the same is blocked.
func commandText(root *affected.Source, name string, bodies map[string]string) (text string, readable, blocked bool) {
	if text, readable = bodies[name]; readable {
		return text, true, false
	}
	body, err := root.Read(name)
	switch script := vitestScriptExtensions[path.Ext(name)]; {
	case errors.Is(err, affected.ErrWalkLimit): // a program this long is a stated limit
		return "", false, script
	case err != nil:
		return "", false, true
	case !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0:
		return "", false, script
	}
	return string(body), true, false
}

// vitestWorkspaceName reports a file that lists Vitest projects, whatever kind of file it is and
// whatever it holds: a plain array of paths starts them as well as a call does.
func vitestWorkspaceName(base string) bool {
	return strings.HasPrefix(base, "vitest.workspace.") || strings.HasPrefix(base, "vitest.projects.")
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

// vitestCommandFile reports whether this reader reads a file that the module walk does not: every
// one but the listed prose, media, data and lock files, build output and the other hidden
// directories.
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
	switch extension := path.Ext(name); {
	case relative == ".corvint/test-inventory.json" || vitestUnreadNames[name] || typeScriptConfigName(name) || javaScriptConfigName(name):
		return false
	case hasSourceExtension(name):
		return hidden || strings.HasPrefix(relative, "build/") || strings.Contains(relative, "/build/")
	default:
		return name == "CMakeLists.txt" || !vitestUnreadExtensions[extension]
	}
}

// nearestManifest is the package.json beside name or in the closest directory above it.
func nearestManifest(name string, bodies map[string]string) string {
	for directory := path.Dir(name); ; directory = path.Dir(directory) {
		if manifest := path.Join(directory, "package.json"); directory == "." || bodies[manifest] != "" {
			return manifest
		}
	}
}

// jsonText is one string of a JSON document: a key or a value, the top-level field it is under, the
// array it is an item of, and where it ends.
type jsonText struct {
	text, field string
	key         bool
	list, at    int
}

// jsonTexts returns every string of a JSON document in order.
func jsonTexts(body string) ([]jsonText, error) {
	decoder := json.NewDecoder(strings.NewReader(body))
	var texts []jsonText
	lists := 0
	var value func(field string, depth, list int) error
	value = func(field string, depth, list int) error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		at := func() int { return max(int(decoder.InputOffset())-1, 0) }
		if text, ok := token.(string); ok {
			texts = append(texts, jsonText{text: text, field: field, list: list, at: at()})
			return nil
		}
		delimiter, _ := token.(json.Delim)
		if delimiter != '[' && delimiter != '{' {
			return nil
		}
		inner := 0
		if delimiter == '[' {
			lists++
			inner = lists
		}
		for decoder.More() {
			if delimiter == '{' {
				token, err := decoder.Token()
				if err != nil {
					return err
				}
				key, _ := token.(string)
				if depth == 0 {
					field = key
				}
				texts = append(texts, jsonText{text: key, field: field, key: true, at: at()})
			}
			if err := value(field, depth+1, inner); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	}
	if err := value("", 0, 0); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON value")
	}
	return texts, nil
}

// document reads the strings of a JSON file. Package scripts, and the commands Corvint's own
// .corvint/test-commands.json lists, match the grammar. Any other string that names Vitest is
// refused, and one that names a script is when the document also holds something to give it: a flag
// or an expansion.
func (read vitestInvocations) document(name, body string) (int, string) {
	if found := listedPattern.FindStringIndex(body); found != nil && len(read.scripts) != 0 {
		return found[0], "script"
	}
	if !read.names(body) && !nodeOptions.MatchString(body) && !vitestOtherExecutor.MatchString(body) && !read.unnamed(body) && !strings.Contains(body, `\`) {
		return 0, ""
	}
	texts, err := jsonTexts(body)
	if err != nil { // comments, or not JSON
		if read.names(body) || nodeOptions.MatchString(body) || strings.Contains(body, `\u`) {
			return max(strings.Index(body, runnerVitest), 0), runnerVitest
		}
		return 0, ""
	}
	manifest, listed := path.Base(name) == "package.json", name == ".corvint/test-commands.json"
	var others []jsonText
	for index, text := range texts {
		if manifest && text.field == "scripts" && !text.key {
			if nodeOptions.MatchString(text.text) {
				return text.at, "NODE_OPTIONS"
			}
			if token := read.command(text.text, path.Dir(name)); token != "" {
				return text.at, token
			}
			continue
		}
		if manifest && (text.field == "scripts" || manifestData[text.field]) {
			continue
		}
		switch {
		case nodeOptions.MatchString(text.text):
			return text.at, "NODE_OPTIONS"
		case vitestOtherExecutor.MatchString(text.text):
			return text.at, sourceToken(`"` + text.text)
		case read.unnamed(text.text):
			return text.at, "script"
		case text.key && text.text == "$schema":
		case listed && text.key:
		case listed && text.list == 0:
			if token := read.command(text.text, ""); token != "" {
				return text.at, token
			}
		case listed:
			if index > 0 && texts[index-1].list == text.list {
				continue // read with the first item
			}
			if token := read.argumentList(texts[index:]); token != "" {
				return text.at, token
			}
		default:
			others = append(others, text)
		}
	}
	given := slices.ContainsFunc(others, func(text jsonText) bool { return passedOn.MatchString(text.text) })
	for _, text := range others {
		if strings.Contains(text.text, runnerVitest) || given && read.names(text.text) {
			return text.at, read.blame(text.text)
		}
	}
	return 0, ""
}

// argumentList reads the array that starts texts as the words of one command.
func (read vitestInvocations) argumentList(texts []jsonText) string {
	var words []commandWord
	var line []string
	for _, text := range texts {
		if text.key || text.list != texts[0].list {
			break
		}
		words, line = append(words, quotedWord(text.text)), append(line, text.text)
	}
	joined := strings.Join(line, " ")
	if !read.names(joined) || read.segment(words, "") {
		return ""
	}
	return read.blame(joined)
}

// The kinds of command file, by how a line of one holds a command.
type commandKind int

const (
	plainText commandKind = iota
	shellText
	batchText
	yamlText
	makeText
	dockerText
	tomlText
)

func commandFileKind(name, body string) commandKind {
	base := path.Base(name)
	switch extension := path.Ext(base); {
	case strings.HasPrefix(base, "Dockerfile") || strings.HasPrefix(base, "Containerfile") || extension == ".dockerfile":
		return dockerText
	case base == "Makefile" || base == "makefile" || base == "GNUmakefile" || extension == ".mk" || extension == ".just" || strings.EqualFold(base, "justfile") || strings.EqualFold(base, ".justfile"):
		return makeText
	case extension == ".yml" || extension == ".yaml":
		return yamlText
	case extension == ".toml":
		return tomlText
	case extension == ".bat" || extension == ".cmd":
		return batchText
	case vitestScriptExtensions[extension] || extension == "" && (shellBang.MatchString(body) || strings.Contains("/"+name, "/.husky/")):
		return shellText
	}
	return plainText
}

// commandFile reads a shell, YAML, Make, Docker, TOML or other file line by line. Each line that
// names Vitest or a script has to be, by the rules of its kind, one whole line of the grammar.
func (read vitestInvocations) commandFile(name, body string) (int, string) {
	if !read.names(body) && !nodeOptions.MatchString(body) && !(len(read.scripts) != 0 && managerNamed.MatchString(body)) {
		return 0, ""
	}
	kind := commandFileKind(name, body)
	lines, offsets := strings.Split(body, "\n"), []int{}
	offset := 0
	for _, line := range lines {
		offsets = append(offsets, offset)
		offset += len(line) + 1
	}
	lines = withoutComments(kind, name, lines)
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " \t\r")
	}
	clean := strings.Join(lines, "\n")
	if found := nodeOptions.FindStringIndex(clean); found != nil {
		return offsets[strings.Count(clean[:found[0]], "\n")], "NODE_OPTIONS"
	}
	given := kind == plainText && passedOn.MatchString(clean)
	refused := kind == yamlText && yamlArguments.MatchString(clean) || kind != plainText && strings.Contains(clean, "<<")
	for _, wrapped := range wrappedLines(kind, lines) {
		if read.unnamed(wrapped.text) {
			return offsets[wrapped.line], "script"
		}
	}
	for index, line := range lines {
		if !read.names(line) && !read.unnamed(line) {
			continue
		}
		text, command := line, true
		switch kind {
		case plainText:
			if given || strings.Contains(line, runnerVitest) {
				return offsets[index], read.blame(line)
			}
			continue
		case yamlText:
			text, command = yamlCommand(lines, index)
		case makeText:
			if recipe := strings.TrimLeft(line, " \t"); recipe != line {
				text = strings.ReplaceAll(strings.TrimLeft(recipe, "@+-"), "$(MAKE)", "make")
			} else {
				command = !makeLabel.MatchString(line)
			}
		case dockerText:
			text = strings.TrimPrefix(line, "RUN ")
		case tomlText:
			_, value, assigned := strings.Cut(line, "=")
			command = strings.Contains(line, runnerVitest) || !tomlHeader.MatchString(line) && (!assigned || read.names(value))
			text = "=" + line // no line of TOML is a command by itself
		case shellText, batchText:
			if openQuote(lines[:index]) {
				return offsets[index], read.blame(line)
			}
		}
		if !command {
			continue
		}
		token := read.command(text, "")
		if token == "" && (refused || index > 0 && continues(lines[index-1]) && (kind != yamlText || !yamlBlockKey(lines[index-1]))) {
			token = read.blame(line)
		}
		if token != "" {
			return offsets[index], token
		}
	}
	return 0, ""
}

// wrappedLine is a text that goes on over more than one line, as one, and the first of its lines.
type wrappedLine struct {
	line int
	text string
}

// wrappedLines returns every text of a command file that may go on over more than one line: one with
// a mark at the end of a line, and in YAML any value but a `|` block, where a line break is a space.
func wrappedLines(kind commandKind, lines []string) []wrappedLine {
	var found []wrappedLine
	indent := func(text string) int { return len(text) - len(strings.TrimLeft(text, " ")) }
	column, literal := -1, false // of the key or item whose block of text this is, and whether it is a `|`
	for start, end := 0, 0; start < len(lines); start = end {
		line := lines[start]
		end = start + 1
		within := func(column int) {
			for end < len(lines) && (lines[end] == "" || indent(lines[end]) > column) {
				end++
			}
		}
		block := column >= 0 && (line == "" || indent(line) > column)
		if !block {
			column = -1
		}
		switch at, value, known := yamlValue(line); {
		case kind != yamlText || block && literal:
			for end < len(lines) && (lineMark(lines[end-1]) || kind == dockerText && lines[end-1] == "" && end-1 > start) {
				end++
			}
		case line == "":
		case block:
			within(column)
		case yamlScalar.MatchString(line):
			column, literal = at, strings.Contains(yamlScalar.FindString(line), "|")
		case yamlEmpty.MatchString(value) || !known && (strings.HasSuffix(line, ":") || line == "---"):
		case !known: // the rest of a value, or a key of another form
			within(at - 1)
		default:
			within(at)
			if value[0] == '"' || value[0] == '\'' {
				read := commentReader{}
				read.cut(strings.Join(lines[start:end], "\n"))
				for ; end < len(lines) && read.quote != 0; end++ {
					read.cut(lines[end])
				}
			}
		}
		if end > start+1 {
			text := strings.Builder{}
			for _, line := range lines[start:end] {
				text.WriteString(line)
				if lineMark(line) {
					text.WriteString("\n")
				} else {
					text.WriteString(" ")
				}
			}
			found = append(found, wrappedLine{line: start, text: text.String()})
		}
	}
	return found
}

// lineMark reports a line that a mark at its end joins to the next one.
func lineMark(line string) bool {
	return strings.HasSuffix(line, `\`) || strings.HasSuffix(line, "^") || strings.HasSuffix(line, "`")
}

// continues reports a line that the next one belongs to.
func continues(line string) bool {
	return lineMark(line) || strings.HasSuffix(line, "|") || strings.HasSuffix(line, "&")
}

// yamlBlockKey reports a key whose value is the `|` block below it, which is no pipe.
func yamlBlockKey(line string) bool {
	key := yamlKey.FindStringSubmatch(line)
	return key != nil && yamlBlock.MatchString(key[3])
}

// openQuote reports whether a quote is still open after the lines.
func openQuote(lines []string) bool {
	quote := byte(0)
	for _, line := range lines {
		for index := 0; index < len(line); index++ {
			switch character := line[index]; {
			case character == '\\' && quote != '\'':
				index++
			case quote != 0:
				if character == quote {
					quote = 0
				}
			case character == '\'' || character == '"':
				quote = character
			}
		}
	}
	return quote != 0
}

// yamlCommand returns the command one line of a YAML file holds, or false for a line that only names
// something. Only the text of a key in yamlCommands is a command: on its own line, as a list item, or
// in a `|` block. Any other line comes back as a text the grammar refuses.
func yamlCommand(lines []string, index int) (string, bool) {
	const unread = "="
	line := lines[index]
	indent := func(text string) int { return len(text) - len(strings.TrimLeft(text, " ")) }
	// parent is the line above that holds this one: a key less indented, or level with a list item.
	parent := func(column int, item bool) (int, string, string) {
		for above := index - 1; above >= 0; above-- {
			text := lines[above]
			if text == "" || indent(text) > column || indent(text) == column && (!item || strings.HasPrefix(text[column:], "-")) {
				continue
			}
			if key := yamlKey.FindStringSubmatch(text); key != nil {
				return above, key[2], key[3]
			}
			return above, "", unread
		}
		return -1, "", unread
	}
	next := func(column int) bool { // whether the value goes on in the lines below
		for _, text := range lines[index+1:] {
			if text != "" {
				return indent(text) > column
			}
		}
		return false
	}
	unquoted := func(text string) string {
		if len(text) > 1 && (text[0] == '"' || text[0] == '\'') && text[len(text)-1] == text[0] && !strings.ContainsAny(text[1:len(text)-1], `"'\`) {
			return text[1 : len(text)-1]
		}
		return text
	}
	if above, key, value := parent(indent(line), false); yamlCommands[key] && yamlBlock.MatchString(value) {
		if next(indent(line)) || openQuote(lines[above+1:index]) {
			return unread + line, true
		}
		return line, true
	}
	if key := yamlKey.FindStringSubmatch(line); key != nil {
		switch {
		case key[3] == "" || yamlLabels[key[2]]:
			return "", false
		case yamlCommands[key[2]] && !next(len(key[1])):
			return unquoted(key[3]), true
		}
		return unread + line, true
	}
	if item := yamlItem.FindStringSubmatch(line); item != nil {
		_, key, value := parent(len(item[1]), true)
		switch {
		case value != "":
		case yamlLabels[key]:
			return "", false
		case yamlCommands[key] && !next(len(item[1])):
			return unquoted(item[2]), true
		}
	}
	return unread + line, true
}

// module reports whether a TypeScript or JavaScript module can start Vitest. Its name passes in
// an ordinary import and as an identifier, never in another string; a string that names a script
// passes when nothing in the module starts a program. A declaration file starts nothing.
func (read vitestInvocations) module(name, body string) bool {
	if !hasSourceExtension(name) || strings.HasSuffix(name, ".d.ts") {
		return false
	}
	if !read.names(body) && !read.matches(body) && !moduleNodeOptions.MatchString(body) {
		return false
	}
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) {
		return read.names(body) || moduleNodeOptions.MatchString(body)
	}
	if moduleNodeOptions.MatchString(clean) {
		return true
	}
	base := path.Base(name)
	config := prefixedConfig(base, "vitest.config") || prefixedConfig(base, "vite.config")
	starts := moduleStarts.MatchString(clean)
	for _, span := range moduleStrings(clean) {
		text := clean[span[0]:span[1]]
		if strings.Contains(text, runnerVitest) && !ordinaryImport(clean[max(0, span[0]-401):max(0, span[0]-1)], text, config) {
			return true
		}
		if starts && !strings.Contains(text, runnerVitest) && read.reaches(text) {
			return true
		}
	}
	return false
}

// ordinaryImport reports whether a string that names Vitest, after the source before, is the
// specifier of an import that starts nothing: `vitest` itself, `vitest/config` in a config, any entry
// of Vitest imported for its types, another package, or a module of this repository, which is read
// in its own place.
func ordinaryImport(before, specifier string, config bool) bool {
	if !importPlace.MatchString(before) {
		return false
	}
	segments := strings.Split(specifier, "/")
	switch {
	case specifier == runnerVitest || config && specifier == "vitest/config":
		return true
	case segments[0] == runnerVitest:
		return typeImportPlace.MatchString(before) && packageName.MatchString(specifier)
	case slices.Contains(segments, "node_modules") || slices.Contains(segments, ".bin"):
		return false
	case packageName.MatchString(specifier):
		return true
	}
	return localModule.MatchString(specifier) && !slices.ContainsFunc(segments, func(segment string) bool {
		return segment == runnerVitest || strings.HasPrefix(segment, "vitest.mjs") || strings.HasPrefix(segment, "vitest.js")
	})
}

// moduleStrings returns where the strings, template chunks and regular expressions of comment-free
// source are, without their delimiters. After a quote that may be JSX text, the rest of the line is
// taken for a string.
func moduleStrings(clean string) [][2]int {
	var spans [][2]int
	var braces []int // open `{` in each template substitution
	source := []byte(clean)
	for index := 0; index < len(clean); {
		top := len(braces) - 1
		switch character := clean[index]; {
		case character == '`' || character == '}' && top >= 0 && braces[top] == 0:
			if character == '}' {
				braces = braces[:top]
			}
			end, opened := templateChunkEnd(clean, index+1)
			end = min(end, len(clean))
			if opened {
				braces = append(braces, 0)
			}
			spans = append(spans, [2]int{index + 1, end})
			index = end
			continue
		case character == '{' && top >= 0:
			braces[top]++
		case character == '}' && top >= 0:
			braces[top]--
		case character == '\'' || character == '"':
			end := quotedEnd(clean, index)
			if !jsxQuoteStartsLiteral(source, index) || end > len(clean) || strings.Contains(clean[index:end], "\n") {
				line := strings.IndexByte(clean[index:], '\n')
				if line < 0 {
					line = len(clean) - index
				}
				spans = append(spans, [2]int{index + 1, max(index+1, index+line)})
				break
			}
			spans = append(spans, [2]int{index + 1, end - 1})
			index = end
			continue
		case character == '/':
			if end, regex := regexEnd(clean, index); regex {
				spans = append(spans, [2]int{index + 1, end})
				index = end
				continue
			}
		}
		index++
	}
	return spans
}

// programCode is a program in another language with its comment lines blank.
func programCode(body string) string {
	lines := strings.Split(body, "\n")
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "* ") {
			lines[index] = strings.Repeat(" ", len(line))
		}
	}
	return strings.Join(lines, "\n")
}

// program reports where a program in another language can start Vitest: its name anywhere but in a
// comment line, or a string that names a script in a program that starts others.
func (read vitestInvocations) program(body string) (int, string) {
	if !read.names(body) && !read.matches(body) && !nodeOptions.MatchString(body) {
		return 0, ""
	}
	text := programCode(body)
	if found := moduleNodeOptions.FindStringIndex(text); found != nil {
		return found[0], "NODE_OPTIONS"
	}
	if at := strings.Index(text, runnerVitest); at >= 0 {
		return at, runnerVitest
	}
	if !programStarts.MatchString(text) {
		return 0, ""
	}
	text = builderCall.ReplaceAllStringFunc(text, func(call string) string { return strings.Repeat(" ", len(call)) })
	for _, span := range programText.FindAllStringIndex(text, -1) {
		if content := strings.Trim(text[span[0]:span[1]], "\"'`"); read.reaches(content) {
			return span[0], runnerVitest
		}
	}
	return 0, ""
}
