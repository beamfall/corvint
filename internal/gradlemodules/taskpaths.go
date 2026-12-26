// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// taskCall takes a task by its path.
	taskCall = wordSet(`dependsOn finalizedBy mustRunAfter shouldRunAfter named getByName findByName findByPath getByPath`)
	// comparingCall only tests or cuts text by the literal it takes.
	comparingCall = wordSet(`
		startsWith endsWith split contains equals removePrefix removeSuffix indexOf lastIndexOf
		substringBefore substringBeforeLast substringAfter substringAfterLast`)
	// ownTaskPath is a task of the module the build file configures.
	ownTaskPath = regexp.MustCompile(`^\$\{(?:project\s*\.\s*)?path\}:[\w.-]+$`)
	// wholeTemplate is a path held in one name: ":$requested".
	wholeTemplate = regexp.MustCompile(`^:\$\w+$`)
	escapedColon  = regexp.MustCompile(`(?i)\\u003a`)
	valueBefore   = regexp.MustCompile(`\bva[lr]\s+([A-Za-z_]\w*)[^\n;={}]*=[^\n;{}]*$`)
)

// taskPaths returns the projects the project and task paths in build name
// (":core:jar", or "sub:jar" in a task call of module), and the first path
// literal whose value it cannot tell: one that is a template, or is joined
// to more text, and could name any project (GMS-V0-004). A module of "" is a
// root block that configures other projects, where "sub:jar" means a different
// task in each of them, so a relative path there is one it cannot tell. So is
// a task call's path that names no included module.
func taskPaths(build, module string, dirs map[string]string) (targets []string, unknown string) {
	literals := scanLiterals(build)
	for _, span := range literals.spans {
		text := strings.Trim(build[span[0]:span[1]], `"'`)
		if escapedColon.MatchString(text) {
			return nil, text
		}
		if !strings.Contains(text, ":") || strings.ContainsAny(text, " \t\n/") || ownTaskPath.MatchString(text) {
			continue
		}
		before, after := strings.TrimSpace(build[:span[0]]), strings.TrimSpace(build[span[1]:])
		call := ""
		if opener := enclosingOpener(literals, span[0]); opener >= 0 && build[opener] == '(' {
			if m := trailingName().FindStringSubmatch(nameTail(build[:opener])); m != nil {
				call = m[1]
			}
		}
		if comparingCall[call] || strings.HasSuffix(before, "==") || strings.HasSuffix(before, "!=") ||
			strings.HasPrefix(after, "==") || strings.HasPrefix(after, "!=") {
			continue
		}
		if text == ":" || strings.ContainsAny(text, "$%") || joined(build[:span[0]], build[span[1]:]) || joinedOperand(build, span[0], span[1]) {
			// "androidx.core:core:$version" is a dependency's coordinates,
			// "fixtures:$task" a task of a nested module.
			first, _, _ := strings.Cut(text, ":")
			if !strings.ContainsAny(text[:1], ":$%") && !taskCall[call] && !namesModule(strings.TrimSuffix(module, ":")+":"+first, dirs) {
				continue
			}
			// val t = ":$requested" names a task only where a task call
			// takes t.
			if m := valueBefore.FindStringSubmatch(build[:span[0]]); m != nil && !taskCall[call] && wholeTemplate.MatchString(text) && !passedToTaskCall(build, m[1]) {
				continue
			}
			return nil, text
		}
		if !strings.HasPrefix(text, ":") {
			// val gen = "fixtures:gen" can reach a task call under its name.
			first, _, _ := strings.Cut(text, ":")
			if module == "" {
				if taskCall[call] || namesNested(first, dirs) {
					return nil, text
				}
				continue
			}
			own := strings.TrimSuffix(module, ":") + ":"
			if !taskCall[call] && !namesModule(own+first, dirs) {
				continue
			}
			text = own + text
		} else if first, _, _ := strings.Cut(text[1:], ":"); taskCall[call] && !namesModule(":"+first, dirs) {
			// ":gate" is a root task, which can depend on any module.
			return nil, text
		}
		if _, ok := dirs[text[:strings.LastIndexByte(text, ':')]]; taskCall[call] && !ok {
			return nil, text
		}
		found := false
		for at := text; at != ""; at = at[:strings.LastIndexByte(at, ':')] {
			if _, ok := dirs[at]; ok {
				found = true
				if at != module {
					targets = append(targets, at)
				}
				break
			}
		}
		// ":jar" outside a task call can end a path made elsewhere.
		if !found {
			return nil, text
		}
	}
	return targets, ""
}

