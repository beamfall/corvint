package kotlin

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// moduleGraph says which modules may depend on which, so that a module's build
// script also reaches the tests of its dependents (KAT-V0-006). It is a token
// scan, not a Gradle evaluation: each doubt adds dependents.
type moduleGraph struct {
	// modules holds each directory with a build script or named as a project.
	modules map[string]bool
	// dependents holds, per module directory, the directories that name it.
	dependents map[string]map[string]bool
	// everywhere holds the modules a script may make every module depend on.
	everywhere map[string]bool
	// onAll holds the modules that may depend on every other module.
	onAll map[string]bool
	// unresolved is set when some project dependency cannot be read.
	unresolved bool
}

var (
	// projectPathLiteral matches a quoted project or task path, which names a
	// module wherever it stands (`targetProjectPath = ":app"`).
	projectPathLiteral = regexp.MustCompile(`["'](:[A-Za-z0-9_][A-Za-z0-9_.:-]*)["']`)
	// accessorProject is an accessor up to the project it stands for.
	accessorProject = regexp.MustCompile(`(?s)^.*?\.\s*dependencyProject\b`)
	projectAccessor = regexp.MustCompile(`^(?:\s*\.\s*[A-Za-z_][A-Za-z0-9_]*)+`)
	projectCalls    = []string{"project", "findProject", "evaluationDependsOn"}
	projectSets     = []string{"subprojects", "allprojects", "childProjects"}
	projectHooks    = []string{"beforeProject", "afterProject", "projectsEvaluated"}
	accessorName    = strings.NewReplacer("-", "", "_", "", ".", "")
)

func observeModules(root *affected.Source, projectMapped bool) (*moduleGraph, error) {
	scripts, err := root.Files(func(relative, name string) bool {
		return strings.HasSuffix(name, ".gradle") || strings.HasSuffix(name, ".gradle.kts") || isBuildLogic(relative)
	})
	if err != nil {
		return nil, err
	}
	graph := &moduleGraph{
		modules:    map[string]bool{".": true},
		dependents: map[string]map[string]bool{},
		everywhere: map[string]bool{},
		onAll:      map[string]bool{},
		// A remapped project directory breaks the path-to-directory rule that
		// every reference below relies on (KAT-V0-009).
		unresolved: projectMapped,
	}
	builds := map[string]bool{".": true}
	for _, script := range scripts {
		switch path.Base(script) {
		case "settings.gradle", "settings.gradle.kts":
			builds[path.Dir(script)] = true
		case "build.gradle", "build.gradle.kts":
			graph.modules[path.Dir(script)] = true
		}
	}
	for _, script := range scripts {
		body, readErr := root.Read(script)
		text := strings.TrimPrefix(string(body), "\ufeff")
		code, ok := sourceText(text)
		if readErr != nil || !ok {
			graph.unresolved = true
			continue
		}
		graph.scan(root, builds, script, text, code)
	}
	return graph, nil
}

// isBuildLogic reports a source of a convention plugin, whose dependencies land
// in whichever modules apply the plugin.
func isBuildLogic(relative string) bool {
	rooted := "/" + relative
	if !strings.Contains(rooted, "/buildSrc/") && !strings.Contains(rooted, "/build-logic/") {
		return false
	}
	switch path.Ext(relative) {
	case ".kt", ".kts", ".java", ".groovy", ".gradle":
		return true
	}
	return false
}

// scan records the projects one script names. code is text with comments and
// literals blanked at the same offsets.
func (graph *moduleGraph) scan(root *affected.Source, builds map[string]bool, script, text, code string) {
	directory := path.Dir(script)
	name := path.Base(script)
	shared := isBuildLogic(script) || name != "build.gradle" && name != "build.gradle.kts"
	setBlock, setValue := projectSetUse(code)
	shared = shared || setBlock
	if strings.HasPrefix(name, "settings.gradle") {
		if len(wordEnds(code, "includeFlat")) > 0 {
			graph.unresolved = true
		}
		// A settings script includes and substitutes projects by path; only a
		// hook that configures projects can add a dependency.
		if !setBlock && !setValue {
			return
		}
	}
	var named []string
	for _, call := range projectCalls {
		for _, end := range wordEnds(code, call) {
			at := end + len(code[end:]) - len(strings.TrimLeft(code[end:], " \t"))
			if at >= len(code) || code[at] != '(' {
				continue
			}
			value, after, ok := projectArgument(text, code, at+1)
			targets := resolveProject(root, builds, directory, value)
			if !ok || len(targets) == 0 {
				graph.unresolved = true
				continue
			}
			named = append(named, targets...)
			shared = shared || configuresProject(text, code, end-len(call), after)
		}
	}
	for _, end := range wordEnds(code, "projects") {
		accessor := projectAccessor.FindString(code[end:])
		if project := accessorProject.FindString(accessor); project != "" {
			shared = shared || configuresProject(text, code, end-len("projects"), end+len(project))
		}
		targets := graph.resolveAccessor(builds, directory, accessor)
		if len(targets) == 0 {
			graph.unresolved = true
		}
		named = append(named, targets...)
	}
	for _, target := range named {
		graph.modules[target] = true
		if shared {
			graph.everywhere[target] = true
		}
		add(graph.dependents, target, directory)
	}
	for _, match := range projectPathLiteral.FindAllStringSubmatch(text, -1) {
		for value := match[1]; value != ""; value = value[:strings.LastIndex(value, ":")] {
			targets := resolveProject(root, builds, directory, value)
			for _, target := range targets {
				graph.modules[target] = true
				// A literal that names a project outright can be a dependency of
				// every module; one that goes on to name a task is an ordering.
				if shared && value == match[1] {
					graph.everywhere[target] = true
				}
				add(graph.dependents, target, directory)
			}
			if len(targets) != 0 {
				break
			}
		}
	}
	if setValue {
		graph.onAll[directory] = true
		graph.unresolved = graph.unresolved || shared
	}
}

