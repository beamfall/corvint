// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// This file finds the source commands that no literal command word shows
// (NSA-V0-820 to NSA-V0-827): text a builtin runs as commands, a command word an
// expansion gives, a shell that reads its script from a pipe or a device, and
// text that arithmetic evaluates again. Each rule only adds commands to scan,
// an edge or a hold.

// textCommands run a file, or text, in the shell itself.
var textCommands = map[string]bool{".": true, "source": true, "eval": true, "trap": true, "alias": true}

// evaluatedOperands returns the operands of a builtin that the shell runs as
// commands: those of eval, joined as eval joins them, the action of trap and
// the value of each alias (NSA-V0-820).
func evaluatedOperands(word string, args []string) []string {
	if len(args) != 0 && unquote(args[0]) == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return nil
	}
	switch word {
	case "eval":
		return []string{strings.Join(args, " ")}
	case "trap":
		if action := unquote(args[0]); len(args) == 1 || action == "" || action[0] == '-' {
			return nil
		}
		return args[:1]
	case "alias":
		var values []string
		for _, arg := range args {
			if _, value, ok := strings.Cut(arg, "="); ok {
				values = append(values, value)
			}
		}
		return values
	}
	return nil
}

// aliasRunsText reports an alias of a command that runs the words after it as text or
// as a script (`alias z=eval`, `alias z='bash -c'`).
func aliasRunsText(word string, args []string) bool {
	return word == "alias" && slices.ContainsFunc(evaluatedOperands(word, args), func(raw string) bool {
		first, rest := commandWord(strings.Fields(unquote(raw)))
		return len(dropFlags(rest)) == 0 && (textCommands[first] || shells[path.Base(first)])
	})
}

// evaluatesNames are the commands that evaluate the subscript of a name they
// are given, whose quoted substitutions then run.
var evaluatesNames = map[string]bool{
	"let": true, "declare": true, "typeset": true, "local": true, "readonly": true, "export": true, "unset": true,
	"read": true, "printf": true, "test": true, "[": true, "[[": true, "mapfile": true, "readarray": true, "getopts": true, "wait": true,
}

// quotedSubstitution matches a subscript with a command substitution.
var quotedSubstitution = regexp.MustCompile("(?s)[A-Za-z0-9_]\\[.*(?:\\$\\(|`)")

