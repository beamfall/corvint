// SPDX-License-Identifier: Apache-2.0
package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// call is one place that starts corvint-tasks. command is empty when no command can be read there.
type call struct {
	line    int
	command string
}

// syntax is how a kind of file marks its comments.
type syntax int

const (
	noComments syntax = iota
	hashComments
	slashComments
)

// textKinds are the files read as text, by extension; "" covers a Makefile and a script without one.
// Markdown and Go have readers of their own. A file of any other kind that names corvint-tasks fails.
var textKinds = map[string]syntax{
	"": hashComments, ".sh": hashComments, ".bash": hashComments, ".zsh": hashComments, ".mk": hashComments,
	".py": hashComments, ".rb": hashComments, ".pl": hashComments, ".jq": hashComments,
	".toml": hashComments, ".yml": hashComments, ".yaml": hashComments,
	".json": noComments, ".html": noComments,
	".js": slashComments, ".cjs": slashComments, ".mjs": slashComments, ".jsx": slashComments,
	".ts": slashComments, ".cts": slashComments, ".mts": slashComments, ".tsx": slashComments,
	".java": slashComments, ".kt": slashComments, ".kts": slashComments, ".swift": slashComments,
	".c": slashComments, ".h": slashComments, ".cs": slashComments, ".rs": slashComments,
}

const tasksBinary = `corvint-tasks(?:\.exe)?`

var (
	// A shell default, ${NAME:-corvint-tasks} or ${NAME-corvint-tasks}, puts a dash before the name, and
	// an escaped line break or tab in a string puts a letter there.
	tasksName = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-]|\\[nrt]|\$\{\w+:?-)(` + tasksBinary + `)(?:$|[^A-Za-z0-9_-])`)
	// otherName is what follows the name when it is part of a file name or a directory.
	otherName = regexp.MustCompile(`^(?:\.[A-Za-z0-9]|/)`)
	// commandWord is a word of a command name; anything else ends the command.
	commandWord = regexp.MustCompile(`^[a-z][a-z-]*$`)
	callEnd     = regexp.MustCompile(`[|;&]|(?:\b\d)?[<>]`)
	argvMarks   = strings.NewReplacer(`"`, " ", `'`, " ", "`", " ", ",", " ", "[", " ", "]", " ", "(", " ", ")", " ", "}", " ")
	// openArgv is a line that ends inside an argument array begun by the name. An object member
	// whose value is the name begins none.
	openArgv = regexp.MustCompile(`(?:^|[^:\s])\s*["'` + "`" + `][^"'` + "`" + `\s]*` + tasksBinary + `["'` + "`" + `]\s*(?:,\s*[^,]+)*,\s*$`)

	// repositoryPath is what stands before the name in the repository's own name, not in a path to a file.
	repositoryPath = regexp.MustCompile("(?i)(?:^|[\\s\"'`(\\[<=,:]|github\\.com[/:]|/repos/)beamfall/$")
	repositoryRef  = regexp.MustCompile(`^[#@][\w.-]+`)

	// shellPrefix is what may stand before the first word of a simple command.
	shellPrefix  = `^\s*(?:[$%]\s+)?(?:\w+=\S*\s+)*(?:sudo\s+)?`
	fetchCommand = regexp.MustCompile(shellPrefix + `(?:brew\s+(?:install|upgrade|uninstall)|go\s+install|cd|chmod\s+\+x)\s`)
	findCommand  = regexp.MustCompile(shellPrefix + `(?:(?:if|!)\s+)*(?:command\s+-v|which)\s`)
	cloneCommand = regexp.MustCompile(shellPrefix + `git\s+clone\s`)
	fetched      = regexp.MustCompile("^(?:@[\\w.+-]+)?[\\s)\"'`]*$")
	cloned       = regexp.MustCompile("^[\"']?(?:\\s+[^\\s$]+)?[\\s)\"'`]*$")
)

// proseLeads are the words before a name that make it a mention inside a quoted sentence. Any other
// word before it is read as a command line, so that a new wording fails instead of passing unread.
var proseLeads = strings.Fields("a an the in of for with by from and or to into per each every than that this no its names")

// readCalls returns every place in text that starts corvint-tasks. ok is false when the check cannot
// read this kind of file.
func readCalls(name, text string) (calls []call, ok bool) {
	kind := path.Ext(name)
	switch {
	case kind == ".md" || path.Base(name) == "llms.txt":
		return markdownCalls(text), true
	case kind == ".go":
		return goCalls(text)
	}
	comments, known := textKinds[kind]
	if kind == ".json" {
		calls = jsonCalls(codeLines(text, comments, false))
	} else {
		calls = codeCalls(codeLines(text, comments, kind == ".py"))
	}
	if !known {
		return nil, len(calls) == 0
	}
	return calls, true
}

