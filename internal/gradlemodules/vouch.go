// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// refusals collects every refusal a reader finds, so that one run names them
// all (GMS-V0-021). A project with any refusal is never used.
type refusals struct {
	file  int
	found []refusal
}

type refusal struct {
	file, at int
	text     string
}

// next starts the next file; the refusals of a file stay together.
func (r *refusals) next() { r.file++ }

// add records a refusal about the text at offset at of the current file, or
// about the whole file when at is 0.
func (r *refusals) add(at int, format string, arguments ...any) {
	text := fmt.Sprintf(format, arguments...)
	if !slices.ContainsFunc(r.found, func(f refusal) bool { return f.text == text }) {
		r.found = append(r.found, refusal{r.file, at, text})
	}
}

// err returns the refusals in file order as one error, or nil. One refusal is
// returned as it is; more are counted and numbered.
func (r *refusals) err() error {
	slices.SortStableFunc(r.found, func(a, b refusal) int {
		if a.file != b.file {
			return a.file - b.file
		}
		return a.at - b.at
	})
	switch len(r.found) {
	case 0:
		return nil
	case 1:
		return errors.New(r.found[0].text)
	}
	texts := make([]string, len(r.found))
	for i, f := range r.found {
		texts[i] = fmt.Sprintf("(%d) %s", i+1, f.text)
	}
	return fmt.Errorf("%d refusals: %s", len(texts), strings.Join(texts, "; "))
}

// addEntry ends a refusal with the entry that clears it and the key it goes
// under; it is empty when no entry does.
func addEntry(entry, key string) string {
	if entry == "" {
		return ""
	}
	return "; add " + jsonString(entry) + " to " + key
}

// canVouch is addEntry for the refusals that first name the list.
func canVouch(entry, list, key, what string) string {
	if entry == "" {
		return ""
	}
	return "; " + list + " can vouch for " + what + addEntry(entry, key)
}

// jsonString writes text the way the declaration file does.
func jsonString(text string) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(text) != nil {
		return fmt.Sprintf("%q", text)
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// validSettingsEntry and validReadsEntry report whether the declaration
// accepts an entry of gradle.computedSettings and gradle.computedReads. A
// refusal advises only an entry they accept (GMS-V0-020).
func validSettingsEntry(entry string) bool {
	return entry != "" && strings.TrimSpace(entry) == entry && !strings.Contains(entry, "\n")
}

func validReadsEntry(entry string) bool {
	return validSettingsEntry(entry) &&
		(!strings.ContainsAny(entry, "()") || textUse.MatchString(entry) || soleString(entry) || wholeUse(entry))
}

// soleString reports whether entry is one string literal and nothing else.
func soleString(entry string) bool {
	spans := scanLiterals(entry).spans
	return len(spans) == 1 && spans[0][0] == 0 && spans[0][1] == len(entry)
}

// directoriesCall adds to a source set's directories.
var directoriesCall = regexp.MustCompile(`\b(?:directories|srcDirs)\s*\??\.\s*[A-Za-z_]\w*\s*\(`)

// projectUse finds another module looked up in an entry's code. No entry
// vouches for one, since its directory is a module's.
var projectUse = regexp.MustCompile(`\bproject\s*\(|\bprojects\s*\.`)

// statementStart begins a statement that is no expression. An entry for one
// would name a declaration instead of the read inside it.
var statementStart = regexp.MustCompile(`^(?:val|var|fun|def|final|private|internal|public|protected|lateinit|const|return|throw|for|while|do|class|object|interface|import|package|typealias|@)`)

// oneExpression reports whether entry is a single expression, or a value given
// to a property that the reader takes for a path, such as srcDirs = f(p).
func oneExpression(entry string) bool {
	if word := statementStart.FindString(entry); word != "" && (len(word) == len(entry) || !wordByte(entry[len(word)]) || word == "@") {
		return false
	}
	code := blankStrings(entry)
	depth := 0
	for i := range len(code) {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ';':
			if depth == 0 {
				return false
			}
		case '=':
			if depth > 0 || i > 0 && strings.IndexByte("=!<>", code[i-1]) >= 0 || strings.HasPrefix(code[i:], "==") {
				continue
			}
			if assigned := assignSink().FindStringIndex(code); assigned == nil || assigned[1] != i+1 {
				return false
			}
		}
	}
	return true
}

