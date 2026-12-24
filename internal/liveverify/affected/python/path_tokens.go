// SPDX-License-Identifier: Apache-2.0
package python

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// maxPathTokens bounds one unit's distinct path tokens. A unit over it keeps
// none and is marked PathTokensBounded (AFP-V0-021, AFP-V0-880); tests lower it.
var maxPathTokens = affected.MaxPathsPerUnit

// maxLiteralNesting bounds how deep f-strings nest inside f-strings before the
// module is read whole.
const maxLiteralNesting = 64

// pathLexicon is the AFP-V0-012 path-token lexicon the other plugins use.
var pathLexicon = regexp.MustCompile(`[A-Za-z0-9._~@+/-]+`)

// bracketedPath matches a run of the lexicon that also holds the characters a
// file router puts in names (`web/[id].tsx`, `(group)/$slug.tsx`), which the
// lexicon splits (AFP-V0-880).
var bracketedPath = regexp.MustCompile(`[A-Za-z0-9._~@+/()\[\]$-]+`)

// conversion matches a `%` format conversion (`%s`, `%(name)03d`), which
// stands for computed text.
var conversion = regexp.MustCompile(`%(?:\([^()]*\))?[-#0 +]*[0-9*]*(?:\.[0-9*]*)?[hlL]?[diouxXeEfFgGcrsab]`)

// componentConversion matches a conversion that ends a path component.
var componentConversion = regexp.MustCompile(conversion.String() + `/`)

// literalTokens adds to into the lexicon tokens of every string literal of a
// module, escapes decoded, that could name a file (AFP-V0-880). Adjacent
// literals, which Python joins into one, are read both apart and joined.
// Comments and code add nothing. A module whose literals do not tokenize is
// read whole, so a literal the scan cannot place still names its paths.
func literalTokens(text string, fileNames map[string]bool, into map[string]bool) {
	addText := func(content string) {
		for _, at := range pathLexicon.FindAllStringIndex(content, -1) {
			token := content[at[0]:at[1]]
			// `{base}..{head}` is a revision range, not a parent directory.
			isRange := token == ".." && strings.HasSuffix(content[:at[0]], "}") && strings.HasPrefix(content[at[1]:], "{")
			if pathShaped(token) || fileNames[token] || climbs(token) && !isRange {
				into[token] = true
			}
		}
		if !strings.ContainsAny(content, "[($") {
			return
		}
		for _, token := range bracketedPath.FindAllString(content, -1) {
			if strings.ContainsAny(token, "[($") && pathShaped(token) {
				into[token] = true
			}
		}
	}
	// A conversion's letter is no part of a name: `%s/a` gives `/a`, not `s/a`.
	// Before other text the `%` may be plain, so both readings are kept.
	add := func(content string) {
		content = componentConversion.ReplaceAllString(content, " /")
		addText(content)
		if conversion.MatchString(content) {
			addText(conversion.ReplaceAllString(content, " "))
		}
	}
	// joined holds the run of adjacent literals that ends at runEnd.
	var joined strings.Builder
	literals, runEnd := 0, 0
	flush := func() {
		if literals > 1 {
			add(joined.String())
		}
		joined.Reset()
		literals = 0
	}
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case '#':
			index = lineEnd(text, index)
		case '"', '\'':
			end, ok := literalEnd(text, index, 0)
			if !ok {
				add(text)
				add(decodeEscapes(text))
				return
			}
			prefix := literalPrefix(text, index)
			width := delimiterWidth(text, index)
			content := text[index+width : end-width]
			if !strings.ContainsAny(prefix, "rR") {
				content = decodeEscapes(content)
			}
			if literals != 0 && !onlySpace(text[runEnd:index-len(prefix)]) {
				flush()
			}
			add(content)
			joined.WriteString(content)
			literals++
			runEnd = end
			index = end - 1
		}
	}
	flush()
}

// lineEnd returns the index of the line feed that ends the line holding
// start, or the last index of the text.
func lineEnd(text string, start int) int {
	if end := strings.IndexByte(text[start:], '\n'); end >= 0 {
		return start + end
	}
	return len(text) - 1
}

