package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file models a computed command word or interpreter operand
// (TSP-V0-960). A word such as "$heavy" or "$dir/$name.sh" names no literal
// path, so the resolver alone gives it no edge. Its value is expanded through
// the file's own assignments, `${NAME-default}` defaults and `for NAME in`
// word lists: each fully literal value is linked like a literal target, and
// each value whose file name is still computed but ends in an owned shell
// suffix is a constructed script name. A constructed name keeps the caller's
// FrontierForeignInvocation and counts, in the foreign-caller completeness
// scan, as naming every script it may be. A value with no literal shell
// suffix (a binary in a variable, "$@", an environment input) is not a script
// the file builds and stays outside the model.

const (
	// wildcard marks the unknown part of an expanded value.
	wildcard      = "\x00"
	maxValueDepth = 4
	maxValueCount = 64
	maxNameValues = 16
)

// computedNames are the file-name patterns of the scripts one file builds,
// sorted and unique: a literal file name it spells only in parts, or a name
// with wildcard for each computed part.
type computedNames []string

// names reports whether the file may run the script whose file name is base:
// some pattern matches it, each wildcard standing for any text.
func (names computedNames) names(base string) bool {
	for _, pattern := range names {
		if matchesPattern(pattern, base) {
			return true
		}
	}
	return false
}

func matchesPattern(pattern, base string) bool {
	parts := strings.Split(pattern, wildcard)
	if len(parts) == 1 {
		return pattern == base
	}
	if !strings.HasPrefix(base, parts[0]) {
		return false
	}
	rest := base[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		at := strings.Index(rest, part)
		if at < 0 {
			return false
		}
		rest = rest[at+len(part):]
	}
	return strings.HasSuffix(rest, parts[len(parts)-1])
}

func (names computedNames) empty() bool { return len(names) == 0 }

// maxNameTexts bounds the values recorded for one name. A name of more than
// maxNameValues has values a bound cuts, but their text still tells whether the
// name may be a path (namesPath) and which expansions change it.
const maxNameTexts = 256

// droppedName names the path droppedText changes.
const droppedName = "__dropped"

// droppedText is what variableValues records of a value past maxNameTexts:
// nothing for a plain word, one path for a path, and a path no rule works out
// for one that an expansion or a marker may change, which holds its readers.
func droppedText(value string) string {
	if strings.ContainsAny(value, "$`@") {
		return "${" + droppedName + "/?/}"
	}
	if holdsPath(value) {
		return "./x"
	}
	return ""
}

// variableValues returns every distinct value the file gives each name: each
// assignment's value, as written, each element of an array assignment
// (AFP-V0-784), and each word of a `for NAME in` list. A value repeated
// verbatim (the same word list in several loops) expands to the same values,
// so it counts once toward maxNameValues (AFP-V0-3148).
func variableValues(commands []command) map[string][]string {
	values, seen := map[string][]string{}, map[[2]string]bool{}
	add := func(name, value string) {
		if len(values[name]) >= maxNameTexts {
			value = droppedText(value)
			values[droppedName] = []string{"./x"}
		}
		if key := [2]string{name, value}; value != "" && !seen[key] || len(values[name]) == 0 {
			seen[key] = true
			values[name] = append(values[name], value)
		}
	}
	for _, cmd := range commands {
		words := plainWords(cmd.words)
		// `then F=script/x.sh` assigns as `F=script/x.sh` does.
		for len(words) != 0 && testLeaders[words[0]] {
			words = words[1:]
		}
		if len(words) >= 3 && words[0] == "for" && words[2] == "in" {
			for _, word := range words[3:] {
				add(words[1], unquote(word))
			}
			continue
		}
		for index, raw := range words {
			if index == 0 && declarers[unquote(raw)] {
				continue
			}
			match := assignment.FindStringSubmatch(raw)
			if match == nil {
				if index > 0 && declarers[unquote(words[0])] && strings.HasPrefix(raw, "-") {
					continue
				}
				break
			}
			raw := raw[len(match[0]):]
			if len(raw) > 1 && raw[0] == '(' && raw[len(raw)-1] == ')' {
				for _, element := range arrayElements(raw) {
					if !ownElements(match[1], element) {
						add(match[1], element)
					}
				}
				continue
			}
			value, _, _, certain := quoteRemoved(raw, false)
			if !certain {
				value += wildcard
			}
			add(match[1], value)
		}
	}
	addAssignedDefaults(commands, values, add)
	copiedNames(values)
	return values
}

