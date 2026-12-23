// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The closed grammar of a command line that starts Vitest (TJAA-V0-1188). A line that names Vitest,
// or a package script that reaches it, passes only when the whole line is made of the forms below.
// Nothing here names a bad form: what the grammar does not spell out keeps the suite.
//
//	line    = segment { ("&&" | "||" | ";") segment }
//	segment = { NAME=value } ( start | call | install | deaf | neighbour )
//	start   = [runner] vitest ["run" | "watch"] { flag | file filter }
//	call    = npm|pnpm|yarn|bun { "--prefix" WORD | "-s" | "--silent" | "--if-present" } ["run" | "run-script"] SCRIPT ["--"] { flag | file filter }

// commandWord is one word of a command line. A plain one is made of plain characters only; a loose
// one also holds characters that a shell or a tool expands, and passes only where nothing reads it.
type commandWord struct {
	text  string
	plain bool
	// spaced says the word was quoted and holds a space, so it can only be the value of a flag.
	spaced bool
}

var (
	plainWord    = regexp.MustCompile(`^[A-Za-z0-9_./:,=+-]+$`)
	plainPhrase  = regexp.MustCompile(`^[A-Za-z0-9_./:,=+]+[A-Za-z0-9_./:,=+-]*(?: [A-Za-z0-9_./:,=+][A-Za-z0-9_./:,=+-]*)+$`)
	plainSetting = regexp.MustCompile(`^[A-Z][A-Z0-9_]*=(?:[0-9]+|true|false|test|UTC)$`)
	// unnamedScript matches a package manager told to run a name the text does not spell out.
	unnamedScript = regexp.MustCompile("(?:\\b(?:npm|pnpm|yarn|bun|npx|bunx)|\\b(?:npm|pnpm|yarn|bun)\\b[^;&|\n]*\\b(?:run|run-script)|(?:^|\\s)--run)(?:\\s+-\\S+)*\\s+[\"']?[$%{`]")

	// scriptPattern matches a '/pattern/', which pnpm takes for every script whose name it matches.
	scriptPattern = regexp.MustCompile("\\b(?:pnpm\\b|(?:npm|yarn|bun)\\b[^;&|\n]*\\s(?:run|run-script)\\b)[^;&|\n]*\\s(?:/[^\\s\"';&|]*/|\"/[^\"\n]*/\"|'/[^'\n]*/')(?:[\\s\"'`;&|)]|$)")
	// lineContinued matches the end of a line that goes on in the next one, in any of the shells.
	lineContinued = regexp.MustCompile("[\\\\^`]\r?\n")
	// listedPattern matches the same in a list of words.
	listedPattern = regexp.MustCompile(`"run(?:-script)?"\s*,\s*"/[^"\n]*/"`)

	vitestBinaries = stringSet([]string{"vitest", "node_modules/.bin/vitest", "./node_modules/.bin/vitest"})
	// vitestRunners are the words that may stand before a binary of the repository.
	vitestRunners = [][]string{
		{"npx", "--no-install"}, {"npx", "--no"}, {"npx", "--yes"}, {"npx", "-y"}, {"npx"},
		{"npm", "exec", "--"}, {"npm", "exec"}, {"pnpm", "exec"}, {"pnpm"}, {"yarn"}, {"bunx"},
	}
	vitestSubcommands = stringSet([]string{"run", "watch"})

	// vitestSwitches take no value but true and false.
	vitestSwitches = stringSet([]string{
		"--run", "-w", "--watch", "--no-watch", "--ui", "--coverage", "--coverage.enabled", "--no-coverage", "--passWithNoTests", "--silent",
		"--color", "--no-color", "--isolate", "--no-isolate", "--fileParallelism", "--no-file-parallelism", "--no-fileParallelism",
		"--logHeapUsage", "--globals", "--allowOnly", "-u", "--update", "--hideSkippedTests", "--clearScreen",
		"--poolOptions.forks.singleFork", "--poolOptions.threads.singleThread",
	})
	// vitestValued take one plain value, which names no file Vitest loads.
	vitestValued = stringSet([]string{
		"--maxWorkers", "--minWorkers", "--testTimeout", "--hookTimeout", "--bail", "--retry", "-t", "--testNamePattern", "--shard",
		"--changed", "--exclude", "--outputFile", "--outputFile.json", "--outputFile.junit", "--outputFile.html",
	})
	// vitestNamedFlags take a value that can be a file, so only the built-in names pass.
	vitestNamedFlags = map[string]map[string]bool{
		"--reporter": vitestReporters, "--coverage.reporter": vitestCoverageReporters, "--environment": vitestEnvironments, "--pool": vitestPools,
		"--coverage.provider": stringSet([]string{"v8", "istanbul"}), "--mode": stringSet([]string{"test"}),
	}

	scriptManagers = stringSet([]string{"npm", "pnpm", "yarn", "bun"})
	// scriptShorthands are the scripts npm, pnpm and yarn run without the word "run". `bun test` is
	// a runner of its own, so bun needs it.
	scriptShorthands = stringSet([]string{"test", "t", "tst", "start", "stop", "restart"})
	installVerbs     = map[string]map[string]bool{
		"npm":  stringSet([]string{"ci", "install", "i", "add", "update", "uninstall", "remove", "rm"}),
		"pnpm": stringSet([]string{"install", "i", "add", "update", "up", "remove", "rm"}),
		"yarn": stringSet([]string{"install", "add", "up", "upgrade", "remove"}),
		"bun":  stringSet([]string{"install", "i", "add", "update", "remove", "rm"}),
	}
	// deafCommands start no program named by their arguments. deafTools are the same, and can be
	// started through a runner.
	deafCommands = stringSet([]string{"echo", "printf", "rm", "mkdir", "make"})
	deafTools    = stringSet([]string{
		"vite", "tsc", "vue-tsc", "eslint", "stylelint", "prettier", "biome", "playwright", "rollup", "esbuild", "tsup",
	})
	deafBuilders = map[string]map[string]bool{
		"go": stringSet([]string{"test", "build", "vet"}), "cargo": stringSet([]string{"test", "build", "check", "clippy"}),
	}
	// neighbourCommands may stand beside a start when their own words name neither Vitest nor a script.
	neighbourCommands = stringSet([]string{"npm", "pnpm", "yarn", "bun", "npx", "bunx", "node", "sh", "bash", "true"})
)