// codeLine is one logical line, numbered by its first physical line.
type codeLine struct {
	number int
	text   string
	quoted bool // the line lies inside a string that began on an earlier line
}

// codeLines drops the comments and joins continued lines and argument arrays.
func codeLines(text string, comments syntax, docstrings bool) []codeLine {
	var lines []codeLine
	open, inString := false, false
	for i, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSuffix(raw, "\r")
		quoted := inString
		if docstrings && (strings.Count(raw, `"""`)+strings.Count(raw, "'''"))%2 == 1 {
			inString = !inString
		}
		if !quoted {
			raw = withoutComment(raw, comments)
		}
		if open {
			lines[len(lines)-1].text += " " + strings.TrimSpace(raw)
		} else {
			lines = append(lines, codeLine{i + 1, raw, quoted})
		}
		last := &lines[len(lines)-1]
		before, continued := strings.CutSuffix(last.text, `\`)
		last.text = before
		open = continued || openArgv.MatchString(last.text)
	}
	return lines
}

// withoutComment removes a comment line, or a comment after code. A "#!" line starts a program. A mark
// inside a quoted string is no comment, and neither is one in a line whose quotes do not balance: that
// line is read whole.
func withoutComment(line string, comments syntax) string {
	mark := map[syntax]string{hashComments: "#", slashComments: "//"}[comments]
	if mark == "" || strings.HasPrefix(line, "#!") {
		return line
	}
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, mark) {
		return ""
	}
	if comments == slashComments && (strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "* ")) {
		_, code, _ := strings.Cut(trimmed, "*/")
		return code
	}
	for i := range line {
		if !strings.HasPrefix(line[i:], mark) || i > 0 && line[i-1] != ' ' && line[i-1] != '\t' {
			continue
		}
		if !inQuotes(line[:i]) && !inQuotes(line[i:]) {
			return line[:i]
		}
	}
	return line
}

// inQuotes reports whether a quote opened in text is still open at its end.
func inQuotes(text string) bool {
	var open rune
	escaped := false
	for _, r := range text {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && open != '\'':
			escaped = true
		case open == 0 && (r == '"' || r == '\'' || r == '`'):
			open = r
		case r == open:
			open = 0
		}
	}
	return open != 0
}

func codeCalls(lines []codeLine) []call {
	return callsIn(lines, func(string, string) bool { return false })
}

// jsonSentence is the rest of a string value that goes on with one of a few verbs and ends as a
// sentence does. None of the verbs is a command, so any other sentence fails instead of hiding one.
var jsonSentence = regexp.MustCompile(`^ (?:has|is|publishes|ships|widens) [^"]*[A-Za-z0-9)]\."`)

// jsonCalls also passes over two mentions JSON text has: the name alone in backticks, and the name as
// the subject of a sentence, before one of the verbs above.
func jsonCalls(lines []codeLine) []call {
	return callsIn(lines, func(before, after string) bool {
		return strings.HasSuffix(before, "`") && strings.HasPrefix(after, "`") ||
			strings.HasSuffix(before, `: "`) && jsonSentence.MatchString(after)
	})
}

func callsIn(lines []codeLine, mention func(before, after string) bool) []call {
	var calls []call
	open := ""
	for _, l := range lines {
		eachName(l.text, func(before, after string) {
			if repository(before, after) || argumentOnly(openSigns(open, before), before, after) || mention(before, after) {
				return
			}
			if (l.quoted || inQuotes(before)) && afterProse(before) {
				return
			}
			calls = append(calls, call{l.number, commandName(after)})
		})
		open = openSigns(open, l.text)
	}
	return calls
}

// openSigns adds to open the substitutions and parentheses that text opens, "$" for "$(", and removes
// those it closes.
func openSigns(open, text string) string {
	for i, r := range text {
		last := open[max(0, len(open)-1):]
		switch {
		case r == '(' && strings.HasSuffix(text[:i], "$"):
			open += "$"
		case r == '(' || r == '`' && last != "`":
			open += string(r)
		case r == '`' || r == ')' && last != "" && last != "`":
			open = open[:len(open)-1]
		}
	}
	return open
}

// eachName visits every place in text that holds the name corvint-tasks: not a longer name, a file or a
// directory.
func eachName(text string, visit func(before, after string)) {
	for at := 0; ; {
		m := tasksName.FindStringSubmatchIndex(text[at:])
		if m == nil {
			return
		}
		before, after := text[:at+m[2]], text[at+m[3]:]
		at += m[3]
		if !otherName.MatchString(after) {
			visit(before, after)
		}
	}
}