// expand lists the values word may take, with wildcard for each part the
// file does not fix, at most maxValueCount of them. It sets *cut when the
// bound drops a value, so the caller can record that the list is incomplete.
func expand(word string, values map[string][]string, depth int, cut *bool) []string {
	out := expandMarked(word, values, depth, cut)
	for index, value := range out {
		out[index] = unmarked.Replace(value)
	}
	return out
}

// unmarked writes every unknown part as wildcard.
var unmarked = strings.NewReplacer(opaque, wildcard, changedPath, wildcard)

// expandMarked is expand with opaque, not wildcard, for each unknown part
// that comes from text the file gives.
func expandMarked(word string, values map[string][]string, depth int, cut *bool) []string {
	out := []string{""}
	// dropped stands for the values the bound drops, which keep whatever text
	// follows them.
	dropped := ""
	appendAll := func(alternatives []string) {
		if dropped != "" && len(alternatives) == 1 {
			dropped += alternatives[0]
		} else if dropped != "" {
			dropped = opaque
		}
		next := make([]string, 0, len(out)*len(alternatives))
		for _, prefix := range out {
			for _, alternative := range alternatives {
				if len(next) == maxValueCount {
					dropped, *cut = opaque, true
					break
				}
				next = append(next, prefix+alternative)
			}
		}
		out = next
	}
	for index := 0; index < len(word); {
		switch {
		case word[index] == '`':
			end := strings.IndexByte(word[index+1:], '`')
			if end < 0 {
				return []string{wildcard}
			}
			appendAll(printedNames(word[index+1:index+1+end], values, depth))
			index += end + 2
		case word[index] == '$' && index+1 < len(word) && (word[index+1] == '{' || word[index+1] == '('):
			end := closing(word, index+1)
			if end < 0 {
				return []string{wildcard}
			}
			inner := word[index+2 : end]
			if word[index+1] == '(' {
				if repositoryRootCommand(inner) {
					appendAll([]string{"."})
					index = end + 1
					continue
				}
				// A leading `$(dirname "$0")/` keeps its directory form so the
				// resolver can place the value (AFP-V0-553).
				form, own := ownDirectory(inner)
				if !own || index != 0 || end+1 >= len(word) || word[end+1] != '/' {
					form = wildcard
				}
				if form == wildcard {
					appendAll(printedNames(inner, values, depth))
				} else {
					appendAll([]string{form})
				}
			} else {
				appendAll(braced(inner, values, depth, cut))
			}
			index = end + 1
		case word[index] == '$':
			end := index + 1
			for end < len(word) && (word[end] == '_' || word[end] >= 'a' && word[end] <= 'z' || word[end] >= 'A' && word[end] <= 'Z' || end > index+1 && word[end] >= '0' && word[end] <= '9') {
				end++
			}
			if end == index+1 {
				// $1, $@, $#, $? and a lone $ are fixed by no text here.
				appendAll([]string{wildcard})
				if end < len(word) {
					end++
				}
			} else {
				appendAll(named(word[index+1:end], values, depth, cut))
			}
			index = end
		default:
			end := index + 1
			for end < len(word) && word[end] != '$' && word[end] != '`' {
				end++
			}
			appendAll([]string{word[index:end]})
			index = end
		}
	}
	if dropped != "" {
		out = append([]string{dropped}, out...)
	}
	return out
}