// namesModule reports whether path is an included module or a parent of one.
func namesModule(path string, dirs map[string]string) bool {
	for module := range dirs {
		if module == path || strings.HasPrefix(module, path+":") {
			return true
		}
	}
	return false
}

// namesNested reports whether name is one part of an included module's path.
func namesNested(name string, dirs map[string]string) bool {
	for module := range dirs {
		if slices.Contains(strings.Split(module, ":"), name) {
			return true
		}
	}
	return false
}

// ownTask is a task of the project a build file configures.
const ownTask = `tasks\s*\.\s*(?:(?:named|register|getByName|create)\s*(?:<[^>\n]*>)?\s*\(\s*"[^":$\\\n]*"[^()"]*\)|withType\s*<[^>\n]*>(?:\s*\(\s*\))?|[A-Za-z_]\w*)`

var (
	anyDeclaration = regexp.MustCompile(`\b(?:va[lr]|def|fun|[A-Z]\w*(?:<[^>\n]*>)?)\s+(?:<[^>\n]*>\s*)?(?:[A-Z]\w*(?:<[^>\n]*>)?\??\.)?([A-Za-z_]\w*)`)
	assignedName   = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*\+?=[^=]`)
	destructured   = regexp.MustCompile(`\bva[lr]\s*\(([^)]*)\)`)
	usedName       = regexp.MustCompile(`[A-Za-z_]\w*`)
	// rootTask is a root task reached from another project's block, which can
	// depend on any module.
	rootTask  = regexp.MustCompile(`\brootProject\b\s*(?:\??\.\s*(?:tasks|getTasks)\b|[^\s.?])`)
	valueless = regexp.MustCompile(`^\s*(?:tasks|subprojects|allprojects)\b`)
	// ownBlock is a statement that is itself a block on other projects, and
	// otherProjects is any use of them.
	ownBlock      = regexp.MustCompile(`^\s*(?:subprojects|allprojects|gradle\s*\.\s*(?:lifecycle\s*\.\s*)?(?:beforeProject|afterProject|projectsLoaded|projectsEvaluated))\b`)
	otherProjects = regexp.MustCompile(`\b(?:subprojects|allprojects|getSubprojects|getAllprojects|childProjects|project|configure|beforeProject|afterProject|projectsLoaded|projectsEvaluated)\b`)
	// valueWrite puts something into the value group 1 names.
	valueWrite = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*(?:\??\.\s*(?:add|addAll|put|putAll|set|plusAssign|addLast|addFirst|append|getOrPut|computeIfAbsent)\b|\[[^\]\n]*\]\s*\+?=[^=]|\+?=[^=])`)
	// anyTask is a use of a project's tasks.
	anyTask = regexp.MustCompile(`\b(?:tasks|getTasks|task|Task|registering|creating|existing|getting)\b`)
	// extraProperty is a value a root build file gives every project, and
	// extraComparison only tests one.
	extraProperty   = regexp.MustCompile(`\b(?:extra|ext|setProperty)\b`)
	extraComparison = regexp.MustCompile(`\bextra\s*\[[^\]\n]*\]\s*[!=]=`)
	// orderCall takes tasks, by path or by value.
	orderCall = regexp.MustCompile(`\b(?:dependsOn|setDependsOn|finalizedBy|setFinalizedBy|mustRunAfter|setMustRunAfter|shouldRunAfter|setShouldRunAfter|getByPath|findByPath)\b\s*\(?`)
	// taskArgument is one argument unplacedTask can place; group 1 is a name.
	taskArgument = regexp.MustCompile(`^(?:"[^"$\\\n]*"|` + ownTask + `|([A-Za-z_]\w*))\s*(?:,|$)`)
	matchingCall = regexp.MustCompile(`^\.\s*matching\s*\{`)
	taskValue    = regexp.MustCompile(`^(?:"[^"$\\\n]*"|` + ownTask + `)`)
	taskDelegate = regexp.MustCompile(`^tasks\s*\.\s*(?:registering|existing|creating|getting)\b(?:\s*\([^()"]*\))?`)
)