// evaluatedSubstitutions returns the commands in the quoted subscripts of a
// command's words: `let 'a[$(. x)]=1'` runs one, and so does arithmetic that
// reads a variable with such text, which is why the value of every assignment
// is read, whatever uses it (NSA-V0-821).
//
// A function of the file may pass its operands on to one, so its operands are read.
func evaluatedSubstitutions(words []string, functions map[string]int) []command {
	var found []command
	names := false
	for _, raw := range words {
		text := raw
		if match := assignment.FindString(raw); match != "" {
			text = raw[len(match):]
		} else if !names {
			_, own := functions[raw]
			names = own || evaluatesNames[unquote(raw)]
			continue
		}
		if !strings.ContainsAny(raw, `'\`) {
			continue // the lexer read its substitutions
		}
		for _, value := range []string{unquote(raw), unquote(text)} {
			if !quotedSubstitution.MatchString(value) {
				continue
			}
			out := newScript()
			lexer := &lexer{out: &out, meter: &meter{limit: workPerByte*len(value) + workFloor}}
			lexer.substitutions(value, false)
			if found = append(found, out.commands...); out.incomplete {
				found = append(found, command{words: []string{"."}, block: -1}) // holds
			}
			break
		}
	}
	return found
}

// unquotedExpansion matches a word that is expansions alone, none in quotes, which
// leaves no word when each is empty.
var unquotedExpansion = regexp.MustCompile("^(?:\\$\\{[^{}]*\\}|\\$[A-Za-z_][A-Za-z0-9_]*|\\$[0-9@*]|\\$\\([^()]*\\)|`[^`]*`)+$")

// givenDefault matches an expansion that is never empty: one with a default or
// an error for an empty value.
var givenDefault = regexp.MustCompile(`\$\{[^{}:]*:[-=?][^{}]+\}`)

// neverEmpty are the parameters every shell sets.
var neverEmpty = map[string]bool{"$BASH": true, "${BASH}": true, "$SHELL": true, "${SHELL}": true, "$0": true, "${0}": true, "$PWD": true, "${PWD}": true, "$HOME": true, "${HOME}": true}

// quotedMembers matches a quoted list of words, which leaves none when it is empty.
var quotedMembers = regexp.MustCompile(`^"\$(?:@|\{@(?::[^{}]*)?\}|\{([A-Za-z_][A-Za-z0-9_]*)\[@\](?::[^{}]*|\+"\$\{[^{}]*\[@\]\}")?\})"$`)

// emptiedNames lists the names that may be empty where the file uses them, although
// variableValues lists no empty value: those it unsets, sets to nothing or sets without
// an assignment word, and those it assigns only where a condition, a loop or a function
// lets it.
func emptiedNames(commands []command) map[string]bool {
	emptied, always := map[string]bool{}, map[string]bool{}
	for name := range setNames(commands) {
		emptied[name] = true
	}
	for _, cmd := range commands {
		words := plainWords(cmd.words)
		for len(words) != 0 && testLeaders[words[0]] {
			words = words[1:]
		}
		if len(words) != 0 && words[0] == "unset" {
			for _, name := range words[1:] {
				emptied[unquote(name)] = true
			}
		}
		// `x=a cmd` sets x for cmd alone.
		prefix := slices.ContainsFunc(words, func(raw string) bool { return !assignment.MatchString(raw) }) && len(words) != 0 && !declarers[words[0]]
		if len(words) > 1 && (words[0] == "local" || words[0] == "declare" || words[0] == "typeset") {
			for _, raw := range words[1:] {
				emptied[raw] = emptied[raw] || shellName.MatchString(raw) // `local x`
			}
		}
		if len(words) > 2 && words[0] == "for" && slices.ContainsFunc(words[2:], func(raw string) bool { return unquote(raw) == "" }) {
			emptied[words[1]] = true
		}
		for index, raw := range words {
			match := assignment.FindStringSubmatch(raw)
			if match == nil {
				if index == 0 && declarers[raw] {
					continue
				}
				break
			}
			if value := unquote(raw[len(match[0]):]); match[3] == "" && (value == "" || strings.Trim(value, "() \t\n") == "") {
				emptied[match[1]] = true
			}
			if cmd.block == 0 && !cmd.inFunction && !cmd.substituted && !prefix && cmd.trail != "|" && cmd.trail != "&" && !slices.Contains([]string{"&&", "||", "|", "&"}, cmd.lead) {
				always[match[1]] = true
			} else if !always[match[1]] {
				emptied[match[1]] = true
			}
		}
	}
	return emptied
}

// mayLeaveNoWord reports a word that an empty value removes.
func mayLeaveNoWord(raw string, in *scope) bool {
	if match := quotedMembers.FindStringSubmatch(raw); match != nil {
		return match[1] == "" || in.emptied[match[1]] || len(in.values[match[1]]) == 0
	}
	if !unquotedExpansion.MatchString(raw) || givenDefault.MatchString(raw) || neverEmpty[raw] {
		return false
	}
	if names := referencedNames(raw); len(names) != 0 && !strings.Contains(raw, "(") && !slices.ContainsFunc(names, func(name string) bool { return !in.emptied[name] }) {
		return true
	}
	cut := false
	return slices.ContainsFunc(expand(raw, in.values, 0, &cut), func(value string) bool { return strings.Trim(value, wildcard+" \t\n") == "" }) || cut
}

// afterEmptyWords returns the commands that run when the expansions before them
// leave no word (`$e bash ./x.sh`): one for each such expansion that opens the
// command (NSA-V0-822).
func afterEmptyWords(words []string, in *scope) []invocation {
	var found []invocation
	for index, raw := range words {
		if assignment.MatchString(raw) || commandPrefixes[unquote(raw)] {
			continue
		}
		if !mayLeaveNoWord(raw, in) || index+1 == len(words) {
			break
		}
		word, args := commandWord(words[index+1:])
		found = append(found, invocation{word, args})
		if inner, rest, ok := wrapped(plainWords(words[index+1:])); ok && inner != word {
			found = append(found, invocation{inner, rest})
		}
	}
	return found
}

// givesSource reports a command word whose expansion the file gives a command that
// sources or runs text (`D=.; $D "$X"`, `a=(. "$X"); "${a[@]}"`), or a value that values
// marks as set by a command of the file. A value from outside the file is not reported:
// `"$@"` may run anything (NSA-V0-823).
func givesSource(word string, values map[string][]string) bool {
	if !strings.ContainsAny(word, "$`") {
		return false
	}
	if slices.Contains(values[""], setValue) && slices.ContainsFunc(referencedNames(word), func(name string) bool { return shellName.MatchString(name) && len(values[name]) == 0 }) {
		return true // a computed name may be this one
	}
	cut := false
	return slices.ContainsFunc(expand(word, values, 0, &cut), func(value string) bool {
		first, _ := commandWord(strings.Fields(value))
		return textCommands[first] || first == setValue
	})
}

// setValue stands in setElsewhere's values for one that a command of the file sets.
const setValue = "\x03"

// readValue stands there for one that a command reads from its input, or sets under a
// computed name. As a command word it is a value from outside the file, unless text of
// the file starts a line with a command that sources or runs text, which it may be
// (NSA-V0-823).
const readValue = "\x04"

// setNames lists the names a command sets without an assignment word (`read c`,
// `printf -v c`, `declare "c=x"`, `eval 'c=x'`), with the value that stands for what
// it sets. A name that is computed lists "".
func setNames(commands []command) map[string]string {
	names := map[string]string{}
	give := func(name, value string) {
		if names[name] != setValue {
			names[name] = value
		}
	}
	add := func(raw, value string) {
		name := unquote(raw)
		if at := strings.IndexByte(name, '['); at > 0 {
			name = name[:at]
		}
		if !shellName.MatchString(name) {
			name, value = "", readValue
		}
		give(name, value)
	}
	for _, cmd := range commands {
		word, args := commandWord(plainWords(cmd.words))
		switch {
		case word == "printf":
			if len(args) != 0 {
				if option := unquote(args[0]); option == "-v" && len(args) > 1 {
					add(args[1], setValue)
				} else if name, joined := strings.CutPrefix(option, "-v"); joined && name != "" {
					add(name, setValue)
				}
			}
		case word == "read" || word == "mapfile" || word == "readarray" || word == "getopts":
			for _, arg := range args {
				if value := unquote(arg); shellName.MatchString(value) || computed(arg) {
					add(arg, readValue)
				}
			}
		case declarers[word]:
			for _, arg := range args {
				if name, _, set := strings.Cut(unquote(arg), "="); set && !assignment.MatchString(arg) {
					add(strings.TrimSuffix(name, "+"), setValue)
				}
			}
		case word == "eval":
			for _, inner := range parse(unquote(strings.Join(args, " "))).commands {
				for _, raw := range inner.words {
					if match := assignment.FindStringSubmatch(raw); match != nil {
						give(match[1], setValue)
					} else if !declarers[raw] {
						break
					}
				}
			}
		}
	}
	return names
}

// setElsewhere returns the values of a file with the one of setNames for each name.
func setElsewhere(parsed script, values map[string][]string) map[string][]string {
	names := setNames(parsed.commands)
	out := maps.Clone(values)
	if len(names) == 0 {
		return out
	}
	given := givesInput(parsed)
	for name, value := range names {
		if given {
			value = setValue
		}
		out[name] = append(slices.Clone(values[name]), value)
	}
	if value := names[""]; value != "" {
		// Any name of the file may be the computed one.
		if given {
			value = setValue
		}
		for name, texts := range values {
			out[name] = append(slices.Clone(texts), value)
		}
	}
	return out
}

// givesInput reports text of the file that a command may read or set, the operands of
// echo, printf, a declaration and `<<<`, and each here-document, with a line that starts
// with a command that sources or runs text.
func givesInput(parsed script) bool {
	gives := func(text string) bool {
		for line := range strings.Lines(writtenEscapes.Replace(text)) {
			if first, _ := commandWord(strings.Fields(line)); textCommands[first] {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(parsed.documents, func(body document) bool { return gives(body.text) }) ||
		slices.ContainsFunc(parsed.commands, func(cmd command) bool {
			_, texts := redirected(cmd)
			if word, args := commandWord(plainWords(cmd.words)); word == "echo" || word == "printf" {
				texts = append(texts, args...)
			} else if declarers[word] {
				for _, arg := range args {
					_, value, _ := strings.Cut(unquote(arg), "=")
					texts = append(texts, value)
				}
			}
			return slices.ContainsFunc(texts, func(raw string) bool { return gives(unquote(raw)) })
		})
}

// expansionWord matches one braced expansion that runs no command.
var expansionWord = regexp.MustCompile("^\\$\\{[^()`]*\\}$")

// plainExpansion reports a value that, read as commands, is one expansion alone
// (`a=${a% *}`). It is an operand of the string that holds it as often as its
// command, and unknownCommand judges its place.
func plainExpansion(value script) bool {
	return len(value.commands) == 1 && len(value.commands[0].words) == 1 && expansionWord.MatchString(value.commands[0].words[0])
}

// builtText reports a command string that takes text from an expansion before
// the shell that runs it reads it.
func builtText(raw string) bool {
	var quote byte
	for at := 0; at < len(raw); at++ {
		switch c := raw[at]; {
		case quote == '\'':
			if c == quote {
				quote = 0
			}
		case c == '\\':
			at++
		case c == '$' || c == '`':
			if quote != 0 || c == '`' || at+1 == len(raw) || raw[at+1] != '\'' {
				return true
			}
			// `$'...'` expands nothing. Its escaped quotes end no string.
			for at += 2; at < len(raw) && raw[at] != '\''; at++ {
				if raw[at] == '\\' {
					at++
				}
			}
		case c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		}
	}
	return false
}

// unknownCommand reports a command string in which the shell that builds it
// expands a whole command to text the file does not fix (`bash -c "$1"`,
// `eval "$(cat f)"`), so that it may be a source command. An unknown part inside
// a command word, or among its operands, is not reported (NSA-V0-824).
//
// A bound that cuts the values leaves an unknown one in their place, so it is read
// where it stands.
func unknownCommand(raw string, values map[string][]string) bool {
	return unknownText(unquote(raw), values)
}

// givenName matches a plain expansion of a name or an argument.
var givenName = regexp.MustCompile(`^\$(?:\{([A-Za-z_][A-Za-z0-9_]*|[0-9@*]+)\}|([A-Za-z_][A-Za-z0-9_]*|[0-9@*]))`)

// unknownInside is unknownCommand for a substitution that the string itself runs, whose
// command the shell that builds it gives (`eval "x=\$($1)"`).
func unknownInside(raw string, values map[string][]string) bool {
	if !strings.Contains(raw, "\\$(") && !strings.Contains(raw, "\\`") {
		return false
	}
	var out strings.Builder
	quoted := false
	for at := 0; at < len(raw); at++ {
		match := givenName.FindStringSubmatch(raw[at:min(len(raw), at+256)])
		switch {
		case quoted || raw[at] == '\'' && !strings.HasPrefix(raw, "\""):
			quoted = quoted != (raw[at] == '\'')
		case raw[at] == '\\' && at+1 < len(raw):
			out.WriteByte(raw[at])
			at++
		case strings.HasPrefix(raw[at:], "$("):
			// The shell that builds the string runs this one.
			depth := 0
			for ; at < len(raw); at++ {
				if raw[at] == '(' {
					depth++
				} else if raw[at] == ')' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			out.WriteString(":")
			continue
		case match != nil && len(values[match[1]+match[2]]) == 0:
			out.WriteString("$_")
			at += len(match[0]) - 1
			continue
		}
		out.WriteByte(raw[at])
	}
	return slices.ContainsFunc(parse(unquote(out.String())).commands, func(cmd command) bool {
		word, _ := commandWord(plainWords(cmd.words))
		return cmd.substituted && word != "" && strings.ReplaceAll(word, "$_", "") == ""
	})
}

// unknownText is unknownCommand for text whose quotes the shell that builds it keeps.
func unknownText(text string, values map[string][]string) bool {
	cut := false
	return slices.ContainsFunc(expand(text, values, 0, &cut), func(value string) bool {
		return slices.ContainsFunc(parse(strings.NewReplacer(wildcard, "$_", setValue, "$_", readValue, "$_").Replace(value)).commands, func(cmd command) bool {
			word, _ := commandWord(plainWords(cmd.words))
			return word != "" && strings.ReplaceAll(word, "$_", "") == ""
		})
	})
}

// inputDevices name what a command reads on a descriptor.
var inputDevices = regexp.MustCompile(`^/(?:dev/stdin|dev/fd/|proc/[^/]+/fd/)`)

// readsStream reports a script operand that names no file: a process
// substitution or a descriptor (NSA-V0-825).
func readsStream(target string) bool {
	return processOutput(target) || inputDevices.MatchString(target)
}

// processOutput reports a process substitution.
func processOutput(target string) bool {
	return strings.HasPrefix(target, "<(") || strings.HasPrefix(target, "=(")
}

// standardInput are the spellings of descriptor 0.
var standardInput = map[string]bool{"/dev/stdin": true, "/dev/fd/0": true, "/proc/self/fd/0": true}

// redirected returns the operands of a command's reading redirections, those of
// here-strings apart.
func redirected(cmd command) (files, texts []string) {
	for at, word := range cmd.words {
		if word != redirect || at+1 >= len(cmd.words) || slices.Contains(cmd.outputs, at+1) {
			continue
		}
		if slices.Contains(cmd.here, at+1) {
			texts = append(texts, cmd.words[at+1])
		} else {
			files = append(files, cmd.words[at+1])
		}
	}
	return files, texts
}

// plainFormat matches a printf format that writes each operand as it is.
var plainFormat = regexp.MustCompile(`^(?:%[sb](?:\\n| )?)+$`)

// writtenEscapes are the escapes that echo and printf, and double quotes, read in a
// way pipedText follows.
var writtenEscapes = strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `\"`, `\$`, `\$`, "\\`", "\\`")

// formatVerb matches one verb of a plainFormat and what it writes after the operand.
var formatVerb = regexp.MustCompile(`%[sb](\\n| )?`)

// printed returns what printf writes for a plainFormat, which it uses again while
// operands remain, so that `printf %s sou 'rce x'` writes one word.
func printed(format string, operands []string) string {
	verbs := formatVerb.FindAllStringSubmatch(format, -1)
	var out strings.Builder
	for index, operand := range operands {
		out.WriteString(operand)
		switch verbs[index%len(verbs)][1] {
		case " ":
			out.WriteByte(' ')
		case `\n`:
			out.WriteByte('\n')
		}
	}
	return out.String()
}

// pipedText returns what a shell reads from the command before it in a pipe:
// the command strings that echo or printf write, and the files that cat does.
// ok is false for any other output, which the file does not show: another
// command's, a format that builds text, and an escape not read here.
func pipedText(commands []command, index int) (texts, files []string, ok bool) {
	if index == 0 || commands[index-1].trail != "|" {
		return nil, nil, false
	}
	word, args := commandWord(plainWords(commands[index-1].words))
	operands := dropFlags(args)
	if len(operands) == 0 {
		return nil, nil, false
	}
	switch path.Base(word) {
	case "echo":
		texts = []string{strings.Join(operands, " ")}
	case "printf":
		if format := unquote(operands[0]); plainFormat.MatchString(format) {
			operands = []string{printed(format, operands[1:])}
		} else if strings.Contains(format, "%") {
			return nil, nil, false
		}
		texts = operands
	case "cat":
		return nil, operands, len(operands) == len(args)
	default:
		return nil, nil, false
	}
	for _, text := range slices.Clone(texts) {
		if !strings.Contains(text, `\`) {
			continue
		}
		// Some shells keep the escapes of a plain echo, so both are read.
		written := writtenEscapes.Replace(text)
		if strings.ContainsAny(strings.NewReplacer(`\"`, "", `\$`, "", "\\`", "").Replace(written), `\`) {
			return nil, nil, false
		}
		texts = append(texts, written)
	}
	return texts, nil, true
}

// joinedExpansions matches the expansions that end a word.
var joinedExpansions = regexp.MustCompile("(?:\\$\\{[^{}]*\\}|\\$[A-Za-z_][A-Za-z0-9_]*|\\$[0-9@*]|\\$\\([^()]*\\)|`[^`]*`)+$")

// withoutJoined returns a script operand without the expansions joined to its
// end, which are empty when it names the script (`bash x.sh$x`), or "" when it
// names none that way (NSA-V0-826).
func withoutJoined(target string) string {
	at := joinedExpansions.FindStringIndex(target)
	if at == nil || !hasAnySuffix(target[:at[0]], Suffixes) {
		return ""
	}
	return target[:at[0]]
}

// bashShebang matches the first line of a script that a shell with `$'...'`
// runs, unless its caller names another one.
var bashShebang = regexp.MustCompile(`^#![^\n]*\b(?:bash|zsh|ksh)\b`)

// positionalOperand matches a command string that is one argument of the function
// around it.
var positionalOperand = regexp.MustCompile(`^"\$\{?([1-9])\}?"$`)

// functionCalls holds, for one file, what calledWith asks of each of its functions.
type functionCalls struct {
	// around names the innermost function that holds each command.
	around []string
	calls  map[string][]int
	// refused marks a function that may be called by a name or a string this does
	// not read, or that changes its arguments.
	refused map[string]bool
	read    map[string]bool // functions and arguments whose operands were read
}

// callsOf reads the functions of parsed and their calls once.
func callsOf(parsed script) *functionCalls {
	found := &functionCalls{around: make([]string, len(parsed.commands)), calls: map[string][]int{}, refused: map[string]bool{}, read: map[string]bool{}}
	starts := make([]int, len(parsed.commands))
	for _, function := range slices.Sorted(maps.Keys(parsed.bodies)) {
		start, end, ok := functionCommands(parsed, function)
		for at := start; ok && at < end; at++ {
			if found.around[at] == "" || start > starts[at] {
				found.around[at], starts[at] = function, start
			}
		}
	}
	mention := func(text string) {
		for _, name := range functionName.FindAllString(text, -1) {
			if parsed.definitions[name] != 0 {
				found.refused[name] = true
			}
		}
	}
	for _, text := range parsed.data {
		mention(text)
	}
	for position, cmd := range parsed.commands {
		word, _ := commandWord(plainWords(cmd.words))
		if word == "set" || word == "shift" {
			found.refused[found.around[position]] = true
		}
		if parsed.definitions[word] != 0 {
			found.calls[word] = append(found.calls[word], position)
		}
		for _, other := range cmd.words {
			if parsed.definitions[word] == 0 || unquote(other) != word {
				mention(withoutSubstitutions(other))
			}
		}
	}
	return found
}

// functionName matches the words of a text that may name a function.
var functionName = regexp.MustCompile(`[A-Za-z0-9_:.-]+`)

// calledWith returns what a function runs as the command string raw, one of its
// arguments (`wait_for() { while eval "$1"; ...`): the operand each call of the file
// gives it, or none when they were read before. ok is false when a call may come from
// elsewhere, when the function may change its arguments, or when a call's words cannot
// be counted (NSA-V0-824).
func (f *functionCalls) calledWith(parsed script, index int, raw string) (operands []string, ok bool) {
	match := positionalOperand.FindStringSubmatch(raw)
	if match == nil || index >= len(f.around) {
		return nil, false
	}
	name, at := f.around[index], int(match[1][0]-'1')
	if name == "" || f.refused[name] || parsed.definitions[name] != 1 {
		return nil, false
	}
	key := name + " " + match[1]
	if f.read[key] {
		return nil, true
	}
	for _, position := range f.calls[name] {
		_, args := commandWord(plainWords(parsed.commands[position].words))
		if slices.ContainsFunc(args[:min(at+1, len(args))], func(arg string) bool { return !oneWord(arg) }) {
			return nil, false
		}
		if at < len(args) {
			operands = append(operands, args[at])
		}
	}
	f.read[key] = len(operands) != 0
	return operands, len(operands) != 0
}

// oneWord reports an operand that is one word whatever its expansions give.
func oneWord(raw string) bool {
	quoted := false
	for at := 0; at < len(raw); at++ {
		switch c := raw[at]; {
		case c == '\\':
			at++
		case c == '"':
			quoted = !quoted
		case c == '\'' && !quoted:
			end := strings.IndexByte(raw[at+1:], '\'')
			if end < 0 {
				return false
			}
			at += end + 1
		case quoted && c == '@', !quoted && strings.IndexByte("$`*?[{~<>", c) >= 0:
			return false
		}
	}
	return !quoted
}

// ownDefault matches a value that is another variable's or its default.
var ownDefault = regexp.MustCompile(`(?s)^\$\{([A-Za-z_][A-Za-z0-9_]*):?-(.*)\}$`)

// withDefaults returns values with each one that takes the default of a name the
// file never sets as that default (`cmd=${CMD:-make vet}`): only the environment can
// replace it, as it can replace the `cmd` of a plain `$cmd` (NSA-V0-824).
func withDefaults(values map[string][]string) map[string][]string {
	out := make(map[string][]string, len(values))
	for name, given := range values {
		list := make([]string, len(given))
		for index, value := range given {
			if match := ownDefault.FindStringSubmatch(value); match != nil && len(values[match[1]]) == 0 {
				value = unquote(match[2])
			}
			list[index] = value
		}
		out[name] = list
	}
	return out
}

// evaluatedText is one string that readText reads.
type evaluatedText struct {
	raw string
	in  *scope
	own bool
}

// firstWords returns values in which a name that is added to (`O="$O -a"`) stands for
// nothing or an unknown word in its own value. A command word starts the same way, and
// its values do not multiply.
func firstWords(values map[string][]string) map[string][]string {
	out := make(map[string][]string, len(values))
	for name, given := range values {
		out[name] = given
		if !shellName.MatchString(name) {
			continue
		}
		var list []string
		for index, value := range given {
			rest := withoutSelf(value, name)
			if rest == value {
				if list != nil {
					list = append(list, value)
				}
				continue
			}
			if list == nil {
				list = slices.Clone(given[:index])
			}
			list = append(list, rest, wildcard+rest)
		}
		if list != nil {
			out[name] = list
		}
	}
	return out
}

// withoutSelf returns value without its plain expansions of name, each `${name:+x}` and
// the operator of each `${name:-x}`.
func withoutSelf(value, name string) string {
	if !strings.Contains(value, name) {
		return value
	}
	var out strings.Builder
	for at := 0; at < len(value); at++ {
		rest, braced := strings.CutPrefix(value[at:], "${"+name)
		if braced {
			inner, _, closed := strings.Cut(rest, "}")
			if closed && !strings.ContainsAny(inner, "{") {
				operator := strings.TrimPrefix(inner, ":")
				if operator == "" || operator[0] == '+' || operator[0] == '-' {
					if operator != "" && operator[0] == '-' {
						out.WriteString(operator[1:])
					}
					at += len("${"+name) + len(inner)
					continue
				}
			}
		} else if rest, plain := strings.CutPrefix(value[at:], "$"+name); plain && (rest == "" || !isNameByte(rest[0])) {
			at += len(name)
			continue
		}
		out.WriteByte(value[at])
	}
	return out.String()
}

func isNameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// maxEvaluatedText bounds the text that command strings give one file, beside
// maxWrittenText times its size. Text past it holds the file.
const maxEvaluatedText = 1 << 16

// setValues is values with the names that commands of the file set, where the scope
// knows them.
func (s *scope) setValues() map[string][]string {
	if s.set != nil {
		return s.set
	}
	return s.values
}