// configuresProject reports whether the project that code[start:after] names is
// kept or called on, so that it can gain dependencies in this script. Kotlin and
// Groovy both continue a call chain on the next line.
func configuresProject(text, code string, start, after int) bool {
	before := trimReceiver(code[:start])
	rest := strings.TrimLeft(code[after:], " \t\r\n")
	for strings.HasPrefix(rest, ")") && opensGroup(text, before) {
		before = strings.TrimRight(before[:len(before)-1], " \t\r\n")
		rest = strings.TrimLeft(rest[1:], " \t\r\n")
	}
	return rest != "" && strings.IndexByte("{.?!", rest[0]) >= 0 ||
		strings.HasSuffix(before, "=") || opensCall(before, "with")
}

// projectType is the type argument of a call that takes projects.
var projectType = regexp.MustCompile(`^<\s*(?:org\.gradle\.api\.)?Project\s*>[ \t]*`)

// trimReceiver returns before without the objects that the name after it is
// called on: "with(" for "with(rootProject.".
func trimReceiver(before string) string {
	for {
		before = strings.TrimRight(before, " \t\r\n")
		object, called := strings.CutSuffix(before, ".")
		if !called {
			return before
		}
		object = strings.TrimSuffix(strings.TrimRight(object, "!? \t\r\n"), "()")
		rest := strings.TrimRightFunc(object, isIdentifier)
		if rest == object {
			return before
		}
		before = rest
	}
}

// opensGroup reports whether before, the start of a script's code, ends in a
// parenthesis that opens no call's arguments. text is the script with its
// literals, which can name a call too: "implementation"(...).
func opensGroup(text, before string) bool {
	opened := strings.HasSuffix(before, "(")
	callee := strings.TrimRight(text[:max(len(before)-1, 0)], " \t")
	return opened && (statementStart.MatchString(callee) || closesCondition(before[:len(before)-1]) || callee == "" || !strings.ContainsRune("\"'`])>", rune(callee[len(callee)-1])) &&
		strings.TrimRightFunc(callee, isIdentifier) == callee)
}

// statementStart is a keyword that an expression follows, so that a parenthesis
// after it opens no arguments.
var statementStart = regexp.MustCompile(`(?:^|\W)(?:else|return|in)$`)

// conditionStart is a keyword whose parentheses hold a condition or a loop.
var conditionStart = regexp.MustCompile(`(?:^|\W)(?:if|while|for)\s*$`)

// closesCondition reports whether code ends in the parenthesis that closes the
// condition of a statement: "if (enabled)".
func closesCondition(code string) bool {
	code = strings.TrimRight(code, " \t")
	if !strings.HasSuffix(code, ")") {
		return false
	}
	depth := 0
	for at := len(code) - 1; at >= 0; at-- {
		switch code[at] {
		case ')':
			depth++
		case '(':
			depth--
		}
		if depth == 0 {
			return conditionStart.MatchString(code[:at])
		}
	}
	return false
}

