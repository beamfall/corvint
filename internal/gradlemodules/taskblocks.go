// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

// taskMembers are the properties Kotlin sees on every task. They and
// taskTypes come from the public getters of the classes in Gradle 9.9.4, and
// from the older versions that had convention and main.
const taskMembers = `
	actions ant asDynamicObject convention conventionMapping dependsOn description destroyables didWork enabled
	extensions extra finalizedBy group identityPath impliesSubProjects inputs isCompatibleWithConfigurationCache
	isEnabled isHasCustomActions lifecycleDependencies localState logger logging loggingManager mustRunAfter name
	onlyIf outputs path project reasonNotToTrackState reasonTaskIsIncompatibleWithConfigurationCache
	reasonsNotToTrackState requiredServices sharedResources shouldRunAfter standardOutputCapture state taskActions
	taskDependencies taskIdentity temporaryDir temporaryDirFactory this timeout `

const execMembers = `
	args argumentProviders commandLine environment errorOutput executable executionResult isIgnoreExitValue
	standardInput standardOutput workingDir workingDirectory `

const jvmMembers = `
	allJvmArgs bootstrapClasspath classpath debug debugOptions defaultCharacterEncoding enableAssertions
	environment executable javaLauncher javaVersion jvmArgs jvmArgumentProviders jvmArguments maxHeapSize
	minHeapSize modularity systemProperties workingDir workingDirectory `

const copyMembers = `
	destinationDir destinationDirectory dirPermissions duplicatesStrategy excludes filePermissions
	filteringCharset includeEmptyDirs includes isCaseSensitive rootSpec source `

const archiveMembers = copyMembers + `
	archiveAppendix archiveBaseName archiveClassifier archiveExtension archiveFile archiveFileName
	archiveVersion entryCompression isPreserveFileTimestamps isReproducibleFileOrder isZip64 metadataCharset
	reproducibleFileTimestamp `

// taskType is a task type whose properties this reader knows.
type taskType struct {
	pkg     string
	members map[string]bool
}

var taskTypes = map[string]taskType{
	"Task":        {"org.gradle.api", wordSet(taskMembers)},
	"DefaultTask": {"org.gradle.api", wordSet(taskMembers)},
	"Exec":        {"org.gradle.api.tasks", wordSet(taskMembers + execMembers)},
	"JavaExec":    {"org.gradle.api.tasks", wordSet(taskMembers + execMembers + jvmMembers + `main mainClass mainModule`)},
	"Copy":        {"org.gradle.api.tasks", wordSet(taskMembers + copyMembers)},
	"Sync":        {"org.gradle.api.tasks", wordSet(taskMembers + copyMembers + `preserve skipWhenSourceIsEmpty`)},
	"Delete":      {"org.gradle.api.tasks", wordSet(taskMembers + `delete isFollowSymlinks targetFiles`)},
	"Zip":         {"org.gradle.api.tasks.bundling", wordSet(taskMembers + archiveMembers)},
	"Jar":         {"org.gradle.api.tasks.bundling", wordSet(taskMembers + archiveMembers + `manifest manifestContentCharset metaInf`)},
	"Test": {"org.gradle.api.tasks.testing", wordSet(taskMembers + jvmMembers + `
		binaryResultsDirectory candidateClassFiles dryRun excludes failFast failOnNoDiscoveredTests filter forkEvery
		ignoreFailures includes isScanForTestClasses maxParallelForks options reports testClassesDirs
		testDefinitionDirs testFramework testFrameworkProperty testLogging`)},
	"JavaCompile": {"org.gradle.api.tasks.compile", wordSet(taskMembers + `
		classpath destinationDirectory excludes includes javaCompiler modularity options source sourceCompatibility
		targetCompatibility`)},
	"AbstractPublishToMaven":   {"org.gradle.api.publish.maven.tasks", wordSet(taskMembers + `publication`)},
	"PublishToMavenLocal":      {"org.gradle.api.publish.maven.tasks", wordSet(taskMembers + `publication`)},
	"PublishToMavenRepository": {"org.gradle.api.publish.maven.tasks", wordSet(taskMembers + `publication repository`)},
}