// repository reports whether the name is the repository beamfall/corvint-tasks: with nothing after it that
// a program could take as an argument, alone in parentheses, or behind a word of prose. A path to a
// file, such as ~/beamfall/corvint-tasks, is no repository.
func repository(before, after string) bool {
	if !repositoryPath.MatchString(before) {
		return false
	}
	after = repositoryRef.ReplaceAllString(after, "")
	lead := before[:len(before)-len("beamfall/")]
	return len(strings.Fields(argvMarks.Replace(ownArguments(after)))) == 0 || afterProse(lead) ||
		strings.HasSuffix(lead, " (") && strings.HasPrefix(after, ")")
}

// argumentOnly reports whether the name is the last argument of a command that installs, removes, clones,
// enters or looks for it, which starts nothing. A clone may name its directory. A command substitution
// that looks for the program hands its path on, so it is no such place. open holds the signs still open
// before the name.
func argumentOnly(open, before, after string) bool {
	start := strings.LastIndexAny(before, "|;&<>(`\n") + 1
	command, after := before[start:], ownArguments(after)
	substituted := strings.ContainsAny(open, "$`") || start > 0 && strings.ContainsRune("(`", rune(before[start-1]))
	return (fetchCommand.MatchString(command) || !substituted && findCommand.MatchString(command)) && fetched.MatchString(after) ||
		cloneCommand.MatchString(command) && cloned.MatchString(after)
}

// ownArguments cuts after where the simple command ends.
func ownArguments(after string) string {
	if end := callEnd.FindStringIndex(after); end != nil {
		return after[:end[0]]
	}
	return after
}

func afterProse(before string) bool {
	words := strings.Fields(before)
	return strings.HasSuffix(before, " ") && len(words) > 0 &&
		slices.Contains(proseLeads, strings.ToLower(strings.Trim(words[len(words)-1], `"'(`)))
}

// commandName reads the one or two command words after the name, past the global flags and their
// values. It returns "" when something else, such as a variable, stands where the command belongs.
func commandName(after string) string {
	words := strings.Fields(argvMarks.Replace(ownArguments(after)))
	for len(words) > 0 && strings.HasPrefix(words[0], "-") {
		flag := words[0]
		words = words[1:]
		if len(words) > 0 && !strings.HasPrefix(words[0], "-") && (flag == "--root" || !commandWord.MatchString(words[0])) {
			words = words[1:]
		}
	}
	n := 0
	for n < len(words) && n < 2 && commandWord.MatchString(words[n]) {
		n++
	}
	return strings.Join(words[:n], " ")
}

// goCalls reads the string literals of a Go file. A literal that is the name itself starts the program
// with the arguments beside it, unless it is only compared.
func goCalls(text string) ([]call, bool) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", text, parser.SkipObjectResolution)
	if err != nil {
		return nil, false
	}
	var calls []call
	beside := map[*ast.BasicLit][]ast.Expr{}
	compared := map[ast.Expr]bool{}
	note := func(list []ast.Expr) {
		for i, e := range list {
			if lit, ok := e.(*ast.BasicLit); ok {
				beside[lit] = list[i+1:]
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			note(n.Args)
		case *ast.CompositeLit:
			note(n.Elts)
		case *ast.BinaryExpr:
			compared[n.X] = n.Op == token.EQL || n.Op == token.NEQ
			compared[n.Y] = compared[n.X]
		case *ast.CaseClause:
			for _, e := range n.List {
				compared[e] = true
			}
		case *ast.BasicLit:
			if n.Kind != token.STRING || compared[n] {
				return true
			}
			value, line := goString(n), files.Position(n.Pos()).Line
			var argv strings.Builder
			for _, e := range beside[n] {
				word := "$"
				if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					word = goString(lit)
				}
				argv.WriteString(" " + word)
			}
			text := strings.Split(strings.ReplaceAll(value, "\\\n", " "), "\n")
			for i, l := range text {
				eachName(l, func(before, after string) {
					if afterProse(before) || before == "" && i > 0 && afterProse(text[i-1]+" ") {
						return
					}
					if after == "" {
						after = argv.String()
					}
					if repository(before, after) {
						return
					}
					calls = append(calls, call{line + i, commandName(after)})
				})
			}
		}
		return true
	})
	return calls, true
}

func goString(lit *ast.BasicLit) string {
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		panic(err) // the parser accepted the literal
	}
	return value
}