// withDeclarations returns text and every top-level statement of build that
// mentions a name text uses and build declares, directly or through another
// such statement. It gives a block that uses gen the val gen = ":core:jar"
// that stands outside it.
func withDeclarations(build, text string) string {
	statements := []string{}
	declared := map[string]bool{}
	for at := 0; at < len(build); {
		end := max(expressionEnd(build, at), at+1)
		statement := build[at:end]
		at = end
		statements = append(statements, statement)
		code := codeOnly(statement)
		visible := code
		if ownBlock.MatchString(code) || !otherProjects.MatchString(code) {
			// A name declared inside a block is not visible outside it, so
			// it counts only when the block holds the subprojects block too.
			visible = outerCode(code)
		}
		for _, m := range anyDeclaration.FindAllStringSubmatch(visible, -1) {
			declared[m[1]] = true
		}
		for _, m := range destructured.FindAllStringSubmatch(code, -1) {
			for _, name := range usedName.FindAllString(m[1], -1) {
				declared[name] = true
			}
		}
		if m := assignedName.FindStringSubmatch(code); m != nil {
			declared[m[1]] = true
		}
	}
	taken := make([]bool, len(statements))
	seen := map[string]bool{}
	out := text
	for pending := text; pending != ""; {
		added := map[string]bool{}
		for _, name := range usedName.FindAllString(codeOnly(pending), -1) {
			if declared[name] && !seen[name] {
				seen[name], added[name] = true, true
			}
		}
		pending = ""
		if len(added) == 0 {
			break
		}
		for i, statement := range statements {
			if taken[i] || !mentions(codeOnly(statement), added) {
				continue
			}
			taken[i] = true
			pending += statement + "\n"
		}
		out += "\n" + pending
	}
	return out
}

// outerCode returns code with everything inside brackets blanked.
func outerCode(code string) string {
	out := []byte(code)
	depth := 0
	for i, c := range out {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		default:
			if depth > 0 {
				out[i] = ' '
			}
		}
	}
	return string(out)
}

// takesRootTask reports whether blocks uses a value of build that can hold a
// task. A statement on tasks itself, tasks.register("x") { ... }, or a
// subprojects block gives no other statement a value unless it writes to one
// declared outside it.
func takesRootTask(build, blocks string) bool {
	values := ""
	for at := 0; at < len(build); {
		end := max(expressionEnd(build, at), at+1)
		if !valueless.MatchString(build[at:end]) || writesDeclared(build, build[at:end]) {
			values += build[at:end] + "\n"
		}
		at = end
	}
	return anyTask.MatchString(codeOnly(strings.TrimPrefix(withDeclarations(values, blocks), blocks)))
}

// writesDeclared reports whether block writes to a value that build declares
// outside it.
func writesDeclared(build, block string) bool {
	outside := strings.Replace(build, block, "", 1)
	for _, m := range valueWrite.FindAllStringSubmatch(codeOnly(block), -1) {
		if compiled(`\bva[lr]\s+` + regexp.QuoteMeta(m[1]) + `\b`).MatchString(outside) {
			return true
		}
	}
	return false
}

func mentions(text string, names map[string]bool) bool {
	for _, name := range usedName.FindAllString(text, -1) {
		if names[name] {
			return true
		}
	}
	return false
}

