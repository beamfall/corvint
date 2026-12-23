// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"regexp"
	"slices"
	"strings"
)

// assignments is what decides whether a value a file assigns is read only
// through the names the file itself uses (AFP-V0-783).
type assignments struct {
	// exported holds the names a child process may read.
	exported map[string]bool
	// shared marks a file that sources another one, exports every name or
	// evaluates text, so other code may read any of its names.
	shared bool
	// messages holds the functions of the file that only print or compare
	// their arguments.
	messages map[string]bool
	// captured and functionsCaptured mark a file that hands the output of a
	// compound command, or of a function, to a file, a pipe or a substitution,
	// so a message printed inside one may become a name.
	captured, functionsCaptured bool
}

// assignedNames reads how parsed shares the names it assigns.
func assignedNames(parsed script) assignments {
	found := assignments{exported: map[string]bool{}}
	for _, cmd := range parsed.commands {
		words := plainWords(cmd.words)
		name, operands := commandWord(words)
		switch name {
		case "source", ".", "load", "eval":
			found.shared = true
		case "set":
			found.shared = found.shared || slices.ContainsFunc(operands, func(word string) bool {
				return word == "allexport" || strings.HasPrefix(word, "-") && strings.Contains(word, "a")
			})
		case "export", "declare", "typeset", "local", "readonly":
			exports := name == "export"
			for _, operand := range operands {
				if operand = unquote(operand); strings.HasPrefix(operand, "-") {
					exports = exports || strings.Contains(operand, "x")
				} else if exports {
					found.exported[fileName(operand[:identifierEnd(operand)])] = true
				}
			}
		}
	}
	for index, cmd := range parsed.commands {
		words := plainWords(cmd.words)
		name, _ := commandWord(words)
		writes := writesFile(cmd.words)
		if _, called := parsed.functions[name]; called && (cmd.substituted || cmd.trail == "|" || writes) {
			found.functionsCaptured = true
		}
		closes := len(words) == 0 || slices.Contains([]string{"fi", "done", "exec"}, words[0])
		if closes && (writes || cmd.trail == "|") || cmd.lead == "|" && index != 0 && parsed.commands[index-1].trail != "|" {
			found.captured = true
		}
	}
	if !found.shared {
		found.messages = found.messageFunctions(parsed)
	}
	return found
}

// argument matches a use of a function's arguments.
var argument = regexp.MustCompile(`\$\{?[!#]?[1-9@*]`)

// messageFunctions lists the functions of parsed that hand no argument to a
// file or a program. The commands up to the next function beside one are taken
// as its body.
func (a assignments) messageFunctions(parsed script) map[string]bool {
	messages := map[string]bool{}
	for name, start := range parsed.functions {
		own, ok := parsed.bodies[name]
		if !ok || parsed.definitions[name] != 1 {
			continue
		}
		end := len(parsed.commands)
		for other, at := range parsed.functions {
			if other != name && at >= start && at < end && parsed.bodies[other].parent == own.parent && parsed.bodies[other].block > own.block {
				end = at
			}
		}
		messages[name] = true
		for _, cmd := range parsed.commands[start:end] {
			if !cmd.inFunction {
				break
			}
			opens := a.opens(cmd)
			words := plainWords(cmd.words)
			command, _ := commandWord(words)
			// `for word; do` reads the arguments without naming them, and an
			// assignment gives one another name.
			passes := command == "shift" || command == "getopts" || command == "for" && !slices.Contains(words, "in")
			for _, word := range cmd.words {
				passes = passes || argument.MatchString(word) && (command == "" || declarers[command] || command == "for" || opens(word))
			}
			if passes {
				delete(messages, name)
				break
			}
		}
	}
	return messages
}

// fileTests are the `test` operators whose operand is a file.
var fileTests = map[string]bool{"-nt": true, "-ot": true, "-ef": true}

// writesFile reports an output redirection to anything but a device or a
// descriptor (`>&2`).
func writesFile(words []string) bool {
	for index, word := range words {
		if word == writeRedirect && index+1 < len(words) {
			target := words[index+1]
			if !strings.HasPrefix(unquote(target), "/dev/") && strings.Trim(target, "0123456789-") != "" {
				return true
			}
		}
	}
	return false
}

// opens reports, for the command, which of its words may reach a program or a
// file as a name (AFP-V0-783). A value assigned to a name that only the file
// reads counts where the file uses the name, and a word of a message or of a
// text comparison names nothing. Every other word may.
func (a assignments) opens(cmd command) func(word string) bool {
	every := func(string) bool { return true }
	words := plainWords(cmd.words)
	// The operand of an input redirection is a file whatever the command is.
	input := map[string]bool{}
	for index, word := range cmd.words {
		if word == redirect && index+1 < len(cmd.words) {
			input[cmd.words[index+1]] = true
		}
	}
	// What a substitution, a pipe or a written file holds may be a name
	// another command opens.
	printed := cmd.substituted || cmd.trail == "|" || writesFile(cmd.words) || a.captured || a.functionsCaptured && cmd.inFunction
	onlyInput := func(word string) bool { return input[word] }
	name, operands := commandWord(words)
	assigned := func(word string) bool {
		match := assignment.FindStringSubmatch(word)
		return input[word] || match == nil || a.shared || a.exported[fileName(match[1])]
	}
	if a.messages[name] && !printed && !assignment.MatchString(words[0]) {
		return onlyInput
	}
	switch name {
	case "":
		return assigned
	case "export", "declare", "typeset", "local", "readonly":
		return assigned
	case "for":
		if len(operands) > 1 && operands[1] == "in" && !a.shared && !a.exported[fileName(operands[0])] {
			return onlyInput
		}
	case "[", "test", "[[":
		if !slices.ContainsFunc(operands, func(word string) bool {
			return fileTests[word] || len(word) == 2 && word[0] == '-' && !strings.Contains("noz", word[1:])
		}) {
			return onlyInput
		}
	case "mkdir", "rmdir":
		return onlyInput
	case "echo", "printf", ":", "true", "false", "exit", "return":
		// `printf -v` assigns.
		if !printed && !slices.Contains(operands, "-v") &&
			len(words) != 0 && !assignment.MatchString(words[0]) {
			return onlyInput
		}
	}
	return every
}