func isIdentifier(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// opensCall reports whether before ends in name, perhaps with type arguments,
// and the parenthesis that opens its arguments. Kotlin and Groovy both allow a
// space between them.
func opensCall(before, name string) bool {
	callee, opened := strings.CutSuffix(before, "(")
	callee = strings.TrimRight(callee, " \t")
	if typed, ok := strings.CutSuffix(callee, ">"); ok {
		if at := strings.LastIndexAny(typed, "<>"); at >= 0 && typed[at] == '<' {
			callee = strings.TrimRight(typed[:at], " \t")
		}
	}
	return opened && strings.HasSuffix(callee, name)
}

// projectSetUse reports whether a script configures a set of projects in a
// block, and whether it reads such a set as a value.
func projectSetUse(code string) (block, value bool) {
	for _, word := range projectSets {
		for _, end := range wordEnds(code, word) {
			before := strings.TrimRight(code[:end-len(word)], " \t\r\n")
			if strings.HasPrefix(strings.TrimLeft(code[end:], " \t\r\n"), "{") || opensCall(before, "configure") {
				block = true
			} else {
				value = true
			}
		}
	}
	for _, word := range projectHooks {
		block = block || len(wordEnds(code, word)) > 0
	}
	for _, end := range wordEnds(code, "configure") {
		// `extensions.configure(...)` and the like configure no project.
		before := code[:end-len("configure")]
		rest := strings.TrimLeft(code[end:], " \t")
		if typed := projectType.FindString(rest); typed != "" {
			rest = rest[len(typed):] // any other type is an extension's
		}
		block = block || strings.HasPrefix(rest, "(") && (!strings.HasSuffix(before, ".") || strings.HasSuffix(before, "roject."))
	}
	return block, value
}

// projectArgument reads the literal project path that is the first argument of
// a call opened just before at, and the offset past the call. Anything but one
// whole absolute literal is not read.
func projectArgument(text, code string, at int) (value string, after int, ok bool) {
	skip := func() {
		for at < len(code) && strings.IndexByte(" \t\r\n", code[at]) >= 0 && text[at] != '"' && text[at] != '\'' {
			at++
		}
	}
	skip()
	if rest := strings.TrimPrefix(code[at:], "path"); len(rest) < len(code[at:]) {
		at = len(code) - len(rest)
		skip()
		if at >= len(code) || code[at] != '=' && code[at] != ':' {
			return "", at, false
		}
		at++
		skip()
	}
	if at >= len(text) || text[at] != '"' && text[at] != '\'' {
		return "", at, false
	}
	length := strings.IndexByte(text[at+1:], text[at])
	if length < 1 {
		return "", at, false
	}
	value = text[at+1 : at+1+length]
	at += length + 2
	skip()
	if !strings.HasPrefix(value, ":") || strings.ContainsAny(value, "$\\\n") || at >= len(code) || code[at] != ',' && code[at] != ')' {
		return "", at, false
	}
	closing := strings.IndexByte(code[at:], ')')
	if closing < 0 {
		return "", at, false
	}
	return value, at + closing + 1, true
}

// resolveProject returns the directories an absolute project path can name,
// one per build root at or above the script.
func resolveProject(root *affected.Source, builds map[string]bool, directory, value string) []string {
	if !strings.HasPrefix(value, ":") {
		return nil
	}
	var targets []string
	for build := range builds {
		if !within(directory, build) {
			continue
		}
		target := path.Join(build, strings.ReplaceAll(value, ":", "/"))
		if !fs.ValidPath(target) {
			continue
		}
		if info, err := root.Stat(target); err == nil && info.IsDir() {
			targets = append(targets, target)
		}
	}
	return targets
}

// resolveAccessor returns the modules a type-safe accessor (`.fooBar.baz` for
// `:foo-bar:baz`) names: the longest match, since a property can follow it.
func (graph *moduleGraph) resolveAccessor(builds map[string]bool, directory, accessor string) []string {
	segments := strings.Split(strings.Join(strings.Fields(accessor), ""), ".")[1:]
	var targets []string
	longest := 1
	for module := range graph.modules {
		for build := range builds {
			if module == build || !within(directory, build) || !within(module, build) {
				continue
			}
			names := strings.Split(strings.TrimPrefix(module, strings.TrimPrefix(build+"/", "./")), "/")
			if len(names) < longest || len(names) > len(segments) || !accessorMatches(names, segments) {
				continue
			}
			if len(names) > longest {
				longest, targets = len(names), nil
			}
			targets = append(targets, module)
		}
	}
	return targets
}

func accessorMatches(names, segments []string) bool {
	for index, name := range names {
		if !strings.EqualFold(accessorName.Replace(name), accessorName.Replace(segments[index])) {
			return false
		}
	}
	return true
}

func within(relative, directory string) bool {
	return directory == "." || relative == directory || strings.HasPrefix(relative, directory+"/")
}

// reach returns the modules a build script in directory can affect through
// project dependencies, and whether that is every module. The script also
// configures the modules below it, so their dependents count.
func (graph *moduleGraph) reach(directory string) (reached map[string]bool, all bool) {
	if graph.unresolved {
		return nil, true
	}
	reached = map[string]bool{}
	var pending []string
	visit := func(module string) {
		if !reached[module] {
			reached[module] = true
			pending = append(pending, module)
		}
	}
	for module := range graph.modules {
		if within(module, directory) || graph.onAll[module] {
			visit(module)
		}
	}
	for len(pending) > 0 {
		module := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if graph.everywhere[module] {
			return nil, true
		}
		for dependent := range graph.dependents[module] {
			visit(dependent)
		}
	}
	return reached, false
}

// owner returns the module holding a source: the nearest one above it.
func (graph *moduleGraph) owner(source string) string {
	for directory := path.Dir(source); ; directory = path.Dir(directory) {
		if graph.modules[directory] {
			return directory
		}
	}
}