// sharesTaskPath reports whether build puts a project or task path into a
// property that other projects can read.
func sharesTaskPath(build string, dirs map[string]string) bool {
	for at := 0; at < len(build); {
		end := max(expressionEnd(build, at), at+1)
		statement := build[at:end]
		at = end
		if !extraProperty.MatchString(extraComparison.ReplaceAllString(statement, "")) {
			continue
		}
		if targets, unknown := taskPaths(withDeclarations(build, statement), "", dirs); unknown != "" || len(targets) > 0 {
			return true
		}
	}
	return false
}

// unplacedTask reports whether a dependsOn or similar call in text takes
// anything other than a literal, a task of the same project, or a value of
// build that is only ever one of those. A property, a variable written later
// or a parameter can name any module's task.
func unplacedTask(build, text string) bool {
	code := codeOnly(text)
	for _, m := range orderCall.FindAllStringIndex(text, -1) {
		if code[m[0]] != text[m[0]] {
			continue
		}
		arguments := text[m[1]:]
		if text[m[1]-1] != '(' {
			return true
		}
		end := closerOf(arguments)
		if end < 0 {
			return true
		}
		for arguments = strings.TrimSpace(arguments[:end]); arguments != ""; {
			m := taskArgument.FindStringSubmatch(arguments)
			if m == nil || m[1] != "" && !placedTask(build, m[1]) {
				return true
			}
			arguments = strings.TrimSpace(arguments[len(m[0]):])
		}
	}
	return false
}

// placedTask reports whether every value build binds to name is a val made
// from a literal or a task of the same project, and whether each dependsOn or
// similar call that takes name sees one of those values.
func placedTask(build, name string) bool {
	if kotlinWords[name] || plainNames[name] || pathNames[name] {
		// it, and a member of the block's receiver, hide a val of the name.
		return false
	}
	declaration := compiled(`\bval\s+` + regexp.QuoteMeta(name) + `\b(?:\s*:\s*[A-Z][\w.<>?]*)?(\s*=\s*|\s+by\s+)`)
	declared := declaration.FindAllStringSubmatchIndex(build, -1)
	if len(declared) == 0 {
		return false
	}
	starts := map[int]bool{}
	for _, m := range declared {
		value := build[m[1]:]
		value = value[:expressionEnd(value, 0)]
		source := taskValue
		if strings.Contains(build[m[2]:m[3]], "by") {
			source = taskDelegate
		}
		made := source.FindString(value)
		rest := strings.TrimSpace(value[len(made):])
		// matching only filters the tasks it is called on.
		rest = matchingCall.ReplaceAllString(rest, "{")
		if strings.HasPrefix(rest, "{") {
			end := closerOf(rest[1:])
			if end < 0 {
				return false
			}
			rest = strings.TrimSpace(rest[end+2:])
		}
		if made == "" || rest != "" {
			return false
		}
		starts[m[0]] = true
	}
	code := codeOnly(build)
	return !boundElsewhere(code, name, starts) && seenByOrderCalls(build, name, starts)
}

// boundElsewhere reports whether code binds name anywhere but at starts: a
// parameter, a later write, a loop or a destructured value can hold another
// value.
func boundElsewhere(code, name string, starts map[int]bool) bool {
	quoted := regexp.QuoteMeta(name)
	binding := compiled(`\b(?:va[lr]|def|fun|object|class)\s+` + quoted + `\b|\b` + quoted + `\b\s*(?:->|:(?:[^:]|$)|[-+]?=[^=])`)
	for _, m := range binding.FindAllStringIndex(code, -1) {
		if !starts[m[0]] {
			return true
		}
	}
	for _, m := range declaredGroup.FindAllStringSubmatch(code, -1) {
		if slices.Contains(nameToken.FindAllString(strings.Join(m[1:], " "), -1), name) {
			return true
		}
	}
	return false
}

