// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"maps"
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

// changedPath is opaque for the text of a path the file gives, changed in a
// way the model does not work out. A file operand that takes one may name any
// file (AFP-V0-783).
const changedPath = "\x02"

// unknownParts are the marks of a value's unknown parts.
const unknownParts = wildcard + opaque + changedPath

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
	for _, directory := range changedDirectory(inner, values, depth) {
		if !slices.Contains(out, directory) {
			out = append(out, directory)
		}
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

// bounded keeps at most maxValueCount values, puts an opaque one first for
// those it drops, and records the cut.
func bounded(out []string, cut *bool) []string {
	if len(out) > maxValueCount+1 || len(out) > maxValueCount && out[0] != opaque {
		out, *cut = append([]string{opaque}, out[:maxValueCount]...), true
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
		results, ok := worked(value, operator, values, depth, cut)
		if !ok {
			results = []string{opaque}
			if holdsPath(value) {
				results = []string{changedPath}
			}
		}
		for _, result := range results {
			add(result)
		}
	}
	return bounded(out, cut)
}

// worked applies an operator the model can work out to one value.
func worked(value, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	if results, ok := removed(value, operator, values, depth, cut); ok {
		return results, true
	}
	if results, ok := homeReplaced(value, operator); ok {
		return results, true
	}
	return replaced(value, operator, values, depth, cut)
}

// replaced works out `${name/text/new}`, `//`, `/#` and `/%` for a text with
// no glob syntax. ok is false when an unknown part of the value may take part
// in a match, and for a new text with `&`, which some shells replace by the
// match.
func replaced(value, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	if operator[0] != '/' || len(operator) == 1 || depth >= maxValueDepth || strings.ContainsAny(operator, "'`") {
		return nil, false
	}
	kind, rest := byte(0), operator[1:]
	if strings.IndexByte("/#%", rest[0]) >= 0 {
		kind, rest = rest[0], rest[1:]
	}
	at := 0
	for at < len(rest) && rest[at] != '/' {
		if rest[at] == '\\' {
			at++
		}
		at++
	}
	if at > len(rest) {
		return nil, false
	}
	old, given := rest[:at], strings.TrimPrefix(rest[at:], "/")
	if strings.ContainsAny(old, "*?[($") || strings.Contains(given, "&") {
		return nil, false
	}
	if old = strings.NewReplacer(`\`, "", `"`, "").Replace(old); old == "" {
		return nil, false
	}
	parts := strings.Split(unmarked.Replace(value), wildcard)
	for index, known := range parts {
		for size := 1; size < len(old); size++ {
			if index > 0 && strings.HasPrefix(known, old[len(old)-size:]) || index+1 < len(parts) && strings.HasSuffix(known, old[:size]) {
				return nil, false
			}
		}
	}
	var out []string
	for _, given := range expandMarked(unquote(given), values, depth+1, cut) {
		switch kind {
		case '/':
			out = append(out, strings.ReplaceAll(value, old, given))
		case '#':
			if kept, ok := strings.CutPrefix(value, old); ok {
				out = append(out, given+kept)
			} else {
				out = append(out, value)
			}
		case '%':
			if kept, ok := strings.CutSuffix(value, old); ok {
				out = append(out, kept+given)
			} else {
				out = append(out, value)
			}
		default:
			out = append(out, strings.Replace(value, old, given, 1))
		}
	}
	return out, true
}

// blankParts blanks the unknown parts of a value.
var blankParts = strings.NewReplacer(wildcard, " ", opaque, " ", changedPath, " ")

// holdsPath reports whether the known text of a value holds a path that may be
// one of the repository. A device or a file in the system's temporary
// directory is none.
func holdsPath(value string) bool {
	found := false
	addPathTokens(blankParts.Replace(value), func(token string) {
		found = found || !strings.HasPrefix(token, "/dev/") && !strings.HasPrefix(token, "/tmp/") && token != "/tmp"
	})
	return found
}

// settled lists the values of a name that the file assigns again only as
// itself with text removed (`dir=${dir%/}`): each value it is given, with the
// removals applied until they give no new one. ok is false for any other
// assignment that reads the name, for a value a bound cuts or that is not
// worked out, and for removals that do not settle (AFP-V0-784).
func settled(name string, values map[string][]string) (out []string, ok bool) {
	var operators, seeds []string
	for _, value := range values[name] {
		at, end := selfReference(name, value)
		if at < 0 {
			seeds = append(seeds, value)
			continue
		}
		if match := defaultsToOther.FindStringSubmatch(value); match != nil && match[2] == name && match[1] != name {
			// `root=${ROOT:-$root}` gives root the value of ROOT or its own.
			seeds = append(seeds, "$"+match[1])
			operators = append(operators, "")
			continue
		}
		operator, own := strings.CutPrefix(value, "${"+name)
		if !own || end != len(value) || operator == "" || strings.IndexByte("#%/", operator[0]) < 0 || slices.Contains(referencedNames(operator), name) {
			return nil, false
		}
		operators = append(operators, strings.TrimSuffix(operator, "}"))
	}
	if len(operators) == 0 {
		return nil, false
	}
	cut := false
	for _, seed := range seeds {
		for _, given := range expandMarked(seed, values, 1, &cut) {
			if !slices.Contains(out, given) {
				out = append(out, given)
			}
		}
	}
	if len(out) == 0 {
		out = []string{wildcard}
	}
	for index := 0; index < len(out); index++ {
		if cut || len(out) > maxValueCount || strings.ContainsAny(out[index], opaque+changedPath) {
			return nil, false
		}
		for _, operator := range operators {
			if operator == "" || out[index] == "" {
				continue
			}
			results, ok := worked(out[index], operator, values, 0, &cut)
			if !ok {
				return nil, false
			}
			for _, result := range results {
				if !slices.Contains(out, result) {
					out = append(out, result)
				}
			}
		}
	}
	return out, !cut
}

// defaultsToOther matches `${NAME:-$own}`.
var defaultsToOther = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):?[-=]\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?\}$`)

// settledValues returns values with those of each settled name.
func settledValues(values map[string][]string) map[string][]string {
	out := maps.Clone(values)
	for name := range values {
		if list, ok := settled(name, values); ok {
			out[name] = list
		}
	}
	return out
}

// copiedNames gives each name of a cycle of plain copies
// (`for w in "${all[@]}"; do all+=("$w"); done`) the values all of them are
// given otherwise, which is what any of them may hold. The copies that close
// the cycle add nothing (AFP-V0-784).
func copiedNames(values map[string][]string) {
	copies := map[string][]string{}
	for name, list := range values {
		for _, value := range list {
			if other := copiedName(value); len(values[other]) != 0 {
				copies[name] = append(copies[name], other)
			}
		}
	}
	joined := map[string][]string{}
	for _, cycle := range copyCycles(copies) {
		if name := cycle[0]; len(cycle) == 1 && !slices.ContainsFunc(copies[name], func(other string) bool { return other != name }) {
			// A name that only copies itself is unrolled.
			continue
		}
		inside, seen, list := map[string]bool{}, map[string]bool{}, []string(nil)
		for _, name := range cycle {
			inside[name] = true
		}
		for _, name := range cycle {
			for _, value := range values[name] {
				if !inside[copiedName(value)] && !seen[value] {
					seen[value] = true
					list = append(list, value)
				}
			}
		}
		if len(list) == 0 {
			list = []string{wildcard}
		}
		for _, name := range cycle {
			joined[name] = list
		}
	}
	maps.Copy(values, joined)
}

// copyCycles lists the names of each cycle of copies, sorted: the strongly
// connected parts of the relation, found in one pass (Tarjan).
func copyCycles(copies map[string][]string) [][]string {
	var cycles [][]string
	var open []string
	order, low, closed := map[string]int{}, map[string]int{}, map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		order[name] = len(order) + 1
		low[name] = order[name]
		open = append(open, name)
		for _, other := range copies[name] {
			if order[other] == 0 {
				visit(other)
			}
			if !closed[other] {
				low[name] = min(low[name], low[other])
			}
		}
		if low[name] != order[name] {
			return
		}
		at := len(open) - 1
		for open[at] != name {
			at--
		}
		cycle := slices.Sorted(slices.Values(open[at:]))
		open = open[:at]
		for _, member := range cycle {
			closed[member] = true
		}
		if len(cycle) > 1 || slices.Contains(copies[name], name) {
			cycles = append(cycles, cycle)
		}
	}
	for _, name := range sortedKeys(copies) {
		if order[name] == 0 {
			visit(name)
		}
	}
	return cycles
}

// plainCopy matches a value that is another variable, or every member of one.
// A list that may be empty is often written `${all[@]+"${all[@]}"}`.
var plainCopy = regexp.MustCompile(`^\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)(?:\[[@*]\](?::?\+\$\{([A-Za-z_][A-Za-z0-9_]*)\[[@*]\]\})?)?\})$`)

// copiedName returns the variable a value is a plain copy of, or "".
func copiedName(value string) string {
	match := plainCopy.FindStringSubmatch(value)
	if match == nil || match[3] != "" && match[3] != match[2] {
		return ""
	}
	return match[1] + match[2]
}

// removedAsWritten works out `${name#$root/}` and `${name%$tail}` when every
// value of name is written with that same text at its start or end
// (`name=$root/x`), which needs no value for root. A variable of the text
// has at most one value in the file, so both uses mean the same.
func removedAsWritten(name, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	pattern := unquote(controlText.Replace(operator[1:]))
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
// with other glob syntax or an unfixed part. Where an unknown part of the
// value decides the result, every result it may give is listed.
func removed(value, operator string, values map[string][]string, depth int, cut *bool) ([]string, bool) {
	if operator[0] != '#' && operator[0] != '%' || depth >= maxValueDepth {
		return nil, false
	}
	pattern, longest := controlText.Replace(operator[1:]), false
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
		if strings.ContainsAny(value, unknownParts) {
			out = append(out, remainders(value, pattern, operator[0] == '#')...)
			continue
		}
		out = append(out, removeOne(value, pattern, "", false, longest, operator[0] == '#'))
		if before, after, star := strings.Cut(pattern, "*"); star {
			out = append(out, removeOne(value, before, after, true, longest, operator[0] == '#'))
		}
	}
	return out, true
}

// homeReplaced works out `${name/#\~/$HOME}`, which changes only a value that
// starts with `~`. The home directory is outside the repository.
func homeReplaced(value, operator string) ([]string, bool) {
	home, ok := strings.CutPrefix(strings.ReplaceAll(operator, `\`, ""), "/#~")
	if home, _ = strings.CutPrefix(home, "/"); !ok || home != "$HOME" && home != "${HOME}" {
		return nil, false
	}
	if rest, own := strings.CutPrefix(value, "~"); own {
		return []string{wildcard + rest}, true
	}
	if strings.IndexByte(unknownParts, value[0]) >= 0 {
		return []string{value, wildcard + value[1:]}, true
	}
	return []string{value}, true
}

// controlText writes the ANSI-C forms of blanks a pattern may hold as the
// characters they are.
var controlText = strings.NewReplacer(`$'\t'`, "\t", `$'\n'`, "\n", `$'\r'`, "\r")

// removeOne removes one match of before, or of before*after when star, from
// the end of the literal value, or from its start when prefix.
func removeOne(value, before, after string, star, longest, prefix bool) string {
	if prefix {
		// A prefix match is a suffix match of the text read backwards.
		if star {
			before, after = after, before
		}
		return reversed(removeOne(reversed(value), reversed(before), reversed(after), star, longest, false))
	}
	if !star {
		return strings.TrimSuffix(value, before)
	}
	kept, ok := strings.CutSuffix(value, after)
	if !ok {
		return value
	}
	at := strings.LastIndex(kept, before)
	if longest {
		at = strings.Index(kept, before)
	}
	if at < 0 {
		return value
	}
	return kept[:at]
}

// remainders lists what may remain of value, which has unknown parts, when a
// match of pattern is removed from its end, or from its start when prefix:
// all of it, what lies before any text the start of pattern may match, and
// what lies before an unknown part, with and without the start of that part.
func remainders(value, pattern string, prefix bool) []string {
	if prefix {
		out := remainders(reversed(value), reversed(pattern), false)
		for index := range out {
			out[index] = reversed(out[index])
		}
		return out
	}
	pattern, _, _ = strings.Cut(pattern, "*")
	out := []string{value}
	for at := range len(value) {
		if strings.IndexByte(unknownParts, value[at]) >= 0 {
			out = append(out, value[:at+1], value[:at])
			continue
		}
		rest := value[at:]
		if unknown := strings.IndexAny(rest, unknownParts); unknown >= 0 && unknown < len(pattern) {
			if strings.HasPrefix(pattern, rest[:unknown]) {
				out = append(out, value[:at])
			}
		} else if strings.HasPrefix(rest, pattern) {
			out = append(out, value[:at])
		}
	}
	return out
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

// changedWord is what changedReads found in one word of a file.
type changedWord struct {
	tokens  []string
	unknown bool
	// opaque marks a value not worked out that the file gives no path.
	opaque bool
}

func (w *changedWord) add(token string) {
	if !slices.Contains(w.tokens, token) {
		w.tokens = append(w.tokens, token)
	}
}

// changedReads finds, for the words of one file, the names that changed values
// give (AFP-V0-783). changing holds the names whose value a changing
// expansion may give (changingNames), and alone what each changing expansion
// gives by itself.
type changedReads struct {
	values   map[string][]string
	changing map[string]bool
	alone    map[string]changedWord
	// keys tells that the file gives an array a key a changing expansion
	// takes part in.
	keys bool
	// budget is the number of texts reached may still visit in the file.
	budget *int
}

// maxReachedTexts bounds the texts all words of a file reach through its
// variables, which a chain of n variables makes n*n/2. A word that would
// pass it stays unknown (AFP-V0-783).
const maxReachedTexts = 1 << 16

// reached is reachedTexts within the file's budget. ok is false when the
// budget ended the walk.
func (c changedReads) reached(text string, visit func(text string) bool) (ok bool) {
	reachedTexts(text, c.values, func(text string) bool {
		*c.budget--
		return *c.budget >= 0 && visit(text)
	})
	return *c.budget >= 0
}

// memberKey matches the assignment of an array member with its key.
var memberKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\[([^\]]*)\]\+?=`)

// changes reports whether a changing expansion takes part in text's value.
func (c changedReads) changes(text string) bool {
	return changedValue.MatchString(text) || (c.keys || len(c.changing) != 0) && strings.Contains(text, "${!") ||
		slices.ContainsFunc(referencedNames(text), func(name string) bool { return c.changing[name] })
}

// tokens lists the path tokens of the values word takes when it, or a
// variable it reads, changes a variable's text (`${F%.old}`), which no literal
// of the file spells (AFP-V0-783). It reports whether such a value stays
// unknown and may be a file name: the word puts it at the end of a path, or
// the file gives the variable a path.
func (c changedReads) tokens(word string) (out changedWord) {
	text := unquote(word)
	if !c.changes(text) {
		return out
	}
	cut := false
	results := expandMarked(text, c.values, 0, &cut)
	// A path whose last part is known is read below any directory.
	for _, value := range results {
		addPathTokens(blankParts.Replace(value), out.add)
		if cut || !strings.ContainsAny(value, opaque+changedPath) {
			continue
		}
		for _, token := range pathToken.FindAllString(strings.NewReplacer(wildcard, " ", opaque, "@", changedPath, "@@").Replace(value), -1) {
			base := path.Base(token)
			out.unknown = out.unknown || strings.Contains(base, "@@") || strings.Contains(base, "@") && pathShaped(token)
		}
	}
	if !cut {
		return out
	}
	// A bound cut the values of the word, so each changing expansion it reads
	// is read alone.
	expansions, ok := c.changingExpansions(text)
	out.unknown = out.unknown || !ok
	for _, expansion := range expansions {
		alone, ok := c.alone[expansion]
		if !ok {
			alone = c.expansion(expansion)
			c.alone[expansion] = alone
		}
		for _, token := range alone.tokens {
			out.add(token)
		}
		out.unknown = out.unknown || alone.unknown || alone.opaque && c.namesPath(text)
	}
	return out
}

// expansion reads one changing expansion alone.
func (c changedReads) expansion(text string) (out changedWord) {
	if marker, ok := keepsNames(text); ok {
		if marker != "" {
			out.unknown = !c.reached(text, func(value string) bool {
				if strings.Contains(value, marker) && value != text {
					addPathTokens(strings.ReplaceAll(value, marker, " "), out.add)
				}
				return true
			})
		}
		return out
	}
	if inner := text[2 : len(text)-1]; inner[0] == '!' && !changedValue.MatchString(text) {
		// The keys of an array, or the value of the variable a pointer names,
		// whose changing expansions are read by themselves.
		out.unknown = c.keys && strings.Contains(inner, "[")
		return out
	} else if parameter := leadingParameter.FindString(inner); inner[len(parameter):] == "##*/" {
		// A base name is the end of a value.
		out.unknown = !c.reached(text, func(value string) bool {
			if value != text {
				addPathTokens(value, func(token string) { out.add(path.Base(token)) })
			}
			return true
		})
		return out
	}
	cut := false
	for _, value := range expandMarked(text, c.values, 0, &cut) {
		addPathTokens(blankParts.Replace(value), out.add)
		out.unknown = out.unknown || strings.Contains(value, changedPath)
		out.opaque = out.opaque || strings.Contains(value, opaque)
	}
	out.unknown = out.unknown || cut && c.namesPath(text)
	return out
}

// keepsNames reports a changing expansion that gives no file name its value
// does not spell: a slice of an array, a removal that ends where a name ends
// (`${line%% *}`, `${arg#*=}`, `${dir%/}`), a replaced quote or blank, and the
// home directory. marker is the `@NAME@` text an expansion replaces.
func keepsNames(expansion string) (marker string, ok bool) {
	inner := expansion[2 : len(expansion)-1]
	parameter := leadingParameter.FindString(inner)
	operator := strings.NewReplacer(`\`, "", `"`, "", "'", "").Replace(controlText.Replace(inner[len(parameter):]))
	separates := func(c byte) bool { return !pathToken.MatchString(string(c)) && strings.IndexByte("*?[]$(){}", c) < 0 }
	if strings.HasPrefix(parameter, "!") || operator == "" {
		return "", false
	}
	pattern := strings.TrimLeft(operator, operator[:1])
	switch {
	case operator[0] == ':':
		return "", strings.HasSuffix(parameter, "[@]") || strings.HasSuffix(parameter, "[*]")
	case operator[0] == '%':
		return "", pattern != "" && (pattern[0] == '/' || separates(pattern[0]))
	case operator[0] == '#':
		return "", pattern == "-" || pattern == "--" || pattern != "" && separates(pattern[len(pattern)-1])
	case operator == "/#~/$HOME":
		return "", true
	case operator[0] == '/':
		if match := replacedMarker.FindStringSubmatch(operator); match != nil {
			return match[1], true
		}
		changed := inner[len(parameter):]
		return "", blankReplacement.MatchString(controlText.Replace(changed))
	}
	return "", false
}

// replacedMarker matches the replacement of an `@NAME@` text.
var replacedMarker = regexp.MustCompile(`^//?(@[A-Za-z0-9_]+@)/`)

// blankReplacement matches the replacement of one quote or blank by nothing
// or a blank.
var blankReplacement = regexp.MustCompile(`^//?(?:\\?["']|[\t\n\r ])/?[ ]?$`)

// joinedLists returns values with a word list that a value extends
// (`list="$list $name"`) held as its parts, which name what the list names.
// A value that only puts a directory before the name (`p=$top/$p`) goes: it
// names the same file, which is read below any directory. Any other reference
// of a name to itself stays.
func joinedLists(values map[string][]string) map[string][]string {
	out := make(map[string][]string, len(values))
	for name, list := range values {
		kept := make([]string, 0, len(list))
		for _, value := range list {
			for _, own := range []string{"$" + name, "${" + name + "}"} {
				value = strings.TrimPrefix(value, own+" ")
				value = strings.TrimSuffix(value, " "+own)
			}
			if at, end := selfReference(name, value); at > 0 && value[at-1] == '/' && end == len(value) &&
				!strings.HasPrefix(value[at:], "${"+name+"[") && len(value)-at <= len(name)+3 && topLevel(value[:at]) {
				continue
			}
			kept = append(kept, value)
		}
		out[name] = kept
	}
	return out
}

// changingNames lists the names one of whose values changes a variable's text,
// itself or through another variable.
func changingNames(values map[string][]string) map[string]bool {
	changing, readers := map[string]bool{}, map[string][]string{}
	var found []string
	mark := func(name string) {
		if !changing[name] {
			changing[name] = true
			found = append(found, name)
		}
	}
	for name, list := range values {
		for _, value := range list {
			if changedValue.MatchString(value) || strings.Contains(value, "${!") {
				mark(name)
			}
			for _, read := range referencedNames(value) {
				readers[read] = append(readers[read], name)
			}
		}
	}
	for ; len(found) != 0; found = found[1:] {
		for _, name := range readers[found[0]] {
			mark(name)
		}
	}
	return changing
}

// changingExpansions lists the changing expansions in text and in the value of
// each variable it reads, and the indirect ones. ok is false when the budget
// ended the list.
func (c changedReads) changingExpansions(text string) (found []string, ok bool) {
	ok = c.reached(text, func(text string) bool {
		for at := range len(text) {
			if !strings.HasPrefix(text[at:], "${") {
				continue
			}
			match := changedValue.FindStringIndex(text[at:])
			if changes := match != nil && match[0] == 0; !changes && !strings.HasPrefix(text[at:], "${!") {
				continue
			}
			if end := closing(text, at+1); end > at+2 && !slices.Contains(found, text[at:end+1]) {
				found = append(found, text[at:end+1])
			}
		}
		return true
	})
	return found, ok
}

// reachedTexts calls visit with text and the value of each variable it reads,
// itself or through another variable, until visit returns false.
func reachedTexts(text string, values map[string][]string, visit func(text string) bool) {
	seen := map[string]bool{}
	for texts := []string{text}; len(texts) != 0; texts = texts[1:] {
		if !visit(texts[0]) {
			return
		}
		for _, name := range givingNames(texts[0], values) {
			if !seen[name] {
				seen[name] = true
				texts = append(texts, values[name]...)
			}
		}
	}
}

// indirectReference matches an indirect expansion of a plain name.
var indirectReference = regexp.MustCompile(`\$\{!([A-Za-z_][A-Za-z0-9_]*)`)

// givingNames lists the variables whose text may be part of text's value: the
// ones it expands, and the ones a pointer of it may name, which are all of the
// file's unless the file gives the pointer plain names only. What a command
// substitution reads is in its own command; only a printed word is part of
// the value.
func givingNames(text string, values map[string][]string) []string {
	text = withoutSubstitutions(text)
	names := referencedNames(text)
	for _, match := range indirectReference.FindAllStringSubmatch(text, -1) {
		cut := false
		for _, name := range named(match[1], values, 0, &cut) {
			if cut || name == "" || identifierEnd(name) != len(name) {
				return sortedKeys(values)
			}
			names = append(names, name)
		}
	}
	return names
}

// withoutSubstitutions blanks each `$(command)` of text whose command prints
// none of its words (printers).
func withoutSubstitutions(text string) string {
	var out strings.Builder
	for {
		at := strings.Index(text, "$(")
		if at < 0 {
			return out.String() + text
		}
		out.WriteString(text[:at])
		end := closing(text, at+1)
		words := fieldsTop(text[at+2 : max(end, at+2)])
		if end < 0 || len(words) != 0 && printers[words[0]] {
			out.WriteString("$(")
			text = text[at+2:]
			continue
		}
		out.WriteByte(' ')
		text = text[end+1:]
	}
}

// namesPath reports whether text refers, itself or through a variable, to a
// variable the file gives a path. An indirect reference may be to any, and a
// walk the budget ends may reach one.
func (c changedReads) namesPath(text string) bool {
	found, first := false, true
	ok := c.reached(text, func(value string) bool {
		if !first {
			// A device is no file of the repository.
			addPathTokens(value, func(token string) { found = found || !strings.HasPrefix(token, "/dev/") })
		}
		first = false
		return !found
	})
	return found || !ok
}
