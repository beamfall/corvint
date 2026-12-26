// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"path"
	"regexp"
	"strings"
	"sync"
)

// The root directory has many names, and a module that takes it as a value can
// read any other module below it. rootReference finds rootDir and the members
// of rootProject. The others are here, with the objects that lead to them. An
// object is known only by the members listed: any other one is refused, and no
// entry vouches for it (GMS-V0-004, GMS-V0-024).
var (
	// rootDirectoryName gives the root or the settings directory, or an object
	// that has it, wherever it stands.
	rootDirectoryName = regexp.MustCompile(`\b(?:settingsDirectory|settingsDir|rootDirectory|getRootDir|getRootDirectory|getSettingsDir|getSettingsDirectory|getLayout|getGradle|getStartParameter|getIsolated|getRootProject)\b`)
	// rootDirectoryKey looks such a member up by its name, and joinedKey one
	// by a name written in parts.
	rootDirectoryKey = regexp.MustCompile(`(?:[pP]roperty\s*\(|\bproperties\s*(?:\[|\??\.\s*get\w*\s*\())\s*["'](?:rootDir|rootProject|settingsDir|parent|layout|gradle|project|isolated)["']|\b(?:property|findProperty|getProperty)\s*\(\s*["']projectDir["']\s*\)|\bproperties\s*(?:\[|\??\.\s*get\w*\s*\()\s*["']projectDir["']`)
	joinedKey        = regexp.MustCompile(`\b(?:property|findProperty|System\s*\.\s*(?:getProperty|getenv))\s*\(\s*["'][^"'\n]*["']\s*[^\s"',)]`)
	// anyRootDirectory is every way the root build file has to name the
	// checkout. The members of a project are its own inside a project block.
	anyRootDirectory = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(rootReference().String() + `|` + rootDirectoryName.String() + `|\bgradle\s*\??\.\s*rootProject\b`)
	})
	ownRootDirectory = regexp.MustCompile(`\b(?:projectDir|projectDirectory|getProjectDir|getProjectDirectory)\b`)
	// belowOwnRoot takes a path below that directory. The root build file's
	// strings and computed paths are read on their own, as after rootDir.
	belowOwnRoot = regexp.MustCompile(`^(?:\s*\(\s*\))?(?:\s*\.\s*asFile)?\s*\.\s*(?:resolve|dir|file)\s*\(`)
	// pathGiven is what may follow such a path and still give it.
	pathGiven = regexp.MustCompile(`^(?:\s*\.\s*(?:asFile|path|absolutePath|absoluteFile|invariantSeparatorsPath|toString\s*\(\s*\))(?:\b|$))*\s*(?:[),;}]|$|\n\s*[^\s.?!/])`)

	// memberUse is an object with the member taken from it: group 1 is the
	// object and group 2 the member, empty where the object is a value.
	memberUse = regexp.MustCompile(`\b(layout|gradle|startParameter|lifecycle)\b(?:\s*(?:!!|\?)?\s*\.\s*([A-Za-z_]\w*))?`)
	// packageBefore is a package or a version catalog before a word, which is
	// then no member of a project.
	packageBefore = regexp.MustCompile(`\b(?:org|com|io|net|dev|de|libs)(?:\s*\.\s*\w+)*\s*\.\s*$`)
	// rootProjectBefore makes layout the root project's.
	rootProjectBefore = regexp.MustCompile(`\brootProject\s*\??\.\s*$`)

	// gradleBefore makes lifecycle gradle's: logger.lifecycle prints.
	gradleBefore = regexp.MustCompile(`\bgradle\s*\??\.\s*$`)

	knownMembers = map[string]map[string]bool{
		"layout": wordSet(`projectDirectory buildDirectory dir file files`),
		"gradle": wordSet(`extra ext taskGraph startParameter gradleVersion lifecycle
			beforeProject afterProject projectsLoaded projectsEvaluated`),
		"startParameter": wordSet(`taskNames taskRequests excludedTaskNames logLevel isOffline isDryRun isBuildScan
			isRerunTasks isRefreshDependencies isContinueOnFailure isBuildCacheEnabled isParallelProjectExecutionEnabled
			maxWorkerCount`),
		"lifecycle": wordSet(`beforeProject afterProject`),
	}

	// parentOf leaves a project or a directory for the one above it, which is
	// the root for most modules, on any receiver or on none: run { parent }.
	// Making or testing it names nothing.
	parentOf     = regexp.MustCompile(`\b(?:parent|parentFile|getParent|getParentFile|toPath\s*\(\s*\)\s*\.\s*(?:root|getRoot))\b`)
	parentTested = regexp.MustCompile(`^(?:\s*\(\s*\))?\s*(?:!!|\?)?\s*\.\s*(?:mkdirs?|exists)\b`)
	// parentGiven follows a member that is set, as a publication's parent.
	parentGiven = regexp.MustCompile(`^\s*=[^=]`)
	// workingDirectory is the directory the build was started in.
	workingDirectory = regexp.MustCompile(`["'](?:user\.dir|PWD)["']`)
	// taskOfAny takes a task of any project by its path, or by the task graph.
	taskOfAny  = regexp.MustCompile(`\b(?:getByPath|findByPath|beforeTask|afterTask|addTask\w*Listener|allTasks)\b`)
	tasksAsked = regexp.MustCompile(`^\s*\.\s*(?:any|none|all|count|size|isEmpty|isNotEmpty|contains)\b`)

	// askedOfTask is what the condition of such a question may use.
	askedOfTask = wordSet(`name path project group enabled didWork getDependencies startsWith endsWith contains equals matches lowercase if`)
	taskMember  = regexp.MustCompile(`(?:\.|::)\s*([A-Za-z_]\w*)|\b([A-Za-z_]\w*)\s*[({]`)

	// projectHook runs a block or an action for every project.
	projectHook = regexp.MustCompile(`\b(?:beforeProject|afterProject|projectsLoaded|projectsEvaluated)\b`)
	// plainTemplate is a name in a string.
	plainTemplate = regexp.MustCompile(`\$[A-Za-z_]\w*`)
	// buildSegment is a build directory in a path.
	buildSegment = regexp.MustCompile(`(?:^|[/"'}])build(?:[/"']|$)`)
	// tasksOfAll takes tasks of every project below the one it is called on.
	tasksOfAll = regexp.MustCompile(`\b(?:getTasksByName|getAllTasks)\b\s*`)
	// everyProject is the other projects as a value, or a call other than the
	// block that dynamicProject finds.
	everyProject = regexp.MustCompile(`\b(?:subprojects|allprojects|getSubprojects|getAllprojects|childProjects|getChildProjects)\b`)
	ownTasks     = regexp.MustCompile(`^\([^()]*,\s*(?:recursive\s*=\s*)?false\s*,?\s*\)|^\(\s*false\s*\)`)
)

