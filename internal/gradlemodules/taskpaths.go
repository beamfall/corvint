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
			// "androidx.core:core:$version" is a dependency's coordinates.
			if !strings.ContainsAny(text[:1], ":$%") && !taskCall[call] {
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
			if !taskCall[call] {
				continue
			}
			text = strings.TrimSuffix(module, ":") + ":" + text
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
