// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file models a script that a file writes from a here-document and then
// runs (AFP-V0-780): `cat >run.sh <<EOF ... EOF; bash run.sh`. The body is
// data to the lexer, so without this the commands it runs are seen by nothing.
// The relation is by file name and covers the whole file: when some name the
// file writes may be the name of a script it runs, or a shell reads its
// standard input, every here-document of the file is scanned as commands. That
// adds edges, holds and frontiers and takes none away.

const (
	// maxWrittenText bounds the here-document text scanned for one file, in
	// multiples of the file's size. A nested here-document is read once for
	// each level that holds it, and one in a command string once for each
	// value; text past the bound holds the file as a dynamic source
	// (AFP-V0-782).
	maxWrittenText = 8
	// maxNamePatterns bounds the computed names of one scriptNames.
	maxNamePatterns = 256
)

// scope is what the names of a command are resolved against: the file's own
// assignments, or those of one written script.
type scope struct {
	resolve            *resolver
	values             map[string][]string
	temp, privateRoots map[string]bool
	// strings expands the computed command strings of these commands. The
	// commands of a command string do not expand theirs, which could name
	// the string again without end.
	strings bool
}

// inString is the scope of a command string's commands.
func (s *scope) inString() *scope {
	inner := *s
	inner.strings = false
	return &inner
}

// writtenScope is the scope of a script the file writes: its own
// assignments, and the values the file gives a name, which the script may
// inherit. A name only the file assigns may also be unset there. No directory
// form resolves, since the script runs from another place (AFP-V0-781).
func writtenScope(relative, text string, commands []command, outer *scope) *scope {
	resolve := newResolver(relative, commands)
	resolve.text, resolve.written = text, true
	values := variableValues(commands)
	for name, given := range outer.values {
		_, assigned := values[name]
		for _, value := range given {
			if !slices.Contains(values[name], value) {
				values[name] = append(values[name], value)
			}
		}
		if !assigned && !slices.Contains(values[name], wildcard) {
			values[name] = append(values[name], wildcard)
		}
	}
	return &scope{resolve: resolve, values: values, strings: outer.strings}
}

// writtenBody is a here-document not scanned yet and the scope it expands in.
type writtenBody struct {
	document
	in *scope
}

// namedWord is a word that may name a written file.
type namedWord struct {
	text string
	in   *scope
}

// writtenScripts holds the here-documents of one file.
type writtenScripts struct {
	bodies []writtenBody
	// named are the operands of the commands that read a here-document.
	named  []namedWord
	budget int
	runs   bool
}

// collect records the here-documents of parsed that may be shell text. text is
// the file parsed was read from, or "" for a part of one.
func (w *writtenScripts) collect(parsed script, text string, in *scope) {
	for _, body := range parsed.documents {
		if body.owner >= 0 {
			word, args := commandWord(plainWords(parsed.commands[body.owner].words))
			if programFromInput(word, args) || word == "read" && programVariable(text, args) {
				continue
			}
			if !shells[path.Base(word)] {
				// The operands of a shell are what it runs, not files it writes.
				for _, arg := range args {
					w.named = append(w.named, namedWord{arg, in})
				}
			}
		}
		if !foreignScript(body.text) {
			w.bodies = append(w.bodies, writtenBody{body, in})
		}
	}
}

// scan passes the commands of the collected here-documents to add when the
// file may run one of them. It reports whether the file must be held: a body
// no delimiter ends or text past the bound.
func (w *writtenScripts) scan(relative string, commands []command, scopes []*scope, loads bool, add func([]command, *scope)) bool {
	if len(w.bodies) == 0 || !w.runs && !w.mayRun(commands, scopes, loads) {
		return false
	}
	w.runs = true
	held := false
	bodies := w.bodies
	w.bodies = nil
	for _, body := range bodies {
		w.budget -= len(body.text)
		if w.budget < 0 {
			w.bodies = nil
			return true
		}
		text, in := body.text, body.in
		escaped := strings.Contains(text, `\$`) || strings.Contains(text, "\\`")
		if body.expands {
			text = bodyEscape.ReplaceAllString(text, "$1")
		}
		parsed := parse(text)
		held = held || parsed.incomplete
		if !body.expands || escaped {
			// The written script expands these names itself.
			in = writtenScope(relative, text, parsed.commands, in)
		}
		add(parsed.commands, in)
		w.collect(parsed, "", in)
	}
	return held
}

