// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// opaque marks, in a value expandMarked returns, a part that comes from text
// the file gives but that the model does not work out (`${F/old/new}`,
// `${!F}` for a pointer it cannot follow). Unlike wildcard, which may stand
// for an environment input outside the model, it may be a script or a file
// the file names, so it is reported (AFP-V0-784).
const opaque = "\x01"

// unknownParts are the marks of a value's unknown parts.
const unknownParts = wildcard + opaque

// arrayElements lists the words of an array value `(a "b c" [k]=d)`, each
// quote-removed and without its subscript. A comment is no word.
func arrayElements(value string) []string {
	text := value[1 : len(value)-1]
	var elements []string
	start, quote := -1, byte(0)
	end := func(at int) {
		if start >= 0 {
			word := text[start:at]
			element, _, _, certain := quoteRemoved(word[len(elementSubscript.FindString(word)):], false)
			if !certain {
				element += wildcard
			}
			elements = append(elements, element)
		}
		start = -1
	}
	for index := 0; index < len(text); index++ {
		c := text[index]
		switch {
		case c == '\\' && quote != '\'':
			if start < 0 {
				start = index
			}
			index++
		case c == '$' && quote != '\'' && index+1 < len(text) && (text[index+1] == '{' || text[index+1] == '('):
			if start < 0 {
				start = index
			}
			if closed := closing(text, index+1); closed >= 0 {
				index = closed
			}
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == ' ' || c == '\t' || c == '\n':
			end(index)
		case c == '#' && start < 0:
			for index+1 < len(text) && text[index+1] != '\n' {
				index++
			}
		default:
			if start < 0 {
				start = index
			}
			if c == '\'' || c == '"' {
				quote = c
			}
		}
	}
	end(len(text))
	return elements
}

// elementSubscript is the subscript of one array element with its `=`.
var elementSubscript = regexp.MustCompile(`^` + valueSubscript + `\+?=`)