// visibleCode returns text with its strings blanked, the code and the names of
// their templates kept.
func visibleCode(text string) string {
	out := []byte(text)
	for _, span := range quotedIn(text).words {
		for i := span[0]; i < span[1]; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
		if text[span[0]] == '\'' {
			continue
		}
		for _, m := range plainTemplate.FindAllStringIndex(text[span[0]:span[1]], -1) {
			copy(out[span[0]+m[0]+1:], text[span[0]+m[0]+1:span[0]+m[1]])
		}
	}
	return string(out)
}

// inPackage reports whether the word at offset at in code follows a package or
// a version catalog, and not a value that code declares by such a name.
func inPackage(code string, at int) bool {
	start := max(0, at-256)
	m := packageBefore.FindStringIndex(code[start:at])
	if m == nil {
		return false
	}
	first := usedName.FindString(code[start+m[0] : at])
	return !compiled(`\b(?:va[lr]|fun)\s+` + first + `\b|\b` + first + `\s*(?:->|:)`).MatchString(code)
}

// stepsUp returns the first step in code from a project or a directory to the
// one above it, and where it is; "" when there is none.
func stepsUp(code string) (string, int) {
	for _, m := range parentOf.FindAllStringIndex(code, -1) {
		if !parentTested.MatchString(code[m[1]:]) && !parentGiven.MatchString(code[m[1]:]) && !inPackage(code, m[0]) {
			return strings.Join(strings.Fields(code[m[0]:m[1]]), ""), m[0]
		}
	}
	return "", 0
}

