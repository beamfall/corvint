// SPDX-License-Identifier: Apache-2.0
package cfamily

import (
	"path"
	"regexp"
	"strings"
)

// The lexical reading of what a file may open beyond its includes
// (SATS-V0-771). It over-approximates: a name that merely looks like a file
// operation counts, and one is bounded only when the path it takes is a whole
// string literal with a file extension.
const readName = `\w*(?:open|file|path|stream|load|dir|access|glob|ftw|walk|archive|image|resource|bundle|asset|document|content|slurp|imread|named|url)\w*|\w*stat(?:64|at|x|vfs|fs)?|read\w+`

var (
	// readCall is a call, or a variable built by a type, whose name suggests
	// that it takes a path.
	readCall = regexp.MustCompile(`(?i)\b(` + readName + `)\b(?:\s*<[^;(){}]*>)?(?:\s+\w+)?\s*[({]`)
	readOnly = regexp.MustCompile(`(?i)^(?:` + readName + `)$`)
	// streamObject is a file stream or directory iterator, constructed with a
	// path or opened later.
	streamObject = regexp.MustCompile(`\b(?:w?[io]?fstream|basic_[io]?fstream|w?filebuf|basic_filebuf|(?:recursive_)?directory_iterator)\b(?:\s+\w+)?\s*[({]?`)
	// unboundedRead is text that reads through no call this file shows the path
	// of: a shell, a function pointer, an embedded or linked-in file.
	unboundedRead = regexp.MustCompile(`(?m)\b(?:_?w?popen|_?w?system)\s*\(` +
		`|\b(?:openat|fopen|fopen64|freopen|popen|system)\b\s*(?:[^\s(]|$)` +
		`|[=&,(?:{]\s*(?:open|open64)\s*[;,):}]|^[ \t]*#[ \t]*define\b[^\n]*\bopen(?:64)?[ \t]*$` +
		`|\b_binary_\w+`)
	// selectorRead is the Objective-C form of readCall.
	selectorRead = regexp.MustCompile(`(?i)\b\w*(?:open|file|path|stream|load|dir|glob|archive|resource|bundle|asset|document|content|named|url)\w*\s*:`)
	// embedDirective is C23 `#embed`, which reads a file of any kind.
	embedDirective = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*embed\b[ \t]*`)
	includeLine    = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:include_next|include|import|embed)\b[^\n]*`)
)

// notPaths are the spellings readCall matches that name no file operation.
var notPaths = []string{"direct", "profile", "payload", "stringstream"}

// foreignReads lists the literal paths a file opens or embeds, and reports
// whether it may also open a path the text does not show. code is the
// comment-free text and masked the same text with literal contents blanked.
func foreignReads(relative string, code, masked []byte) (literals []string, unbounded bool) {
	for _, match := range embedDirective.FindAllIndex(masked, -1) {
		rest := string(code[match[1]:])
		if line, _, found := strings.Cut(rest, "\n"); found {
			rest = line
		}
		target, ok := embedTarget(rest)
		if !ok {
			unbounded = true
			continue
		}
		literals = append(literals, target)
	}
	text := includeLine.ReplaceAllFunc(masked, func(line []byte) []byte {
		return []byte(strings.Repeat(" ", len(line)))
	})
	read := func(argument int) {
		literal, bounded := literalArgument(code, masked, argument)
		if !bounded {
			unbounded = true
		} else if literal != "" {
			literals = append(literals, literal)
		}
	}
	for _, match := range readCall.FindAllSubmatchIndex(text, -1) {
		name := strings.ToLower(string(text[match[2]:match[3]]))
		if strings.HasPrefix(name, "atomic_") || strings.HasPrefix(name, "_mm") {
			continue
		}
		for _, spelling := range notPaths {
			name = strings.ReplaceAll(name, spelling, "")
		}
		if readOnly.MatchString(name) {
			read(match[1])
		}
	}
	for _, match := range streamObject.FindAllIndex(text, -1) {
		read(match[1])
	}
	if unboundedRead.Match(text) || strings.Contains(string(code), "incbin") {
		unbounded = true
	}
	if objectiveC(relative, text) && selectorRead.Match(text) {
		unbounded = true
	}
	return literals, unbounded
}

// embedTarget is the file one #embed names, or false for a macro.
func embedTarget(rest string) (string, bool) {
	closing := map[byte]string{'"': `"`, '<': ">"}
	if rest == "" || closing[rest[0]] == "" {
		return "", false
	}
	target, _, found := strings.Cut(rest[1:], closing[rest[0]])
	return target, found && target != ""
}

// literalArgument reads the first argument at offset start of a call. It is
// bounded only when it is one plain string literal that names a file with an
// extension. Every other argument may be any path, and an empty list may use a
// path the object already holds. A literal with no extension is not bounded,
// because the callee may append one or list a directory.
func literalArgument(code, masked []byte, start int) (literal string, bounded bool) {
	skip := func(position int) int {
		for position < len(masked) && strings.IndexByte(" \t\r\n", masked[position]) >= 0 {
			position++
		}
		return position
	}
	open := skip(start)
	if open >= len(masked) || masked[open] != '"' {
		return "", false
	}
	end := open + 1
	for end < len(masked) && masked[end] != '"' && masked[end] != '\n' {
		end++
	}
	after := skip(end + 1)
	if end >= len(masked) || masked[end] != '"' || after >= len(masked) || strings.IndexByte(",)}", masked[after]) < 0 {
		return "", false
	}
	literal = string(code[open+1 : end])
	if strings.Contains(literal, `\`) {
		return "", false
	}
	// Only an absolute path into the device tree is certain to name no
	// repository file without an extension.
	if path.Ext(literal) == "" && !strings.HasPrefix(literal, "/dev/") {
		return "", false
	}
	return literal, true
}

// objectiveC reports text that may send Objective-C messages.
func objectiveC(relative string, text []byte) bool {
	if strings.HasSuffix(relative, ".m") || strings.HasSuffix(relative, ".mm") {
		return true
	}
	return isHeader(relative) && (strings.Contains(string(text), "[NS") || strings.Contains(string(text), `@"`))
}

// foreignTokens lists, sorted and unique, the files outside the plugin that one
// observation names: the unowned targets of its includes and its literal reads.
// A dirty path one names then reaches the unit (AFP-V0-021).
func (index pathIndex) foreignTokens(item observation) []string {
	named := map[string]bool{}
	unresolved := map[string]bool{}
	for _, target := range item.quoted {
		for _, candidate := range index.quoted(item.relative, target, unresolved) {
			if !index.units[candidate] {
				named[candidate] = true
			}
		}
	}
	for _, target := range item.angled {
		for _, candidate := range suffixMatches(index.foreignByBase, target) {
			named[candidate] = true
		}
	}
	for _, literal := range item.literals {
		named[literal] = true
	}
	return sortedKeys(named)
}