// seenByOrderCalls reports whether each dependsOn or similar call in build that
// takes name comes after one of the declarations at starts, inside its block,
// with only blocks in between that taskBlock knows.
func seenByOrderCalls(build, name string, starts map[int]bool) bool {
	code := blankStrings(build)
	use := compiled(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, m := range orderCall.FindAllStringIndex(codeOnly(build), -1) {
		end := closerOf(code[m[1]:])
		if end < 0 || code[m[0]] == ' ' {
			// A call in a template has blocks this reader does not follow.
			return false
		}
		for _, u := range use.FindAllStringIndex(code[m[1]:m[1]+end], -1) {
			around, seen := openBlocks(code, m[1]+u[0]), false
			for start := range starts {
				outer := openBlocks(code, start)
				if start < m[0] && len(outer) <= len(around) && slices.Equal(outer, around[:len(outer)]) &&
					!slices.ContainsFunc(around[len(outer):], func(brace int) bool { return !taskBlock(code, brace) }) {
					seen = true
				}
			}
			if !seen {
				return false
			}
		}
	}
	return true
}

// openBlocks returns the index of every { in code still open at the index at,
// outermost first.
func openBlocks(code string, at int) []int {
	open := []int{}
	for i, c := range code[:at] {
		switch {
		case c == '{':
			open = append(open, i)
		case c == '}' && len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	return open
}

var (
	// callBrackets is an innermost (...) or <...> of a call.
	callBrackets = regexp.MustCompile(`\([^()]*\)|<[^<>\n]*>`)
	// taskBlockCall ends the text before a { whose block has no receiver, or
	// has a task or a project for one. with, apply and run take any receiver,
	// whose members can hide a val.
	taskBlockCall = regexp.MustCompile(`(?:^|[^.\w])(?:(?:\w+\s*\.\s*)*(?:subprojects|allprojects|afterEvaluate|projectsEvaluated|whenReady|withPlugin|withId|doFirst|doLast)|(?:\w+\s*\.\s*)*tasks(?:\s*\.\s*\w+)*?\s*\.\s*(?:named|register|registering|existing|creating|getting|getByName|create|withType|matching|configureEach|all)|if|else|for|while)\s*$`)
)

// taskBlock reports whether the block that opens at brace is one whose
// receiver taskBlockCall knows.
func taskBlock(code string, brace int) bool {
	before := code[:brace]
	for {
		next := callBrackets.ReplaceAllString(before, "")
		if next == before {
			return taskBlockCall.MatchString(before)
		}
		before = next
	}
}

// passedToTaskCall reports whether a task call's arguments use name, or
// another value is made from it.
func passedToTaskCall(build, name string) bool {
	use := compiled(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, at := range use.FindAllStringIndex(build, -1) {
		line := build[strings.LastIndexByte(build[:at[0]], '\n')+1:]
		line, _, _ = strings.Cut(line, "\n")
		declares := valueBefore.MatchString(build[:at[0]])
		if declares || !strings.Contains(line, name+" ==") && !strings.Contains(line, "val "+name+" ") {
			return true
		}
	}
	return false
}

var (
	ownDir = regexp.MustCompile(`\b(?:projectDir|projectDirectory|getProjectDir(?:ectory)?)\b`)
	// belowDir is what follows a directory that only starts a longer path.
	// The path calls check those paths themselves.
	belowDir = regexp.MustCompile(`^(?:\s*\??\.\s*(?:asFile\b|(?:get|getAsFile|toPath)\s*\(\s*\)))*(?:\s*\??\.\s*(?:resolve|file|dir)\s*\(|\}?/\w|\s*,\s*["'])`)
)

// usesOwnDir reports whether build uses its project directory as a whole,
// and so can walk or copy the modules nested in it.
func usesOwnDir(build string) bool {
	for _, at := range ownDir.FindAllStringIndex(build, -1) {
		if !belowDir.MatchString(build[at[1]:]) {
			return true
		}
	}
	return false
}