// commandSegments splits a command line into its words before it looks for operators, so an operator
// inside quotes divides nothing. It reports false for a line it cannot split simply.
func commandSegments(text string) ([][]commandWord, bool) {
	var segments [][]commandWord
	var words []commandWord
	divide := func() bool {
		if len(words) == 0 {
			return false
		}
		segments, words = append(segments, words), nil
		return true
	}
	for index := 0; index < len(text); {
		switch character := text[index]; {
		case character == ' ' || character == '\t':
			index++
		case character == ';':
			if !divide() {
				return nil, false
			}
			index++
		case strings.HasPrefix(text[index:], "&&") || strings.HasPrefix(text[index:], "||"):
			if !divide() {
				return nil, false
			}
			index += 2
		case character == '\'' || character == '"':
			end := strings.IndexByte(text[index+1:], character)
			if end < 0 {
				return nil, false
			}
			content := text[index+1 : index+1+end]
			index += end + 2
			if index < len(text) && !strings.ContainsRune(" \t;&|", rune(text[index])) || strings.ContainsAny(content, "\\`\n\r") || strings.Contains(content, "$(") {
				return nil, false
			}
			words = append(words, quotedWord(content))
		default:
			end := index
			for end < len(text) && !strings.ContainsRune(" \t;&|", rune(text[end])) {
				end++
			}
			word := text[index:end]
			if !looseWord(word) {
				return nil, false
			}
			words = append(words, commandWord{text: word, plain: plainWord.MatchString(word)})
			index = end
		}
	}
	if divide() || strings.HasSuffix(strings.TrimSpace(text), ";") {
		return segments, true
	}
	return nil, false
}

// quotedWord is the word a quoted string, or one string of an argument list, stands for.
func quotedWord(content string) commandWord {
	phrase := plainPhrase.MatchString(content)
	return commandWord{text: content, plain: phrase || plainWord.MatchString(content), spaced: phrase}
}

// looseWord reports whether an unquoted word holds only plain characters, `* ? @ ~ ^` and variables
// written `$NAME` or `${NAME}`, none of which can end the command.
func looseWord(word string) bool {
	return word != "" && strings.Trim(looseVariable.ReplaceAllString(word, "x"), "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:,=+-*?@~^") == ""
}

var looseVariable = regexp.MustCompile(`\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})`)