// namedRoot returns the first name of the root directory in build that is a
// string, and where it is; "" when there is none. code is visibleCode(build).
func namedRoot(build, code string) (string, int) {
	for _, pattern := range []*regexp.Regexp{rootDirectoryKey, joinedKey} {
		for _, m := range pattern.FindAllStringIndex(build, -1) {
			if code[m[0]] == build[m[0]] {
				return build[m[0]:m[1]], m[0]
			}
		}
	}
	if m := workingDirectory.FindStringIndex(build); m != nil {
		return build[m[0]:m[1]], m[0]
	}
	return "", 0
}

// dependOnEachOther makes every module depend on every other one.
func (p *project) dependOnEachOther() {
	for target := range p.dirs {
		for module := range p.dirs {
			if module != target {
				p.addDependent(target, module)
			}
		}
	}
}

// asksOnly reports whether rest, which follows allTasks, asks about the tasks
// and does nothing to them.
func asksOnly(rest string) bool {
	m := tasksAsked.FindStringIndex(rest)
	if m == nil {
		return false
	}
	block := strings.TrimLeft(rest[m[1]:], " \t\r\n")
	if !strings.HasPrefix(block, "{") {
		return true
	}
	end := closerOf(block[1:])
	if end < 0 {
		return false
	}
	for _, m := range taskMember.FindAllStringSubmatch(block[1:1+end], -1) {
		if !askedOfTask[m[1]+m[2]] {
			return false
		}
	}
	return true
}

// unknownMember returns the first use of a project's layout, of gradle or of
// its start parameter that is not a member listed in knownMembers, and where it
// is. A bare object is a value that can be asked for any member later.
func unknownMember(code string) (string, int) {
	next := 0
	for {
		m := memberUse.FindStringSubmatchIndex(code[next:])
		if m == nil {
			return "", 0
		}
		for i := range m {
			if m[i] >= 0 {
				m[i] += next
			}
		}
		// The member can be an object too: gradle.startParameter.currentDir.
		next = m[3]
		object, member := code[m[2]:m[3]], ""
		if m[4] >= 0 {
			member = code[m[4]:m[5]]
		}
		before := code[max(0, m[0]-256):m[0]]
		if inPackage(code, m[0]) {
			continue
		}
		if object == "lifecycle" && !gradleBefore.MatchString(before) {
			continue
		}
		if !knownMembers[object][member] || object == "layout" && rootProjectBefore.MatchString(before) && member != "projectDirectory" && member != "buildDirectory" {
			return strings.Join(strings.Fields(code[m[0]:m[1]]), ""), m[0]
		}
	}
}

// refuseMembers records the first use in code of an object that can give the
// root directory or another project by a member this reader does not know, and
// the first call that takes the tasks of other projects.
func refuseMembers(found *refusals, name, code string) {
	if use, at := unknownMember(code); use != "" {
		found.add(at, "%s uses %q, which can reach another project or the root directory and is not modelled", name, use)
	}
	for _, m := range tasksOfAll.FindAllStringIndex(code, -1) {
		if !ownTasks.MatchString(code[m[1]:]) {
			found.add(m[0], "%s takes tasks of other projects by %s, which is not modelled", name, strings.TrimSpace(code[m[0]:m[1]]))
			return
		}
	}
	for _, m := range taskOfAny.FindAllStringIndex(code, -1) {
		if code[m[0]:m[1]] != "allTasks" || !asksOnly(code[m[1]:]) {
			found.add(m[0], "%s takes tasks of other projects by %s, which is not modelled", name, code[m[0]:m[1]])
			return
		}
	}
}