// bodyEscape matches the escapes an expanding here-document removes.
var bodyEscape = regexp.MustCompile("\\\\([\\\\$`])")

// writers are the commands whose operands name a file they write.
var writers = map[string]bool{"tee": true, "cp": true, "mv": true, "ln": true, "install": true, "dd": true, "rsync": true}

// mayRun reports whether a script the commands run may be a file they write.
func (w *writtenScripts) mayRun(commands []command, scopes []*scope, loads bool) bool {
	var files, scripts scriptNames
	for _, named := range w.named {
		files.add(named.text, named.in)
	}
	for index, cmd := range commands {
		in := scopes[index]
		for at, word := range cmd.words {
			if (word == redirect || word == writeRedirect) && at+1 < len(cmd.words) {
				files.add(cmd.words[at+1], in)
			}
		}
		plain := plainWords(cmd.words)
		word, args := commandWord(plain)
		runs := []invocation{{word, args}}
		if inner, rest, ok := wrapped(plain); ok && inner != word {
			runs = append(runs, invocation{inner, rest})
		}
		for _, operand := range wrapperOperands(plain) {
			scripts.add(operand, in)
		}
		for _, run := range runs {
			if writers[path.Base(run.word)] {
				for _, arg := range run.args {
					files.add(arg, in)
				}
			}
			var targets []string
			switch {
			case run.word == "source" || run.word == "." || run.word == "load" && loads:
				targets = run.args[:min(1, len(run.args))]
			case runsShell(run.word, in):
				if path.Base(run.word) != "bats" && readsInput(run.args) || computedString(run.args, in) {
					return true
				}
				targets = invokedScripts(path.Base(run.word), run.args)
			case strings.Contains(run.word, "/") || strings.HasPrefix(run.word, "$"):
				scripts.add(run.word, in)
			default:
				// A bare word runs a written file that PATH finds. Only a
				// name both sides fix counts, or every command would.
				scripts.bare(run.word)
			}
			for _, target := range targets {
				if value := unquote(target); value == "/dev/stdin" || strings.HasPrefix(value, "<(") {
					return true
				}
				scripts.add(target, in)
				if run.word == "load" {
					scripts.add(target+".bash", in)
				}
			}
		}
	}
	return files.overlaps(&scripts)
}

// runsShell reports a command word that is a shell, by name, by path or as
// the value of a variable (`"$BASH" run.sh`).
func runsShell(word string, in *scope) bool {
	if shells[path.Base(word)] {
		return true
	}
	switch word {
	case "$BASH", "${BASH}", "$SHELL", "${SHELL}":
		return true
	}
	if !strings.HasPrefix(word, "$") {
		return false
	}
	var cut bool
	return slices.ContainsFunc(expand(word, in.values, 0, &cut), func(value string) bool { return shells[path.Base(value)] })
}

// computedString reports a command string that starts with text the file does
// not fix (`bash -c "$(cat <<EOF`), which may be a here-document's.
func computedString(args []string, in *scope) bool {
	text, _, ok := commandString(args)
	if !ok || !strings.ContainsAny(text, "$`") {
		return false
	}
	var cut bool
	return slices.ContainsFunc(expand(text, in.values, 0, &cut), func(value string) bool {
		return strings.HasPrefix(strings.TrimSpace(value), wildcard)
	})
}