// names reports whether a text names Vitest, or a package script that reaches it: the name alone, or
// after the last `:` or `#` of a word, or by a `*` pattern.
func (read vitestInvocations) names(text string) bool {
	if strings.Contains(text, runnerVitest) {
		return true
	}
	if len(read.scripts) == 0 {
		return false
	}
	for _, word := range strings.FieldsFunc(text, func(character rune) bool {
		return strings.ContainsRune(" \t\r\n'\"`()[]{}<>;|&$\\,=", character)
	}) {
		word = strings.TrimRight(word, ".:")
		for _, name := range []string{word, word[strings.LastIndexAny(word, ":")+1:], word[strings.LastIndexAny(word, "#")+1:]} {
			if read.scripts[name] || (name == "t" || name == "tst") && read.scripts["test"] {
				return true
			}
			if _, target, found := strings.Cut(name, ":"); found && read.scripts[target] {
				return true
			}
			if strings.Contains(name, "*") && strings.Trim(name, "*") != "" {
				_, target, _ := strings.Cut(name, ":")
				for script := range read.scripts {
					if globMatches(name, script) || target != "" && globMatches(target, script) {
						return true
					}
				}
			}
		}
	}
	for script := range read.scripts { // a name that the split above would cut
		if strings.ContainsAny(script, " '\"()[]{}<>;|&$\\,=*") && strings.Contains(text, script) {
			return true
		}
	}
	return false
}

// matches reports a text that runs scripts by a pattern. unnamed reports one that runs a script it
// does not spell out in any way. A line that a mark at its end continues is one with the next, with
// a blank in between or without one, as the shells differ in that.
func (read vitestInvocations) matches(text string) bool {
	return len(read.scripts) != 0 && continued(scriptPattern, text)
}

func (read vitestInvocations) unnamed(text string) bool {
	return read.matches(text) || len(read.scripts) != 0 && continued(unnamedScript, text)
}

func continued(pattern *regexp.Regexp, text string) bool {
	return pattern.MatchString(lineContinued.ReplaceAllString(text, " ")) || pattern.MatchString(lineContinued.ReplaceAllString(text, ""))
}

func globMatches(pattern, name string) bool {
	return regexp.MustCompile(`^` + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + `$`).MatchString(name)
}

// reaches reports whether a script text runs Vitest, directly or through a script known to: any text
// that names one, unless every command that does is deaf.
func (read vitestInvocations) reaches(text string) bool {
	if read.matches(text) {
		return true
	}
	if !read.names(text) {
		return false
	}
	segments, simple := commandSegments(text)
	return !simple || slices.ContainsFunc(segments, func(words []commandWord) bool {
		words = withoutSettings(words)
		return !read.deaf(words) && !installs(words) && slices.ContainsFunc(words, func(word commandWord) bool { return read.names(word.text) })
	})
}

// command returns "" when a command line names neither Vitest nor a script that reaches it, or is a
// line of the grammar above, and otherwise a word that says why it is not. directory is the folder
// whose found config a `--config` may name, or "".
func (read vitestInvocations) command(text, directory string) string {
	if !read.names(text) {
		if read.unnamed(text) {
			return "script"
		}
		return ""
	}
	segments, simple := commandSegments(text)
	if !simple || read.unnamed(text) {
		return read.blame(text)
	}
	for _, words := range segments {
		if !read.segment(words, directory) {
			return read.blame(text)
		}
	}
	return ""
}

// segment reports whether one command is a form of the grammar.
func (read vitestInvocations) segment(words []commandWord, directory string) bool {
	words = withoutSettings(words)
	if len(words) == 0 {
		return false
	}
	if installs(words) || read.deaf(words) {
		return true
	}
	if rest, starts := afterBinary(words); starts {
		return read.arguments(rest, directory)
	}
	if rest, calls := read.afterScript(words); calls {
		return read.arguments(rest, "")
	}
	return words[0].plain && neighbourCommands[words[0].text] && !slices.ContainsFunc(words, func(word commandWord) bool { return read.names(word.text) })
}

func withoutSettings(words []commandWord) []commandWord {
	for len(words) != 0 && words[0].plain && !words[0].spaced && plainSetting.MatchString(words[0].text) {
		words = words[1:]
	}
	return words
}

// afterRunner returns the words after a listed runner, or the words as they are.
func afterRunner(words []commandWord) []commandWord {
	for _, runner := range vitestRunners {
		if len(words) > len(runner) && slices.EqualFunc(words[:len(runner)], runner, func(word commandWord, name string) bool { return word.text == name }) {
			return words[len(runner):]
		}
	}
	return words
}