// refuseOtherProjects records in a module's build file the first name of the
// root directory that rootReference does not find, and the first use that
// reaches the other projects.
func refuseOtherProjects(found *refusals, name, build string) {
	code := visibleCode(build)
	refuseMembers(found, name, code)
	if m := rootDirectoryName.FindStringIndex(code); m != nil {
		found.add(m[0], "%s uses %s, a computed root path that is not modelled", name, code[m[0]:m[1]])
	}
	if use, at := namedRoot(build, code); use != "" {
		found.add(at, "%s names %s, a computed root path that is not modelled", name, use)
	}
	if use, at := stepsUp(code); use != "" {
		found.add(at, "%s uses %s, a project or a directory above one of its own that is not modelled", name, use)
	}
	if m := projectHook.FindStringIndex(code); m != nil {
		found.add(m[0], "%s configures other projects by %s", name, code[m[0]:m[1]])
	}
	if m := everyProject.FindStringIndex(code); m != nil {
		found.add(m[0], "%s uses %s, which can configure other projects and is not modelled", name, code[m[0]:m[1]])
	}
}

var (
	// handsOn is a place that a module can take a value from: the properties
	// and extensions of a project or of gradle, and those of the process.
	handsOn = regexp.MustCompile(extraProperty.String() + `|\b(?:extraProperties|getExtraProperties|getExt|extensions|getExtensions|setVersion|setGroup|version\s*=[^=]|(?:project|rootProject|this|it)\s*\??\.\s*(?:description|group)\s*=[^=])|\btaskGraph\b|` + systemStore.String())
	// ownText is a description or a group, which a task has too.
	ownText     = regexp.MustCompile(`\b(?:(?:description|group)\s*=[^=]|setDescription\b)`)
	systemStore = regexp.MustCompile(`\bSystem\s*\.\s*(?:setProperty|getProperties|setProperties|properties)\b`)
	// keptStatement starts a statement that hands a module nothing unless
	// handsOn finds it: a declaration, a task of the root project, or a block
	// of the settings that names repositories or modules. Any other statement
	// is taken to hand on what it names.
	keptStatement = regexp.MustCompile(`^\s*(?:@\w+(?:\s*\([^()]*\))?\s*)*(?:(?:private|internal|public|const|lateinit|inline)\s+)*(?:import|plugins|buildscript|val|var|fun|tasks|task|println|logger|require|check|repositories|pluginManagement|dependencyResolutionManagement|include|includeBuild|enableFeaturePreview)\b`)
	// hostBlock runs with gradle for its receiver, so projectDir in it is the
	// root project's.
	hostBlock = regexp.MustCompile(`\b(?:projectsLoaded|projectsEvaluated)\b`)
	// projectValue is a project or the settings as a value, with every
	// directory it has.
	projectValue   = regexp.MustCompile(`\b(?:project|rootProject|settings|this)\b(?:\s*(?:!!|\?)?\s*\.\s*(?:let|also|run|takeIf|takeUnless|apply\s*\{)|\s*(?:!!|\?)?\s*(?:[^\s.!?(]|$))`)
	rootProjectUse = regexp.MustCompile(`\brootProject\b(?:\s*\.\s*([A-Za-z_]\w*))?`)
	// rootMembers are the members of the root project that a block may use.
	rootMembers = wordSet(`file projectDir rootDir layout extra ext name version group description findProperty property hasProperty libs`)
	// upSegment is a .. in a path, or beside a value in one.
	upSegment = regexp.MustCompile(`(?:^|[/\\}]|\$\w+)\.\.(?:[/\\$]|$)`)
	// besideRoot is a path to a directory beside the checkout or above that,
	// and besideCall the call that reads it from the root directory.
	besideRoot = regexp.MustCompile(`^(?:\.\./)+[\w-][\w.-]*(?:/[\w-][\w.-]*)*/?$`)
	besideCall = regexp.MustCompile(`(?:^|[^.\w])(?:rootProject\s*\.\s*)?file\s*\(\s*$`)
	testItself = regexp.MustCompile(`\bthis\s+as\s+Test\b`)
	dots       = regexp.MustCompile(`\.{2,}`)
)

