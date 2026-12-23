// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// localScopes separates the names functions declare local, so that one
// function's `path` does not take the values of another's (AFP-V0-783).
type localScopes struct {
	// local holds, for each function by its first command, its own names.
	local map[int]map[string]bool
	// owner gives the function of each command, or -1.
	owner []int
}

// scopeMark joins a local name and its function. No name of a script holds
// it unless the script spells it, which then only merges two names.
const scopeMark = "__local"

// variableUse matches an expansion of a name, with the text before the name.
var variableUse = regexp.MustCompile(`(\$\{?[!#]?)([A-Za-z_][A-Za-z0-9_]*)`)

// scopesOf finds the names each function of parsed keeps to itself: every
// function that uses the name declares it local before any other use, no
// `trap` or `eval` text reads it, and no pointer is given its name. Every
// other name is one variable of the whole file.
func scopesOf(parsed script, values map[string][]string) localScopes {
	found := localScopes{local: map[int]map[string]bool{}, owner: make([]int, len(parsed.commands))}
	for index := range found.owner {
		found.owner[index] = -1
	}
	for name := range parsed.functions {
		if parsed.definitions[name] != 1 {
			// The commands of a second body belong to no known function.
			return found
		}
	}
	for name, start := range parsed.functions {
		own, ok := parsed.bodies[name]
		if !ok || own.parent != 0 {
			continue
		}
		for index := start; index < len(parsed.commands) && parsed.commands[index].inFunction; index++ {
			if index != start && startsFunction(parsed, index) {
				break
			}
			found.owner[index] = start
		}
	}
	shared, pointers := map[string]bool{}, false
	for index, cmd := range parsed.commands {
		words := plainWords(cmd.words)
		for len(words) != 0 && testLeaders[words[0]] {
			words = words[1:]
		}
		name, _ := commandWord(words)
		owner := found.owner[index]
		use := func(name string) {
			if cmd.inFunction && !found.local[owner][name] {
				shared[name] = true
			}
		}
		declares := len(words) != 0 && slices.Contains([]string{"local", "declare", "typeset"}, words[0])
		if declares && slices.ContainsFunc(words, func(word string) bool {
			return strings.HasPrefix(word, "-") && strings.ContainsAny(word, "gn")
		}) {
			// The names are the file's, or names of other variables.
			pointers, declares = true, false
		}
		for at, word := range cmd.words {
			pointers = pointers || strings.Contains(word, "${!")
			quoted := len(word) > 1 && word[0] == '\'' && strings.IndexByte(word[1:], '\'') == len(word)-2
			for _, used := range referencedNames(word) {
				if name == "trap" || name == "eval" {
					shared[used] = true
				} else if !quoted {
					use(used)
				}
			}
			switch end := identifierEnd(word); {
			case declares && owner >= 0 && end != 0 && at != 0 && word != words[0]:
				if found.local[owner] == nil {
					found.local[owner] = map[string]bool{}
				}
				found.local[owner][word[:end]] = true
			case assignment.MatchString(word):
				use(word[:end])
			}
		}
		if len(words) > 1 && words[0] == "for" {
			use(words[1])
		}
	}
	if pointers {
		for _, list := range values {
			for _, value := range list {
				shared[value] = true
			}
		}
	}
	for _, names := range found.local {
		for name := range shared {
			delete(names, name)
		}
	}
	return found
}

// startsFunction reports whether a function's body starts at the command.
func startsFunction(parsed script, index int) bool {
	for _, start := range parsed.functions {
		if start == index {
			return true
		}
	}
	return false
}

// word writes a word of the command at index with its function's own names.
func (s localScopes) word(index int, word string) string {
	names := s.local[s.owner[index]]
	if len(names) == 0 {
		return word
	}
	mark := scopeMark + strconv.Itoa(s.owner[index])
	word = markUses(word, mark, func(name string) bool { return names[name] })
	if end := identifierEnd(word); names[word[:end]] && (end == len(word) || strings.IndexByte("[+=", word[end]) >= 0) {
		word = word[:end] + mark + word[end:]
	}
	return word
}

// markUses adds mark to each expansion of a name that marked holds.
func markUses(word, mark string, marked func(name string) bool) string {
	return variableUse.ReplaceAllStringFunc(word, func(use string) string {
		if marked(variableUse.FindStringSubmatch(use)[2]) {
			return use + mark
		}
		return use
	})
}

// fileName returns the name as the file writes it. A local name takes the
// export of the variable it hides.
func fileName(name string) string {
	name, _, _ = strings.Cut(name, scopeMark)
	return name
}

// commands lists the commands of parsed with each word so written.
func (s localScopes) commands(parsed script) []command {
	out := slices.Clone(parsed.commands)
	for index := range out {
		if len(s.local[s.owner[index]]) == 0 {
			continue
		}
		words := make([]string, len(out[index].words))
		for at, word := range out[index].words {
			words[at] = s.word(index, word)
		}
		out[index].words = words
	}
	return out
}

// values gives each function's own names the values the file gives them
// outside any function as well: a declaration that is not reached leaves the
// file's variable in use.
func (s localScopes) values(commands []command) map[string][]string {
	values := variableValues(commands)
	for start, names := range s.local {
		for name := range names {
			mark := scopeMark + strconv.Itoa(start)
			own := name + mark
			for _, value := range values[name] {
				// `dir=${dir%/}` changes the value it is joined to.
				value = markUses(value, mark, func(used string) bool { return used == name })
				if !slices.Contains(values[own], value) {
					values[own] = append(values[own], value)
				}
			}
		}
	}
	return values
}
