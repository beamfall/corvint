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
	// captured marks a file that hands the output of a compound command to a
	// file, a pipe or a substitution, so a message printed inside one may
	// become a name. taken marks each command whose output may go there through
	// a function, and errors that its standard error may too.
	captured, errors bool
	commands         []command
	taken            []bool
}

// assignedNames reads how parsed shares the names it assigns. sourced reports
// that another file sources the one parsed, and so may call its functions.
func assignedNames(parsed script, sourced bool) assignments {
	found := assignments{exported: map[string]bool{}, commands: parsed.commands}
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
	spelled := true
	for index, cmd := range parsed.commands {
		spells := spellsCommand(cmd)
		spelled = spelled && spells
		words := plainWords(cmd.words)
		writes := writesFile(cmd)
		closes := len(words) == 0 || slices.Contains([]string{"fi", "done", "esac", "exec"}, words[0])
		if closes && (writes || cmd.trail == "|") || cmd.lead == "|" && index != 0 && parsed.commands[index-1].trail != "|" {
			found.captured = true
		}
		merged := cmd.errors && errorsKept(cmd) || cmd.trail == "|" && index+1 < len(parsed.commands) && parsed.commands[index+1].lead == "&"
		found.errors = found.errors || merged && (closes || !spells || len(functionsNamed(parsed, cmd)) != 0 || len(functionsPassed(parsed, cmd)) != 0)
	}
	found.taken = make([]bool, len(parsed.commands))
	switch {
	case len(parsed.functions) == 0:
	case sourced || found.shared:
		// Text this reader does not see may call a function, so its output
		// and its errors may both go anywhere.
		found.errors = true
		takeEvery(found.taken)
	case !spelled && len(parsed.bodies) == len(parsed.functions):
		// Any function may run, and what lies in none is not part of one.
		for index, cmd := range parsed.commands {
			found.taken[index] = cmd.inFunction
		}
	case !spelled:
		takeEvery(found.taken)
	default:
		takeCommands(parsed, found.errors, found.taken)
	}
	if !found.shared {
		found.messages = found.messageFunctions(parsed)
	}
	return found
}

// functionsNamed lists the functions of parsed a word of cmd names, for a
// function may run the one it is given (`run b`).
func functionsNamed(parsed script, cmd command) []string {
	var named []string
	for _, word := range plainWords(cmd.words) {
		if _, ok := parsed.functions[unquote(word)]; ok {
			named = append(named, unquote(word))
		}
	}
	return named
}

// takeEvery marks every command.
func takeEvery(taken []bool) {
	for index := range taken {
		taken[index] = true
	}
}

// literalText matches text that no expansion changes.
var literalText = regexp.MustCompile(`^[\w./:+@%,=!#~^\[\]-]*$`)

// spellsCommand reports that the text of cmd spells what it runs, in whole or
// in part, so that a call of a function by name shows.
func spellsCommand(cmd command) bool {
	name, _ := commandWord(plainWords(cmd.words))
	text := strings.Join(computedPart.Split(name, -1), "")
	return name == "" || text != "" && literalText.MatchString(text)
}

// takeCommands marks in taken the commands of parsed that lie in a function
// whose output a file, a pipe or a substitution takes, or in one that such a
// function calls. errors reports that what goes to standard error may go there
// too. A function that is named anywhere but as a command counts, for a command
// may run it by that name; every command counts where one of these functions has
// no body the file tells apart.
func takeCommands(parsed script, errors bool, taken []bool) {
	var next []string
	for _, cmd := range parsed.commands {
		if cmd.substituted || cmd.trail == "|" || writesFile(cmd) {
			next = append(next, functionsNamed(parsed, cmd)...)
		}
		next = append(next, functionsPassed(parsed, cmd)...)
	}
	seen := map[string]bool{}
	for len(next) != 0 {
		name := next[len(next)-1]
		next = next[:len(next)-1]
		if seen[name] {
			continue
		}
		seen[name] = true
		start, end, ok := functionCommands(parsed, name)
		if !ok {
			takeEvery(taken)
			return
		}
		for index := start; index < end; index++ {
			taken[index] = true
			if cmd := parsed.commands[index]; errors || !toErrors(cmd) {
				next = append(next, functionsNamed(parsed, cmd)...)
			}
		}
	}
}

// computedPart matches one expansion in a word.
var computedPart = regexp.MustCompile(`\$(?:\{[^}]*\}|\w+|[@*#?])`)