// readsInput reports a shell given neither a script nor a command string, so
// it runs its standard input.
func readsInput(args []string) bool {
	for index := 0; index < len(args); index++ {
		switch value := unquote(args[index]); {
		case value == "-" || value == "--":
			return index+1 == len(args)
		case value == "--version" || value == "--help":
			return false
		case value == "-o" || value == "-O" || value == "+o" || value == "+O":
			index++
		case strings.HasPrefix(value, "--") || strings.HasPrefix(value, "+"):
		case strings.HasPrefix(value, "-"):
			if strings.Contains(value, "c") {
				return false
			}
			if strings.Contains(value, "s") {
				return true
			}
		default:
			return false
		}
	}
	return true
}

// inputFlags are the options that may precede the `-` operand of an
// interpreter that reads its program from its standard input.
var inputFlags = map[string]bool{"-u": true, "-B": true, "-I": true, "-s": true, "-S": true, "-E": true, "-w": true}

// programFromInput reports an interpreter of another language that reads its
// program from the here-document, which is then never a shell script.
func programFromInput(word string, args []string) bool {
	switch word = path.Base(word); {
	case strings.HasPrefix(word, "python"):
	case word == "node" || word == "ruby" || word == "perl":
	default:
		return false
	}
	for len(args) != 0 && inputFlags[unquote(args[0])] {
		args = args[1:]
	}
	return len(args) == 0 || unquote(args[0]) == "-"
}

// shellName matches a parameter name, which needs no quoting in a pattern.
var shellName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// commentLine matches a line that holds a comment only.
var commentLine = regexp.MustCompile(`(?m)^[ \t]*#.*$`)

const (
	// commandStart matches where a command word may stand: after a separator
	// or a reserved word, assignments and a directory included.
	commandStart = `(?m)(?:^|[;|&(!]|\b(?:if|then|do|else|elif|while|until|exec|command|env)\b)[ \t]*` +
		`(?:[A-Za-z_][A-Za-z0-9_]*=[^ \t\n]*[ \t]+)*(?:[^ \t\n;|&()"'$]*/)?`
	// foreignProgram matches, up to the operand, an interpreter of another
	// language that runs its operand as a program (`perl -e `).
	foreignProgram = `(?:(?:perl|ruby)(?:[ \t]+-[A-Za-z]+)*[ \t]+-[A-Za-z]*e|node[ \t]+(?:-e|-p|--eval)|` +
		`python[0-9.]*(?:[ \t]+-[A-Za-z]+)*[ \t]+-[A-Za-z]*c)[ \t]+`
)

// programVariable reports a `read -r -d ” NAME` whose variable the file uses
// only as the program of an interpreter of another language, so the
// here-document it reads is never a shell script (AFP-V0-785). Any other
// mention of the name could write the text to a file or give it to a shell.
func programVariable(text string, args []string) bool {
	if len(args) == 0 {
		return false
	}
	name := args[len(args)-1]
	if !shellName.MatchString(name) {
		return false
	}
	for _, arg := range args[:len(args)-1] {
		// A second name, or an option with a value of its own, is not modelled.
		if value := unquote(arg); value != "" && value != "-r" && value != "-d" && value != "-rd" {
			return false
		}
	}
	operand := foreignProgram + `"\$(?:` + name + `|\{` + name + `\})"`
	rest := regexp.MustCompile(commandStart+operand).ReplaceAllString(text, "")
	if rest == text {
		return false
	}
	// A comment may name the variable, or show the use, but a line that expands
	// it otherwise could belong to a here-document or a string.
	shown, expands := regexp.MustCompile(operand), regexp.MustCompile(`\$(?:\{[!#]?)?`+name+`\b`)
	rest = commentLine.ReplaceAllStringFunc(rest, func(line string) string {
		if expands.MatchString(shown.ReplaceAllString(line, "")) {
			return line
		}
		return ""
	})
	// What is left is the operand of read itself.
	return len(regexp.MustCompile(`\b`+name+`\b`).FindAllStringIndex(rest, -1)) == 1
}