// closing returns the index of the bracket that closes the one at open.
func closing(word string, open int) int {
	closer := byte('}')
	if word[open] == '(' {
		closer = ')'
	}
	depth := 0
	for index := open; index < len(word); index++ {
		switch word[index] {
		case word[open]:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

// ownDirectory reports a substitution that names the running script's
// directory, `dirname "$0"` or `dirname "${BASH_SOURCE[0]}"`, and the
// directory form the resolver places the same way.
func ownDirectory(inner string) (string, bool) {
	words := dropFlags(fieldsTop(redirection.ReplaceAllString(inner, "")))
	if len(words) != 2 || words[0] != "dirname" || !scriptPaths[words[1]] {
		return "", false
	}
	switch {
	case words[1] == "$0" || words[1] == "${0}":
		return "${0%/*}", true
	case strings.Contains(words[1], "BATS_TEST_FILENAME"):
		return "${BATS_TEST_FILENAME%/*}", true
	}
	return "${BASH_SOURCE%/*}", true
}

// braced expands `${...}`: a plain name, or a name with a `-`, `:-`, `=` or
// `:=` default, takes the name's values and the default's. A `+` or `:+`
// alternative takes the empty value and its alternative's first field, the
// word a command runs (AFP-V0-553). A `?` or `:?` form takes the name's
// values: its word is a message. An array member takes every element the file
// gives, and an indirect parameter the values of the names its pointer takes
// (AFP-V0-784). A positional, special, indirect or subscripted parameter
// takes an unknown value beside a default. Any other operator changes the
// value (transformed).
func braced(inner string, values map[string][]string, depth int, cut *bool) []string {
	parameter := leadingParameter.FindString(inner)
	if parameter == "" {
		return []string{wildcard}
	}
	rest := inner[len(parameter):]
	pointer := strings.HasPrefix(parameter, "!") && len(parameter) > 1
	name, subscript := parameter, ""
	if at := strings.IndexByte(parameter, '['); at >= 0 {
		name, subscript = parameter[:at], parameter[at:]
	}
	fixed := !pointer && subscript == "" && identifierEnd(name) == len(name)
	var base []string
	switch {
	case !pointer || name == "!#":
		// `${!#}` is the last argument.
		base = named(name, values, depth, cut)
	case subscript == "" && rest != "*" && rest != "@":
		base = indirect(name[1:], values, depth, cut)
	default:
		// `${!arr[@]}` lists the keys of an array, `${!X*}` variable names.
		base = []string{opaque}
	}
	if rest == "" || pointer && (rest == "*" || rest == "@") {
		return base
	}
	for _, operator := range []string{":-", ":=", "-", "="} {
		if strings.HasPrefix(rest, operator) {
			if depth >= maxValueDepth {
				return truncated(cut)
			}
			if !fixed && !slices.Contains(base, wildcard) {
				base = append(base, wildcard)
			}
			return bounded(append(base, expandMarked(unquote(rest[len(operator):]), values, depth+1, cut)...), cut)
		}
	}
	for _, operator := range []string{":+", "+"} {
		if strings.HasPrefix(rest, operator) {
			fields := fieldsTop(rest[len(operator):])
			if len(fields) == 0 {
				return []string{wildcard}
			}
			if depth >= maxValueDepth {
				return truncated(cut)
			}
			alternatives := []string{""}
			if !fixed {
				alternatives = []string{"", wildcard}
			}
			return append(alternatives, expandMarked(unquote(fields[0]), values, depth+1, cut)...)
		}
	}
	switch {
	case strings.HasPrefix(rest, "?") || strings.HasPrefix(rest, ":?"):
		return base
	case (subscript == "[@]" || subscript == "[*]") && rest[0] == ':':
		// A slice of an array names some of its elements.
		return base
	}
	if fixed {
		if out, ok := removedAsWritten(name, rest, values, depth, cut); ok {
			return out
		}
	}
	return transformed(base, rest, values, depth, cut)
}

// leadingParameter matches the parameter at the start of a braced expansion.
var leadingParameter = regexp.MustCompile(`^` + valueParameter)

// readsUnfixedDefault reports a word whose expansion takes the default of a
// parameter the file does not fix, an array member or an indirect parameter
// the file gives a value (AFP-V0-784), itself or through a variable it names.
// The parameter may hold any other target, so a script it links does not
// account for the command.
func readsUnfixedDefault(word string, values map[string][]string) bool {
	seen := map[string]bool{}
	texts := []string{word}
	for len(texts) != 0 {
		text := texts[len(texts)-1]
		texts = texts[:len(texts)-1]
		if unfixedOpener.MatchString(text) {
			return true
		}
		for _, member := range memberOpener.FindAllStringSubmatch(text, -1) {
			if len(values[member[1]+member[2]]) != 0 {
				return true
			}
		}
		for _, name := range referencedNames(text) {
			if !seen[name] {
				seen[name] = true
				texts = append(texts, values[name]...)
			}
		}
	}
	return false
}

// unfixedOpener is a valueOpener whose parameter is no plain name.
var unfixedOpener = regexp.MustCompile(`\$\{(?:(?:![A-Za-z0-9_]+|[0-9]+|[@*#?$!-])` + valueSubscript + `?|[A-Za-z_][A-Za-z0-9_]*` + valueSubscript + `):?[-=+]`)

// memberOpener opens an indirect parameter or an array member.
var memberOpener = regexp.MustCompile(`\$\{(?:!([A-Za-z_][A-Za-z0-9_]*)|([A-Za-z_][A-Za-z0-9_]*)\[)`)

// named expands one variable: its in-file values, or wildcard for a name the
// file never sets. A name it sets more often than maxNameValues, or one that
// recurses past maxValueDepth, is a truncated expansion: the values the file
// does give are dropped, so it sets *cut as the count bound does
// (AFP-V0-3146, AFP-V0-3147).
func named(name string, values map[string][]string, depth int, cut *bool) []string {
	given := values[name]
	if len(given) == 0 {
		return []string{wildcard}
	}
	if len(given) > maxNameValues || depth >= maxValueDepth {
		return truncated(cut)
	}
	var out []string
	for _, value := range given {
		// An unrolled value expands at this depth: its reference takes values
		// that no longer refer to name, so it adds no level to a chain and
		// cannot recur on itself (AFP-V0-3149).
		expanded, next := values, depth+1
		if others, ok := unrolled(name, value, values, depth); ok {
			expanded, next = others, depth
		} else if at, _ := selfReference(name, value); at >= 0 {
			// An uncertified self-reference may transform values the file
			// supplies even if braced cannot follow it to a depth bound.
			*cut = true
		}
		out = append(out, expandMarked(value, expanded, next, cut)...)
	}
	return bounded(out, cut)
}

// unrolled substitutes a closed set of seeds only when every assignment to
// name is certified. Defaults contribute their literal operands; dropping them
// would lose composed targets. Other self-reference forms retain the cut in
// named, even when an unsupported operator does not recurse (AFP-V0-3149).
func unrolled(name, value string, values map[string][]string, depth int) (map[string][]string, bool) {
	if at, _ := selfReference(name, value); at < 0 {
		return nil, false
	}
	others := []string{wildcard}
	for _, other := range values[name] {
		seed, ok := unrollSeed(name, other, values, depth)
		if !ok {
			return nil, false
		}
		if !slices.Contains(others, seed) {
			others = append(others, seed)
		}
	}
	copied := make(map[string][]string, len(values))
	for key, list := range values {
		copied[key] = list
	}
	copied[name] = others
	return copied, true
}

// unrollSeed admits non-self values, plain identities, standalone defaults
// with literal operands, and plain references normalized by exactly $PWD/ or
// ${PWD}/, with no suffix and no in-file directory component in that prefix.
// Everything else fails closed; a braced expression's enclosing span alone
// never proves it is an identity.
func unrollSeed(name, value string, values map[string][]string, depth int) (string, bool) {
	at, end := selfReference(name, value)
	if at < 0 {
		return value, true
	}
	ref := value[at:end]
	plain := ref == "$"+name || ref == "${"+name+"}"
	if at == 0 && end == len(value) {
		if plain {
			return wildcard, true
		}
		for _, operator := range []string{":-", ":=", "-", "="} {
			prefix := "${" + name + operator
			if strings.HasPrefix(value, prefix) && strings.HasSuffix(value, "}") {
				operand := value[len(prefix) : len(value)-1]
				if !strings.ContainsAny(operand, "$`") {
					return unquote(operand), true
				}
			}
		}
		return "", false
	}
	if !plain || at == 0 || end != len(value) || !topLevel(value[:at]) {
		return "", false
	}
	// Only working-directory normalization preserves the seed's relative path.
	// An arbitrary unknown prefix can add directories ("$PWD/script/$x")
	// or transform it opaquely. constructed cannot resolve the resulting
	// wildcard-prefixed extensionless target, so those forms retain the cut.
	prefix := value[:at]
	if prefix != "$PWD/" && prefix != "${PWD}/" {
		return "", false
	}
	var cut bool
	prefixes := expand(prefix, values, depth+1, &cut)
	if cut || len(prefixes) != 1 || prefixes[0] != wildcard+"/" {
		return "", false
	}
	return wildcard, true
}

// selfReference locates a reference the value expander follows. Command
// substitutions and backquotes produce opaque results: their argument references
// do not recursively expand values and must not create a false cycle.
func selfReference(name, value string) (int, int) {
	for at := 0; at < len(value); at++ {
		if value[at] == '`' {
			end := strings.IndexByte(value[at+1:], '`')
			if end < 0 {
				break
			}
			at += end + 1
			continue
		}
		if value[at] != '$' {
			continue
		}
		rest := value[at+1:]
		switch {
		case strings.HasPrefix(rest, "("):
			end := closing(value, at+1)
			if end < 0 {
				return -1, -1
			}
			at = end
		case strings.HasPrefix(rest, "{"+name) && !identifierByte(rest, len(name)+1):
			if end := closing(value, at+1); end >= 0 {
				return at, end + 1
			}
			return at, len(value)
		case strings.HasPrefix(rest, name) && !identifierByte(rest, len(name)):
			return at, at + 1 + len(name)
		}
	}
	return -1, -1
}

// topLevel reports whether prefix closes every `${`, `$(` and backquote it
// opens, so a reference right after it is not nested in another expansion
// (`${y:-abc$x}`), whose unrollings could be literal.
func topLevel(prefix string) bool {
	for index := 0; index < len(prefix); index++ {
		switch {
		case prefix[index] == '`':
			end := strings.IndexByte(prefix[index+1:], '`')
			if end < 0 {
				return false
			}
			index += end + 1
		case prefix[index] == '$' && index+1 < len(prefix) && (prefix[index+1] == '{' || prefix[index+1] == '('):
			end := closing(prefix, index+1)
			if end < 0 {
				return false
			}
			index = end
		}
	}
	return true
}

// identifierByte reports whether text has a name character at index.
func identifierByte(text string, index int) bool {
	if index >= len(text) {
		return false
	}
	c := text[index]
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// truncated is the opaque part a value bound puts in place of values the file
// gives: it records the cut, so the caller keeps the unbounded-reader
// protection instead of reading an environment input that names no owned
// script (AFP-V0-3147). A wildcard for a part no text fixes
// (an unset name, `$1`, a command substitution, an operator the model does
// not follow, which opaque marks) is no cut unless it discards a
// self-referential assignment rejected by the closed allowlist in unrolled
// (AFP-V0-3149).
func truncated(cut *bool) []string {
	*cut = true
	return []string{opaque}
}

// constructed links each fully literal value of a computed target and
// collects the script names among its other values. It reports whether some
// value is a script name the resolver could not link, and whether a value it
// does not have may be a script: one the value bound dropped, or one in text
// the file gives that the model does not work out.
func (s *scope) constructed(target string, known, edges map[string]bool, names *computedNames) (unresolved, cut bool) {
	// A target whose file name is literal, carries no shell suffix and is the
	// name of no owned extensionless script (`"$sdk/go"`, a binary in a
	// computed directory) names no script this plugin owns under any
	// expansion, so no dropped value could be one: it stays outside the model
	// without expanding (TSP-V0-960, AFP-V0-3144). A name such a script has
	// (`"$dir/check"` beside script/check) is expanded, so its values link.
	if !strings.ContainsAny(target, "$`") {
		return false, false
	}
	if base := path.Base(target); !strings.ContainsAny(base, "$`{}") && !hasAnySuffix(base, Suffixes) && !ownedExtensionless(known, base) {
		return false, false
	}
	values, placed := s.values, s.placedValues()
	if memberOpener.MatchString(target) {
		// `g=(git -C "$dir")` names no script by its options, so a removal in
		// one is worked out. A name's own value keeps the hold (AFP-V0-3149).
		values, placed = settledValues(values), settledValues(placed)
	}
	expanded := expandMarked(target, values, 0, &cut)
	if located := s.resolve.located(target); s.placed != nil || located != target {
		// The located values have the shape of the plain ones, so a bound cuts
		// both. Only a self-reference reads otherwise (`x=./$x`), and the plain
		// values have decided it (AFP-V0-3149), so a cut here marks nothing. In
		// a written script the mark may stand for its own place, so it stays.
		var decided bool
		for _, value := range expandMarked(located, placed, 0, &decided) {
			if decided && !s.resolve.written {
				value = unmarked.Replace(value)
			}
			expanded = append(expanded, value)
		}
	}
	for _, value := range expanded {
		// An unquoted expansion splits into words, and one of them may be the
		// script (`F="-x script/x.sh"; bash $F`).
		if fields := strings.Fields(value); len(fields) > 1 {
			expanded = append(expanded, fields...)
		}
	}
	for _, value := range expanded {
		value = strings.ReplaceAll(value, changedPath, opaque)
		base := path.Base(strings.ReplaceAll(value, opaque, wildcard))
		// A file name from text the file gives that the model does not work
		// out may be a script, so it is reported as a dropped value is
		// (AFP-V0-784). So is a script's name in such a directory (AFP-V0-787).
		cut = cut || strings.Contains(path.Base(value), opaque) || strings.Contains(value, opaque) && namesOwned(known, base)
		value = strings.ReplaceAll(value, opaque, wildcard)
		if !strings.Contains(value, wildcard) {
			if s.resolve.link(value, nil, known, edges) {
				continue
			}
		}
		if !hasAnySuffix(base[strings.LastIndex(base, wildcard)+1:], Suffixes) {
			continue
		}
		unresolved = true
		if !slices.Contains(*names, base) {
			*names = append(*names, base)
			slices.Sort(*names)
		}
	}
	return unresolved, cut
}

// namesOwned reports whether the file-name pattern base matches an owned file.
func namesOwned(known map[string]bool, base string) bool {
	for relative := range known {
		if matchesPattern(base, path.Base(relative)) {
			return true
		}
	}
	return false
}

// ownedExtensionless reports whether an owned file in known has the file name
// base, which carries no shell suffix: an ExtensionlessScript (AFP-V0-2205,
// AFP-V0-3144). A target value links only a known path, and that path's file
// name is the target's literal one, so a name no known file has links nothing.
func ownedExtensionless(known map[string]bool, base string) bool {
	for relative := range known {
		if path.Base(relative) == base {
			return true
		}
	}
	return false
}