// nameEnd reports a character that ends a function's name in shell text.
func nameEnd(char rune) bool { return strings.ContainsRune(" \t\n;|&()<>=\"'`", char) }

// functionsPassed lists the functions of parsed that cmd names in an argument,
// in an assigned value or by a word it computes in part (`check_$kind`).
func functionsPassed(parsed script, cmd command) []string {
	var passed []string
	words := plainWords(cmd.words)
	for index, word := range words {
		assigns := assignment.MatchString(word)
		if assigns {
			_, word, _ = strings.Cut(word, "=")
		}
		for _, name := range strings.FieldsFunc(unquote(word), nameEnd) {
			if name = unquote(name); computedPart.MatchString(name) {
				if parts := computedPart.Split(name, -1); strings.Join(parts, "") != "" {
					for function := range parsed.functions {
						if holdsInOrder(function, parts) {
							passed = append(passed, function)
						}
					}
				}
			} else if _, ok := parsed.functions[name]; ok && (assigns || index != 0) {
				passed = append(passed, name)
			}
		}
	}
	return passed
}

// holdsInOrder reports a name that starts with the first of parts, ends with
// the last, and holds the others between them in order.
func holdsInOrder(name string, parts []string) bool {
	last := len(parts) - 1
	rest, ok := strings.CutPrefix(name, parts[0])
	for _, part := range parts[1:last] {
		if ok {
			_, rest, ok = strings.Cut(rest, part)
		}
	}
	return ok && strings.HasSuffix(rest, parts[last])
}

// functionCommands returns the range of commands taken as the body of the
// function name: those up to the next function beside it. It refuses a
// function defined twice, or without a brace body.
func functionCommands(parsed script, name string) (start, end int, ok bool) {
	own, ok := parsed.bodies[name]
	if !ok || parsed.definitions[name] != 1 {
		return 0, 0, false
	}
	start, limit := parsed.functions[name], len(parsed.commands)
	for other, at := range parsed.functions {
		if other != name && at >= start && at < limit && parsed.bodies[other].parent == own.parent && parsed.bodies[other].block > own.block {
			limit = at
		}
	}
	for end = start; end < limit && parsed.commands[end].inFunction; end++ {
	}
	return start, end, true
}

// argument matches a use of a function's arguments.
var argument = regexp.MustCompile(`\$\{?[!#]?[1-9@*]`)

// messageFunctions lists the functions of parsed that hand no argument to a
// file or a program.
func (a assignments) messageFunctions(parsed script) map[string]bool {
	messages := map[string]bool{}
	for name := range parsed.functions {
		start, end, ok := functionCommands(parsed, name)
		if !ok {
			continue
		}
		messages[name] = true
		for index := start; index < end; index++ {
			cmd := parsed.commands[index]
			opens := a.opens(index)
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
func writesFile(cmd command) bool {
	for index, word := range cmd.words {
		if (word == writeRedirect || word == redirect && cmd.appends) && index+1 < len(cmd.words) {
			target := cmd.words[index+1]
			if !strings.HasPrefix(unquote(target), "/dev/") && strings.Trim(target, "0123456789-") != "" {
				return true
			}
		}
	}
	return false
}

// errorsKept reports a redirection of cmd, one of which takes its standard
// error, to anything but a device.
func errorsKept(cmd command) bool {
	return writesFile(cmd) || redirectsTo(cmd, func(target string) bool { return strings.Trim(target, "0123456789") == "" })
}

// toErrors reports a command that prints to standard error alone (`>&2`).
func toErrors(cmd command) bool {
	return cmd.appends && !writesFile(cmd) && redirectsTo(cmd, func(target string) bool { return target == "2" })
}

// redirectsTo reports a redirection of cmd to a target that matches.
func redirectsTo(cmd command, matches func(target string) bool) bool {
	for index, word := range cmd.words {
		if word == redirect && index+1 < len(cmd.words) && matches(cmd.words[index+1]) {
			return true
		}
	}
	return false
}

// opens reports, for the command at index, which of its words may reach a
// program or a file as a name (AFP-V0-783). A value assigned to a name that
// only the file reads counts where the file uses the name, and a word of a
// message or of a text comparison names nothing. Every other word may.
func (a assignments) opens(index int) func(word string) bool {
	cmd := a.commands[index]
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
	printed := cmd.substituted || cmd.trail == "|" || writesFile(cmd) || a.captured || a.taken[index] && (a.errors || !toErrors(cmd))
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