// onlySpace reports text that separates no two literals: white space, line
// continuations and comments.
func onlySpace(text string) bool {
	for index := 0; index < len(text); index++ {
		switch text[index] {
		case ' ', '\t', '\r', '\n', '\f', '\\':
		case '#':
			index = lineEnd(text, index)
		default:
			return false
		}
	}
	return true
}

// literalPrefix returns the string prefix (`r`, `f`, `rb`, ...) that ends at
// the opening quote text[open], or "".
func literalPrefix(text string, open int) string {
	start := open
	for start > 0 && open-start < 2 && strings.IndexByte("rRbBuUfFtT", text[start-1]) >= 0 {
		start--
	}
	if start > 0 {
		if before := text[start-1]; before == '_' || before >= 0x80 || isAlphanumeric(before) {
			return ""
		}
	}
	return text[start:open]
}

func isAlphanumeric(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// delimiterWidth is 3 for a triple quote at text[open] and 1 for a single one.
func delimiterWidth(text string, open int) int {
	if strings.HasPrefix(text[open:], strings.Repeat(text[open:open+1], 3)) {
		return 3
	}
	return 1
}

// literalEnd returns the index after the string literal that opens at the
// quote text[open], and whether the literal closes. A replacement field of an
// f-string or t-string may hold literals of its own with the same quote
// (Python 3.12), so it is scanned as code.
func literalEnd(text string, open, nesting int) (int, bool) {
	if nesting > maxLiteralNesting {
		return 0, false
	}
	width := delimiterWidth(text, open)
	delimiter := text[open : open+width]
	formatted := strings.ContainsAny(literalPrefix(text, open), "fFtT")
	for index := open + width; index < len(text); {
		switch c := text[index]; {
		case c == '\\' && !(formatted && strings.HasPrefix(text[index+1:], "{")):
			index += 2
		case c == '\n' && width == 1:
			return 0, false
		case strings.HasPrefix(text[index:], delimiter):
			return index + width, true
		case formatted && c == '{' && strings.HasPrefix(text[index+1:], "{"):
			index += 2
		case formatted && c == '{':
			end, ok := replacementEnd(text, index+1, nesting+1)
			if !ok {
				return 0, false
			}
			index = end
		default:
			index++
		}
	}
	return 0, false
}

// replacementEnd returns the index after the `}` that closes the replacement
// field whose text starts at start, and whether one does. A comment inside a
// field is not modelled.
func replacementEnd(text string, start, nesting int) (int, bool) {
	if nesting > maxLiteralNesting {
		return 0, false
	}
	depth, format := 0, false
	for index := start; index < len(text); {
		switch c := text[index]; {
		case format && c == '{':
			end, ok := replacementEnd(text, index+1, nesting+1)
			if !ok {
				return 0, false
			}
			index = end
			continue
		case c == '}' && depth == 0:
			return index + 1, true
		case format:
		case c == '"' || c == '\'':
			end, ok := literalEnd(text, index, nesting+1)
			if !ok {
				return 0, false
			}
			index = end
			continue
		case c == '#':
			return 0, false
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ':' && depth == 0:
			format = true
		}
		index++
	}
	return 0, false
}

// simpleEscapes are the one-character escapes that stand for white space or a
// control character, none of which the path lexicon holds.
const simpleEscapes = "abfnrtv"

// decodeEscapes returns the text a non-raw literal's content stands for. An
// escape for a character the lexicon does not hold becomes a space, which ends
// a token there as the character does.
func decodeEscapes(text string) string {
	if !strings.Contains(text, `\`) {
		return text
	}
	var decoded strings.Builder
	for index := 0; index < len(text); index++ {
		if text[index] != '\\' || index+1 == len(text) {
			decoded.WriteByte(text[index])
			continue
		}
		index++
		c := text[index]
		digits, base := 0, 16
		switch {
		case c == '\n':
			continue
		case c == '\r' && strings.HasPrefix(text[index+1:], "\n"):
			index++
			continue
		case strings.IndexByte(simpleEscapes, c) >= 0:
			decoded.WriteByte(' ')
			continue
		case c == 'x':
			digits = 2
		case c == 'u':
			digits = 4
		case c == 'U':
			digits = 8
		case c >= '0' && c <= '7':
			base = 8
			for digits < 3 && index+digits < len(text) && text[index+digits] >= '0' && text[index+digits] <= '7' {
				digits++
			}
			index--
		default:
			// An escaped quote or backslash, or a backslash Python keeps:
			// neither is in the lexicon, so the next character decides.
			decoded.WriteByte(' ')
			if c != '\\' && c != '"' && c != '\'' {
				decoded.WriteByte(c)
			}
			continue
		}
		end := index + 1 + digits
		value, err := uint64(0), strconv.ErrRange
		if end <= len(text) {
			value, err = strconv.ParseUint(text[index+1:end], base, 32)
		}
		if err != nil {
			decoded.WriteByte(' ')
			continue
		}
		code := utf8.RuneError
		if value <= utf8.MaxRune {
			code = rune(value)
		}
		decoded.WriteRune(code)
		index = end - 1
	}
	return decoded.String()
}

// pathShaped keeps a token that carries a slash or a dot, is not a bare
// number, and has a letter or digit, as the shell and TypeScript plugins do.
func pathShaped(token string) bool {
	return strings.ContainsAny(token, "/.") && strings.Trim(token, "0123456789.") != "" &&
		strings.IndexFunc(token, func(c rune) bool { return c < 0x80 && isAlphanumeric(byte(c)) }) >= 0 //nolint:gosec // G115: c is below 0x80 here
}

// climbs reports a token made only of parent components (`..`, `../..`). It
// names no file, but it tells where the unit's other tokens may be joined
// (AFP-V0-882).
func climbs(token string) bool {
	parent := false
	for _, component := range strings.Split(token, "/") {
		switch component {
		case "", ".":
		case "..":
			parent = true
		default:
			return false
		}
	}
	return parent
}

// directoryTokens returns the tokens that name a directory of the listing and
// no file of it (AFP-V0-881). A token that names nothing listed is not one: its
// file may be deleted by the change, or lie in a directory the walk skips.
func directoryTokens(tokens map[string]bool, listed []string) map[string]bool {
	const file, directory = 1, 2
	// found maps the trailing components of each token to what they name.
	found := make(map[string]int, len(tokens))
	for token := range tokens {
		if name := trailingComponents(token); name != "" {
			found[name] = 0
		}
	}
	mark := func(name string, kind int) {
		for {
			if have, wanted := found[name]; wanted && have&kind == 0 {
				found[name] = have | kind
			}
			_, rest, more := strings.Cut(name, "/")
			if !more {
				return
			}
			name = rest
		}
	}
	seen := make(map[string]bool)
	for _, relative := range listed {
		mark(relative, file)
		for cut := strings.LastIndexByte(relative, '/'); cut > 0; cut = strings.LastIndexByte(relative[:cut], '/') {
			if seen[relative[:cut]] {
				break
			}
			seen[relative[:cut]] = true
			mark(relative[:cut], directory)
		}
	}
	directories := make(map[string]bool)
	for token := range tokens {
		if climbs(token) {
			continue
		}
		if name := trailingComponents(token); name == "" || strings.HasSuffix(token, "/") || found[name] == directory {
			directories[token] = true
		}
	}
	return directories
}

// trailingComponents returns the path components a token ends with, after its
// last `..` and without empty and `.` components.
func trailingComponents(token string) string {
	var kept []string
	for _, component := range strings.Split(token, "/") {
		switch component {
		case "", ".":
		case "..":
			kept = kept[:0]
		default:
			kept = append(kept, component)
		}
	}
	return strings.Join(kept, "/")
}

// setPathTokens gives each unit the path tokens of its files (AFP-V0-880),
// less those that name only a directory (AFP-V0-881).
func setPathTokens(units []affected.Unit, tokens []map[string]bool, listed []string) {
	all := make(map[string]bool)
	for _, unitTokens := range tokens {
		for token := range unitTokens {
			all[token] = true
		}
	}
	directories := directoryTokens(all, listed)
	for index, unitTokens := range tokens {
		for token := range unitTokens {
			if directories[token] {
				delete(unitTokens, token)
			}
		}
		switch {
		case len(unitTokens) > maxPathTokens:
			units[index].PathTokensBounded = true
		case len(unitTokens) != 0:
			units[index].PathTokens = sortedKeys(unitTokens)
		}
	}
}