var (
	// typeCalls takes a task type as any argument, and nameCalls as one after
	// the task's name.
	typeCalls = wordSet(`withType registering existing creating getting`)
	nameCalls = wordSet(`register create named getByName maybeCreate replace task`)
	// taskChain is a member of the task container, a provider or a task whose
	// block has the task for its receiver, or whose value is still the task.
	taskChain = wordSet(`
		withType registering existing creating getting register create named getByName maybeCreate replace
		findByName getByPath findByPath matching configureEach configure all whenTaskAdded whenObjectAdded
		filterIsInstance forEach onEach filter first last single get getOrNull orNull apply also run let doFirst doLast`)
	// containerScope runs a block on the task container itself.
	containerScope = wordSet(`apply also run let configure`)

	chainStart   = regexp.MustCompile(`\b(?:tasks\b|getTasks\s*\(\s*\)|task\b)`)
	chainMember  = regexp.MustCompile(`^\s*\??\.\s*([A-Za-z_]\w*)`)
	chainTypes   = regexp.MustCompile(`^\s*<([^<>(){}\n]*(?:<[^<>(){}\n]*>[^<>(){}\n]*)*)>`)
	chainCast    = regexp.MustCompile(`^\s*as\??\s+([\w.]+)(\s*\))?`)
	classLiteral = regexp.MustCompile(`([A-Za-z_][\w.]*)\s*(?:<[^()]*>)?\s*::\s*class\b`)
	chainValue   = regexp.MustCompile(`\bva[lr]\s+([A-Za-z_]\w*)\s*(?::[^=\n{}]*)?(?:=|\bby\b)[\s(]*(?:\w+\s*\.\s*)*$`)
	withCall     = regexp.MustCompile(`\bwith\s*\(\s*(?:\w+\s*\.\s*)*$`)
	withBlock    = regexp.MustCompile(`^\s*\)\s*\{`)
	importLine   = regexp.MustCompile(`(?m)^\s*import\s+(\w+(?:\.\w+)*)(\.\*)?`)
	scriptValue  = regexp.MustCompile(`\b(?:(va[lr])|fun)\s+(?:<[^>\n]*>\s*)?(?:[A-Z][\w.]*(?:<[^>\n]*>)?\??\.)?(?:([A-Za-z_]\w*)|\(([^)]*)\))`)
	// declaresName and assignsName are the text around a name that is not a
	// use of its value.
	declaresName = regexp.MustCompile(`\b(?:va[lr]|fun)\s+$`)
	assignsName  = regexp.MustCompile(`^\s*=[^=]`)
	// simpleTemplate is a "$name" template, which codeParts leaves out.
	simpleTemplate = regexp.MustCompile(`\$([A-Za-z_]\w*)`)
	ownMember      = regexp.MustCompile(`\bthis\s*\??\.\s*$`)
)

// typedBlock is a block with a task for its receiver, and the types the build
// gives that task. A type in a form this reader does not read holds a space.
type typedBlock struct {
	open, close int
	types       []string
}

// taskChainReader collects the blocks of the call chains that start at a task
// container or at a value that holds a task.
type taskChainReader struct {
	code   string
	blocks []typedBlock
	// values holds the types of the tasks each name is declared from, and
	// containers the names that are the task container.
	values     map[string][]string
	containers map[string]bool
}