// wholeUse reports whether entry is the whole text of a use the reader checks:
// one balanced expression that holds a path call, a file read, a lookup or a
// reference in its code. f(x) is none, so it names no use (GMS-V0-020).
func wholeUse(entry string) bool {
	if !oneExpression(entry) || !strings.Contains(entry, "(") || textUse.MatchString(entry) || nestedProject().MatchString(entry) || closerOf(entry+")") != len(entry) {
		return false
	}
	code := codeOnly(entry)
	return !projectUse.MatchString(code) && slices.ContainsFunc([]*regexp.Regexp{sinkCall(), readerSink(), assignSink(), lookupCall(), hiddenSink(), directoriesCall},
		func(use *regexp.Regexp) bool { return use.MatchString(code) })
}

// coverage finds the whole uses a declaration names in one build text. The
// text is compared with each run of whitespace outside a string written as one
// space, since an entry is one line.
type coverage struct {
	flat string
	// offsets maps an offset of the build text to one of flat.
	offsets []int
	// found keeps where each entry occurs: every read asks again.
	found map[string][][2]int
	// settings is set for the settings file, whose entries promise more.
	settings bool
	// moved is set when another build file may move this one's build
	// directory.
	moved bool
}

func newCoverage(text string) *coverage {
	literals := scanLiterals(text)
	c := &coverage{offsets: make([]int, len(text)+1), found: map[string][][2]int{}}
	flat := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		run := i
		for run < len(text) && strings.IndexByte(" \t\r\n", text[run]) >= 0 {
			run++
		}
		if run == i || literalAt(literals, i) >= 0 {
			run = max(run, i+1)
			for ; i < run; i++ {
				c.offsets[i] = len(flat)
				flat = append(flat, text[i])
			}
			continue
		}
		for ; i < run; i++ {
			c.offsets[i] = len(flat)
		}
		flat = append(flat, ' ')
	}
	c.offsets[len(text)] = len(flat)
	c.flat = string(flat)
	return c
}

// flatten returns text, a part of a build, as an entry writes it.
func flatten(text string) string {
	return newCoverage(text).text(0, len(text))
}

// text returns the build text from start to end as an entry writes it.
func (c *coverage) text(start, end int) string {
	return strings.TrimSpace(c.flat[c.offsets[start]:c.offsets[end]])
}

// spans returns where the whole uses in vouched occur, as offsets of flat.
// a.file(p) and profile(p) are not occurrences of file(p).
func (c *coverage) spans(vouched []string) [][2]int {
	var out [][2]int
	for _, entry := range vouched {
		found, ok := c.found[entry]
		if !ok {
			found = c.occurrences(entry)
			c.found[entry] = found
		}
		out = append(out, found...)
	}
	return out
}

func (c *coverage) occurrences(entry string) [][2]int {
	if !wholeUse(entry) || entry[0] == '.' || entry[0] == '?' {
		return nil
	}
	var out [][2]int
	entry = flatten(entry)
	for from := 0; ; {
		i := strings.Index(c.flat[from:], entry)
		if i < 0 {
			return out
		}
		start, end := from+i, from+i+len(entry)
		from = start + 1
		if start > 0 && (wordByte(c.flat[start-1]) || strings.IndexByte("$`.:", c.flat[start-1]) >= 0) {
			continue
		}
		// file(p).path is no occurrence in file(p).pathSeparator.
		if end < len(c.flat) && (wordByte(c.flat[end]) || c.flat[end] == '(' || c.flat[end] == '[') {
			continue
		}
		out = append(out, [2]int{start, end})
	}
}

// covers reports whether offset at of the build text is inside a whole use
// that vouched names. What follows the use is not covered.
func (c *coverage) covers(at int, vouched []string) bool {
	at = c.offsets[at]
	return slices.ContainsFunc(c.spans(vouched), func(s [2]int) bool { return s[0] <= at && at < s[1] })
}

// usesIn returns where a whole use that vouched names occurs inside value,
// which starts at offset start of the build, as offsets of value. A part of
// value that is not the build's own text there is left alone.
func (r resolver) usesIn(value string, start int) [][2]int {
	if start < 0 || start+len(value) > len(r.build) {
		return nil
	}
	var out [][2]int
	for _, s := range r.uses.spans(r.vouched) {
		from, _ := slices.BinarySearch(r.uses.offsets, s[0])
		to, _ := slices.BinarySearch(r.uses.offsets, s[1])
		if from < start || to > start+len(value) || value[from-start:to-start] != r.build[from:to] {
			continue
		}
		out = append(out, [2]int{from - start, to - start})
	}
	return out
}

// patterns keeps the patterns built from a build's own names. Every read of a
// script asks for the same few again.
var patterns sync.Map

func compiled(pattern string) *regexp.Regexp {
	if re, ok := patterns.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	re := regexp.MustCompile(pattern)
	patterns.Store(pattern, re)
	return re
}

func wordByte(b byte) bool {
	return b == '_' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || b >= 0x80
}

