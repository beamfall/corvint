package gradlemodules

import "strings"

// A root build file often checks what the modules build: an Exec task whose
// command line names app/build/outputs. The words of that command are not a
// read by every module, as another path in the root build file is
// (GMS-V0-008), when no module can take the task (GMS-V0-025).

var (
	// commandTask registers a root task that runs a command, as a statement
	// that gives its task to no name.
	commandTask = compiled(`^\s*tasks\s*\.\s*register\s*<\s*Exec\s*>\s*\(\s*"[^":$\\\n]*"\s*\)\s*\{`)
	// commandWords are what the block of such a task may use. Anything else, an
	// output or an action of its own included, can pass on what it reads.
	commandWords = wordSet(`dependsOn commandLine args executable environment workingDir
		description group isIgnoreExitValue true false`)
)

// rootCommands returns the spans of the root build file's statements that only
// run a command after other tasks. It returns none when a project block or an
// extra property can hold a root task. A module's own build file that reaches
// one is refused where that file is read.
func rootCommands(root string) [][2]int {
	spans, extras := [][2]int{}, ""
	for at := 0; at < len(root); {
		end := max(expressionEnd(root, at), at+1)
		statement := root[at:end]
		start := at
		at = end
		if extraProperty.MatchString(extraComparison.ReplaceAllString(statement, "")) {
			extras += statement + "\n"
		}
		head := commandTask.FindString(statement)
		if head == "" {
			continue
		}
		block := statement[len(head):]
		closer := closerOf(block)
		if closer < 0 || strings.TrimSpace(block[closer+1:]) != "" {
			continue
		}
		known := true
		for _, word := range usedName.FindAllString(codeOnly(block[:closer]), -1) {
			known = known && commandWords[word]
		}
		if known {
			spans = append(spans, [2]int{start, end})
		}
	}
	if takesRootTask(root, projectBlocks(root)) || anyTask.MatchString(codeOnly(extras)) || takesRootTask(root, extras) {
		return nil
	}
	return spans
}

// inSpan reports whether at is inside one of spans.
func inSpan(spans [][2]int, at int) bool {
	for _, span := range spans {
		if span[0] <= at && at < span[1] {
			return true
		}
	}
	return false
}