// foreignScript reports text whose `#!` line names an interpreter that is
// certainly no shell.
func foreignScript(text string) bool {
	line, _, _ := strings.Cut(text, "\n")
	line, ok := strings.CutPrefix(line, "#!")
	if !ok || strings.ContainsAny(line, "$`") {
		return false
	}
	for _, field := range strings.Fields(line) {
		name := path.Base(field)
		if name == "env" || strings.HasPrefix(name, "-") || strings.Contains(name, "=") {
			continue
		}
		return !strings.HasSuffix(name, "sh") && !shells[name] && name != "busybox"
	}
	return false
}

// scriptNames is a set of file names: the ones that are fixed, and patterns
// with wildcard for each computed part. all stands for every name.
type scriptNames struct {
	fixed    map[string]bool
	bared    map[string]bool
	patterns []string
	all      bool
}

// add records the file name of each value word may take.
func (n *scriptNames) add(word string, in *scope) {
	if n.all {
		return
	}
	cut := false
	values := expand(unquote(word), in.values, 0, &cut)
	if cut {
		n.all = true
		return
	}
	for _, value := range values {
		if strings.HasPrefix(value, "/dev/") || strings.Trim(value, "0123456789-") == "" {
			// A device, or the descriptor of `>&2`, is no script.
			continue
		}
		n.name(path.Base(value))
		if at := strings.LastIndexByte(value, '='); at >= 0 {
			// `of=run.sh` and `--target=run.sh` name the text after `=`.
			n.name(path.Base(value[at+1:]))
		}
	}
}

// globPart matches a pathname pattern or brace expansion in a file name.
var globPart = regexp.MustCompile(`[*?]|\[[^]]*\]|\{[^}]*\}`)

func (n *scriptNames) name(base string) {
	base = globPart.ReplaceAllString(base, wildcard)
	switch {
	case !strings.Contains(base, wildcard):
		if n.fixed == nil {
			n.fixed = map[string]bool{}
		}
		n.fixed[base] = true
	case strings.Trim(base, wildcard) == "" || len(n.patterns) == maxNamePatterns:
		n.all = true
	case !slices.Contains(n.patterns, base):
		n.patterns = append(n.patterns, base)
	}
}

func (n *scriptNames) bare(word string) {
	if n.bared == nil {
		n.bared = map[string]bool{}
	}
	n.bared[word] = true
}

func (n *scriptNames) empty() bool { return !n.all && len(n.fixed)+len(n.patterns) == 0 }

// overlaps reports whether some written file may be a run script.
func (n *scriptNames) overlaps(scripts *scriptNames) bool {
	for name := range n.fixed {
		if scripts.bared[name] {
			return true
		}
	}
	if n.all || scripts.all {
		return !n.empty() && !scripts.empty()
	}
	for name := range n.fixed {
		if scripts.fixed[name] || slices.ContainsFunc(scripts.patterns, func(pattern string) bool { return matchesPattern(pattern, name) }) {
			return true
		}
	}
	for _, pattern := range n.patterns {
		for name := range scripts.fixed {
			if matchesPattern(pattern, name) {
				return true
			}
		}
		if slices.ContainsFunc(scripts.patterns, func(other string) bool { return patternsMeet(pattern, other) }) {
			return true
		}
	}
	return false
}

// patternsMeet reports whether two patterns may name one file: their fixed
// starts agree, and so do their fixed ends.
func patternsMeet(one, other string) bool {
	first, _, _ := strings.Cut(one, wildcard)
	second, _, _ := strings.Cut(other, wildcard)
	if !strings.HasPrefix(first, second) && !strings.HasPrefix(second, first) {
		return false
	}
	first = one[strings.LastIndex(one, wildcard)+1:]
	second = other[strings.LastIndex(other, wildcard)+1:]
	return strings.HasSuffix(first, second) || strings.HasSuffix(second, first)
}