// names reports whether vouched holds value, whatever whitespace either has
// between its words.
func names(vouched []string, value string) bool {
	if slices.Contains(vouched, value) {
		return true
	}
	if !spaced.MatchString(value) && !slices.ContainsFunc(vouched, spaced.MatchString) {
		return false
	}
	value = flatten(value)
	return slices.ContainsFunc(vouched, func(entry string) bool { return flatten(entry) == value })
}

// spaced finds whitespace that is not one space.
var spaced = regexp.MustCompile(`[\t\r\n]| \s`)

// unnamedValue finds it and this, which name another value in every block,
// and a reference, which names every use of a function: an entry of one alone
// would vouch for reads the refusal is not about.
var unnamedValue = regexp.MustCompile(`\b(?:it|this)\b|::`)

// advise returns the first candidate the declaration accepts and that clears
// the refusal, or "" (GMS-V0-020). The argument of a call comes first, unless
// it is too broad; then the whole call.
func advise(argument string, whole []string, valid, clears func(string) bool) string {
	argument = flatten(argument)
	if !unnamedValue.MatchString(codeOnly(argument)) {
		whole = append([]string{argument}, whole...)
	}
	for _, entry := range whole {
		if valid(entry) && clears(entry) {
			return entry
		}
	}
	return ""
}

// wholeCall returns the text of the call whose name starts at at and whose
// parenthesis opens just before arguments, with what it is called on:
// base.dir.resolve(it). It returns none when either end is not found.
func (c *coverage) wholeCall(build string, at, arguments int, literals *literalScan) []string {
	start, end := calledOn(build, at, literals), closerOf(build[arguments:])
	if start < 0 || end < 0 {
		return nil
	}
	return []string{c.text(start, arguments+end+1)}
}

// calledOn returns where the expression starts that the name, or the member
// dot, at at belongs to: the b of b.c().d for the offset of d. It returns -1
// when it cannot tell.
func calledOn(build string, at int, literals *literalScan) int {
	const space = " \t\r\n"
	i := at
	operand := strings.HasPrefix(build[i:], ".") || strings.HasPrefix(build[i:], "?.") || strings.HasPrefix(build[i:], "::")
	for {
		before := strings.TrimRight(build[:i], space)
		if !operand {
			switch {
			case strings.HasSuffix(before, "..") || strings.HasSuffix(before, "?:"):
				return i
			case strings.HasSuffix(before, "?."), strings.HasSuffix(before, "::"):
				i = len(before) - 2
			case strings.HasSuffix(before, "."):
				i = len(before) - 1
			default:
				return i
			}
			operand = true
			continue
		}
		before = strings.TrimSuffix(before, "!!")
		if before == "" {
			return -1
		}
		switch last := before[len(before)-1]; {
		case last == ')' || last == ']' || last == '}':
			i = openerOf(before[:len(before)-1])
			if i < 0 {
				return -1
			}
			// name(...), name[...] and name(...) { ... } go on; a group is
			// the operand itself.
			named := strings.TrimRight(build[:i], " \t")
			operand = named != "" && (wordByte(named[len(named)-1]) || named[len(named)-1] == '`' || named[len(named)-1] == '>' ||
				last == '}' && named[len(named)-1] == ')')
		case last == '"' || last == '\'':
			l := literalAt(literals, len(before)-1)
			if l < 0 || literals.spans[l][1] != len(before) {
				return -1
			}
			i, operand = literals.spans[l][0], false
		case last == '`':
			if i = strings.LastIndexByte(before[:len(before)-1], '`'); i < 0 {
				return -1
			}
			operand = false
		case wordByte(last):
			for i = len(before); i > 0 && wordByte(build[i-1]); {
				i--
			}
			operand = false
		default:
			return -1
		}
	}
}

// callName ends the text before a call's parenthesis with its name.
var callName = regexp.MustCompile("[A-Za-z_`][\\w`]*\\s*$")

// referenceCall returns the text of the call a reference at at is passed to,
// p.let(::file), or of the call a name in backticks makes; none for others.
func (c *coverage) referenceCall(build string, at, end int, literals *literalScan) []string {
	if build[at] == '`' {
		if rest := strings.TrimLeft(build[end:], " \t"); strings.HasPrefix(rest, "(") {
			return c.wholeCall(build, at, len(build)-len(rest)+1, literals)
		}
		return nil
	}
	opener := enclosingOpener(literals, at)
	if opener < 0 || build[opener] != '(' {
		return nil
	}
	name := callName.FindStringIndex(nameTail(build[:opener]))
	if name == nil {
		return nil
	}
	shift := opener - len(nameTail(build[:opener]))
	return c.wholeCall(build, shift+name[0], opener+1, literals)
}