// read follows the chain whose first member starts at at. call is the call
// that ended there, or "".
func (r *taskChainReader) read(start, at int, call string, container bool, types []string) {
	code := r.code
	types = slices.Clone(types)
	typed := false
	for {
		rest := code[at:]
		trimmed := strings.TrimLeft(rest, " \t\r\n")
		from := at + len(rest) - len(trimmed)
		if m := chainTypes.FindStringSubmatchIndex(rest); m != nil && call != "" {
			for _, argument := range splitArguments(rest[m[2]:m[3]]) {
				name, _, _ := strings.Cut(strings.TrimSpace(argument), "<")
				types = append(types, name)
			}
			typed = true
			at += m[1]
			continue
		}
		if strings.HasPrefix(trimmed, "[") && container {
			end := closerOf(code[from+1:])
			if end < 0 {
				return
			}
			at, container = from+end+2, false
			continue
		}
		if strings.HasPrefix(trimmed, "(") && call != "" {
			end := closerOf(code[from+1:])
			if end < 0 {
				return
			}
			if !typed {
				types = append(types, argumentTypes(call, code[from+1:from+1+end])...)
			}
			at = from + end + 2
			continue
		}
		if strings.HasPrefix(trimmed, "{") {
			end := closerOf(code[from+1:])
			if end < 0 {
				end = len(code) - from - 1
			}
			block := typedBlock{from, from + 1 + end, slices.Clone(types)}
			if container {
				block.types = []string{"the task container"}
			}
			r.blocks = append(r.blocks, block)
			if at = from + end + 2; at >= len(code) {
				return
			}
			call = ""
			continue
		}
		if m := chainMember.FindStringSubmatchIndex(rest); m != nil {
			name := rest[m[2]:m[3]]
			at += m[1]
			if container && !containerScope[name] {
				if !taskChain[name] {
					types = append(types, "accessor "+name)
				}
				container = false
			} else if !taskChain[name] {
				return
			}
			call, typed = name, false
			continue
		}
		if m := chainCast.FindStringSubmatchIndex(rest); m != nil {
			types = append(types, rest[m[2]:m[3]])
			at += m[1]
			if m[4] >= 0 {
				call = ""
				continue
			}
		}
		break
	}
	before := code[:start]
	if m := chainValue.FindStringSubmatch(before); m != nil {
		if container {
			r.containers[m[1]] = true
		} else {
			r.values[m[1]] = append(r.values[m[1]], types...)
		}
	}
	if m := withBlock.FindStringIndex(code[at:]); m != nil && withCall.MatchString(before) {
		r.read(start, at+m[1]-1, "", container, types)
	}
}

// argumentTypes returns the task types the arguments of call give. An
// argument in the place of a type that is not a class literal is one this
// reader does not read.
func argumentTypes(call, arguments string) []string {
	if !typeCalls[call] && !nameCalls[call] {
		return nil
	}
	types := []string{}
	for _, m := range classLiteral.FindAllStringSubmatch(arguments, -1) {
		types = append(types, m[1])
	}
	given := slices.DeleteFunc(splitArguments(arguments), func(a string) bool { return strings.TrimSpace(a) == "" })
	if len(types) == 0 && (typeCalls[call] && len(given) > 0 || nameCalls[call] && (len(given) > 1 || strings.Contains(arguments, "mapOf"))) {
		types = append(types, "type from "+call)
	}
	return types
}

// taskTypeBlocks returns every block of code whose receiver is a task or the
// task container.
func taskTypeBlocks(code string) []typedBlock {
	r := &taskChainReader{code: code, values: map[string][]string{}, containers: map[string]bool{}}
	for _, m := range chainStart.FindAllStringIndex(code, -1) {
		if declaresName.MatchString(code[:m[0]]) {
			continue
		}
		if code[m[0]:m[1]] == "task" {
			r.read(m[0], m[1], "task", false, nil)
		} else {
			r.read(m[0], m[1], "", true, nil)
		}
	}
	// t { }, t.configure { } and with(t) { } after val t = tasks.named("x").
	done := map[string]bool{}
	for range 8 {
		names := []string{}
		for name := range r.values {
			names = append(names, name)
		}
		for name := range r.containers {
			names = append(names, name)
		}
		slices.Sort(names)
		pending := false
		for _, name := range slices.Compact(names) {
			if done[name] || name == "tasks" {
				continue
			}
			done[name], pending = true, true
			for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).FindAllStringIndex(code, -1) {
				if !declaresName.MatchString(code[:m[0]]) && !member(code, m[0]) {
					r.read(m[0], m[1], "", r.containers[name], r.values[name])
				}
			}
		}
		if !pending {
			break
		}
	}
	return r.blocks
}