// handedOn returns the statements of build that can hand a value to a module
// other than in the blocks that configure it.
func handedOn(build string) string {
	stored := ""
	for at := 0; at < len(build); {
		end := max(expressionEnd(build, at), at+1)
		statement := build[at:end]
		at = end
		code := codeOnly(extraComparison.ReplaceAllString(statement, ""))
		if strings.TrimSpace(code) == "" {
			continue
		}
		gives := false
		switch {
		case projectBlock().MatchString(code) || projectList().MatchString(code):
			// projectDir there is each project's own.
			gives = extraProperty.MatchString(code) || systemStore.MatchString(code) || hostBlock.MatchString(code) || strings.Contains(code, "taskGraph")
		case !keptStatement.MatchString(code) || strings.Contains(outerCode(code), ";"):
			gives = true
		default:
			gives = handsOn.MatchString(code) || !anyTask.MatchString(code) && ownText.MatchString(code)
		}
		if gives {
			stored += statement + "\n"
		}
	}
	return stored
}

// givesRoot returns the first name of the root directory, or of a step up to
// it, that build, the root build file or the settings, can hand to a module:
// in one of blocks, which configure other projects, in a statement that
// handedOn finds, or in a value one of them uses. relativeTo(rootDir) hands on
// nothing, and rootProject.file("x") and the other modelled reads name their
// own path.
func givesRoot(build, blocks string) string {
	reached := withDeclarations(build, blocks+handedOn(build))
	code := visibleCode(reached)
	uses := func(from int, pattern *regexp.Regexp, isOwn bool) string {
		for _, m := range pattern.FindAllStringIndex(code[from:], -1) {
			start, end := from+m[0], from+m[1]
			rest := code[end:]
			if relativeToRoot().MatchString(code[:start]) && strings.HasPrefix(strings.TrimSpace(rest), ")") ||
				(isOwn || startsAt(rootFile(), reached, start)) && staysBelow(reached[end:]) {
				continue
			}
			return code[start:end]
		}
		return ""
	}
	if use := uses(0, anyRootDirectory(), false); use != "" {
		return use
	}
	if use := uses(len(blocks), ownRootDirectory, true); use != "" {
		return use
	}
	if use, _ := namedRoot(reached, code); use != "" {
		return use
	}
	if use, _ := stepsUp(code); use != "" {
		return use
	}
	for _, m := range rootProjectUse.FindAllStringSubmatchIndex(code, -1) {
		if m[2] < 0 || !rootMembers[code[m[2]:m[3]]] {
			return strings.TrimSpace(code[m[0]:m[1]])
		}
	}
	// this as Test is a task: a project cannot be cast to it.
	if m := projectValue.FindString(testItself.ReplaceAllString(code[len(blocks):], " ")); m != "" {
		return usedName.FindString(m)
	}
	for _, loc := range scanLiterals(reached).spans {
		text := reached[loc[0]+1 : loc[1]-1]
		if loc[0] < len(blocks) || !upSegment.MatchString(text) ||
			besideRoot.MatchString(text) && besideCall.MatchString(reached[:loc[0]]) && strings.HasPrefix(strings.TrimSpace(reached[loc[1]:]), ")") {
			continue
		}
		return reached[loc[0]:loc[1]]
	}
	return ""
}

// stepInBlock returns the first string with a .. that one of blocks uses. Each
// project that the block configures reads such a path from its own directory,
// where it leads to the other modules (GMS-V0-025).
func stepInBlock(build, blocks string) string {
	reached := withDeclarations(build, blocks)
	for _, loc := range scanLiterals(reached).spans {
		for _, run := range dots.FindAllString(reached[loc[0]:loc[1]], -1) {
			if len(run) == 2 {
				return reached[loc[0]:loc[1]]
			}
		}
	}
	return ""
}

// staysBelow reports whether rest, which follows a name of the root directory,
// takes a path below it and nothing else, such as the directory above.
func staysBelow(rest string) bool {
	call := belowOwnRoot.FindString(rest)
	if call == "" {
		return false
	}
	end := closerOf(rest[len(call):])
	if end < 0 {
		return false
	}
	argument, after := rest[len(call):len(call)+end], rest[len(call)+end+1:]
	return !strings.Contains(argument, "..") && !parentOf.MatchString(argument) && pathGiven.MatchString(after)
}