// assigningDefault opens an expansion that assigns its default to the name.
var assigningDefault = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*):?=`)

// addAssignedDefaults adds the values that `${NAME:=word}` gives a name, which
// later commands read (`: "${F:=script/x.sh}"; bash "$F"`). A name nothing
// else of the file sets may have any value before.
func addAssignedDefaults(commands []command, values map[string][]string, add func(name, value string)) {
	for _, cmd := range commands {
		for _, word := range cmd.words {
			for _, match := range assigningDefault.FindAllStringSubmatchIndex(word, -1) {
				end := closing(word, match[0]+1)
				if end < 0 {
					continue
				}
				name := word[match[2]:match[3]]
				if len(values[name]) == 0 {
					add(name, wildcard)
				}
				add(name, unquote(word[match[1]:end]))
			}
		}
	}
}

// printers are the commands whose output is one of their operands.
var printers = map[string]bool{"echo": true, "printf": true, "realpath": true, "readlink": true}

// printedNames lists the values of a command substitution: an unknown one,
// and each file name its text holds that the command may print
// (`$(echo script/x.sh)`). A name the value bound would cut stays unknown.
func printedNames(inner string, values map[string][]string, depth int) []string {
	out := []string{wildcard}
	if depth >= maxValueDepth {
		return out
	}
	words := fieldsTop(inner)
	for index, word := range words {
		word = unquote(word)
		name := path.Base(word)
		if index == 0 || strings.HasPrefix(word, "-") || strings.ContainsAny(name, "*?[") ||
			!printers[words[0]] && (!hasAnySuffix(name, Suffixes) || strings.HasPrefix(name, ".")) {
			continue
		}
		cut := false
		names := expandMarked(word, values, depth+1, &cut)
		if cut {
			continue
		}
		for _, name := range names {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// ownElements matches every element of the array name, which an assignment to
// name keeps (`name=("${name[@]}" x)`) and so adds no value.
func ownElements(name, element string) bool {
	return element == "${"+name+"[@]}" || element == "${"+name+"[*]}"
}

// indirect lists the values of `${!pointer}`: those of each name the file
// gives the pointer. A pointer the file does not fix may name any variable of
// the file.
func indirect(pointer string, values map[string][]string, depth int, cut *bool) []string {
	if depth >= maxValueDepth {
		return truncated(cut)
	}
	var out []string
	for _, name := range named(pointer, values, depth, cut) {
		if name == "" || identifierEnd(name) != len(name) {
			return []string{opaque}
		}
		out = append(out, named(name, values, depth+1, cut)...)
	}
	return bounded(out, cut)
}

// identifierEnd returns the length of the plain name text starts with.
func identifierEnd(text string) int {
	end := 0
	for identifierByte(text, end) && (end > 0 || text[end] < '0' || text[end] > '9') {
		end++
	}
	return end
}

// bounded keeps at most maxValueCount values and records a cut.
func bounded(out []string, cut *bool) []string {
	if len(out) > maxValueCount {
		out, *cut = out[:maxValueCount], true
	}
	return out
}

// transformed applies the operator text that follows a parameter to each of
// its values. The removals `#`, `##`, `%` and `%%` are worked out; every
// other operator, and a removal whose result the file does not fix, leaves an
// opaque part. A value that is unknown as a whole stays so.
func transformed(base []string, operator string, values map[string][]string, depth int, cut *bool) []string {
	var out []string
	add := func(value string) {
		if !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	for _, value := range base {
		if strings.Trim(value, unknownParts) == "" {
			add(value)
			continue
		}
		results, ok := removed(value, operator, values, depth, cut)
		if !ok {
			results = []string{opaque}
		}
		for _, result := range results {
			add(result)
		}
	}
	return bounded(out, cut)
}

// removedAsWritten works out `${name#$root/}` and `${name%$tail}` when every
// value of name is written with that same text at its start or end
// (`name=$root/x`), which needs no value for root. A variable of the text
// has at most one value in the file, so both uses mean the same.
func removedAsWritten(name, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	pattern := unquote(operator[1:])
	if operator[0] != '#' && operator[0] != '%' || strings.ContainsAny(pattern, "#%*?[(\\`") || !strings.Contains(pattern, "$") {
		return nil, false
	}
	for _, variable := range referencedNames(pattern) {
		if len(values[variable]) > 1 {
			return nil, false
		}
	}
	if unnamedParameter.MatchString(pattern) || len(values[name]) == 0 || depth >= maxValueDepth {
		return nil, false
	}
	var out []string
	for _, value := range values[name] {
		kept, ok := strings.CutPrefix(value, pattern)
		if operator[0] == '%' {
			kept, ok = strings.CutSuffix(value, pattern)
		}
		if !ok {
			return nil, false
		}
		out = append(out, expandMarked(kept, values, depth+1, cut)...)
	}
	return bounded(out, cut), true
}

// unnamedParameter matches a reference that is no plain variable, whose value
// changes while a script runs.
var unnamedParameter = regexp.MustCompile(`\$\{?[^A-Za-z_{]`)

// removed works out `${name#pattern}` and its three companions for one value.
// Quote removal has already lost whether a `*` was quoted, so a pattern with
// one gives both results. ok is false for another operator, for a pattern
// with other glob syntax or an unfixed part, and for a result an unknown part
// of the value decides.
func removed(value, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	if operator[0] != '#' && operator[0] != '%' || depth >= maxValueDepth {
		return nil, false
	}
	pattern, longest := operator[1:], false
	if strings.HasPrefix(pattern, operator[:1]) {
		if strings.Contains(value, operator[:1]) {
			// `${F##x}` may be `${F#\#x}` with its quote removed.
			return nil, false
		}
		pattern, longest = pattern[1:], true
	}
	var out []string
	for _, pattern := range expandMarked(unquote(pattern), values, depth+1, cut) {
		if strings.ContainsAny(pattern, "?[(\\\"'"+unknownParts) || strings.Count(pattern, "*") > 1 {
			return nil, false
		}
		literal, ok := removeOne(value, pattern, "", false, longest, operator[0] == '#')
		if !ok {
			return nil, false
		}
		out = append(out, literal)
		if before, after, star := strings.Cut(pattern, "*"); star {
			glob, ok := removeOne(value, before, after, true, longest, operator[0] == '#')
			if !ok {
				return nil, false
			}
			out = append(out, glob)
		}
	}
	return out, true
}

// removeOne removes one match of before, or of before*after when star, from
// the end of value, or from its start when prefix. It reports false when an
// unknown part of value may change the result.
func removeOne(value, before, after string, star, longest, prefix bool) (string, bool) {
	if prefix {
		// A prefix match is a suffix match of the text read backwards.
		if star {
			before, after = after, before
		}
		result, ok := removeOne(reversed(value), reversed(before), reversed(after), star, longest, false)
		return reversed(result), ok
	}
	if !star {
		before, after = "", before
	}
	tail := value[strings.LastIndexAny(value, unknownParts)+1:]
	if !strings.HasSuffix(value, after) {
		// The unknown part may hold the rest of a longer match.
		return value, len(tail) == len(value) || !strings.HasSuffix(after, tail)
	}
	kept := value[:len(value)-len(after)]
	if !star {
		return kept, true
	}
	first, last := strings.Index(kept, before), strings.LastIndex(kept, before)
	if longest {
		unknown := strings.IndexAny(kept, unknownParts)
		if first < 0 {
			return value, unknown < 0
		}
		return kept[:first], unknown < 0 || unknown > first
	}
	if last < 0 {
		return value, len(tail) == len(value)
	}
	return kept[:last], last >= len(value)-len(tail)
}

func reversed(text string) string {
	bytes := []byte(text)
	slices.Reverse(bytes)
	return string(bytes)
}

// changedValue matches an expansion that changes its parameter's value: an
// operator after the parameter other than a default, an alternative or an
// error message.
var changedValue = regexp.MustCompile(`\$\{!?[A-Za-z_][A-Za-z0-9_]*` + valueSubscript + `?(?:[#%/^,@]|:[^-=+?])`)

// changedTokens adds the path tokens of the values word takes when it changes
// a variable's text (`${F%.old}`), which no literal of the file spells
// (AFP-V0-783). It reports whether such a value stays unknown and may be a
// file name: the word puts it at the end of a path, or the file gives the
// variable a path.
func changedTokens(word string, values map[string][]string, add func(token string)) bool {
	text := unquote(word)
	changed := changedValue.FindAllString(text, -1)
	if changed == nil {
		return false
	}
	var cut bool
	for _, value := range expandMarked(text, values, 0, &cut) {
		value = strings.ReplaceAll(value, wildcard, " ")
		addPathTokens(strings.ReplaceAll(value, opaque, " "), add)
		for _, token := range pathToken.FindAllString(strings.ReplaceAll(value, opaque, "@"), -1) {
			if !strings.Contains(value, opaque) || !strings.Contains(path.Base(token), "@") {
				continue
			}
			if pathShaped(token) {
				return true
			}
			cut = true
		}
	}
	return cut && namesPath(strings.Join(changed, " "), values)
}

// namesPath reports whether text refers, itself or through a variable, to a
// variable the file gives a path. An indirect reference may be to any.
func namesPath(text string, values map[string][]string) bool {
	seen := map[string]bool{}
	for texts := []string{text}; len(texts) != 0; texts = texts[1:] {
		names := referencedNames(texts[0])
		if strings.Contains(texts[0], "${!") {
			names = sortedKeys(values)
		}
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			for _, value := range values[name] {
				found := false
				addPathTokens(value, func(string) { found = true })
				if found {
					return true
				}
				texts = append(texts, value)
			}
		}
	}
	return false
}
