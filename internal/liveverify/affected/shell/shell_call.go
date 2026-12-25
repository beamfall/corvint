// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// shellCall is what one shell command reads: its command strings, the files
// it may run or read at its start, and whether it reads its standard input
// (AFP-V0-786).
type shellCall struct {
	strings, targets []string
	input            bool
	checks           bool // `bash -n` runs nothing
}

// optionName matches the argument of `-o` and `-O`, which names an option and
// no file.
var optionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// readShell reads the operands of the shell word. An option it cannot tell
// from an operand is taken both ways, so a script is never lost to it.
func readShell(word string, args []string, in *scope) shellCall {
	var call shellCall
	name := path.Base(word)
	if name == "bats" {
		call.targets = batsTargets(args)
		call.strings = exactCommandStrings(args)
		return call
	}
	// certain is set by a `-c` that is one, maybe by one that may be.
	certain, maybe, input, operand := false, false, false, false
	if options, ok := computedOptions(word, in); ok {
		maybe = options.command
	}
	argument := func(index int, file bool) {
		if index < len(args) && (file || !optionName.MatchString(unquote(args[index]))) {
			call.targets = append(call.targets, args[index])
		}
	}
	for index := 0; index < len(args) && !operand; index++ {
		raw := args[index]
		value := unquote(raw)
		if options, ok := computedOptions(raw, in); ok {
			call.targets = append(call.targets, raw)
			if certain || maybe {
				call.strings = append(call.strings, raw)
			}
			maybe = maybe || options.command
			if options.argument {
				index++
				argument(index, true)
			}
			continue
		}
		switch {
		case value == "-" || value == "--":
			if operand = index+1 < len(args); operand {
				raw = args[index+1]
			}
		case value == "--version" || value == "--help":
			call.strings = append(call.strings, exactCommandStrings(args)...)
			return call
		case value == "--rcfile" || value == "--init-file":
			index++
			argument(index, true)
		case value == "--emulate":
			index++
		case strings.HasPrefix(value, "--"):
		case len(value) > 1 && (value[0] == '-' || value[0] == '+'):
			letters, attached := value[1:], ""
			if at := strings.IndexAny(letters, "oO"); at >= 0 {
				// `-opipefail` is one option in ksh and zsh, and nine in bash.
				attached = letters[at+1:]
				letters = letters[:at]
			}
			if value[0] == '-' {
				certain = certain || strings.Contains(letters, "c")
				maybe = maybe || strings.Contains(attached, "c")
				input = input || strings.Contains(value, "s")
				call.checks = call.checks || strings.Contains(letters, "n")
			}
			for _, letter := range value[1:] {
				switch {
				case letter == 'o' || letter == 'O':
					index++
					argument(index, attached != "" || letter == 'O' && name != "bash" && name != "rbash")
				case letter == 'R' && strings.HasPrefix(name, "ksh"):
					index++
					argument(index, true)
				}
			}
		default:
			operand = true
		}
		if operand {
			if certain || maybe || len(call.targets) != 0 && strings.ContainsAny(value, " \t\n;") {
				call.strings = append(call.strings, raw)
			}
			if !certain {
				call.targets = append(call.targets, raw)
			}
		}
	}
	call.input = input || !operand && !certain
	for _, script := range exactCommandStrings(args) {
		if !slices.Contains(call.strings, script) {
			call.strings = append(call.strings, script)
		}
	}
	return call
}

// exactCommandStrings returns the word after the first `-c`, wherever it is.
func exactCommandStrings(args []string) []string {
	for index, arg := range args {
		if unquote(arg) == "-c" && index+1 < len(args) {
			return args[index+1 : index+2]
		}
	}
	return nil
}

// batsTargets lists every operand of bats.
func batsTargets(args []string) []string {
	var targets []string
	for index := 0; index < len(args); index++ {
		switch value := unquote(args[index]); {
		case value == "-o" || value == "-O" || value == "+o" || value == "+O":
			index++
		case strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+"):
		default:
			targets = append(targets, args[index])
		}
	}
	return targets
}

// optionValue is what the options held in an expansion do: name a command
// string, or take the next word as their argument.
type optionValue struct{ command, argument bool }

// computedOptions reports a word that starts with an expansion and may hold
// options, or nothing at all, so the operand after it may be the script
// (`bash $flags run.sh`, `bash "${opts[@]}" run.sh`). A quoted plain variable
// is an operand unless the file gives it an option.
func computedOptions(raw string, in *scope) (optionValue, bool) {
	var options optionValue
	quoted := strings.HasPrefix(raw, `"$`)
	if !quoted && !strings.HasPrefix(raw, "$") {
		return options, false
	}
	several := !quoted || raw == `"$@"` || strings.HasPrefix(raw, `"${@`) || strings.Contains(raw, "[@]")
	found, cut := false, false
	for _, value := range expand(unquote(raw), in.values, 0, &cut) {
		fields := []string{value}
		if several {
			fields = strings.Fields(value)
			found = found || len(fields) == 0 || strings.HasPrefix(value, wildcard) && !strings.Contains(value, "/")
		}
		for _, field := range fields {
			if len(field) < 2 || field[0] != '-' && field[0] != '+' {
				continue
			}
			found = true
			options.command = options.command || field[0] == '-' && field[1] != '-' && strings.Contains(field, "c")
			options.argument = options.argument || field[1] != '-' && strings.ContainsAny(field, "oO")
		}
	}
	return options, found || cut
}
