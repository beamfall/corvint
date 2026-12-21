// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"strings"
)

var (
	// taskCall takes a task by its path.
	taskCall = wordSet(`dependsOn finalizedBy mustRunAfter shouldRunAfter named getByName findByName findByPath`)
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
// to more text, and could name any project (GMS-V0-004).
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
			if m := trailingName.FindStringSubmatch(nameTail(build[:opener])); m != nil {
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
			own := strings.TrimSuffix(module, ":") + ":"
			if !taskCall[call] && !namesModule(own+first, dirs) {
				continue
			}
			text = own + text
		} else if first, _, _ := strings.Cut(text[1:], ":"); taskCall[call] && !namesModule(":"+first, dirs) {
			// ":gate" is a root task, which can depend on any module.
			return nil, text
		}
		found := taskCall[call]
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

var (
	anyDeclaration = regexp.MustCompile(`\b(?:va[lr]|def|fun|[A-Z]\w*(?:<[^>\n]*>)?)\s+(?:<[^>\n]*>\s*)?(?:[A-Z]\w*(?:<[^>\n]*>)?\??\.)?([A-Za-z_]\w*)`)
	assignedName   = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*\+?=[^=]`)
	destructured   = regexp.MustCompile(`\bva[lr]\s*\(([^)]*)\)`)
	usedName       = regexp.MustCompile(`[A-Za-z_]\w*`)
	// sharedProperty is a value another file can set or read.
	sharedProperty = regexp.MustCompile(`\b(?:extra|ext|property|properties|findProperty|gradleProperty|environmentVariable|systemProperty|getenv|getProperty|hasProperty|providers)\b|\bby\s+(?:project|rootProject|settings)\b`)
	// rootTask is a root task reached from another project's block, which can
	// depend on any module.
	rootTask = regexp.MustCompile(`\brootProject\b\s*(?:\??\.\s*(?:tasks|getTasks)\b|[^\s.?])`)
	// extraProperty is a value a root build file gives every project, and
	// extraComparison only tests one.
	extraProperty   = regexp.MustCompile(`\b(?:extra|ext|setProperty)\b`)
	extraComparison = regexp.MustCompile(`\bextra\s*\[[^\]\n]*\]\s*[!=]=`)
	orderCall       = regexp.MustCompile(`\b(?:dependsOn|finalizedBy|mustRunAfter|shouldRunAfter)\b\s*\(?`)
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
		for _, m := range anyDeclaration.FindAllStringSubmatch(code, -1) {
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

// propertyTaskPath reports whether a dependsOn or similar call takes a value
// from a property, which another file sets.
func propertyTaskPath(build string) bool {
	for _, m := range orderCall.FindAllStringIndex(build, -1) {
		arguments := build[m[1]:]
		if build[m[1]-1] == '(' {
			if end := closerOf(arguments); end >= 0 {
				arguments = arguments[:end]
			}
		} else {
			arguments = arguments[:expressionEnd(arguments, 0)]
		}
		seen := map[string]bool{}
		for pending := arguments; pending != ""; {
			if sharedProperty.MatchString(pending) {
				return true
			}
			next := ""
			for _, name := range usedName.FindAllString(pending, -1) {
				if seen[name] {
					continue
				}
				seen[name] = true
				for _, d := range anyDeclaration.FindAllStringSubmatchIndex(build, -1) {
					if build[d[2]:d[3]] == name {
						next += build[d[0]:max(expressionEnd(build, d[0]), d[1])] + "\n"
					}
				}
			}
			pending = next
		}
	}
	return false
}

// passedToTaskCall reports whether a task call's arguments use name, or
// another value is made from it.
func passedToTaskCall(build, name string) bool {
	use := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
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