// staticPart returns the directory, or the whole path, that a string names
// from the root directory before any part this reader cannot tell. It is "."
// when that is nothing.
func staticPart(read string, isJoined bool) string {
	// The arguments of a format string are computed too.
	if at := strings.IndexByte(read, '%'); at >= 0 {
		read = read[:strings.LastIndexByte(read[:at], '/')+1]
	}
	if prefix, computed := computedPrefix(read, isJoined); computed {
		read = prefix
	}
	if clean, ok := relativeDir(".", read); ok && plainPath().MatchString(read) {
		return clean
	}
	return "."
}

// readBelow records what reader's vouched path names before its computed part.
// The entry promises that the rest is no other module's source, but the start
// can name a module, and what a module builds comes from all of its sources
// (GMS-V0-025). A build directory below a computed part, there or in a name of
// build that the path uses, can be any module's.
func (p *project) readBelow(build, argument, reader string) {
	reached := withDeclarations(build, argument)
	for _, loc := range scanLiterals(reached).spans {
		read := reached[loc[0]+1 : loc[1]-1]
		if buildSegment.MatchString(reached[loc[0]:loc[1]]) && staticPart(read, false) == "." {
			for module := range p.dirs {
				p.addDependent(module, reader)
			}
		}
	}
	literals := scanLiterals(argument).spans
	if len(literals) == 0 || strings.TrimSpace(argument[:literals[0][0]]) != "" {
		return
	}
	start, end := literals[0][0], literals[0][1]
	prefix := staticPart(argument[start+1:end-1], strings.TrimSpace(argument[end:]) != "")
	if prefix == "." {
		return
	}
	for _, dir := range p.dirs {
		if within(prefix, dir) {
			p.addShared(prefix, reader)
			return
		}
	}
	p.dependOnBuilt(prefix, reader, true)
}

// dependOnBuilt makes reader depend on each module whose build directory holds
// prefix and, with above, on each one whose build directory is below it. An
// entry that vouches for the rest of a path says nothing about the module that
// the start of it names (GMS-V0-025).
func (p *project) dependOnBuilt(prefix, reader string, above bool) {
	if prefix == "." {
		return
	}
	for module, dir := range p.dirs {
		if output := path.Join(dir, "build"); within(prefix, output) || above && within(output, prefix) {
			p.addDependent(module, reader)
		}
	}
}

// refuseRootNames records the first name of the root directory in build, the
// root build file or the settings, that is a string, and the first step to the
// project above, wherever they are. parentFile, which many tasks use to make a
// directory, is refused in what a module can take (givesRoot).
func refuseRootNames(found *refusals, name, build string) {
	code := visibleCode(build)
	if use, at := namedRoot(build, code); use != "" {
		found.add(at, "%s names %s, a computed root path that is not modelled", name, use)
	}
	for at := 0; ; {
		use, next := stepsUp(code[at:])
		if use == "" {
			return
		}
		if at += next + 1; !strings.HasSuffix(use, "arentFile") {
			found.add(at-1, "%s uses %s, a project or a directory above one of its own that is not modelled", name, use)
			return
		}
	}
}

// refuseSettingsMembers is refuseMembers for the settings, whose own layout is
// the root directory's and is read like it. What they hand to the modules must
// not be that directory.
func refuseSettingsMembers(found *refusals, text string) {
	refuseMembers(found, "settings", settingsLayout.ReplaceAllStringFunc(visibleCode(text), func(use string) string {
		return strings.Repeat(" ", len(use))
	}))
	if m := projectByName().FindStringIndex(codeOnly(text)); m != nil {
		found.add(m[0], "settings look up a project by a name, which is not modelled")
	}
	refuseRootNames(found, "settings", text)
	if use := givesRoot(text, ""); use != "" {
		found.add(len(text), "settings give the modules %s, a computed root path that is not modelled", use)
	}
}

// settingsLayout is a directory of the settings' layout.
var settingsLayout = regexp.MustCompile(`\blayout\s*\.\s*(?:settingsDirectory|rootDirectory)\b`)