// afterBinary returns the words after the Vitest binary.
func afterBinary(words []commandWord) ([]commandWord, bool) {
	words = afterRunner(words)
	if !vitestBinaries[words[0].text] {
		return nil, false
	}
	return words[1:], true
}

// afterScript returns the words after the package script that a package manager is told to run.
func (read vitestInvocations) afterScript(words []commandWord) ([]commandWord, bool) {
	if !scriptManagers[words[0].text] {
		return nil, false
	}
	manager, spelled := words[0].text, false
	for at := 1; at < len(words); at++ {
		switch word := words[at]; {
		case !word.plain || word.spaced:
			return nil, false
		case word.text == "--prefix" && at+1 < len(words) && words[at+1].plain && !words[at+1].spaced && !strings.HasPrefix(words[at+1].text, "-"):
			at++
		case word.text == "-s" || word.text == "--silent" || word.text == "--if-present":
		case !spelled && (word.text == "run" || word.text == "run-script"):
			spelled = true
		case read.scripts[word.text] || (word.text == "t" || word.text == "tst") && read.scripts["test"]:
			if !spelled && (manager == "bun" || manager == "npm" && !scriptShorthands[word.text]) {
				return nil, false
			}
			rest := words[at+1:]
			if len(rest) != 0 && rest[0].text == "--" {
				rest = rest[1:]
			}
			return rest, true
		default:
			return nil, false
		}
	}
	return nil, false
}

// installs reports a package manager's own command that installs packages.
func installs(words []commandWord) bool {
	return len(words) > 1 && installVerbs[words[0].text][words[1].text]
}

// deaf reports a command whose arguments start no program.
func (read vitestInvocations) deaf(words []commandWord) bool {
	if len(words) < 2 || read.scripts[words[0].text] {
		return false
	}
	if deafCommands[words[0].text] || deafBuilders[words[0].text][words[1].text] {
		return true
	}
	tool := afterRunner(words)
	return len(tool) > 1 && deafTools[tool[0].text] && !read.scripts[tool[0].text]
}

// arguments reports whether every word after a start is a listed flag, its value or a file filter.
// Without `run` or `watch` a bare word could be another subcommand, so only a path is a filter.
func (read vitestInvocations) arguments(words []commandWord, directory string) bool {
	spelled := len(words) != 0 && vitestSubcommands[words[0].text]
	if spelled {
		words = words[1:]
	}
	for at := 0; at < len(words); at++ {
		word := words[at]
		if !word.plain || word.spaced {
			return false
		}
		if !strings.HasPrefix(word.text, "-") {
			if !spelled && !strings.ContainsAny(word.text, "./") {
				return false
			}
			continue
		}
		flag, value, joined := strings.Cut(word.text, "=")
		next := !joined && at+1 < len(words) && !strings.HasPrefix(words[at+1].text, "-")
		if next && !vitestSwitches[flag] {
			if at++; !words[at].plain {
				return false
			}
			value = words[at].text
		}
		names, named := vitestNamedFlags[flag]
		switch {
		case vitestSwitches[flag]:
			if joined && value != "true" && value != "false" {
				return false
			}
		case vitestValued[flag]:
		case named && names[value]:
		case (flag == "--config" || flag == "-c") && directory != "" && !path.IsAbs(value) && read.configs[path.Join(directory, value)] && path.Dir(path.Join(directory, value)) == path.Clean(directory):
		default:
			return false
		}
	}
	return true
}

// blame is the word of a refused line that a reader should look at first: a flag that is not listed,
// a word a shell expands, or Vitest itself.
func (read vitestInvocations) blame(text string) string {
	started := false
	for _, word := range strings.FieldsFunc(text, func(character rune) bool { return strings.ContainsRune(" \t\r\n'\"()[]{},;\\", character) }) {
		if !started {
			started = read.names(word)
			continue
		}
		flag, _, _ := strings.Cut(word, "=")
		_, named := vitestNamedFlags[flag]
		if strings.ContainsAny(word, "$`%@") {
			return sourceToken(word)
		}
		if strings.HasPrefix(word, "-") && flag != "--" && !named && !vitestSwitches[flag] && !vitestValued[flag] {
			return flag
		}
	}
	return runnerVitest
}