// hiddenValue returns a val, var or function of build used in the block of a
// task whose type can have a member of that name, and that type. Kotlin reads
// the member there, and this reader the script's own value. A type is known
// by taskTypes, or vouched for by knownNames (GMS-V0-004).
func hiddenValue(build string, knownNames []string) (name, taskType string) {
	code := blankStrings(build)
	blocks := taskTypeBlocks(code)
	if len(blocks) == 0 {
		return "", ""
	}
	type value struct {
		at       int
		function bool
	}
	values := map[string][]value{}
	for _, m := range scriptValue.FindAllStringSubmatchIndex(code, -1) {
		names := []string{}
		if m[4] >= 0 {
			names = append(names, code[m[4]:m[5]])
		} else {
			names = usedName.FindAllString(code[m[6]:m[7]], -1)
		}
		for _, n := range names {
			values[n] = append(values[n], value{m[0], m[2] < 0})
		}
	}
	for _, block := range blocks {
		unlisted := ""
		members := map[string]bool{}
		for name := range taskTypes["Task"].members {
			members[name] = true
		}
		for _, t := range block.types {
			known, ok := listedType(code, t)
			if !ok && !slices.Contains(knownNames, t[strings.LastIndexByte(t, '.')+1:]) {
				unlisted = t
			}
			for name := range known.members {
				members[name] = true
			}
		}
		around := openBlocks(code, block.open)
		parts := codeParts(build[block.open+1 : block.close])
		for _, m := range simpleTemplate.FindAllStringSubmatch(build[block.open+1:block.close], -1) {
			parts = append(parts, m[1])
		}
		for _, part := range parts {
			for _, u := range usedName.FindAllStringIndex(part, -1) {
				name, before, after := part[u[0]:u[1]], part[:u[0]], part[u[1]:]
				if values[name] == nil || unlisted == "" && !members[name] || declaresName.MatchString(before) ||
					assignsName.MatchString(after) || member(part, u[0]) && !ownMember.MatchString(before) {
					continue
				}
				called := strings.HasPrefix(strings.TrimLeft(after, " \t"), "(")
				for _, v := range values[name] {
					// A listed type's functions are not in its members.
					if v.function != called || v.function && unlisted == "" || v.at > block.open && v.at < block.close {
						continue
					}
					if outer := openBlocks(code, v.at); len(outer) <= len(around) && slices.Equal(outer, around[:len(outer)]) {
						if unlisted == "" {
							unlisted = strings.Join(append([]string{"Task"}, block.types...), ", ")
						}
						return name, unlisted
					}
				}
			}
		}
	}
	return "", ""
}

// listedType returns the taskTypes entry a build file means by name. An
// import or a declaration of the build's own can give a simple name to
// another type.
func listedType(code, name string) (taskType, bool) {
	dot := strings.LastIndexByte(name, '.')
	simple := name[dot+1:]
	known, ok := taskTypes[simple]
	if !ok || dot >= 0 && name[:dot] != known.pkg {
		return taskType{}, false
	}
	if dot >= 0 {
		return known, true
	}
	if regexp.MustCompile(`\b(?:class|interface|object|typealias)\s+` + simple + `\b|\bimport\s+[\w.]+\s+as\s+` + simple + `\b`).MatchString(code) {
		return taskType{}, false
	}
	for _, m := range importLine.FindAllStringSubmatch(code, -1) {
		if m[2] != "" && !strings.HasPrefix(m[1]+".", "org.gradle.") || strings.HasSuffix(m[1], "."+simple) && m[1] != known.pkg+"."+simple {
			return taskType{}, false
		}
	}
	return known, true
}
