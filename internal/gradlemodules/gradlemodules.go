// SPDX-License-Identifier: Apache-2.0

// Package gradlemodules selects the Gradle test tasks a change can affect
// at module granularity (GMS-V0-001 to GMS-V0-012). It reads the
// settings includes and each included module's build file as text, never
// runs Gradle, and fails closed: anything it cannot model keeps the
// project's whole declared suite.
package gradlemodules

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// MaxFileBytes bounds one settings or build file; a larger one is not
// modelled and the selection is Full (GMS-V0-003).
const MaxFileBytes = 1 << 20

// Config is the project's `gradle` member of .corvint/test-commands.json
// (GMS-V0-002).
type Config struct {
	// Argv is the Gradle launcher and its options; the selected tasks are
	// appended to it.
	Argv []string `json:"argv"`
	// Task is the test task each selected module runs unless Modules names
	// it, such as testDebugUnitTest.
	Task string `json:"task"`
	// Languages names each declared language whose whole suite this
	// selection replaces when it narrows.
	Languages []string `json:"languages"`
	// Modules overrides Task per Gradle project path; an empty list
	// declares a module that has no test task to run.
	Modules map[string][]string `json:"modules,omitempty"`
	// Always lists tasks every narrowed selection runs.
	Always []string `json:"always,omitempty"`
	// Ignore lists path globs no Gradle test task can read: `dir/**`, a
	// `**/*.ext` suffix, or an exact path.
	Ignore []string `json:"ignore,omitempty"`
	// Reads declares, per Gradle project path, the repository paths (a
	// directory or a file) its tests read at run time outside its own
	// directory; a change there selects the module (GMS-V0-008).
	Reads map[string][]string `json:"reads,omitempty"`
	// ComputedReads vouches, per Gradle project path, for the exact
	// arguments of computed `rootProject.file` reads in its build file that
	// name nothing a test reads in the repository, such as a release
	// keystore chosen by an environment variable, and the exact string
	// literals, quotes included, of computed module-relative path-call
	// arguments that stay under their static prefix. Any other computed
	// root or path-call read still selects Full (GMS-V0-004). The root
	// project, ":", vouches for the keys of property and environment lookups
	// whose paths the root build file reads.
	ComputedReads map[string][]string `json:"computedReads,omitempty"`
	// ComputedSettings vouches for the exact arguments of computed uri,
	// file and includeBuild calls in the settings file that name nothing
	// inside the repository, such as a sibling checkout chosen by an
	// environment variable. Any other computed settings path selects Full
	// (GMS-V0-004).
	ComputedSettings []string `json:"computedSettings,omitempty"`
	// KnownNames vouches for names the build scripts use that this reader
	// does not know, such as another plugin's settings: each reads no path
	// in the repository that a string next to it does not name
	// (GMS-V0-004).
	KnownNames []string `json:"knownNames,omitempty"`
}

// Validate refuses a declaration the selector cannot apply exactly.
func (c Config) Validate() error {
	if len(c.Argv) == 0 || c.Argv[0] == "" {
		return errors.New("gradle.argv is empty")
	}
	if !taskName(c.Task) {
		return fmt.Errorf("gradle.task %q is not a task name", c.Task)
	}
	if len(c.Languages) == 0 {
		return errors.New("gradle.languages is empty")
	}
	for _, language := range c.Languages {
		if language == "" || language == "go" {
			return fmt.Errorf("gradle.languages has an invalid language %q", language)
		}
	}
	for _, module := range slices.Sorted(maps.Keys(c.Modules)) {
		tasks := c.Modules[module]
		if !projectPath(module) {
			return fmt.Errorf("gradle.modules has an invalid project path %q", module)
		}
		for _, task := range tasks {
			if !taskName(task) {
				return fmt.Errorf("gradle.modules[%q] has an invalid task %q", module, task)
			}
		}
	}
	for _, task := range c.Always {
		if !taskName(task) && !qualifiedTask(task) {
			return fmt.Errorf("gradle.always has an invalid task %q", task)
		}
	}
	for _, module := range slices.Sorted(maps.Keys(c.Reads)) {
		paths := c.Reads[module]
		if !projectPath(module) {
			return fmt.Errorf("gradle.reads has an invalid project path %q", module)
		}
		for _, read := range paths {
			if clean, ok := relativeDir(".", read); !ok || clean != strings.TrimSuffix(read, "/") {
				return fmt.Errorf("gradle.reads[%q] has an invalid path %q", module, read)
			}
		}
	}
	for _, module := range slices.Sorted(maps.Keys(c.ComputedReads)) {
		arguments := c.ComputedReads[module]
		if module != ":" && !projectPath(module) {
			return fmt.Errorf("gradle.computedReads has an invalid project path %q", module)
		}
		for _, argument := range arguments {
			if !validReadsEntry(argument) {
				return fmt.Errorf("gradle.computedReads[%q] has an invalid argument %q", module, argument)
			}
		}
	}
	for _, name := range c.KnownNames {
		if !plainName.MatchString(name) {
			return fmt.Errorf("gradle.knownNames has an invalid name %q", name)
		}
	}
	for _, argument := range c.ComputedSettings {
		if !validSettingsEntry(argument) {
			return fmt.Errorf("gradle.computedSettings has an invalid argument %q", argument)
		}
	}
	for _, glob := range c.Ignore {
		if glob == "" || strings.HasPrefix(glob, "/") || strings.Contains(glob, "..") {
			return fmt.Errorf("gradle.ignore has an invalid glob %q", glob)
		}
	}
	return nil
}

// Selection is the module decision for one change set. Full means the whole
// declared suite runs, for Reason. Otherwise Tasks (possibly empty) are the
// exact tasks to run and Modules the selected Gradle project paths, each
// with the changed path or dependency that selected it in Why. Owned are
// the changed paths a module owns, which the selected tasks cover even when
// no language runner claims them (a resource, GMS-V0-011).
type Selection struct {
	Full    bool
	Reason  string
	Modules []string
	Tasks   []string
	Why     map[string]string
	Owned   []string
}

func full(format string, args ...any) Selection {
	return Selection{Full: true, Reason: fmt.Sprintf(format, args...)}
}

// rootConfig are the root-level files that configure every module
// (GMS-V0-005).
var rootConfig = map[string]bool{
	"settings.gradle": true, "settings.gradle.kts": true, "build.gradle": true, "build.gradle.kts": true,
	"gradle.properties": true, "gradlew": true, "gradlew.bat": true, "local.properties": true,
}

// configDirs are root-level directories whose every file configures the
// build (GMS-V0-005).
var configDirs = []string{"gradle/", "build-logic/", "buildSrc/"}

// Select decides the Gradle tasks for changed repository-relative paths
// read against fsys, the planned tree (GMS-V0-004 to GMS-V0-010). observed
// are test files another selector already chose for the change; each one's
// module runs too, so the module selection never drops them (GMS-V0-013).
func Select(fsys fs.FS, config Config, changed, observed []string) Selection {
	if err := config.Validate(); err != nil {
		return full("%s", err)
	}
	if len(changed) == 0 && len(observed) == 0 {
		return Selection{Modules: []string{}, Tasks: []string{}, Why: map[string]string{}, Owned: []string{}}
	}
	for _, name := range changed {
		if rootConfig[name] {
			return full("%s configures every Gradle module", name)
		}
		for _, dir := range configDirs {
			if strings.HasPrefix(name, dir) {
				return full("%s configures every Gradle module", name)
			}
		}
	}
	project, err := readProject(fsys, config.ComputedReads, config.ComputedSettings, config.KnownNames)
	if err != nil {
		return full("%s", err)
	}
	for _, module := range slices.Sorted(maps.Keys(config.Modules)) {
		if _, ok := project.dirs[module]; !ok {
			return full("gradle.modules names %s, which the settings do not include", module)
		}
	}
	for _, module := range slices.Sorted(maps.Keys(config.Reads)) {
		if _, ok := project.dirs[module]; !ok {
			return full("gradle.reads names %s, which the settings do not include", module)
		}
		for _, read := range config.Reads[module] {
			project.addShared(strings.TrimSuffix(read, "/"), module)
		}
	}
	project.addBuildReaders()
	// A read through a link inside the checkout names another path than the
	// one a change there has: shared -> core/fixtures (GMS-V0-004).
	// So is a module directory reached through a link: alias -> core.
	paths := slices.Collect(maps.Keys(project.shared))
	paths = append(paths, project.ownReads...)
	paths = append(paths, project.fullPrefixes...)
	for _, dir := range project.dirs {
		paths = append(paths, dir)
	}
	slices.Sort(paths)
	for _, prefix := range paths {
		if link, err := linkOn(fsys, prefix); err != nil {
			return full("%s cannot be read: %v", prefix, err)
		} else if link != "" {
			return full("%s is reached through the link %s, which is not modelled", prefix, link)
		}
	}
	for _, module := range slices.Sorted(maps.Keys(config.ComputedReads)) {
		if _, ok := project.dirs[module]; !ok && module != ":" {
			return full("gradle.computedReads names %s, which the settings do not include", module)
		}
	}
	why := map[string]string{}
	owned := []string{}
	for _, name := range changed {
		if ignored(config.Ignore, name) {
			continue
		}
		for _, prefix := range project.fullPrefixes {
			if within(name, prefix) {
				return full("%s is read by the Gradle settings", name)
			}
		}
		owners := project.owners(name)
		if len(owners) == 0 {
			return full("%s is owned by no Gradle module", name)
		}
		owned = append(owned, name)
		for _, owner := range owners {
			if _, seen := why[owner]; !seen {
				why[owner] = name + " changed"
			}
		}
	}
	for _, name := range observed {
		owners := project.owners(name)
		if len(owners) == 0 {
			return full("selected test %s is owned by no Gradle module", name)
		}
		for _, owner := range owners {
			if _, seen := why[owner]; !seen {
				why[owner] = "selected test " + name
			}
		}
	}
	// Every module that depends on a selected module, directly or
	// transitively, can observe the change (GMS-V0-007).
	queue := slices.Sorted(maps.Keys(why))
	for len(queue) > 0 {
		module := queue[0]
		queue = queue[1:]
		for _, dependent := range project.dependents[module] {
			if _, seen := why[dependent]; !seen {
				why[dependent] = "depends on " + module
				queue = append(queue, dependent)
			}
		}
	}
	modules := slices.Sorted(maps.Keys(why))
	tasks := []string{}
	for _, module := range modules {
		moduleTasks, declared := config.Modules[module]
		if !declared {
			moduleTasks = []string{config.Task}
		}
		for _, task := range moduleTasks {
			tasks = append(tasks, module+":"+task)
		}
	}
	if len(modules) != 0 {
		for _, task := range config.Always {
			if !slices.Contains(tasks, task) {
				tasks = append(tasks, task)
			}
		}
	}
	return Selection{Modules: modules, Tasks: tasks, Why: why, Owned: owned}
}

// project is the modelled settings: each included project path's directory,
// the directories other modules' build files read, the reverse dependency
// edges and the paths the settings themselves read.
type project struct {
	dirs         map[string]string
	shared       map[string][]string // directory prefix -> modules that read it
	reads        []sharedRead
	dependents   map[string][]string
	fullPrefixes []string
	// ownReads are reads inside the reader's own directory: they need no
	// owner, but a link under one still reads elsewhere (GMS-V0-004).
	ownReads []string
}

// sharedRead is one directory prefix that a module reads.
type sharedRead struct{ prefix, module string }

// ownRead reports whether a read of clean by module needs no record: it is
// inside module's own directory and no nested module's directory overlaps
// it, so every change under it already selects module. With :app and
// :app:fixtures both included, :app reading app/fixtures/data must be
// recorded, since owners gives that path to :app:fixtures alone (GMS-V0-008).
func (p project) ownRead(clean, module string) bool {
	dir := p.dirs[module]
	if !within(clean, dir) {
		return false
	}
	for other, otherDir := range p.dirs {
		if other != module && len(otherDir) > len(dir) && within(otherDir, dir) && (within(clean, otherDir) || within(otherDir, clean)) {
			return false
		}
	}
	return true
}

func (p project) owners(name string) []string {
	best, owner := -1, ""
	for module, dir := range p.dirs {
		if within(name, dir) && len(dir) > best {
			best, owner = len(dir), module
		}
	}
	owners := []string{}
	if owner != "" {
		owners = append(owners, owner)
	}
	for prefix, modules := range p.shared {
		if within(name, prefix) {
			for _, module := range modules {
				if !slices.Contains(owners, module) {
					owners = append(owners, module)
				}
			}
		}
	}
	sort.Strings(owners)
	return owners
}

var (
	includeCall = regexp.MustCompile(`\binclude\b\s*(\(?)`)
	// rootReference finds a root directory taken as a value. Outside a
	// modelled read (rootDir.resolve, rootProject.layout.projectDirectory
	// .dir/.file) it is a computed read: "$rootDir/core/fixtures" or
	// File(rootDir, "x") (GMS-V0-004).
	// plainPath is a literal that can name a file: spaces allowed, no quotes,
	// escapes or templates.
	plainPath       = regexp.MustCompile(`^[A-Za-z0-9_.\-/ ]+$`)
	rootSourceValue = regexp.MustCompile(`(?m)\bsrcDirs?\b[^\n;]*\b(?:rootDir|projectDir|layout\s*\.\s*projectDirectory)\s*(?:\.\s*(?:asFile|path)\s*)?(?:[\]),]|$)`)
	rootReference   = regexp.MustCompile(`\b(?:rootDir|rootProject\s*\.\s*(?:projectDir|rootDir)|rootProject\s*\.\s*layout\s*\.\s*projectDirectory)\b`)
	modelledRoot    = regexp.MustCompile(`^(?:\s*\.\s*resolve\b|\s*\.\s*(?:dir|file)\s*\()`)
	// chainedPath is a call after a root read that names another path.
	// It may follow any run of property reads and no-argument calls, as
	// .asFile.resolveSibling("x") or .get().asFile.parentFile does.
	chainedPath = regexp.MustCompile(`^(?:\s*\.\s*[A-Za-z_]\w*(?:\s*\(\s*\))?)*\s*(?:\.\s*(?:resolve\w*|parent\w*|getParent\w*|canonical\w*|absolute\w*|getCanonical\w*|getAbsolute\w*|dir|file|files|div|sibling\w*|relativize|normalize|toPath)\b|/)`)
	// relativeTo(rootDir) names a path relative to the root and reads nothing.
	relativeToRoot = regexp.MustCompile(`\brelativeTo\s*\(\s*$`)
	quoted         = regexp.MustCompile(`^\s*["'](:[^"']*)["']\s*$`)
	projectDir     = regexp.MustCompile(`(?i)projectDir|buildFileName`)
	settingsHook   = regexp.MustCompile(`\b(?:beforeProject|afterProject|allprojects|subprojects|projectsLoaded|projectsEvaluated)\b`)
	settingsPath   = regexp.MustCompile(`\b(?:uri|file|files|includeBuild|resolve)\s*\(\s*["']([^"'$]+)["']`)
	projectCall    = regexp.MustCompile(`\bproject\s*\(\s*(?:path\s*[=:]\s*)?([^,)]*)`)
	projectLiteral = regexp.MustCompile(`^["'](:[^"'$]*)["']\s*$`)
	// projects.`core` is Kotlin's quoted accessor, which accessor does not
	// read (GMS-V0-004).
	quotedAccessor = regexp.MustCompile("\\bprojects\\s*\\.\\s*`")
	accessor       = regexp.MustCompile(`\bprojects((?:\.[A-Za-z_][A-Za-z0-9_]*)+)`)
	rootFile       = regexp.MustCompile(`\b(?:rootProject\s*\.\s*file|(?:rootDir|rootProject\s*\.\s*(?:projectDir|rootDir))\s*\.\s*resolve|rootProject\s*\.\s*layout\s*\.\s*projectDirectory\s*\.\s*(?:dir|file))\s*\(([^)]*)\)?`)
	rootLiteral    = regexp.MustCompile(`^\s*["']([^"'$]+)["']\s*$`)
	// An escaped quote, as in 'it\'s', does not end the string: reading it
	// as the end would hide the code after the real end (GMS-V0-004).
	stringLiteral = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'`)
	parentSegment = regexp.MustCompile(`(?:^|/)\.\.(?:/|$)`)
	pathCall      = regexp.MustCompile(`\b(?:file|files|fileTree|srcDir|srcDirs|setSrcDirs|dir|rootDir\.resolve)\s*\(`)
	settingsWalk  = regexp.MustCompile(`\.\s*(?:walk\w*|listFiles|list|listDirectoryEntries|useDirectoryEntries|forEachDirectoryEntry|eachFile\w*|eachDir\w*|traverse)\s*[({]|\bfileTree\s*[({]`)
	settingsCall  = regexp.MustCompile(`\b(?:uri|file|files|dirs?|includeBuild|resolve)\s*\(`)
	includedBuild = regexp.MustCompile(`^includeBuild\b`)
	solePathCall  = regexp.MustCompile(`^(?:[A-Za-z_][\w.]*\.)?(?:file|files|srcDir|srcDirs|dir|resolve)\s*\(\s*(?:"[^"$]*"|'[^'$]*')\s*\)$`)
	soleLiteral   = regexp.MustCompile(`^\s*(?:"[^"$]*"|'[^'$]*')\s*$`)
	// settingsJavaRead finds a Java file API call in settings; settingsRoot
	// is the root directory a File(dir, "x") read starts from.
	settingsJavaRead = regexp.MustCompile(`(?:^|[^\w.]|\b(?:java\s*\.\s*(?:io|nio\s*\.\s*file|util\s*\.\s*(?:zip|jar))|kotlin\s*\.\s*io\s*\.\s*path)\s*\.\s*)(?:File|FileInputStream|FileReader|RandomAccessFile|ZipFile|JarFile|Path|Paths\s*\.\s*get|Path\s*\.\s*of|Files\s*\.\s*[A-Za-z_]\w*)\s*\(`)
	settingsRoot     = regexp.MustCompile(`^(?:settings\s*\.\s*)?(?:rootDir|settingsDir|rootProject\s*\.\s*projectDir)$`)
	// appliedScript finds apply(from = ...), apply from: ..., apply { from(...) },
	// apply(mapOf("from" to ...)) and apply([from: ...]).
	appliedScript = regexp.MustCompile(`\bapply\s*(?:\{[^}]*?|\(\s*(?:mapOf\s*\(\s*)?\[?\s*["']?)?from\b`)
	// projectRename finds a settings rename such as project(":a").name = "b",
	// which changes the task path but not the directory.
	projectRename = regexp.MustCompile(`\.\s*name\s*=[^=]|\bsetName\s*\(`)
	// otherProject finds a handle on another project than by project(":x")
	// or rootProject.member.
	otherProject   = regexp.MustCompile(`(?m)(?:^|[^.\w])parent\s*(?:!!|\??\.)|\b(?:project|this)\s*\??\.\s*(?:parent|getParent)\b|\bgradle\s*\??\.\s*(?:rootProject|parent|includedBuilds?)\b|\b(?:getRootProject|evaluationDependsOn|evaluationDependsOnChildren|getByPath|findByPath|isolated)\b`)
	rootWord       = regexp.MustCompile(`\brootProject\b`)
	accessorRoot   = regexp.MustCompile(`\bprojects\b`)
	dynamicProject = regexp.MustCompile(`\b(?:subprojects|allprojects)\s*\{`)
	// crossProject configures or reads another project from a module's
	// build file: project(":app") { dependencies { ... } }, project(":app").x
	// and configure(project(":app")) (GMS-V0-004).
	// projectLookup finds a project some way other than a literal
	// project(":x"): findProject(":core")!!, rootProject.project(":core"),
	// rootProject.subprojects, getChildProjects() (GMS-V0-004).
	// rootMember is a member of the root project a module build uses. Only
	// the modelled root reads (file, projectDir, rootDir, layout) and its
	// values (extra, name, version, properties) are allowed; rootProject.files("core/fixtures") or rootProject.fileTree
	// would read a module's files unrecorded (GMS-V0-004).
	rootMember    = regexp.MustCompile(`\brootProject\s*\.\s*([A-Za-z_]\w*)`)
	projectLookup = regexp.MustCompile(`\b(?:findProject|getChildProjects|childProjects|getAllprojects|getSubprojects)\b|\brootProject\s*\.\s*(?:project|subprojects|allprojects|findProject)\b`)
	// projectByName looks up any project by a name: map(::project).
	projectByName = regexp.MustCompile("::\\s*`?project\\b")
	crossProject  = regexp.MustCompile(`\bproject\s*\([^()]*\)\s*[{.]|\bproject\s*\(\s*(?:path\s*[=:]\s*)?["'][^"']*["']\s*,|\bconfigure\s*\(\s*(?:(?:listOf|setOf|arrayOf)\s*\(\s*)?project\b`)
)

// stripComments removes `//` and `/* */` comments outside string literals,
// keeping each comment's newlines. A comment marker inside a string, such as
// the `//` of a URL, is text, not a comment: stripping it would erase the
// code after it (GMS-V0-004). A raw string that holds a quote or a
// backslash, an unterminated string and an unterminated block comment are
// not modelled: later passes pair quotes one by one, and such a string would
// shift every pair after it. stripComments reports false for each, and the
// caller selects Full.
func stripComments(text string) (string, bool) {
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], `"""`):
			end := strings.Index(text[i+3:], `"""`)
			if end < 0 || strings.ContainsAny(text[i+3:i+3+end], "\"\\") || strings.HasPrefix(text[i+3+end+3:], `"`) {
				return "", false
			}
			out = append(out, text[i:i+3+end+3]...)
			i += 3 + end + 3
		case text[i] == '"' || text[i] == '\'':
			end := i + 1
			for end < len(text) && text[end] != text[i] && text[end] != '\n' {
				if text[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(text) || text[end] != text[i] {
				return "", false
			}
			out = append(out, text[i:end+1]...)
			i = end + 1
		case strings.HasPrefix(text[i:], "//"):
			end := strings.IndexByte(text[i:], '\n')
			if end < 0 {
				return string(out), true
			}
			i += end
		case strings.HasPrefix(text[i:], "/*"):
			// Kotlin block comments nest.
			depth, j := 1, i+2
			for ; depth > 0 && j < len(text); j++ {
				switch {
				case strings.HasPrefix(text[j:], "/*"):
					depth, j = depth+1, j+1
				case strings.HasPrefix(text[j:], "*/"):
					depth, j = depth-1, j+1
				case text[j] == '\n':
					out = append(out, '\n')
				}
			}
			if depth > 0 {
				return "", false
			}
			// A comment separates tokens: val/* c */p is val p, not valp.
			out = append(out, ' ')
			i = j
		case text[i] == '.':
			// projects\n    .core and rootDir\n    .resolve("x") are one
			// reference: join a member access across whitespace so each
			// pattern reads it as written on one line (GMS-V0-004).
			// Trimming in place keeps the join linear in the file's size.
			for len(out) > 0 && strings.IndexByte(" \t\r\n", out[len(out)-1]) >= 0 {
				out = out[:len(out)-1]
			}
			out = append(out, '.')
			i++
			for i < len(text) && strings.IndexByte(" \t\r\n", text[i]) >= 0 {
				i++
			}
		default:
			out = append(out, text[i])
			i++
		}
	}
	return string(out), true
}

// readProject reads the settings and every build file. It reports all the
// refusals it finds, in file order (GMS-V0-021).
func readProject(fsys fs.FS, vouched map[string][]string, vouchedSettings []string, knownNames []string) (project, error) {
	settingsName, settings, err := readFirst(fsys, "settings.gradle.kts", "settings.gradle")
	if err != nil {
		return project{}, err
	}
	if settingsName == "" {
		return project{}, errors.New("the repository has no settings.gradle(.kts)")
	}
	text, ok := stripComments(settings)
	if !ok {
		return project{}, fmt.Errorf("%s has a string or comment this reader does not model", settingsName)
	}
	found := &refusals{}
	// incomplete is set when p.dirs may lack a module, so a module missing
	// from it is not refused again for that.
	incomplete := false
	if projectDir.MatchString(text) {
		incomplete = true
		found.add(offset(projectDir, text), "%s remaps a project directory or build file", settingsName)
	}
	if settingsHook.MatchString(text) {
		incomplete = true
		found.add(offset(settingsHook, text), "%s configures projects from the settings", settingsName)
	}
	// An applied script can include modules this reader never sees.
	if appliedScript.MatchString(text) {
		incomplete = true
		found.add(offset(appliedScript, text), "%s applies another script, which is not modelled", settingsName)
	}
	// rootProject.name names the build, not a task path; any other rename
	// moves a project's task path away from its directory (GMS-V0-004).
	for _, loc := range projectRename.FindAllStringIndex(text, -1) {
		if !strings.HasSuffix(strings.TrimRight(text[:loc[0]], " \t"), "rootProject") {
			incomplete = true
			found.add(loc[0], "%s renames a project, which is not modelled", settingsName)
		}
	}
	p := project{dirs: map[string]string{}, shared: map[string][]string{}, dependents: map[string][]string{}}
	for _, loc := range includeCall.FindAllStringSubmatchIndex(text, -1) {
		if loc[3] == loc[2] {
			incomplete = true
			found.add(loc[0], "%s names include without calling it, which is not modelled", settingsName)
			continue
		}
		// include( may span lines: read up to its closing parenthesis.
		arguments, ok := callArguments(text[loc[1]:])
		if !ok {
			incomplete = true
			found.add(loc[0], "%s has an include call without a closing parenthesis", settingsName)
			continue
		}
		// Kotlin allows one trailing comma.
		if n := len(arguments); n > 1 && strings.TrimSpace(arguments[n-1]) == "" {
			arguments = arguments[:n-1]
		}
		for _, argument := range arguments {
			literal := quoted.FindStringSubmatch(argument)
			if literal == nil || !projectPath(literal[1]) {
				incomplete = true
				found.add(loc[0], "%s includes %q, which is not a literal project path", settingsName, strings.TrimSpace(argument))
				continue
			}
			p.dirs[literal[1]] = strings.ReplaceAll(strings.TrimPrefix(literal[1], ":"), ":", "/")
		}
	}
	if len(p.dirs) == 0 && !incomplete {
		found.add(0, "%s includes no project", settingsName)
	}
	// A settings path the reader cannot follow could make any directory an
	// included build or a module's home, so each one must be one literal
	// (GMS-V0-004).
	scan := scanLiterals(text)
	uses := newCoverage(text)
	const settingsKey = "gradle.computedSettings"
	for _, call := range settingsCall.FindAllStringIndex(text, -1) {
		arguments, ok := callArguments(text[call[1]:])
		if !ok {
			found.add(call[0], "settings has an unbalanced call, which is not modelled")
			continue
		}
		// file("core/a.toml").resolveSibling("b.toml") reads b.toml.
		if end := callEnd(text[call[1]:]); end >= 0 && chainedPath.MatchString(text[call[1]+end:]) {
			found.add(call[0], "settings chains a call that changes a path it reads, which is not modelled")
		}
		whole := uses.wholeCall(text, call[0], call[1], scan)
		for _, argument := range arguments {
			argument = strings.TrimSpace(argument)
			// A sole nested path call is checked at its own match.
			if !soleLiteral.MatchString(argument) && !solePathCall.MatchString(argument) &&
				!names(vouchedSettings, argument) && !uses.covers(call[0], vouchedSettings) {
				entry := advise(argument, whole, validSettingsEntry, func(entry string) bool {
					return names([]string{entry}, argument) || uses.covers(call[0], []string{entry})
				})
				found.add(call[0], "settings reads a computed path %q that gradle.computedSettings does not vouch for%s", argument, addEntry(entry, settingsKey))
				vouchedSettings = withEntry(vouchedSettings, entry)
			}
			if includedBuild.MatchString(text[call[0]:call[1]]) && !soleLiteral.MatchString(argument) && !solePathCall.MatchString(argument) && namesCheckout(argument, scan) {
				found.add(call[0], "settings includes the build %q, which can hold the checkout itself and is not modelled", argument)
			}
			// files("a", "b") reads both: every literal argument is a
			// settings read, not only the first.
			if soleLiteral.MatchString(argument) {
				placed := func(vouched []string) bool {
					return vouchedAt(text, call[0], vouched) || uses.covers(call[0], vouched)
				}
				if !settingsRooted(text, call[0], scan) && !placed(vouchedSettings) {
					entry := advise("it", whole, validSettingsEntry, func(entry string) bool { return placed([]string{entry}) })
					found.add(call[0], "settings reads %s from a directory other than the root directory, which is not modelled%s", argument, addEntry(entry, settingsKey))
					vouchedSettings = withEntry(vouchedSettings, entry)
				}
				read := strings.Trim(argument, `"'`)
				if strings.Contains(read, `\`) {
					found.add(call[0], "settings reads an escaped path %q, which is not modelled", read)
					continue
				}
				clean, err := settingsRead(read)
				if err != nil {
					found.add(call[0], "%s", err)
					continue
				}
				if clean != "" {
					p.fullPrefixes = append(p.fullPrefixes, clean)
				}
			}
		}
	}
	// A Java file API resolves a relative path against the JVM's working
	// directory, which Gradle does not fix, so only a path under the root
	// directory, File(rootDir, "x"), is placed; any other is refused
	// (GMS-V0-004).
	literals := scan
	// A directory walk or listing (rootDir.walkTopDown(), dir.listFiles())
	// finds the files it reads at run time, so no literal places them
	// (GMS-V0-004).
	for _, walk := range settingsWalk.FindAllStringIndex(text, -1) {
		if literalAt(literals, walk[0]) < 0 {
			found.add(walk[0], "settings walks or lists a directory (%s), which finds the files it reads at run time and is not modelled", strings.TrimSpace(strings.TrimLeft(text[walk[0]:walk[1]-1], ".")))
		}
	}
	for _, call := range settingsJavaRead.FindAllStringIndex(text, -1) {
		if literalAt(literals, call[0]) >= 0 {
			continue
		}
		arguments, ok := callArguments(text[call[1]:])
		if !ok {
			found.add(call[0], "settings has an unbalanced call, which is not modelled")
			continue
		}
		if end := callEnd(text[call[1]:]); end >= 0 && chainedPath.MatchString(text[call[1]+end:]) {
			found.add(call[0], "settings chains a call that changes a path it reads, which is not modelled")
		}
		first := strings.TrimSpace(arguments[0])
		joined := strings.TrimSpace(strings.Join(arguments, ","))
		// The match can start at the byte before the name.
		start := call[0] + strings.IndexFunc(text[call[0]:call[1]], func(r rune) bool { return r == '_' || unicode.IsLetter(r) })
		placed := func(vouched []string) bool {
			return names(vouched, joined) || names(vouched, first) || uses.covers(start, vouched)
		}
		switch {
		case placed(vouchedSettings):
		case len(arguments) == 1 && solePathCall.MatchString(first):
			// file("x") is a settings read checked at its own match.
		case len(arguments) == 2 && settingsRoot.MatchString(first) && soleLiteral.MatchString(arguments[1]):
			read := strings.Trim(strings.TrimSpace(arguments[1]), `"'`)
			if strings.Contains(read, `\`) {
				found.add(call[0], "settings reads an escaped path %q, which is not modelled", read)
				continue
			}
			clean, err := settingsRead(read)
			if err != nil {
				found.add(call[0], "%s", err)
				continue
			}
			if clean != "" {
				p.fullPrefixes = append(p.fullPrefixes, clean)
			}
		default:
			entry := advise(joined, uses.wholeCall(text, start, call[1], scan), validSettingsEntry, func(entry string) bool {
				return placed([]string{entry})
			})
			end := min(len(text), call[1]+max(0, callEnd(text[call[1]:])))
			found.add(start, "settings reads %q through a Java file API, which resolves it against the JVM's working directory and is not modelled%s", strings.TrimSpace(text[start:end]), addEntry(entry, settingsKey))
			vouchedSettings = withEntry(vouchedSettings, entry)
		}
	}
	// val f = file("core/a.properties") then f.resolveSibling("b") reads b,
	// so a path a saved name holds may not be changed later either: follow
	// each name a settings read is saved in, and names that copy it.
	if err := savedSettingsChain(text); err != nil {
		found.add(len(text), "%s", err)
	}
	for _, match := range settingsPath.FindAllStringSubmatchIndex(text, -1) {
		read := text[match[2]:match[3]]
		if strings.Contains(read, `\`) {
			found.add(match[0], "settings reads an escaped path %q, which is not modelled", read)
			continue
		}
		clean, err := settingsRead(read)
		if err != nil {
			found.add(match[0], "%s", err)
			continue
		}
		if clean != "" {
			p.fullPrefixes = append(p.fullPrefixes, clean)
		}
	}
	// Every other string in the settings may be a path a read takes by a
	// route no pattern above names (commandLine("cat", "core/x")), so a
	// change under any path one names selects Full. A read whose path no
	// literal names fails closed (GMS-V0-004).
	p.fullPrefixes = append(p.fullPrefixes, settingsLiterals(text, scan)...)
	rooted, original := rootReads(text)
	for _, read := range unresolvedReads(rooted, vouchedSettings, validSettingsEntry, coverage{settings: true}) {
		found.add(original(read.at), "settings reads a path from %q, which is not modelled%s%s", read.text, read.lostIn(), canVouch(read.entry, settingsKey, settingsKey, "it"))
	}
	refuseSettingsMembers(found, text)
	knownNames = refuseNames(found, "settings", text, knownNames)
	// include(":a:b") also creates :a; a build file of its own there can
	// configure :a:b from outside it, which is not modelled (GMS-V0-004).
	for _, module := range slices.Sorted(maps.Keys(p.dirs)) {
		for parent := module[:strings.LastIndex(module, ":")]; parent != ""; parent = parent[:strings.LastIndex(parent, ":")] {
			if _, included := p.dirs[parent]; included {
				continue
			}
			dir := strings.ReplaceAll(strings.TrimPrefix(parent, ":"), ":", "/")
			name, _, err := readFirst(fsys, dir+"/build.gradle.kts", dir+"/build.gradle")
			if err != nil {
				return project{}, err
			}
			if name != "" {
				found.next()
				found.add(0, "%s configures the implicit project %s, which is not modelled", name, parent)
			}
		}
	}
	accessors := map[string]string{}
	for module := range p.dirs {
		accessors[accessorName(module)] = module
	}
	// The root build file may wire projects together from outside them
	// (GMS-V0-004): a project reference there is not modelled.
	found.next()
	rootName, rootBody, err := readFirst(fsys, "build.gradle.kts", "build.gradle")
	if err != nil {
		return project{}, err
	}
	root, ok := stripComments(rootBody)
	if !ok {
		found.add(0, "%s has a string or comment this reader does not model", rootName)
		root = ""
	}
	rootCode := codeOnly(root)
	if at, ok := firstOf(rootCode, projectCall, accessor, quotedAccessor, projectLookup, projectByName); ok {
		found.add(at, "%s references a project, which is not modelled", rootName)
	}
	if appliedScript.MatchString(root) {
		found.add(offset(appliedScript, root), "%s applies another script, which is not modelled", rootName)
	}
	// srcDirs = [rootDir] makes every module read the whole checkout
	// through a value no path call carries.
	if rootSourceValue.MatchString(root) {
		found.add(offset(rootSourceValue, root), "%s sets a source directory from a root directory value, which is not modelled", rootName)
	}
	// The root build file can hand a path inside one module to every module,
	// as subprojects { srcDir(rootProject.file("core/fixtures")) } does: a
	// literal there naming a path in a module is read by every module
	// (GMS-V0-008). A path outside the modules already selects Full.
	// A computed path there could name any module's files, so each argument
	// of a path call must be one literal, and a literal that an expression
	// extends must not start inside a module (GMS-V0-004).
	everyModule := slices.Sorted(maps.Keys(p.dirs))
	for _, call := range pathCall.FindAllStringIndex(root, -1) {
		arguments, ok := callArguments(root[call[1]:])
		if !ok {
			found.add(call[0], "%s has an unbalanced call, which is not modelled", rootName)
			continue
		}
		for _, argument := range arguments {
			// A nested path call that is the whole argument is checked at
			// its own match; anything chained onto it is not followed.
			if !soleLiteral.MatchString(argument) && !solePathCall.MatchString(strings.TrimSpace(argument)) {
				found.add(call[0], "%s reads a computed path %q, which is not modelled", rootName, strings.TrimSpace(argument))
				continue
			}
			if wholeCheckout(argument) {
				found.add(call[0], "%s reads the whole checkout through %s, which is not modelled", rootName, strings.TrimSpace(argument))
			}
		}
		// rootProject.file("core/fixtures").parentFile reads core, not the
		// literal (GMS-V0-004).
		if end := callEnd(root[call[1]:]); end >= 0 && chainedPath.MatchString(root[call[1]+end:]) {
			found.add(call[0], "%s chains a call that changes a path it reads, which is not modelled", rootName)
		}
	}
	// file(providers.gradleProperty(key).get()) reads wherever the property
	// points, whatever names the key, unless the root project ":" vouches
	// for that exact key (GMS-V0-004).
	const rootKey = `gradle.computedReads[":"]`
	rootVouched := refuseLookups(found, rootName, root, vouched[":"], rootKey, rootKey)
	literals = scanLiterals(root)
	commands := rootCommands(root)
	for _, loc := range literals.spans {
		read := root[loc[0]+1 : loc[1]-1]
		// A lookup's key names a property, not a path.
		if lookupKey(root, loc[0], literals) {
			continue
		}
		// File(base, "../shared") reads under base (GMS-V0-004).
		if childArgument(root, loc[0], literals) {
			found.add(loc[0], "%s reads %q under a parent path, which is not modelled", rootName, read)
			continue
		}
		if strings.Contains(read, "$") || joined(root[:loc[0]], root[loc[1]:]) {
			// A computed path a path call takes, directly or through a
			// name, can name any module's files (GMS-V0-004).
			if pathArgument(root, loc[0], literals) || flowsToPathCall(root, loc[0], literals) {
				found.add(loc[0], "%s reads a computed path %q, which is not modelled", rootName, read)
				continue
			}
			// "$rootDir/core/fixtures" names core after its template, so
			// every path segment is checked, not only the first.
			segments := strings.Split(strings.TrimPrefix(read, "./"), "/")
			for _, module := range everyModule {
				if top, _, _ := strings.Cut(p.dirs[module], "/"); slices.Contains(segments, top) {
					found.add(loc[0], "%s computes a path %q inside %s, which is not modelled", rootName, read, module)
				}
			}
			continue
		}
		// "core/\u0066ixtures" reads core/fixtures: an escape is not
		// decoded, so the path is not modelled (GMS-V0-004).
		if strings.Contains(read, `\`) {
			found.add(loc[0], "%s has an escaped string %q, which is not modelled", rootName, read)
			continue
		}
		// val fixtures = rootProject.file("core/fixtures") then
		// fixtures.parentFile reads core, not the literal (GMS-V0-004).
		if changesPath(root, loc, literals) {
			found.add(loc[0], "%s changes a path %q it reads, which is not modelled", rootName, read)
			continue
		}
		clean, ok := relativeDir(".", read)
		// subprojects { srcDir("fixtures/data") } reads fixtures/data in
		// each project it configures, not in the checkout, so a relative
		// read there that rootProject.file or rootDir.resolve does not
		// anchor is not modelled (GMS-V0-008).
		if ok && inProjectBlock(root, loc[0]) && !rootAnchored.MatchString(root[:loc[0]]) &&
			(pathArgument(root, loc[0], literals) || flowsToPathCall(root, loc[0], literals)) {
			found.add(loc[0], "%s reads %q relative to each project it configures, which is not modelled", rootName, read)
			continue
		}
		if !ok {
			// An absolute path a path call takes can name any module's
			// files (GMS-V0-004).
			if path.IsAbs(read) && (pathArgument(root, loc[0], literals) || flowsToPathCall(root, loc[0], literals)) {
				found.add(loc[0], "%s reads an absolute path %q, which is not modelled", rootName, read)
			}
			continue
		}
		// shared -> core/fixtures names a module's files through a path
		// outside every module, so the read is link-checked before a path
		// that overlaps no module is dropped (GMS-V0-004).
		if link, err := linkOn(fsys, clean); err != nil {
			found.add(loc[0], "%s cannot be read: %v", clean, err)
			continue
		} else if link != "" {
			found.add(loc[0], "%s reads %s through the link %s, which is not modelled", rootName, clean, link)
			continue
		}
		for _, module := range everyModule {
			// "libs" holding :libs:core and :libs:app is read as much as
			// "core/fixtures" inside one module (GMS-V0-008).
			if within(clean, p.dirs[module]) || within(p.dirs[module], clean) {
				for _, reader := range everyModule {
					if inSpan(commands, loc[0]) {
						p.share(clean, reader)
						continue
					}
					p.addShared(clean, reader)
				}
				break
			}
		}
	}
	for _, read := range unresolvedReads(root, rootVouched, validReadsEntry, coverage{}) {
		found.add(read.at, "%s reads a path from %q, which is not modelled%s%s", rootName, read.text, read.lostIn(), canVouch(read.entry, rootKey, rootKey, "it"))
	}
	// subprojects { tasks.named("test") { dependsOn(":core:jar") } } gives a
	// module a dependency its own build file does not show.
	blocks := projectBlocks(root)
	reached := withDeclarations(root, blocks)
	if takesRootTask(root, blocks) {
		// A block that takes a root task takes what that task depends on,
		// which any statement can add: tasks.named("gate"), withType.
		reached = root
	}
	if targets, unknown := taskPaths(reached, "", p.dirs); unknown != "" || len(targets) > 0 || unplacedTask(root, reached) || rootTask.MatchString(blocks) || sharesTaskPath(root, p.dirs) {
		found.add(len(root), "%s names a project or task in a block that configures other projects, which is not modelled", rootName)
	}
	refuseMembers(found, rootName, visibleCode(root))
	refuseRootNames(found, rootName, root)
	if use := givesRoot(root, blocks); use != "" {
		found.add(len(root), "%s gives other projects %s, a computed root path that is not modelled", rootName, use)
	}
	if step := stepInBlock(root, blocks); step != "" {
		found.add(len(root), "%s uses the path %s in a block that configures other projects, which is not modelled", rootName, step)
	}
	knownNames = refuseNames(found, rootName, root, knownNames)
	moved := movedFolder.MatchString(rootCode) || movedFolder.MatchString(codeOnly(text))
	for _, module := range slices.Sorted(maps.Keys(p.dirs)) {
		dir := p.dirs[module]
		found.next()
		name, body, err := readFirst(fsys, dir+"/build.gradle.kts", dir+"/build.gradle")
		if err != nil {
			return project{}, err
		}
		if name == "" {
			// A module with no build file of its own is configured from
			// elsewhere, unless its directory does not exist either.
			if _, statErr := fs.Stat(fsys, dir); statErr == nil && !incomplete {
				found.add(0, "%s has no build.gradle(.kts)", module)
			}
			continue
		}
		build, ok := stripComments(body)
		if !ok {
			found.add(0, "%s has a string or comment this reader does not model", name)
			continue
		}
		if at, ok := firstOf(build, dynamicProject, crossProject); ok {
			found.add(at, "%s configures other projects", name)
		}
		if projectLookup.MatchString(build) {
			found.add(offset(projectLookup, build), "%s looks up a project other than by a literal project path", name)
		}
		for _, at := range rootMember.FindAllStringSubmatchIndex(build, -1) {
			switch member := build[at[2]:at[3]]; member {
			case "file", "projectDir", "rootDir", "layout":
			case "extra", "ext", "name", "version", "group", "description", "findProperty", "property", "hasProperty":
				// A value of the root project, not a read of its files.
			default:
				found.add(at[0], "%s uses rootProject.%s, which is not modelled", name, member)
			}
		}
		// An entry may accept a project looked up by a name, not hide which one
		// the module reads or changes: then each module goes with the others.
		if projectByName.MatchString(codeOnly(build)) {
			p.dependOnEachOther()
		}
		if appliedScript.MatchString(build) {
			found.add(offset(appliedScript, build), "%s applies another script, which is not modelled", name)
		}
		code := codeOnly(build)
		for _, match := range projectCall.FindAllStringSubmatchIndex(build, -1) {
			// "see project(:core)" in a message is not a call.
			if code[match[0]] != build[match[0]] {
				continue
			}
			argument := build[match[2]:match[3]]
			// The whole first argument must be one literal: project(":a" + x)
			// names some other project than ":a" (GMS-V0-004).
			literal := projectLiteral.FindStringSubmatch(strings.TrimSpace(argument))
			if literal == nil || !projectPath(literal[1]) {
				found.add(match[0], "%s references a project that is not a literal path", name)
				continue
			}
			target := literal[1]
			if _, ok := p.dirs[target]; !ok {
				if !incomplete {
					found.add(match[0], "%s depends on %s, which the settings do not include", name, target)
				}
				continue
			}
			p.addDependent(target, module)
		}
		// dependsOn(":core:jar") reaches a module by a task path.
		targets, unknown := taskPaths(build, module, p.dirs)
		if unknown != "" && !incomplete {
			found.add(max(0, strings.Index(build, unknown)), "%s names a project or task by the computed or unknown path %q, which is not modelled", name, unknown)
		}
		if unplacedTask(build, build) {
			found.add(len(build), "%s gives a dependsOn or similar call a value this reader cannot place", name)
		}
		for _, target := range targets {
			p.addDependent(target, module)
		}
		// projectDir.copyRecursively(out) copies the modules nested in it.
		if usesOwnDir(build) {
			for nested, nestedDir := range p.dirs {
				if within(nestedDir, dir) {
					p.addDependent(nested, module)
				}
			}
		}
		// A path read on another project (parent!!.file("x"), with(rootProject)
		// { file("x") }) would be placed under this module (GMS-V0-004).
		if handle := otherProject.FindString(code); handle != "" || len(rootWord.FindAllString(code, -1)) != len(rootMember.FindAllString(code, -1)) {
			if handle == "" {
				handle = "rootProject"
			}
			found.add(max(0, strings.Index(code, handle)), "%s uses %q to reach another project, which is not modelled", name, strings.TrimSpace(handle))
		}
		if quotedAccessor.MatchString(code) {
			found.add(offset(quotedAccessor, code), "%s uses a quoted project accessor, which is not modelled", name)
		}
		// projects?.core, or refs.core after val refs = projects, names a
		// module no accessor match records (GMS-V0-004).
		if len(accessorRoot.FindAllString(code, -1)) != len(accessor.FindAllString(code, -1)) {
			found.add(offset(accessorRoot, code), "%s uses projects other than as projects.name, which is not modelled", name)
		}
		for _, match := range accessor.FindAllStringSubmatchIndex(code, -1) {
			member := code[match[2]:match[3]]
			target, ok := accessors[strings.TrimPrefix(member, ".")]
			if !ok {
				if !incomplete {
					found.add(match[0], "%s uses project accessor projects%s, which names no included project", name, member)
				}
				continue
			}
			p.addDependent(target, module)
		}
		for _, loc := range rootReference.FindAllStringIndex(build, -1) {
			if relativeToRoot.MatchString(build[:loc[0]]) && strings.HasPrefix(strings.TrimSpace(build[loc[1]:]), ")") {
				continue
			}
			// A root reference counts only where a recorded read starts.
			if !modelledRoot.MatchString(build[loc[1]:]) || !startsAt(rootFile, build, loc[0]) {
				found.add(loc[0], "%s uses %s as a value, a computed root path that is not modelled", name, build[loc[0]:loc[1]])
			}
		}
		refuseOtherProjects(found, name, build)
		uses, literals := newCoverage(build), scanLiterals(build)
		// What another module builds is read under any name the path has
		// (GMS-V0-025).
		for _, loc := range literals.spans {
			read := build[loc[0]+1 : loc[1]-1]
			p.dependOnBuilt(staticPart(read, joined(build[:loc[0]], build[loc[1]:])), module, false)
		}
		key := "gradle.computedReads[" + jsonString(module) + "]"
		moduleVouched := vouched[module]
		for _, loc := range rootFile.FindAllStringSubmatchIndex(build, -1) {
			// The pattern ends at the first parenthesis; the call itself can
			// end later. Neither may be chained.
			open := loc[2]
			end := closerOf(build[open:])
			// rootDir.resolve("core").resolveSibling("app") reads another
			// path than the one recorded (GMS-V0-004).
			if chainedPath.MatchString(build[loc[1]:]) || end >= 0 && chainedPath.MatchString(build[open+end+1:]) {
				found.add(loc[0], "%s chains a call that changes a root path, which is not modelled", name)
			}
			argument := build[loc[2]:loc[3]]
			literal := rootLiteral.FindStringSubmatch(argument)
			if literal == nil {
				if end >= 0 {
					argument = build[open : open+end]
				}
				argument = strings.TrimSpace(argument)
				p.readBelow(build, argument, module)
				if names(moduleVouched, argument) || uses.covers(loc[0], moduleVouched) {
					continue
				}
				entry := advise(argument, uses.wholeCall(build, loc[0], open, literals), validReadsEntry, func(entry string) bool {
					return names([]string{entry}, argument) || uses.covers(loc[0], []string{entry})
				})
				found.add(loc[0], "%s reads a computed root path %q that gradle.computedReads does not vouch for%s", name, argument, addEntry(entry, key))
				moduleVouched = withEntry(moduleVouched, entry)
				continue
			}
			clean, ok := relativeDir(".", literal[1])
			if !ok {
				found.add(loc[0], "%s reads %s, an escaped path or one outside the repository", name, literal[1])
				continue
			}
			if p.ownRead(clean, module) {
				p.ownReads = append(p.ownReads, clean)
			} else {
				p.addShared(clean, module)
			}
		}
		// Any literal with a ".." segment is read as a path relative to the
		// module, whatever call or assignment carries it: file("../x") and
		// srcDirs = listOf("a", "../x") alike (GMS-V0-008).
		// file(providers.gradleProperty("fixturesDir").get()) reads wherever
		// the property points, which can be another module's files: it fails
		// closed unless the project vouches for the lookup's exact key
		// argument, "fixturesDir" or key alike (GMS-V0-004, GMS-V0-008).
		moduleVouched = refuseLookups(found, name, build, moduleVouched, key, "gradle.computedReads")
		for _, loc := range literals.spans {
			read := build[loc[0]+1 : loc[1]-1]
			// A lookup's key names a property, not a path.
			if lookupKey(build, loc[0], literals) {
				continue
			}
			// File(base, "../shared") reads under base (GMS-V0-008).
			if childArgument(build, loc[0], literals) {
				found.add(loc[0], "%s reads %q under a parent path, which is not modelled", name, read)
				continue
			}
			// "\u002e\u002e/core" is "../core": an escape is decoded before
			// the filter, so it cannot hide a relative read (GMS-V0-008).
			if !parentSegment.MatchString(read) {
				if strings.Contains(read, `\`) {
					if parentSegment.MatchString(unescape(read)) {
						found.add(loc[0], "%s reads an escaped relative path %q, which is not modelled", name, read)
						continue
					}
					// "fixtures/\u0064ata" reads fixtures/data.
					read = unescape(read)
				}
				// srcDir("fixtures/data") in app reads app/fixtures/data, which
				// a nested :app:fixtures owns: record it so a change there
				// selects :app too (GMS-V0-008).
				// "fixtures/$variant" and "fixtures/" + variant read somewhere
				// under fixtures: the static prefix's directory covers them,
				// and is shared when a nested module overlaps it (GMS-V0-008).
				if prefix, computed := computedPrefix(read, joined(build[:loc[0]], build[loc[1]:])); computed {
					// Its variable part can name any path, ../core included,
					// so a path call that takes it fails closed unless the
					// project vouches for the literal; a message string no
					// path call takes is not a read (GMS-V0-004, GMS-V0-008).
					literal := build[loc[0]:loc[1]]
					if !pathArgument(build, loc[0], literals) && !flowsToPathCall(build, loc[0], literals) {
						continue
					}
					if !slices.Contains(moduleVouched, literal) && !uses.covers(loc[0], moduleVouched) {
						whole := append(uses.referenceCall(build, loc[0], loc[1], literals), literal)
						entry := advise(literal, whole, validReadsEntry, func(entry string) bool {
							return entry == literal || uses.covers(loc[0], []string{entry})
						})
						found.add(loc[0], "%s reads a computed path %s that gradle.computedReads does not vouch for%s", name, literal, addEntry(entry, key))
						moduleVouched = withEntry(moduleVouched, entry)
					}
					cover, ok := relativeDir(dir, prefix)
					if !ok || !within(cover, dir) {
						continue
					}
					// file("data/$v").parentFile.resolveSibling("x") leaves
					// the covering path, own or not.
					if changesPath(build, loc, literals) {
						found.add(loc[0], "%s chains a call that changes %q, which is not modelled", name, read)
						continue
					}
					// An own covering path is still link-checked: app/data
					// can link to ../core/data (GMS-V0-004).
					if p.ownRead(cover, module) {
						p.ownReads = append(p.ownReads, cover)
						continue
					}
					p.addShared(cover, module)
					continue
				}
				if !plainPath.MatchString(read) {
					// "fixtures/data@v2" taken by a path call is a read
					// this reader cannot name exactly (GMS-V0-008).
					if pathArgument(build, loc[0], literals) || flowsToPathCall(build, loc[0], literals) {
						found.add(loc[0], "%s reads a path %q this reader does not model", name, read)
					}
					continue
				}
				// srcDir("/work/repo/core/fixtures") can name any module's
				// files: an absolute path a path call takes fails closed
				// (GMS-V0-008).
				if path.IsAbs(read) && (pathArgument(build, loc[0], literals) || flowsToPathCall(build, loc[0], literals)) {
					found.add(loc[0], "%s reads an absolute path %q, which is not modelled", name, read)
					continue
				}
				// file("src").parentFile.resolve("x") reads x, not src.
				if changesPath(build, loc, literals) {
					found.add(loc[0], "%s chains a call that changes %q, which is not modelled", name, read)
					continue
				}
				// srcDir("fixtures/data") in app reads app/fixtures/data, which
				// a nested :app:fixtures owns: record it so a change there
				// selects :app too; an own read is still link-checked
				// (GMS-V0-004, GMS-V0-008).
				if clean, ok := relativeDir(dir, read); ok && within(clean, dir) {
					if p.ownRead(clean, module) {
						p.ownReads = append(p.ownReads, clean)
					} else {
						p.addShared(clean, module)
					}
				}
				continue
			}
			if strings.Contains(read, "$") {
				found.add(loc[0], "%s reads a computed relative path", name)
				continue
			}
			// "../core" + "-fixtures" reads core-fixtures, not core: a joined
			// literal is not the path read (GMS-V0-004).
			if joined(build[:loc[0]], build[loc[1]:]) {
				found.add(loc[0], "%s joins %q into a longer path, which is not modelled", name, read)
				continue
			}
			// file("../core").resolveSibling("x") reads x, not core.
			if changesPath(build, loc, literals) {
				found.add(loc[0], "%s chains a call that changes %q, which is not modelled", name, read)
				continue
			}
			clean, ok := relativeDir(dir, read)
			if !ok {
				found.add(loc[0], "%s reads %s, an escaped path or one outside the repository", name, read)
				continue
			}
			if p.ownRead(clean, module) {
				p.ownReads = append(p.ownReads, clean)
			} else {
				p.addShared(clean, module)
			}
		}
		for _, read := range unresolvedReads(build, moduleVouched, validReadsEntry, coverage{moved: moved}) {
			found.add(read.at, "%s reads a path from %q, which is not modelled%s%s", name, read.text, read.lostIn(), canVouch(read.entry, "gradle.computedReads", key, "it"))
		}
		knownNames = refuseNames(found, name, build, knownNames)
	}
	if err := found.err(); err != nil {
		return project{}, err
	}
	return p, nil
}

// offset returns where pattern first matches text, or 0.
func offset(pattern *regexp.Regexp, text string) int {
	at, _ := firstOf(text, pattern)
	return at
}

// firstOf returns where the first of patterns that matches text does.
func firstOf(text string, patterns ...*regexp.Regexp) (int, bool) {
	for _, pattern := range patterns {
		if m := pattern.FindStringIndex(text); m != nil {
			return m[0], true
		}
	}
	return 0, false
}

// refuseNames records the values in build that a task type can hide and the
// names this reader does not know, and returns knownNames with the entries
// the refusals advise. An entry holds for every file, so a name is refused
// only in the first file that uses it.
func refuseNames(found *refusals, file, build string, knownNames []string) []string {
	const key = "gradle.knownNames"
	values, block := newHiddenValues(build), 0
	for {
		hidden, taskType, at := values.next(block, knownNames)
		block = at
		if hidden == "" {
			break
		}
		entry := taskType[strings.LastIndexByte(taskType, '.')+1:]
		if !plainName.MatchString(entry) {
			entry = ""
		} else if h, t, _ := values.next(block, withEntry(knownNames, entry)); h == hidden && t == taskType {
			entry = ""
		}
		found.add(max(0, strings.Index(build, hidden)), "%s uses %q in the block of a task (%s) that can have a member of that name%s", file, hidden, taskType, canVouch(entry, key, key, "a task type"))
		// Without an entry the same value is found again.
		if entry == "" {
			break
		}
		knownNames = withEntry(knownNames, entry)
	}
	for _, name := range unknownNames(build, knownNames) {
		found.add(max(0, strings.Index(build, name.text)), "%s uses %q, which this reader does not know%s", file, name.text, canVouch(name.entry, key, key, "a name"))
		knownNames = withEntry(knownNames, name.entry)
	}
	return knownNames
}

// rootReads writes each literal read from the root directory as file("x"),
// and returns a function from an offset of the result to one of text.
func rootReads(text string) (string, func(int) int) {
	var out strings.Builder
	type shift struct{ to, from int }
	shifts := []shift{{0, 0}}
	last := 0
	for _, m := range settingsRootRead.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(text[last:m[3]])
		shifts = append(shifts, shift{out.Len(), m[3]})
		out.WriteString(`file("` + text[m[4]:m[5]] + `")`)
		shifts = append(shifts, shift{out.Len(), m[1]})
		last = m[1]
	}
	out.WriteString(text[last:])
	return out.String(), func(at int) int {
		i, _ := slices.BinarySearchFunc(shifts, at+1, func(s shift, at int) int { return s.to - at })
		s := shifts[i-1]
		return min(len(text), s.from+at-s.to)
	}
}

// callArguments splits the arguments of a call whose text follows its
// opening parenthesis at the top-level commas, up to the matching closing
// parenthesis; false when that parenthesis is missing. Strings are skipped
// whole, so a parenthesis or comma inside one is text.
func callArguments(text string) ([]string, bool) {
	var arguments []string
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"', '\'':
			end := strings.IndexByte(text[i+1:], text[i])
			if end < 0 {
				return nil, false
			}
			i += end + 1
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return append(arguments, text[start:i]), true
			}
			depth--
		case ',':
			if depth == 0 {
				arguments, start = append(arguments, text[start:i]), i+1
			}
		}
	}
	return nil, false
}

// joined reports whether the literal between before and after is joined to
// more text, by + or by a method called on it, rather than used whole.
// computedPrefix returns the directory of the static part of a literal that
// is computed ("fixtures/$variant") or joined to another value, "." when the
// static part names no directory; computed is false for a whole literal.
func computedPrefix(read string, isJoined bool) (prefix string, computed bool) {
	if i := strings.Index(read, "$"); i >= 0 {
		read, computed = read[:i], true
	}
	if !computed && !isJoined {
		return "", false
	}
	slash := strings.LastIndex(read, "/")
	if slash < 0 || !plainPath.MatchString(read[:slash]) {
		return ".", true
	}
	return read[:slash], true
}

// pathCalls are the calls whose string arguments name a path: Gradle's
// file, files, fileTree and source-set calls, copy specs, directory and
// resolve calls on a path, java.io.File, and the reads sinkCall checks:
// Kotlin's Path, the java.io streams and readers, zip and jar files, and
// any Java NIO Files method (isPathCall).
var pathCalls = map[string]bool{
	"file": true, "files": true, "fileTree": true, "srcDir": true, "srcDirs": true, "setSrcDirs": true,
	"resources": true, "from": true, "into": true, "dir": true, "resolve": true, "resolveSibling": true,
	"File": true, "Paths.get": true, "Path.of": true, "directories": true, "Path": true,
	"FileInputStream": true, "FileReader": true, "FileTree": true, "RandomAccessFile": true,
	"ZipFile": true, "JarFile": true, "srcFile": true, "zipTree": true, "tarTree": true, "storeFile": true,
}

// isPathCall reports whether name is a path call: one of pathCalls or a
// Java NIO Files method, such as Files.readString.
func isPathCall(name string) bool {
	return pathCalls[name] || strings.HasPrefix(name, "Files.")
}

var (
	trailingName = regexp.MustCompile(`((?:Paths\.|Path\.|Files\.)?[A-Za-z_]\w*)\s*$`)
	// receiverCall names the collection a call adds to: srcDirs.add( or
	// kotlin.directories.addAll(.
	receiverCall  = regexp.MustCompile(`([A-Za-z_]\w*)\s*\.\s*(?:add|addAll|plus|set|setFrom|from|value|convention)\s*$`)
	typeArguments = regexp.MustCompile(`<[\w\s.,<>?*]*>\s*$`)
	assignedList  = regexp.MustCompile(`([A-Za-z_]\w*)\s*\+?=\s*$`)
	// qualifiedTail is the receiver before a call name: System. or providers?.
	qualifiedTail = regexp.MustCompile(`(?:[A-Za-z_]\w*\s*\??\.\s*)+$`)
)

// pathArgument reports whether the string literal starting at start is taken
// by a path call: srcDirs = ["x"], or any call,
// list or lambda nested in a path call's arguments, as in
// srcDirs(listOf<String>("x")) or srcDirs(names.map { "x/$it" }). A string
// that no enclosing call takes as a path, such as a message, is not. It errs
// toward true, which fails closed.
func pathArgument(build string, start int, literals *literalScan) bool {
	for at := start; ; {
		opener := enclosingOpener(literals, at)
		if opener < 0 {
			return false
		}
		at = opener
		before := build[:opener]
		var m []string
		switch build[opener] {
		case '[':
			m = assignedList.FindStringSubmatch(nameTail(before))
		case '(':
			// listOf<String>( names listOf: skip its type arguments.
			name := nameTail(withoutTypeArguments(before))
			if r := receiverCall.FindStringSubmatch(name); r != nil && isPathCall(r[1]) {
				return true
			}
			m = trailingName.FindStringSubmatch(name)
		}
		if m != nil && isPathCall(m[1]) {
			return true
		}
	}
}

// childArgument reports whether the literal at start is a later argument of
// a File, Paths.get or Path.of call whose value a path call reads, as in
// srcDir(File(base, "../shared")): it names a path under the first argument,
// which this reader does not place. A child a task only writes, as in
// File(fixtures, "x").mkdirs(), is not read. A child that leaves its parent,
// as File(base, "../other.json").readText() does, is not placed however the
// build uses it: the parent's own read does not cover it.
func childArgument(build string, start int, literals *literalScan) bool {
	call := constructorAt(build, start, literals)
	if call < 0 {
		return false
	}
	opener := strings.IndexByte(build[call:], '(') + call
	if strings.TrimSpace(build[opener+1:start]) == "" {
		return false
	}
	if i := literalAt(literals, start); i >= 0 && literals.spans[i][0] == start {
		child := build[start+1 : literals.spans[i][1]-1]
		if path.IsAbs(child) || strings.HasPrefix(child, `\`) || slices.Contains(strings.Split(child, "/"), "..") {
			return true
		}
	}
	return constructedPathRead(build, call, literals, 0)
}

// constructorAt returns where the File, Paths.get or Path.of call whose
// argument list holds at begins; -1 when at is not in one.
func constructorAt(build string, at int, literals *literalScan) int {
	opener := enclosingOpener(literals, at)
	if opener < 0 || build[opener] != '(' {
		return -1
	}
	before := strings.TrimRight(withoutTypeArguments(build[:opener]), " \t")
	tail := nameTail(before)
	m := trailingName.FindStringSubmatchIndex(tail)
	if m == nil {
		return -1
	}
	if name := tail[m[2]:m[3]]; name != "File" && name != "Paths.get" && name != "Path.of" {
		return -1
	}
	return len(before) - len(tail) + m[2]
}

// constructedPathRead reports whether the path a constructor call at call
// builds reaches a path call: directly, through the names bound to it, or as
// the parent of a further constructor call.
func constructedPathRead(build string, call int, literals *literalScan, depth int) bool {
	if depth > 8 {
		return false
	}
	if pathArgument(build, call, literals) {
		return true
	}
	seen := map[string]bool{}
	for _, name := range declaredAround(build, call, literals) {
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if isPathCall(name) {
			return true
		}
		uses := `\b` + regexp.QuoteMeta(name) + `\b`
		for _, use := range literals.matches(build, uses) {
			if literalAt(literals, use[0]) >= 0 {
				continue
			}
			// File(name, "x") builds a further path from it.
			if next := constructorAt(build, use[0], literals); next >= 0 {
				if constructedPathRead(build, next, literals, depth+1) {
					return true
				}
				continue
			}
			if pathArgument(build, use[0], literals) || flowsToPathCall(build, use[0], literals) {
				return true
			}
		}
	}
	return false
}

// leavingChain matches navigation after a name that can leave the path it
// holds: .parentFile, .resolveSibling("x"), or .resolve, .dir, .file, div or
// / with a ".." or computed argument. .dir("images") stays inside it.
var leavingChain = regexp.MustCompile(`^(?:\s*\.\s*[A-Za-z_]\w*(?:\s*\(\s*\))?)*\s*(?:\.\s*(?:parent\w*|getParent\w*|resolveSibling\w*|sibling\w*|relativize|normalize|canonical\w*|getCanonical\w*)\b|(?:\.\s*(?:resolve|dir|file|div)\s*\(|/)\s*(?:"(?:[^"\\]*/)?\.\.[/"]|"/|"[^"]*\\|[^"\s]))`)

// changesPath reports whether the path a literal at loc names is changed
// before it is read: by a call chained on the path call that takes it, as in
// file("src").parentFile, or on a name bound to it, as in val f = file("x")
// then f.parentFile.resolve("core") (GMS-V0-004).
func changesPath(build string, loc []int, literals *literalScan) bool {
	if end := callEnd(build[loc[1]:]); end >= 0 && chainedPath.MatchString(build[loc[1]+end:]) {
		return true
	}
	seen := map[boundPath]bool{}
	whole := func(names []string) []boundPath {
		out := make([]boundPath, len(names))
		for i, name := range names {
			out[i] = boundPath{name: name, body: [2]int{0, len(build)}}
		}
		return out
	}
	queue := append(whole(declaredAround(build, loc[0], literals)), helperParamsAround(build, loc[0], literals)...)
	for len(queue) > 0 {
		bound := queue[0]
		queue = queue[1:]
		if bound.name == "" || seen[bound] {
			continue
		}
		seen[bound] = true
		uses := `\b` + regexp.QuoteMeta(bound.name) + `\b`
		for _, use := range literals.matches(build, uses) {
			if use[0] < bound.body[0] || use[1] > bound.body[1] || literalAt(literals, use[0]) >= 0 {
				continue
			}
			// A helper parameter leaves its path only by a call that names
			// another one: its computed resolve(n) argument is a placed
			// value the read checks itself.
			leaving := leavingChain
			if bound.parameter {
				leaving = parameterLeavingChain
			}
			if leaving.MatchString(build[use[1]:]) {
				return true
			}
			queue = append(queue, whole(declaredAround(build, use[0], literals))...)
			queue = append(queue, helperParamsAround(build, use[0], literals)...)
		}
	}
	return false
}

// boundPath is a name that holds a path within body: a declaration holds it
// across the build, a helper's parameter only in the helper's body.
type boundPath struct {
	name      string
	body      [2]int
	parameter bool
}

// parameterLeavingChain is leavingChain without its computed-argument case.
var parameterLeavingChain = regexp.MustCompile(`^(?:\s*\.\s*[A-Za-z_]\w*(?:\s*\(\s*\))?)*\s*(?:\.\s*(?:parent\w*|getParent\w*|resolveSibling\w*|sibling\w*|relativize|normalize|canonical\w*|getCanonical\w*)\b|(?:\.\s*(?:resolve|dir|file|div)\s*\(|/)\s*(?:"(?:[^"\\]*/)?\.\.[/"]|"/|"[^"]*\\|'(?:[^'\\]*/)?\.\.[/']|'/))`)

// lookupCalls read a value from outside the build file: a Gradle or system
// property or an environment variable.
var lookupCalls = map[string]bool{
	"gradleProperty": true, "findProperty": true, "getProperty": true, "property": true,
	"environmentVariable": true, "getenv": true, "systemProperty": true,
	"extra": true, "ext": true, "properties": true,
}

// lookupKey reports whether the string literal starting at start is the key
// a lookup call takes: gradleProperty("x"), System.getenv("X") or extra["x"].
func lookupKey(build string, start int, literals *literalScan) bool {
	opener := enclosingOpener(literals, start)
	// systemProperty("dir", "../data") sets a value: only the first argument
	// is a key.
	if opener < 0 || build[opener] == '{' || strings.TrimSpace(build[opener+1:start]) != "" {
		return false
	}
	m := trailingName.FindStringSubmatch(nameTail(build[:opener]))
	return m != nil && lookupCalls[m[1]]
}

// lookupCall finds a lookup call's name and its opening ( or [, or a
// delegated lookup such as by project or by extra.
var lookupCall = regexp.MustCompile(`\b(gradleProperty|findProperty|getProperty|property|environmentVariable|getenv|systemProperty)\s*\(|\b(extra|ext|properties)\s*\[|\bby\s+(?:(?:rootProject|project|settings)\s*\.\s*)?(?:project|extra|ext|properties|settings|rootProject)\b`)

// pathLookup is a lookup call at an offset, its trimmed key and, for one with
// parentheses, the text of the whole call.
type pathLookup struct {
	at    int
	key   string
	whole []string
}

// pathLookups returns every lookup call whose value a path call takes,
// directly or through a declared name, as in
// srcDir(providers.gradleProperty(key).get()).
func pathLookups(build string) []pathLookup {
	literals := scanLiterals(build)
	uses := newCoverage(build)
	var lookups []pathLookup
	for _, m := range lookupCall.FindAllStringIndex(build, -1) {
		if literalAt(literals, m[0]) >= 0 {
			continue
		}
		if !pathArgument(build, m[0], literals) && !flowsToPathCall(build, m[0], literals) {
			continue
		}
		// val fixturesDir: String by project reads the property its name
		// names: the name is the key.
		if strings.HasPrefix(build[m[0]:m[1]], "by") {
			lookups = append(lookups, pathLookup{m[0], declared(build, m[0]), nil})
			continue
		}
		key := build[m[1]:]
		if end := closerOf(key); end >= 0 {
			key = key[:end]
		}
		var whole []string
		if build[m[1]-1] == '(' {
			whole = uses.wholeCall(build, m[0], m[1], literals)
		}
		lookups = append(lookups, pathLookup{m[0], strings.TrimSpace(key), whole})
	}
	return lookups
}

// refuseLookups records each path lookup in build that vouched does not name,
// and returns vouched with the entries the refusals advise.
func refuseLookups(found *refusals, name, build string, vouched []string, key, unvouched string) []string {
	uses := newCoverage(build)
	for _, lookup := range pathLookups(build) {
		if slices.Contains(vouched, lookup.key) || uses.covers(lookup.at, vouched) {
			continue
		}
		entry := advise(lookup.key, lookup.whole, validReadsEntry, func(entry string) bool {
			return entry == lookup.key || uses.covers(lookup.at, []string{entry})
		})
		found.add(lookup.at, "%s reads a path from property or variable %s that %s does not vouch for%s", name, lookup.key, unvouched, addEntry(entry, key))
		vouched = withEntry(vouched, entry)
	}
	return vouched
}

var (
	// storedProjects keeps the list of other projects in a value.
	storedProjects = regexp.MustCompile(`(?:=|\breturn|\()\s*(?:(?:rootProject|project|this)\s*\??\.\s*)?(?:subprojects|allprojects|getSubprojects|getAllprojects|childProjects)\b\s*(?:\n|;|\)\s*(?:\n|;|\.)|$)`)
	projectList    = regexp.MustCompile(`\b(?:subprojects|allprojects)\b\s*[^\s{]|` + projectHook.String())
	// projectBlock opens a block that configures other projects:
	// subprojects {, allprojects {, project(":app") {,
	// configure(subprojects.filter { ... }) { and gradle.beforeProject {.
	projectBlock = regexp.MustCompile(`\b(?:subprojects|allprojects|(?:beforeProject|afterProject|projectsLoaded|projectsEvaluated)\s*(?:\([^{}\n]*\))?|project\s*\(\s*["'][^"'\n]*["']\s*\)|configure\s*\([^{}\n]*\))\s*\{`)
	// rootAnchored ends a call that resolves its first argument against
	// the root project: rootProject.file( or rootDir.resolve(.
	rootAnchored = regexp.MustCompile(`(?:\brootProject\s*\??\.\s*(?:file|files|fileTree|layout\s*\.\s*projectDirectory\s*\.\s*(?:dir|file))|\brootDir\s*\??\.\s*resolve|\brootProject\s*\??\.\s*(?:projectDir|rootDir)\s*\??\.\s*resolve)\s*\(\s*$`)
)

// inProjectBlock reports whether at lies inside a block that configures
// other projects, where a relative path resolves against each of them.
func inProjectBlock(build string, at int) bool {
	for _, m := range projectBlock.FindAllStringIndex(build, -1) {
		if m[1] > at {
			break
		}
		if end := closerOf(build[m[1]:]); end < 0 || at < m[1]+end {
			return true
		}
	}
	return false
}

// projectBlocks returns the bodies of the blocks that configure other
// projects, and the statements that use those projects another way:
// subprojects.forEach { ... }, subprojects(action).
func projectBlocks(build string) string {
	var bodies strings.Builder
	if storedProjects.MatchString(build) {
		// val sub = subprojects: any statement can configure them.
		return build
	}
	for _, m := range projectBlock.FindAllStringIndex(build, -1) {
		body := build[m[1]:]
		if end := closerOf(body); end >= 0 {
			body = body[:end]
		}
		bodies.WriteString(body + "\n")
	}
	for at := 0; at < len(build); {
		end := max(expressionEnd(build, at), at+1)
		if projectList.MatchString(build[at:end]) {
			bodies.WriteString(build[at:end] + "\n")
		}
		at = end
	}
	return bodies.String()
}

// closerOf returns the index of the ), ] or } that closes the bracket text
// is inside, skipping strings and nested brackets; -1 when there is none.
func closerOf(text string) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"', '\'':
			end := strings.IndexByte(text[i+1:], text[i])
			if end < 0 {
				return -1
			}
			i += end + 1
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// declaration binds a name at the start of a statement: val x =, def x =,
// var x: File =, ext.x = or x =, also after a lambda's parameters.
// functionDeclaration starts a function definition: fun
// f(), def f(), String f(x) or private fun <T> Project.f().
var functionDeclaration = regexp.MustCompile(`^\s*(?:(?:private|internal|public|protected|override|static|inline|final)\s+)*(?:fun|def|String|File|Object|Path)\s+(?:<[^>]*>\s*)?(?:\w+\.)*([A-Za-z_]\w*)\s*\(`)

var declaration = regexp.MustCompile(`^\s*(?:[\w, ]+->\s*)?(?:(?:private|internal|public|const|lateinit)\s+)*(?:(?:val|var|def|String|File|Object)\s+)?(?:\w+\.)*([A-Za-z_]\w*)\s*(?::\s*[\w.<>?,* ]+?\s*)?(?:[+-]?=(?:[^=]|$)|\bby\b)`)

// declared returns the name a declaration at the start of offset's
// statement binds, or "". A statement starts after ;, { or }, or after a
// newline unless the line before ends in an operator, comma or opener that
// continues it, as in val p =\n"$fixtures/data".
func declared(build string, offset int) string {
	start := offset
	for {
		start = strings.LastIndexAny(build[:start], "\n;{}")
		if start < 0 || build[start] != '\n' {
			break
		}
		before := strings.TrimRight(build[:start], " \t\r")
		if before == "" || !strings.ContainsAny(before[len(before)-1:], "=+-*/(,[.?:|&") {
			break
		}
	}
	statement := strings.ReplaceAll(build[start+1:offset], "\n", " ")
	if m := declaration.FindStringSubmatch(statement); m != nil {
		return m[1]
	}
	// A function's body is its value: def fixturePath() { ... } binds
	// fixturePath, so fixturePath() is followed like a name.
	if m := functionDeclaration.FindStringSubmatch(statement); m != nil {
		return m[1]
	}
	return ""
}

// flowsToPathCall reports whether the value at start, bound to a name by
// the declaration on its line, reaches a path call through that name or a
// name declared from it, as in val p = "$fixtures/data" then srcDir(p).
func flowsToPathCall(build string, start int, literals *literalScan) bool {
	inLiteral := func(i int) bool {
		return literalAt(literals, i) >= 0
	}
	seen := map[string]bool{}
	queue := declaredAround(build, start, literals)
	// follow reports whether a block's parameter reaches a path call, and
	// queues the names declared from it.
	// A parameter passed on to another helper or lambda is followed there
	// too, as in addFixtures(p) calling passFixtures(p); each body is read
	// once.
	followed := map[[2]int]bool{}
	follow := func(blocks []valueBlock) bool {
		for len(blocks) > 0 {
			b := blocks[0]
			blocks = blocks[1:]
			if followed[b.body] {
				continue
			}
			followed[b.body] = true
			params := compiled(`\b(?:` + strings.Join(b.params, "|") + `)\b`)
			for _, p := range params.FindAllStringIndex(build[b.body[0]:b.body[1]], -1) {
				use := []int{b.body[0] + p[0], b.body[0] + p[1]}
				if inLiteral(use[0]) {
					continue
				}
				if pathArgument(build, use[0], literals) {
					return true
				}
				queue = append(queue, declaredAround(build, use[0], literals)...)
				blocks = append(blocks, blocksOver(build, use)...)
				blocks = append(blocks, helpersOver(build, use[0], literals)...)
			}
		}
		return false
	}
	// addFixtures(providers.gradleProperty("x").get()) passes the value to
	// the helper's parameter, and gradleProperty("x").map { file(it) } to
	// the lambda's.
	if follow(helpersOver(build, start, literals)) {
		return true
	}
	if end := chainEnd(build, start, literals); end >= 0 && follow(blocksOver(build, []int{start, end})) {
		return true
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if name == "" || seen[name] {
			continue
		}
		// srcDirs += listOf(...) assigns the value to a path property.
		if isPathCall(name) {
			return true
		}
		seen[name] = true
		uses := `\b` + regexp.QuoteMeta(name) + `\b`
		for _, use := range literals.matches(build, uses) {
			if inLiteral(use[0]) {
				continue
			}
			if pathArgument(build, use[0], literals) {
				return true
			}
			queue = append(queue, declaredAround(build, use[0], literals)...)
			// paths.forEach { srcDir(it) } and for (p in paths) { srcDir(p) }
			// pass each value to the block's parameter, and addFixtures(p)
			// to the helper's.
			if follow(blocksOver(build, use)) || follow(helpersOver(build, use[0], literals)) {
				return true
			}
		}
	}
	return false
}

// chainEnd returns where a lambda first chains onto the expression at
// start, as before .map { in gradleProperty("x").map { file(it) }; -1 when
// the expression ends with no lambda.
func chainEnd(build string, start int, literals *literalScan) int {
	for i := start; i < len(build); {
		if lambdaCall.MatchString(build[i:]) {
			return i
		}
		switch c := build[i]; {
		case c == '_' || c == '.' || c == '?' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)):
			i++
		case c == '(' || c == '[':
			end := closerOf(build[i+1:])
			if end < 0 {
				return -1
			}
			i += end + 2
		case c == '"' || c == '\'':
			l := literalAt(literals, i)
			if l < 0 || literals.spans[l][0] != i {
				return -1
			}
			i = literals.spans[l][1]
		default:
			return -1
		}
	}
	return -1
}

// valueBlock is a lambda or loop body that receives each value of a name.
type valueBlock struct {
	params []string
	body   [2]int
}

var (
	// lambdaCall is a call that takes a lambda, chained on a name:
	// .forEach {, .map {, .each {, .forEachIndexed {.
	lambdaCall = regexp.MustCompile(`^\s*\??\.\s*[A-Za-z_]\w*\s*(?:\([^()\n]*\))?\s*\{`)
	// lambdaParams names a lambda's explicit parameters: { i, p ->.
	lambdaParams = regexp.MustCompile(`^\s*\(?\s*([A-Za-z_]\w*(?:\s*(?::\s*[\w.<>?]+)?\s*,\s*[A-Za-z_]\w*)*)(?:\s*:\s*[\w.<>?]+)?\s*\)?\s*->`)
	// forIn is a loop over a name: for (p in.
	forIn = regexp.MustCompile(`\bfor\s*\(\s*(?:(?:val|def|final|String|File|Object|var)\s+)?([A-Za-z_]\w*)(?:\s*:\s*[\w.<>?]+)?\s+(?:in|:)\s*$`)
)

// blocksOver returns the lambda and loop bodies that receive the values of
// the name used at use: chained lambdas (paths.map { ... }.forEach { ... })
// and for loops.
func blocksOver(build string, use []int) []valueBlock {
	var blocks []valueBlock
	// Only a for ( just before the name can loop over it.
	before := build[:use[0]]
	head := max(strings.LastIndexByte(before, '('), 0)
	if m := forIn.FindStringSubmatch(before[head-len(nameTail(before[:head])):]); m != nil {
		if open := strings.IndexByte(build[use[1]:], '{'); open >= 0 {
			body := use[1] + open + 1
			if end := closerOf(build[body:]); end >= 0 {
				blocks = append(blocks, valueBlock{[]string{m[1]}, [2]int{body, body + end}})
			}
		}
	}
	for at := use[1]; ; {
		m := lambdaCall.FindStringIndex(build[at:])
		if m == nil {
			return blocks
		}
		body := at + m[1]
		end := closerOf(build[body:])
		if end < 0 {
			return blocks
		}
		params := []string{"it"}
		if p := lambdaParams.FindStringSubmatch(build[body : body+end]); p != nil {
			params = nil
			for _, name := range strings.Split(p[1], ",") {
				params = append(params, strings.TrimSpace(strings.SplitN(name, ":", 2)[0]))
			}
		}
		blocks = append(blocks, valueBlock{params, [2]int{body, body + end}})
		at = body + end + 1
	}
}

// helperDeclaration starts a local function definition named by the
// pattern's %s: fun, def, void or a return type, then the name and its (.
const helperDeclaration = `\b(?:fun|def|void|String|File|Object|Path)\s+(?:<[^>]*>\s*)?(?:\w+\.)*%s\s*\(`

// calledName is the bare name of the call whose ( follows.
var calledName = regexp.MustCompile(`([A-Za-z_]\w*)\s*$`)

// helpersOver returns the bodies of the build's own functions that receive
// the value at at as a call argument, as in addFixtures(p) with def
// addFixtures(dir) { srcDir(dir) }. Every parameter counts, whatever the
// argument's position, so a value is never lost by miscounting.
func helpersOver(build string, at int, literals *literalScan) []valueBlock {
	var blocks []valueBlock
	for opener := enclosingOpener(literals, at); opener >= 0; opener = enclosingOpener(literals, opener) {
		if build[opener] != '(' {
			continue
		}
		name := calledName.FindStringSubmatch(nameTail(build[:opener]))
		if name == nil {
			continue
		}
		for _, d := range literals.helperDeclarations(name[1]) {
			if d[1]-1 == opener {
				continue
			}
			end := closerOf(build[d[1]:])
			if end < 0 {
				continue
			}
			var params []string
			for _, p := range strings.Split(build[d[1]:d[1]+end], ",") {
				p = strings.TrimSpace(strings.SplitN(p, "=", 2)[0])
				if i := strings.IndexByte(p, ':'); i >= 0 {
					p = strings.TrimSpace(p[:i])
				} else if f := strings.Fields(p); len(f) > 0 {
					p = f[len(f)-1]
				}
				if identifier.MatchString(p) {
					params = append(params, p)
				}
			}
			if len(params) == 0 {
				continue
			}
			// The body is a { block } or, for fun f(x) = x.readText(), the
			// rest of the line.
			rest := d[1] + end + 1
			if open := compiled(`^[^{=\n]*\{`).FindStringIndex(build[rest:]); open != nil {
				body := rest + open[1]
				if close := closerOf(build[body:]); close >= 0 {
					blocks = append(blocks, valueBlock{params, [2]int{body, body + close}})
				}
			} else if eq := compiled(`^[^=\n]*=`).FindStringIndex(build[rest:]); eq != nil {
				body := rest + eq[1]
				line := strings.IndexByte(build[body:], '\n')
				if line < 0 {
					line = len(build) - body
				}
				blocks = append(blocks, valueBlock{params, [2]int{body, body + line}})
			}
		}
	}
	return blocks
}

// declaredAround names every declaration whose value holds at, through
// enclosing calls, lists and lambdas: val p = provider { "x/$v" } binds p.
func declaredAround(build string, at int, literals *literalScan) []string {
	names := []string{declared(build, at)}
	for opener := enclosingOpener(literals, at); opener >= 0; opener = enclosingOpener(literals, opener) {
		names = append(names, declared(build, opener))
	}
	return names
}

// literalScan is one pass over a script: its string literals, the brackets
// outside them and the local functions looked up so far. Every string in a
// script asks about the text around it, so the answers are kept rather than
// found again for each one.
type literalScan struct {
	text string
	// spans are the literals, quotes included, in order without overlap.
	spans [][]int
	// brackets are the ( [ { } ] ) outside literals, in order.
	brackets []bracket
	// helpers holds helperDeclarations by name, and bound boundAnywhere.
	helpers map[string][][]int
	bound   map[string]bool
	// found holds matches by pattern.
	found map[string][][]int
	// functions, settingsHelpers and words, where each word stands, are read
	// on first use.
	functions       func() []helper
	words           func() map[string][]int
	settingsHelpers func() [][]int
	// code is the text with what its strings hold blanked, offsets kept.
	code func() string
	// quoted is the text's strings. A span ends at the first quote inside a
	// template, and these do not.
	quoted func() quotedText
}

// bracket is a bracket's index and the innermost opener still unclosed just
// after it, or -1.
type bracket struct{ at, open int }

func scanLiterals(text string) *literalScan {
	s := &literalScan{text: text, spans: stringLiteral.FindAllStringIndex(text, -1), helpers: map[string][][]int{}, bound: map[string]bool{}, found: map[string][][]int{}}
	s.functions = sync.OnceValue(s.readFunctions)
	s.words = sync.OnceValue(func() map[string][]int {
		words := map[string][]int{}
		for _, m := range wordPattern.FindAllStringIndex(text, -1) {
			words[text[m[0]:m[1]]] = append(words[text[m[0]:m[1]]], m[0])
		}
		return words
	})
	s.code = sync.OnceValue(func() string {
		code := []byte(text)
		for _, span := range s.spans {
			for i := span[0] + 1; i < span[1]-1; i++ {
				if code[i] != '\n' {
					code[i] = ' '
				}
			}
		}
		return string(code)
	})
	s.quoted = sync.OnceValue(func() quotedText { return quotedIn(text) })
	s.settingsHelpers = sync.OnceValue(func() [][]int { return settingsHelper.FindAllStringSubmatchIndex(text, -1) })
	var open []int
	next := 0
	for i := 0; i < len(text); i++ {
		if next < len(s.spans) && s.spans[next][0] == i {
			i = s.spans[next][1] - 1
			next++
			continue
		}
		switch text[i] {
		case '(', '[', '{':
			open = append(open, i)
		case ')', ']', '}':
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		default:
			continue
		}
		innermost := -1
		if len(open) > 0 {
			innermost = open[len(open)-1]
		}
		s.brackets = append(s.brackets, bracket{at: i, open: innermost})
	}
	return s
}

// matches returns where pattern matches build, which is s.text unless a caller
// blanked a part of it. Every read of a script asks for the same few names.
func (s *literalScan) matches(build, pattern string) [][]int {
	if s == nil || build != s.text {
		return compiled(pattern).FindAllStringIndex(build, -1)
	}
	found, ok := s.found[pattern]
	if !ok {
		found = compiled(pattern).FindAllStringIndex(build, -1)
		s.found[pattern] = found
	}
	return found
}

// helperDeclarations finds the script's declarations of the function name.
func (s *literalScan) helperDeclarations(name string) [][]int {
	found, ok := s.helpers[name]
	if !ok {
		found = compiled(fmt.Sprintf(helperDeclaration, regexp.QuoteMeta(name))).FindAllStringIndex(s.text, -1)
		s.helpers[name] = found
	}
	return found
}

// enclosingOpener returns the index of the innermost unclosed (, [ or {
// before at, skipping string literals whole; -1 when there is none.
func enclosingOpener(literals *literalScan, at int) int {
	next := sort.Search(len(literals.brackets), func(k int) bool { return literals.brackets[k].at >= at })
	if next == 0 {
		return -1
	}
	return literals.brackets[next-1].open
}

// literalAt returns the index of the literal holding offset i, or -1.
// The literals are in order and do not overlap, so a binary search finds it.
func literalAt(literals *literalScan, i int) int {
	spans := literals.spans
	j := sort.Search(len(spans), func(k int) bool { return spans[k][1] > i })
	if j < len(spans) && spans[j][0] <= i {
		return j
	}
	return -1
}

// nameTail is the end of text that holds only names, spaces, dots, + and =.
// A pattern for what ends just before a bracket, such as trailingName, can
// match nothing earlier, so it need not search the whole script.
func nameTail(text string) string {
	return text[strings.LastIndexFunc(text, func(r rune) bool {
		return !(r == '_' || r == '.' || r == '+' || r == '=' || strings.ContainsRune(" \t\n\f\r", r) ||
			'0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z')
	})+1:]
}

// withoutTypeArguments drops the type arguments text ends with: listOf<String>
// is listOf.
func withoutTypeArguments(text string) string {
	if !strings.HasSuffix(strings.TrimRight(text, " \t\n\f\r"), ">") {
		return text
	}
	return typeArguments.ReplaceAllString(text, "")
}

func joined(before, after string) bool {
	before, after = strings.TrimRight(before, " \t\r\n"), strings.TrimLeft(after, " \t\r\n")
	return strings.HasSuffix(before, "+") || strings.HasPrefix(after, "+") || strings.HasPrefix(after, ".")
}

func (p *project) addDependent(target, module string) {
	if target != module && !slices.Contains(p.dependents[target], module) {
		p.dependents[target] = append(p.dependents[target], module)
	}
}

// linkOn returns the first path element of name, from the root, that is a
// symbolic link; an element that does not exist ends the walk.
func linkOn(fsys fs.FS, name string) (string, error) {
	current := ""
	for _, element := range strings.Split(name, "/") {
		current = path.Join(current, element)
		info, err := fs.Lstat(fsys, current)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return current, nil
		}
	}
	return "", nil
}

// addBuildReaders makes each module that reads another one's build directory
// depend on it. No change lands there, so without the edge a change to the
// sources a file there is made from would leave its reader out (GMS-V0-025).
func (p *project) addBuildReaders() {
	for _, read := range p.reads {
		for _, module := range slices.Sorted(maps.Keys(p.dirs)) {
			if output := path.Join(p.dirs[module], "build"); within(read.prefix, output) || within(output, read.prefix) {
				p.addDependent(module, read.module)
			}
		}
	}
}

// addShared records that module reads prefix.
func (p *project) addShared(prefix, module string) {
	p.reads = append(p.reads, sharedRead{prefix, module})
	p.share(prefix, module)
}

// share makes module an owner of prefix, and no reader of what a build puts
// there.
func (p *project) share(prefix, module string) {
	if !slices.Contains(p.shared[prefix], module) {
		p.shared[prefix] = append(p.shared[prefix], module)
	}
}

// readFirst reads the first of names that exists, bounded; an absent file
// is "", "", nil and any other failure is an error.
func readFirst(fsys fs.FS, names ...string) (string, string, error) {
	for _, name := range names {
		// Stat before Open, so a FIFO never blocks the open.
		// A linked build file is another file's content: a change to the
		// target would select only the target's owner (GMS-V0-004).
		if link, err := linkOn(fsys, name); err != nil {
			return "", "", fmt.Errorf("%s cannot be read: %w", name, err)
		} else if link != "" {
			return "", "", fmt.Errorf("%s is reached through the link %s, which is not modelled", name, link)
		}
		if info, err := fs.Stat(fsys, name); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err == nil && !info.Mode().IsRegular() {
			return "", "", fmt.Errorf("%s is not a regular file", name)
		}
		// Groovy reads files through forms with no Kotlin counterpart
		// (srcDir(/core/), ('x' as File).text), so none of it is modelled.
		if strings.HasSuffix(name, ".gradle") {
			return "", "", fmt.Errorf("%s is a Groovy script, which is not modelled", name)
		}
		file, err := fsys.Open(name)
		if err != nil {
			return "", "", fmt.Errorf("%s is unreadable: %w", name, err)
		}
		info, statErr := file.Stat()
		var raw []byte
		if statErr == nil && info.Mode().IsRegular() {
			raw, err = io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
		}
		_ = file.Close()
		switch {
		case statErr != nil || !info.Mode().IsRegular():
			return "", "", fmt.Errorf("%s is not a regular file", name)
		case err != nil:
			return "", "", fmt.Errorf("%s is unreadable: %w", name, err)
		case len(raw) > MaxFileBytes:
			return "", "", fmt.Errorf("%s exceeds %d bytes", name, MaxFileBytes)
		}
		// Gradle, not this reader, decides which of two build or settings
		// files it runs, so both present is not modelled (GMS-V0-004).
		for _, other := range names[slices.Index(names, name)+1:] {
			if _, err := fs.Lstat(fsys, other); !errors.Is(err, fs.ErrNotExist) {
				return "", "", fmt.Errorf("%s and %s both exist, and which one Gradle runs is not modelled", name, other)
			}
		}
		return name, string(raw), nil
	}
	return "", "", nil
}

// settingsRead places a literal path settings reads in the checkout. A path
// outside the checkout, ../shared, cannot change with it and is dropped;
// an absolute path or the checkout itself can name any file, so it fails
// closed (GMS-V0-004).
func settingsRead(read string) (string, error) {
	if clean, ok := relativeDir(".", read); ok {
		return clean, nil
	}
	if clean := path.Clean(read); !path.IsAbs(read) && (clean == ".." || strings.HasPrefix(clean, "../")) {
		return "", nil
	}
	return "", fmt.Errorf("settings reads %q, which cannot be placed in the checkout", read)
}

// settingsRootRead is one literal path read from the root directory, which
// the settings can spell as file("x"): rootDir.resolve("x"),
// layout.settingsDirectory.file("x").
var settingsRootRead = regexp.MustCompile(`(^|[^\w.\s]|[^.\s]\s+)(?:settings\s*\.\s*)?(?:rootDir|settingsDir|rootProject\s*\.\s*(?:projectDir|rootDir)|(?:rootProject\s*\.\s*)?layout\s*\.\s*(?:settingsDirectory|rootDirectory|projectDirectory))(?:\s*\.\s*asFile)?\s*\.\s*(?:resolve|file|dir)\s*\(\s*"([^"$\\\n]*)"\s*\)`)

// buildName ends where the build's own name is assigned, a string no read
// takes, and includeOpen where an include call's arguments start, which name
// modules.
var (
	buildName   = regexp.MustCompile(`\brootProject\s*\.\s*name\s*=\s*$`)
	includeOpen = regexp.MustCompile(`\binclude\s*$`)
)

// rootTemplate opens a computed literal with one template and a slash, as
// "$rootDir/ does.
var rootTemplate = regexp.MustCompile(`^\$(?:\w+|\{[^{}]*\})/`)

// longName is a path element no file system the reader runs on can hold.
var longName = regexp.MustCompile(`[^/]{256}`)

// settingsLiterals is every path a string literal in the settings can name
// under the root directory: the literal itself, or for a computed one the
// directory of its static start, which after a leading template is what
// follows it, and each word with a slash in it ("cat core/x"). A message
// that names no path matches no changed file.
func settingsLiterals(text string, literals *literalScan) []string {
	var prefixes []string
	add := func(read string, joined bool) {
		read = rootTemplate.ReplaceAllString(read, "")
		if prefix, computed := computedPrefix(read, joined); computed {
			read = prefix
		}
		// No file name is longer than 255 bytes, and looking up a longer
		// one, as a message can be, fails.
		if clean, ok := relativeDir(".", read); ok && !longName.MatchString(clean) {
			prefixes = append(prefixes, clean)
		}
	}
	for _, loc := range literals.spans {
		if buildName.MatchString(text[max(0, loc[0]-256):loc[0]]) {
			continue
		}
		if opener := enclosingOpener(literals, loc[0]); opener >= 0 && includeOpen.MatchString(text[max(0, opener-256):opener]) {
			continue
		}
		read := unescape(text[loc[0]+1 : loc[1]-1])
		add(read, joined(text[:loc[0]], text[loc[1]:]))
		if words := strings.Fields(read); len(words) > 1 {
			for _, word := range words {
				if word = strings.Trim(word, `"'();,`); strings.Contains(word, "/") {
					add(word, false)
				}
			}
		}
	}
	return prefixes
}

// relativeDir resolves a literal path written in a build file under dir to
// a clean repository-relative path; false when it leaves the repository.
// startsAt reports whether pattern matches text at offset.
func startsAt(pattern *regexp.Regexp, text string, offset int) bool {
	loc := pattern.FindStringIndex(text[offset:])
	return loc != nil && loc[0] == 0
}

// callEnd is the offset just past the ")" that closes the call text sits
// in, or -1 when none does; quoted text is skipped.
func callEnd(text string) int {
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '"', '\'':
			end := strings.IndexByte(text[i+1:], text[i])
			if end < 0 {
				return -1
			}
			i += end + 1
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				if text[i] != ')' {
					return -1
				}
				return i + 1
			}
		}
	}
	return -1
}

// wholeCheckout reports a sole literal path argument that names the
// checkout root, as rootProject.file(".") does: every file is its input.
func wholeCheckout(argument string) bool {
	literal := strings.Trim(strings.TrimSpace(argument), `"'`)
	if !soleLiteral.MatchString(argument) || strings.Contains(literal, "$") {
		return false
	}
	return literal == "" || path.Clean(literal) == "."
}

// unescape decodes the \uXXXX escapes Kotlin strings use and
// drops the backslash of any other escape, enough to see the path a
// literal names.
func unescape(literal string) string {
	var out strings.Builder
	for i := 0; i < len(literal); i++ {
		if literal[i] != '\\' || i+1 == len(literal) {
			out.WriteByte(literal[i])
			continue
		}
		if literal[i+1] == 'u' && i+6 <= len(literal) {
			if unit, err := hex.DecodeString(literal[i+2 : i+6]); err == nil {
				out.WriteRune(rune(unit[0])<<8 | rune(unit[1]))
				i += 5
				continue
			}
		}
		i++
		out.WriteByte(literal[i])
	}
	return out.String()
}

func relativeDir(dir, literal string) (string, bool) {
	// An escape such as \u0066 names a path this reader does not decode.
	if strings.HasPrefix(literal, "/") || strings.Contains(literal, `\`) {
		return "", false
	}
	clean := path.Clean(path.Join(dir, literal))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

func within(name, dir string) bool {
	return name == dir || strings.HasPrefix(name, dir+"/")
}

func ignored(globs []string, name string) bool {
	for _, glob := range globs {
		switch {
		case strings.HasSuffix(glob, "/**") && within(name, strings.TrimSuffix(glob, "/**")):
			return true
		case strings.HasPrefix(glob, "**/"):
			if ok, _ := path.Match(strings.TrimPrefix(glob, "**/"), path.Base(name)); ok {
				return true
			}
		default:
			if ok, _ := path.Match(glob, name); ok {
				return true
			}
		}
	}
	return false
}

// accessorName is the type-safe project accessor Gradle generates for a
// project path: ":decoder-ffmpeg" is decoderFfmpeg, ":a:b" is a.b.
func accessorName(module string) string {
	segments := strings.Split(strings.TrimPrefix(module, ":"), ":")
	for i, segment := range segments {
		parts := strings.FieldsFunc(segment, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
		for j := 1; j < len(parts); j++ {
			parts[j] = strings.ToUpper(parts[j][:1]) + parts[j][1:]
		}
		segments[i] = strings.Join(parts, "")
	}
	return strings.Join(segments, ".")
}

var (
	projectPathPattern = regexp.MustCompile(`^(:[A-Za-z0-9_][A-Za-z0-9_.-]*)+$`)
	taskPattern        = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
)

func projectPath(value string) bool { return projectPathPattern.MatchString(value) }

func taskName(value string) bool { return taskPattern.MatchString(value) }

// qualifiedTask is a task addressed by its project path, such as
// ":app:lintDebug".
func qualifiedTask(value string) bool {
	index := strings.LastIndex(value, ":")
	return index > 0 && projectPath(value[:index]) && taskName(value[index+1:])
}

// readSinks find every place a build reads a file: a path call such as
// file(, srcDir( or File(, an assignment to a source-set property (srcDirs = [p]), and
// a read on a file value (p.readText()). unresolvedRead checks each one's
// argument or receiver, so a path that reaches a read by any route the
// source-side tracing misses still fails closed (GMS-V0-004).
var (
	sinkCall = regexp.MustCompile(`\b(file|files|fileTree|zipTree|tarTree|fromFile|uri|getPath|srcFile|srcDir|srcDirs|setSrcDirs|from|into|dir|dirs|resolve|resolveSibling|File|Paths\.get|Path\.of|Path|Files\.\w+|FileInputStream|FileReader|FileTree|RandomAccessFile|ZipFile|JarFile|Scanner|URL|URI|URI\.create|fileContents|fileProvider)\s*(?:<[\w\s.,<>?*]*>\s*)?\(`)
	// hiddenSink finds code that can give a read or a project lookup another
	// name: an import alias, a member import of the NIO path factories, a type
	// alias, a callable reference and a name in backticks that needs none.
	hiddenSink = regexp.MustCompile("\\bimport\\s+[\\w.`]+[ \\t]+as[ \\t]+[\\w`]+|\\bimport\\s+java\\.nio\\.file\\.(?:Paths|Path|Files)\\.[\\w*]+|\\btypealias\\s+\\w+|::\\s*`?\\w+|`[A-Za-z_]\\w*`")
	// harmlessReference names the references that read no file and find no
	// project; a reference to a function the build declares is one too, since
	// the function's own reads are checked.
	harmlessReference = regexp.MustCompile(`^::\s*(?:class|contains|isBlank|isNotBlank|isEmpty|isNotEmpty|trim|lowercase|uppercase|toInt|toLong)$`)
	pathReference     = regexp.MustCompile(`^::\s*(?:file|files|fileTree|zipTree|tarTree|uri|project|include|includeBuild)$`)
	assignSink        = regexp.MustCompile(`\b(srcDirs|srcDir|srcFile|source)[ \t]*\+?=`)
	readerSink        = regexp.MustCompile(`\??\.\s*(readText|readLines|readBytes|inputStream|bufferedReader|reader|forEachLine|useLines|eachLine|withReader|newReader|newInputStream|getText|text)\b`)
	sinkToken         = regexp.MustCompile(`[A-Za-z_]\w*`)
	namedLabel        = regexp.MustCompile(`^\s*(?::|=[^=])`)
	resolvedIDs       = map[string]bool{
		"file": true, "files": true, "fileTree": true, "File": true, "dir": true, "resolve": true,
		"project": true, "rootProject": true, "projectDir": true, "rootDir": true, "layout": true,
		"projectDirectory": true, "buildDirectory": true, "buildDir": true, "asFile": true, "get": true,
		"getAsFile": true, "listOf": true, "setOf": true, "arrayOf": true, "mutableListOf": true,
		"mapOf": true, "to": true, "true": true, "false": true, "null": true, "path": true,
		"absolutePath": true, "toString": true, "configurations": true, "tasks": true, "sourceSets": true,
		"output": true, "classesDirs": true, "temporaryDir": true, "named": true, "getByName": true, "main": true, "test": true,
		"java": true, "kotlin": true, "outputs": true,
		// A file's own name and kind, list operations and Kotlin's keywords
		// derive nothing from outside the values they are applied to.
		"name": true, "extension": true, "isFile": true, "isDirectory": true, "exists": true,
		"listFiles": true, "startsWith": true, "endsWith": true, "sortedBy": true, "sorted": true,
		"filter": true, "filterNot": true, "map": true, "flatMap": true, "forEach": true,
		"emptyList": true, "emptySet": true, "components": true, "ZipInputStream": true,
		"if": true, "else": true, "val": true, "var": true, "in": true, "is": true,
	}
	// memberIDs are the resolvedIDs that are resolved only as a member of
	// a value: bare, name and path are the project's own name and Gradle
	// path, which name no directory the reader records (file(name)).
	memberIDs = map[string]bool{
		"name": true, "extension": true, "path": true, "absolutePath": true, "toString": true,
		"isFile": true, "isDirectory": true, "exists": true, "listFiles": true, "startsWith": true,
		"endsWith": true, "sortedBy": true, "sorted": true, "filter": true, "filterNot": true,
		"map": true, "flatMap": true, "forEach": true,
	}
)

// nestedProject finds a project lookup after a string inside a template,
// "${pick("x", projects.core)}", where codeOnly cannot tell it from text.
var nestedProject = regexp.MustCompile(`(?s)["'].*\bprojects?\b`)

// templateCode returns the expression of each outermost ${...} in text's
// strings. A string inside an expression does not end the one around it, and
// an expression that does not close is returned to the end of text.
func templateCode(text string) []string {
	var out []string
	for i := 0; i < len(text); {
		if text[i] != '"' && text[i] != '\'' {
			i++
			continue
		}
		var found []string
		i, found = skipString(text, i)
		out = append(out, found...)
	}
	return out
}

// skipString returns the index after the string that starts at i, and the
// expressions of its templates.
func skipString(text string, i int) (int, []string) {
	quote := text[i : i+1]
	if strings.HasPrefix(text[i:], `"""`) {
		quote = `"""`
	}
	var found []string
	for i += len(quote); i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], quote):
			return i + len(quote), found
		case text[i] == '\\' && len(quote) == 1:
			i += 2
		case strings.HasPrefix(text[i:], "${") && quote != "'":
			start := i + 2
			end := templateEnd(text, start)
			found = append(found, text[start:end])
			i = end + 1
		default:
			i++
		}
	}
	return len(text), found
}

// templateEnd returns the index of the brace that closes the template whose
// expression starts at i, or len(text).
func templateEnd(text string, i int) int {
	for depth := 0; i < len(text); {
		switch text[i] {
		case '"', '\'':
			i, _ = skipString(text, i)
			continue
		case '{':
			depth++
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		}
		i++
	}
	return len(text)
}

// quotedText is where a script's strings are: the outermost ones, and the
// parts of any string that are text and not the code of a template. Both are
// in order and do not overlap.
type quotedText struct{ outer, words [][2]int }

func quotedIn(text string) quotedText {
	var q quotedText
	var scan func(from, to int)
	scan = func(from, to int) {
		for i := from; i < to; {
			if text[i] != '"' && text[i] != '\'' {
				i++
				continue
			}
			end, _ := skipString(text, i)
			end = min(end, to)
			plain, raw := text[i] == '\'', strings.HasPrefix(text[i:], `"""`)
			for i < end {
				code := strings.Index(text[i:end], "${")
				if plain || code < 0 {
					q.words = append(q.words, [2]int{i, end})
					i = end
					break
				}
				code += i + 2
				q.words = append(q.words, [2]int{i, code})
				if !raw && escapedAt(text, code-2) {
					i = code
					continue
				}
				i = min(templateEnd(text, code), end)
				scan(code, i)
			}
		}
	}
	for i := 0; i < len(text); i++ {
		if text[i] == '"' || text[i] == '\'' {
			end, _ := skipString(text, i)
			q.outer = append(q.outer, [2]int{i, end})
			i = end - 1
		}
	}
	for _, o := range q.outer {
		scan(o[0], o[1])
	}
	return q
}

// escapedAt reports whether the character at i follows an odd number of
// backslashes.
func escapedAt(text string, i int) bool {
	before := strings.TrimRight(text[:i], "\\")
	return (i-len(before))%2 == 1
}

// spanAt returns the span that holds i.
func spanAt(spans [][2]int, i int) ([2]int, bool) {
	j := sort.Search(len(spans), func(k int) bool { return spans[k][1] > i })
	if j < len(spans) && spans[j][0] <= i {
		return spans[j], true
	}
	return [2]int{}, false
}

// declaresFunction reports whether build itself declares a function name.
func declaresFunction(build, name string) bool {
	return compiled(`\bfun\s+` + regexp.QuoteMeta(name) + `\s*\(`).MatchString(build)
}

// read is a read the reader cannot place: its offset, the text to name it by
// and the entry that vouches for it, or "" when none does.
type read struct {
	at          int
	text, entry string
	// place is the statement where the value of a vouched read is lost.
	place string
}

// lostIn names the place in a refusal, when the read has one.
func (r read) lostIn() string {
	if r.place == "" {
		return ""
	}
	return fmt.Sprintf(" (its value is not followed in %q)", r.place)
}

// unresolvedReads returns the reads in build whose path this reader cannot
// place: an argument or receiver built from anything but string literals, the
// project's own directories, Gradle's outputs and names declared from such
// values. A lambda or helper parameter, a loop variable or an unvouched lookup
// fails closed however it reached the read; an argument whose exact text, or
// any of whose literals, vouched lists is accepted, and so is a read inside a
// whole use that it lists (GMS-V0-004, GMS-V0-008, GMS-V0-020). A read that an
// entry advised for an earlier one clears is not returned. settings says that
// build is the settings file, whose entries name nothing in the checkout.
func unresolvedReads(build string, vouched []string, valid func(string) bool, place coverage) []read {
	literals := scanLiterals(build)
	uses := newCoverage(build)
	uses.settings, uses.moved = place.settings, place.moved
	inLiteral := func(i int) bool {
		return literalAt(literals, i) >= 0
	}
	var reads []read
	refuse := func(at int, text, entry string) {
		reads = append(reads, read{at: at, text: text, entry: entry})
		vouched = withEntry(vouched, entry)
	}
	type sink struct {
		at       int
		argument string
		call     string
		// start is where the read itself is, and whole its text.
		start int
		whole []string
	}
	// "${FileInputStream(p).read()}" is code inside a string, which the sinks
	// below skip as text.
	for _, expression := range templateCode(build) {
		at := max(0, strings.Index(build, expression))
		if wholeDirIn(expression) {
			refuse(at, expression, "")
			continue
		}
		if names(vouched, expression) {
			// "${file(p)}/core/x" is not the path that file(p) names.
			for from := 0; ; {
				i := strings.Index(build[from:], "${"+expression+"}")
				if i < 0 {
					break
				}
				i += from
				from = i + 1
				whole, ok := spanAt(literals.quoted().outer, i)
				if !ok {
					continue
				}
				span := whole[:]
				if l := literalAt(literals, i); l < 0 || !slices.Equal(literals.spans[l], span) {
					refuse(i, expression, "") // a string inside a template
					continue
				}
				if c := newChains(build, vouched, literals, uses); !slices.Contains(vouched, build[span[0]:span[1]]) && c.partEscapes(i, i+len(expression)+3, span) {
					refuse(i, expression, "")
					reads[len(reads)-1].place = c.lost()
				}
			}
			continue
		}
		code := codeOnly(expression)
		if sinkCall.MatchString(code) || readerSink.MatchString(code) || nestedProject.MatchString(expression) ||
			slices.ContainsFunc(hiddenSink.FindAllString(code, -1), func(hidden string) bool { return !harmlessReference.MatchString(hidden) }) {
			whole := flatten(expression)
			refuse(at, expression, advise("it", []string{whole}, valid, func(entry string) bool { return names([]string{entry}, expression) }))
		}
	}
	// listOf(p).map(::file) reads each p, and FixtureInput(p) under an import
	// alias, without a call the sinks below find.
	for _, m := range hiddenSink.FindAllStringIndex(build, -1) {
		hidden := build[m[0]:m[1]]
		if inLiteral(m[0]) || harmlessReference.MatchString(hidden) {
			continue
		}
		place := ""
		cleared := func(vouched []string) bool {
			if !slices.Contains(vouched, hidden) && !uses.covers(m[0], vouched) {
				return false
			}
			c := newChains(build, vouched, literals, uses)
			leaves := c.referenceLeaves(hidden, m[0])
			place = c.lost()
			return !leaves
		}
		if cleared(vouched) {
			continue
		}
		if name, ok := strings.CutPrefix(hidden, "::"); ok && !pathReference.MatchString(hidden) && declaresFunction(build, strings.TrimSpace(name)) {
			continue
		}
		lost := place
		whole := append(uses.referenceCall(build, m[0], m[1], literals), hidden)
		refuse(m[0], hidden, advise("it", whole, valid, func(entry string) bool {
			return cleared(withEntry(vouched, entry))
		}))
		reads[len(reads)-1].place = lost
	}
	var sinks []sink
	for _, m := range sinkCall.FindAllStringIndex(build, -1) {
		if inLiteral(m[0]) {
			continue
		}
		end := closerOf(build[m[1]:])
		if end < 0 {
			refuse(m[0], build[m[0]:m[1]], "")
			continue
		}
		call := strings.TrimRight(typeArguments.ReplaceAllString(build[m[0]:m[1]-1], ""), " \t")
		sinks = append(sinks, sink{m[1], build[m[1] : m[1]+end], call, m[0], uses.wholeCall(build, m[0], m[1], literals)})
	}
	for _, m := range assignSink.FindAllStringSubmatchIndex(build, -1) {
		if inLiteral(m[2]) || strings.HasPrefix(build[m[1]:], "=") {
			continue
		}
		// srcDirs =\n    setOf(projectDir) assigns the next line's value.
		start := m[1] + len(build[m[1]:]) - len(strings.TrimLeft(build[m[1]:], " \t\r\n"))
		end := expressionEnd(build, start)
		if strings.TrimSpace(build[start:end]) == "" {
			refuse(m[0], strings.TrimSpace(build[m[0]:end]), "")
			continue
		}
		sinks = append(sinks, sink{start, build[start:end], "", m[2], []string{uses.text(m[2], end)}})
	}
	for _, m := range readerSink.FindAllStringIndex(build, -1) {
		if !inLiteral(m[0]) {
			receiver := receiverBefore(build, m[0], literals)
			var whole []string
			if start := calledOn(build, m[0], literals); start >= 0 {
				end := m[1]
				if strings.HasPrefix(build[end:], "(") {
					end += 1 + max(0, closerOf(build[end+1:])+1)
				}
				whole = []string{uses.text(start, end)}
			}
			sinks = append(sinks, sink{m[0] - len(receiver), receiver, "", m[0], whole})
		}
	}
	// A call on a source directory set (kotlin.directories.add(p),
	// java.directories.addAll(ps)) or on a collection the build declares
	// (dirs.add(p), dirs.fill(p)) can put its arguments where a read takes
	// them, so each argument is checked as a read unless the call only
	// reads the collection (dirs.contains(p)).
	collections := resolver{build, vouched, literals, map[string]bool{}, map[string]bool{}, uses}
	for _, m := range collectionCallSink.FindAllStringSubmatchIndex(build, -1) {
		if inLiteral(m[0]) || readMember.MatchString(build[m[3]:]) {
			continue
		}
		if receiver := build[m[2]:m[3]]; receiver != "directories" && !collections.isCollection(receiver) {
			continue
		}
		end := closerOf(build[m[1]:])
		if end < 0 {
			refuse(m[0], build[m[0]:m[1]], "")
			continue
		}
		sinks = append(sinks, sink{m[1], build[m[1] : m[1]+end], "", m[0], uses.wholeCall(build, m[0], m[1], literals)})
	}
	for _, s := range sinks {
		// A module directory read whole (srcDir(projectDir)) covers every
		// module nested in it, and no literal records that read. No entry
		// vouches for it.
		// srcDirs(projectDir, "x") reads each argument; File(projectDir,
		// "x") reads only under its first.
		args := splitArguments(s.argument)
		if javaFileAPI.MatchString(s.call) && len(args) > 1 {
			args = nil
		}
		r := resolver{build, vouched, literals, map[string]bool{}, map[string]bool{}, uses}
		if r.anyWholeDir(args, -1) || r.boundWholeDir(args, s.at) {
			refuse(s.start, strings.TrimSpace(s.argument), "")
			continue
		}
		// unplaced returns the text of the read when vouched does not place
		// it.
		unplaced := func(vouched []string) string {
			if uses.covers(s.start, vouched) {
				return ""
			}
			r := resolver{build, vouched, literals, map[string]bool{}, map[string]bool{}, uses}
			// FileInputStream("x") reads x under the JVM's working directory,
			// not under the module, so the literal cannot place it.
			if javaFileAPI.MatchString(s.call) && r.relativeBase(strings.TrimSpace(splitArguments(s.argument)[0]), s.at, 0) ||
				!r.value(s.argument, s.at) {
				return strings.TrimSpace(s.argument)
			}
			// srcDir(file("unused/fixtures").name) reads fixtures under the
			// module, not the literal: a file's own name is placed only as the
			// child of File(base, src.name).
			for _, a := range args {
				if a = strings.TrimSpace(a); r.nameOnly(a, map[string]bool{}) {
					return a
				}
			}
			return ""
		}
		place := ""
		// file(p).resolveSibling("x") is not the path that an entry for
		// file(p) vouches for.
		if placed := unplaced; s.call != "" && placed(nil) != "" {
			unplaced = func(vouched []string) string {
				if text := placed(vouched); text != "" {
					return text
				}
				c := newChains(build, vouched, literals, uses)
				if !c.readLeaves(s.start, s.at) {
					return ""
				}
				place = c.lost()
				if chain := c.chained(s.start, s.at); chain != "" {
					return chain
				}
				return strings.TrimSpace(s.argument)
			}
			if chain := newChains(build, vouched, literals, uses).chained(s.start, s.at); chain != "" {
				s.whole = append(s.whole, chain)
			}
		}
		if text := unplaced(vouched); text != "" {
			lost := place
			refuse(s.start, text, advise(s.argument, s.whole, valid, func(entry string) bool {
				return unplaced(withEntry(vouched, entry)) == ""
			}))
			reads[len(reads)-1].place = lost
		}
	}
	reads = append(reads, builtPaths(build, vouched, valid, literals, uses)...)
	return append(reads, textPaths(build, vouched, valid)...)
}

// withEntry returns vouched with entry, leaving vouched itself as it is.
func withEntry(vouched []string, entry string) []string {
	if entry == "" {
		return vouched
	}
	return append(slices.Clone(vouched), entry)
}

// wholeDirIn reports whether the template expression reads a whole module
// directory, which no entry vouches for.
func wholeDirIn(expression string) bool {
	literals := scanLiterals(expression)
	r := resolver{expression, nil, literals, map[string]bool{}, map[string]bool{}, newCoverage(expression)}
	for _, m := range sourceSink.FindAllStringIndex(expression, -1) {
		if end := closerOf(expression[m[1]:]); literalAt(literals, m[0]) < 0 && end >= 0 && r.anyWholeDir(splitArguments(expression[m[1]:m[1]+end]), -1) {
			return true
		}
	}
	return false
}

// sourceSink finds the calls that read every file under a directory.
var sourceSink = regexp.MustCompile(`\b(?:fileTree|srcDirs?|setSrcDirs|from)\s*\(`)

// nameOnlyValue ends a value that keeps only a file's own name, dropping
// the directory the reader recorded: f.name, f.getName().
var nameOnlyValue = regexp.MustCompile(`\??\.\s*(?:name|nameWithoutExtension|extension|fileName|getName\s*\(\s*\)|getFileName\s*\(\s*\)|getNameWithoutExtension\s*\(\s*\))\s*$`)

// nameOnly reports whether arg, or the value a name it is declared from,
// is a file's own name taken as a whole path, through any member read or
// call after it (f.name.toString(), f.name.trim()) and any one-argument
// path wrapper around it (file(f.name)), and through the result of a
// helper it calls or the value of a name it reads, each followed once.
func (r resolver) nameOnly(arg string, seen map[string]bool) bool {
	for range 16 {
		arg = ungroup(strings.TrimSpace(arg))
		if nameOnlyValue.MatchString(arg) {
			return true
		}
		if m := dirWrapper.FindStringSubmatch(arg); m != nil {
			arg = m[1]
			continue
		}
		if receiver, ok := memberReceiver(arg); ok {
			arg = receiver
			continue
		}
		if m := typedCall.FindStringSubmatchIndex(arg); m != nil && closerOf(arg[m[1]:]) == len(arg)-m[1]-1 {
			name := arg[m[2]:m[3]]
			if seen[name+"()"] {
				return false
			}
			helper := false
			for _, h := range r.helpers() {
				if h.name != name {
					continue
				}
				helper = true
				seen[name+"()"] = true
				body := r.build[h.body[0]:h.body[1]]
				results := []string{body}
				if !h.expression {
					results = nil
					for _, ret := range returnValue.FindAllStringIndex(body, -1) {
						at := h.body[0] + ret[1]
						results = append(results, r.build[at:expressionEnd(r.build, at)])
					}
				}
				for _, result := range results {
					if r.nameOnly(result, seen) {
						return true
					}
				}
			}
			if helper {
				return false
			}
			// Any other call, listOf(f.name), may pass an element on as
			// a path; File(parent, f.name) places the name under parent.
			elements := splitArguments(arg[m[1] : len(arg)-1])
			if name == "File" && len(elements) > 1 {
				elements = elements[:1]
			}
			for _, element := range elements {
				if r.nameOnly(element, seen) {
					return true
				}
			}
			return false
		}
		// A list, [f.name], passes each element on.
		if strings.HasPrefix(arg, "[") && closerOf(arg[1:]) == len(arg)-2 {
			for _, element := range splitArguments(arg[1 : len(arg)-1]) {
				if r.nameOnly(element, seen) {
					return true
				}
			}
			return false
		}
		if !identifier.MatchString(arg) || seen[arg] {
			return false
		}
		seen[arg] = true
		for _, m := range r.literals.matches(r.build, `\b(?:val|var|def)\s+`+regexp.QuoteMeta(arg)+`\b[^=\n]*=`) {
			if r.nameOnly(r.build[m[1]:expressionEnd(r.build, m[1])], seen) {
				return true
			}
		}
		// A later assignment, p = f.name or p += f.name, gives it a value too.
		for _, m := range r.literals.matches(r.build, `(?:^|[^\w.])`+regexp.QuoteMeta(arg)+`\s*\+?=(?:[^=]|$)`) {
			at := m[0] + strings.IndexByte(r.build[m[0]:m[1]], '=') + 1
			if r.nameOnly(r.build[at:expressionEnd(r.build, at)], seen) {
				return true
			}
		}
		return false
	}
	return true
}

// returnValue starts the value a block-bodied helper returns.
var returnValue = regexp.MustCompile(`\breturn\s+`)

// typedCall opens a call to a bare name with or without type arguments:
// listOf(, listOf<String>(.
var typedCall = regexp.MustCompile(`^([A-Za-z_]\w*)\s*(?:<[\w\s.,<>?*]*>\s*)?\(`)

// codeOnly returns text with the contents of every string literal that
// holds no template blanked, so a project reference in a description or
// log message, "Uses projects.core", is not read as code. A template,
// "${projects.core.path}", is code and stays.
//
// It finds strings with the boundaries stripComments uses. A string that
// does not close is left as code.
func codeOnly(text string) string {
	out := []byte(text)
	blank := func(from, to int) {
		if strings.Contains(text[from:to], "$") {
			return
		}
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], `"""`):
			end := strings.Index(text[i+3:], `"""`)
			if end < 0 {
				return string(out)
			}
			blank(i+3, i+3+end)
			i += 3 + end + 3
		case text[i] == '"' || text[i] == '\'':
			end := i + 1
			for end < len(text) && text[end] != text[i] && text[end] != '\n' {
				if text[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(text) || text[end] != text[i] {
				i++
				continue
			}
			blank(i+1, end)
			i = end + 1
		default:
			i++
		}
	}
	return string(out)
}

// collectionCallSink is a call on a named receiver: dirs.add( or
// kotlin.directories.addAll(.
var collectionCallSink = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\??\.\s*[A-Za-z_]\w*\s*(?:<[\w\s.,<>?*]*>\s*)?\(`)

// boundName returns the name an argument reads through the conversions,
// wrappers and member reads wholeDir looks through: d for d.path, file(d),
// (d) or d.map { it }.
func boundName(arg string) string {
	name := strings.TrimSpace(arg)
	for range 8 {
		name = ungroup(dirConversion.ReplaceAllString(ungroup(name), ""))
		if m := dirWrapper.FindStringSubmatch(name); m != nil {
			name = strings.TrimSpace(m[1])
			continue
		}
		if receiver, ok := memberReceiver(name); ok {
			name = receiver
			continue
		}
		break
	}
	return name
}

// boundWholeDir reports whether an argument is a lambda parameter or loop
// variable that takes a whole module directory, as d does in
// listOf(projectDir).forEach { d -> srcDir(d) } and
// for (d in listOf(projectDir)) srcDir(d).
func (r resolver) boundWholeDir(args []string, at int) bool {
	for _, arg := range args {
		name := boundName(arg)
		if !identifier.MatchString(name) {
			continue
		}
		if receiver, dot := r.lambdaReceiver(name, at); dot >= 0 && r.wholeDir(receiver, 0) {
			return true
		}
		// Any for loop over the name is checked, wherever it is, so a loop
		// the sink sits in is never missed.
		loop := compiled(`\bfor\s*\(\s*(?:va[lr]\s+|def\s+)?` + regexp.QuoteMeta(name) + `\s*(?::[^()]*?)?\s*(?:\bin\b|:)\s*`)
		for _, m := range loop.FindAllStringIndex(r.build, -1) {
			if literalAt(r.literals, m[0]) >= 0 {
				continue
			}
			open := strings.LastIndexByte(r.build[:m[1]], '(')
			end := closerOf(r.build[open+1:])
			if end < 0 {
				return true
			}
			if r.wholeDir(strings.TrimSpace(r.build[m[1]:open+1+end]), 0) {
				return true
			}
		}
	}
	return false
}

// resolver decides whether values in build are placed: see value.
type resolver struct {
	build    string
	vouched  []string
	literals *literalScan
	seen     map[string]bool
	// collections names the aliases of a collection: val alias = dirs
	// shares dirs, so alias's uses are checked as a collection's.
	collections map[string]bool
	// uses finds the whole uses vouched names in the build.
	uses *coverage
}

// receiverBefore returns the expression a call at dot is made on, as
// file("x") before .readText(): names, dots, literals and bracketed groups.
func receiverBefore(build string, dot int, literals *literalScan) string {
	i := dot
	for i > 0 {
		c := build[i-1]
		switch {
		case c == '_' || c == '.' || c == '?' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)):
			i--
		case c == ' ' || c == '\t':
			// file("x") .readText() and a newline before the dot were joined
			// by stripComments; spaces before a dot are part of the chain.
			if j := strings.TrimRight(build[:i], " \t"); len(j) > 0 && j[len(j)-1] == '.' {
				i = len(j)
				continue
			}
			return build[i:dot]
		case c == ')' || c == ']' || c == '}':
			open := openerOf(build[:i-1])
			if open < 0 {
				return build[:dot]
			}
			i = open
		case c == '"' || c == '\'':
			l := literalAt(literals, i-1)
			if l < 0 || literals.spans[l][1] != i {
				return build[:dot]
			}
			i = literals.spans[l][0]
		default:
			return build[i:dot]
		}
	}
	return build[i:dot]
}

// openerOf returns the index of the ( or [ that the bracket ending text
// closes, skipping strings and nested brackets; -1 when there is none.
func openerOf(text string) int {
	depth := 0
	for i := len(text) - 1; i >= 0; i-- {
		switch text[i] {
		case '"', '\'':
			start := strings.LastIndexByte(text[:i], text[i])
			if start < 0 {
				return -1
			}
			i = start
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// value reports whether value, which starts at offset start of the build,
// is built only from string literals, the identifiers resolvedIDs names,
// vouched lookups, names declared from such values and lambda or helper
// parameters bound only to such values.
func (r resolver) value(value string, start int) bool {
	vouched := r.vouched
	start += len(value) - len(strings.TrimLeft(value, " \t\r\n"))
	value = strings.TrimSpace(value)
	if value == "" || names(vouched, value) {
		return true
	}
	// Every edit below keeps offsets, so a name still finds its scope.
	blank := func(text string, from, to int) string {
		return text[:from] + strings.Repeat(" ", to-from) + text[to:]
	}
	// A whole use that vouched names is resolved where it occurs.
	for _, s := range r.usesIn(value, start) {
		value = blank(value, s[0], s[1])
	}
	// A vouched lookup key is resolved with its lookup below, and so are the
	// lambdas chained onto that lookup (.filter { it.isNotBlank() }). A
	// vouched path literal is resolved, and only that literal. Either way the
	// call's other values, srcDirs("data/$v", fixtureHome)'s fixtureHome, are
	// still checked.
	literals := scanLiterals(value)
	for _, l := range literals.spans {
		if !slices.Contains(vouched, value[l[0]:l[1]]) {
			continue
		}
		if !lookupKey(value, l[0], literals) {
			value = blank(value, l[0], l[1])
			literals = scanLiterals(value)
			continue
		}
		opener := enclosingOpener(literals, l[0])
		end := closerOf(value[opener+1:])
		if end < 0 {
			return false
		}
		for at := opener + 1 + end + 1; ; {
			link := chainLink.FindStringIndex(value[at:])
			if link == nil {
				break
			}
			at += link[1]
			if strings.HasPrefix(value[at:], "(") {
				close := closerOf(value[at+1:])
				if close < 0 {
					return false
				}
				at += close + 2
				at += len(value[at:]) - len(strings.TrimLeft(value[at:], " \t"))
			}
			if strings.HasPrefix(value[at:], "{") {
				close := closerOf(value[at+1:])
				if close < 0 {
					return false
				}
				value = blank(value, at, at+close+2)
				at += close + 2
			}
		}
		literals = scanLiterals(value)
	}
	if strings.TrimSpace(value) == "" {
		return true
	}
	// x.apply { } and x.also { } return x; any read inside the lambda is a
	// sink of its own.
	for m := receiverScope.FindStringIndex(value); m != nil; m = receiverScope.FindStringIndex(value) {
		end := closerOf(value[m[1]:])
		if end < 0 {
			return false
		}
		value = blank(value, m[0], m[1]+end+1)
	}
	// ByteArrayInputStream reads memory; the bytes' own reads are sinks.
	for m := inMemory.FindStringIndex(value); m != nil; m = inMemory.FindStringIndex(value) {
		end := closerOf(value[m[1]:])
		if end < 0 {
			return false
		}
		value = blank(value, m[0], m[1]+end)
	}
	// A vouched lookup's key and call are resolved; any other is not.
	for _, m := range lookupCall.FindAllStringIndex(value, -1) {
		if strings.HasPrefix(value[m[0]:m[1]], "by") {
			return false
		}
		key := value[m[1]:]
		if end := closerOf(key); end >= 0 {
			key = key[:end]
		}
		if !slices.Contains(vouched, strings.TrimSpace(key)) {
			return false
		}
		value = blank(value, m[0], m[1]+len(key))
	}
	// A literal is placed text; only its templates, $name and ${expr}, name
	// values.
	bare := []byte(value)
	for _, l := range stringLiteral.FindAllStringIndex(value, -1) {
		keep := make([]bool, l[1]-l[0])
		for _, t := range template.FindAllStringSubmatchIndex(value[l[0]:l[1]], -1) {
			for g := 2; g < len(t); g += 2 {
				for i := t[g]; t[g] >= 0 && i < t[g+1]; i++ {
					keep[i] = true
				}
			}
		}
		for i := l[0]; i < l[1]; i++ {
			if !keep[i-l[0]] {
				bare[i] = ' '
			}
		}
	}
	if r.namedChild(value, start) {
		return false
	}
	text := typeArgumentsIn.ReplaceAllStringFunc(string(bare), func(t string) string { return strings.Repeat(" ", len(t)) })
	for _, t := range sinkToken.FindAllStringIndex(text, -1) {
		name := text[t[0]:t[1]]
		// providers, System and the like qualify a vouched lookup.
		// A built-in name the build binds itself (val path = ...) is that
		// binding, not the built-in; a member (x.path) is the built-in.
		if memberIDs[name] && !member(text, t[0]) && !r.binds(name, start+t[0]) && !namedLabel.MatchString(text[t[1]:]) {
			return false
		}
		if (lookupReceiver[name] || resolvedIDs[name]) && (member(text, t[0]) || !r.binds(name, start+t[0])) {
			continue
		}
		if slices.Contains(vouched, name) {
			continue
		}
		// fileTree(dir: "libs") and listOf(element = "x") name an argument.
		if namedLabel.MatchString(text[t[1]:]) {
			continue
		}
		if t[0] > 0 && unicode.IsDigit(rune(text[t[0]-1])) {
			continue
		}
		// left + right forms a path no literal records: fail closed when a
		// name the build binds, or a member chain on it, is a + operand. A
		// name declared as a collection (listOf(...) + abis) joins lists, and
		// a chain that ends in a lambda (xs + ys.map { }) joins collections.
		if !member(text, t[0]) && joinedOperand(text, t[0], t[1]) && !r.collection(name) {
			return false
		}
		if !r.name(name, start+t[0]) {
			return false
		}
	}
	return true
}

// wholeDir reports whether value is a whole module or root directory:
// directly, or a name any assignment or binding (val d = projectDir,
// d = rootDir, f = projectDir as an argument) gives such a value.
func (r resolver) wholeDir(value string, depth int) bool {
	// projectDir.path, (projectDir) and file(projectDir) name the same
	// directory.
	value = ungroup(dirConversion.ReplaceAllString(ungroup(value), ""))
	if m := dirWrapper.FindStringSubmatch(value); m != nil {
		value = ungroup(m[1])
	}
	if wholeModuleDir.MatchString(value) || wholeDirLiteral.MatchString(value) {
		return true
	}
	if depth > 8 {
		return false
	}
	// listOf(projectDir, "x") and xs + projectDir read each element.
	if m := dirCollection.FindStringIndex(value); m != nil && closerOf(value[m[1]:]) == len(value)-m[1]-1 {
		return r.anyWholeDir(splitArguments(value[m[1]:len(value)-1]), depth)
	}
	// A list, [projectDir, "x"], reads each element too.
	if len(value) > 1 && value[0] == '[' && closerOf(value[1:]) == len(value)-2 {
		return r.anyWholeDir(splitArguments(value[1:len(value)-1]), depth)
	}
	if parts := splitArguments(value, "+"); len(parts) > 1 {
		return r.anyWholeDir(parts, depth)
	}
	// A helper can return its body or pass an argument through, as
	// identity(projectDir) does: either may be the directory.
	if body, args, ok := r.helperResult(value); ok {
		return r.wholeDir(body, depth+1) || r.anyWholeDir(args, depth)
	}
	// listOf(projectDir).map { it } and dirs.toList() can still hold the
	// directory, so a trailing member read, call or lambda keeps whatever
	// its receiver holds.
	if receiver, ok := memberReceiver(value); ok && r.wholeDir(receiver, depth+1) {
		return true
	}
	if !identifier.MatchString(value) {
		return false
	}
	for _, m := range r.literals.matches(r.build, `\b`+regexp.QuoteMeta(value)+`\s*(?::[^=\n]*)?=`) {
		if m[1] < len(r.build) && r.build[m[1]] == '=' {
			continue // d == x compares
		}
		if r.wholeDir(strings.TrimSpace(r.build[m[1]:expressionEnd(r.build, m[1])]), depth+1) {
			return true
		}
	}
	return false
}

// dirConversion is a trailing conversion that keeps the path it is
// applied to: .path, .absolutePath, .toString(), .asFile, .get().
var dirConversion = regexp.MustCompile(`(?:\s*\??\.\s*(?:path|absolutePath|canonicalPath|absoluteFile|canonicalFile|asFile|toString\(\s*\)|toPath\(\s*\)|toFile\(\s*\)|get\(\s*\)|getAsFile\(\s*\)|normalize\(\s*\)))+$`)

// dirWrapper is a one-argument call that names the path it is given:
// file(projectDir), files(d), fileTree(d), File(d), Path.of(d).
var dirWrapper = regexp.MustCompile(`^(?:project\s*\.\s*)?(?:file|files|fileTree|File|Path|Path\s*\.\s*of|Paths\s*\.\s*get|layout\s*\.\s*projectDirectory\s*\.\s*dir)\s*\(([^,()]*)\)$`)

// wholeDirLiteral is a literal that names the module directory itself:
// ".", "./", "$projectDir", "${rootDir}", or a single-quoted '.'
// or './'.
var wholeDirLiteral = regexp.MustCompile(`^(?:"(?:\.?/?|\$\{?(?:projectDir|rootDir|project\.projectDir|rootProject\.projectDir)\}?/?\.?)"|'\.?/?')$`)

// trailingMember is a member named on a receiver, the first group:
// xs.map, d.path.
var trailingMember = regexp.MustCompile(`^(.*\S)\s*\??\.\s*[A-Za-z_]\w*\s*$`)

// memberReceiver returns the receiver of a trailing member read, call or
// lambda: xs for xs.map { it }, xs.map(f), xs.fold(a) { } or xs.first.
func memberReceiver(value string) (string, bool) {
	end := len(strings.TrimSpace(value))
	// Up to two groups, as fold(a) { } has, follow the member's name.
	for range 2 {
		if end == 0 || (value[end-1] != ')' && value[end-1] != '}') {
			break
		}
		open := openerOf(value[:end-1])
		if open < 0 {
			return "", false
		}
		end = len(strings.TrimRight(value[:open], " \t\n"))
	}
	m := trailingMember.FindStringSubmatch(value[:end])
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// anyWholeDir reports whether any of values is a whole module directory.
func (r resolver) anyWholeDir(values []string, depth int) bool {
	return slices.ContainsFunc(values, func(v string) bool { return r.wholeDir(v, depth+1) })
}

// dirCollection opens a collection of paths: listOf(, files(, setOf(,
// with or without type arguments, as listOf<File>( has.
var dirCollection = regexp.MustCompile(`^(?:project\s*\.\s*)?(?:listOf|setOf|arrayOf|mutableListOf|mutableSetOf|arrayListOf|files|layout\s*\.\s*files)\s*(?:<[^()]*>\s*)?\(`)

// javaFileAPI is a Java call that resolves a relative path against the
// JVM's working directory instead of the module directory.
var javaFileAPI = regexp.MustCompile(`^(?:java\s*\.\s*(?:io|nio\s*\.\s*file|util\s*\.\s*(?:zip|jar))\s*\.\s*)?(?:File|FileInputStream|FileReader|RandomAccessFile|ZipFile|JarFile|Path|Paths\s*\.\s*get|Path\s*\.\s*of)$`)

// leadingTemplate is a string that starts with a template, "$p/x" or
// "${p}/x": the name or the expression is its first group or its second.
var leadingTemplate = regexp.MustCompile(`^"\$(?:([A-Za-z_]\w*)|\{([^{}"]*)\})`)

// memberRead is a property read or a no-argument call on a receiver, the
// first group: p.toString(), p.path.
var memberRead = regexp.MustCompile(`^(.*\S)\s*\??\.\s*[A-Za-z_]\w*\s*(?:\(\s*\))?$`)

// settingsBinding declares a name with an initial value in a settings
// file: val f =, var f: File =, def f =.
var settingsBinding = regexp.MustCompile(`\b(?:val|var|def)\s+([A-Za-z_]\w*)\s*(?::[^=\n]*)?=`)

// savedSettingsChain refuses a settings path that a saved name holds and a
// later member call changes (f.resolveSibling("x"), f.parentFile, f / "x"),
// since the read it makes is neither recorded nor refused at its call
// (GMS-V0-004).
// helperParams names the parameters of a helper's parameter list:
// f: File and val g: File = x name f and g.
func helperParams(list string) []string {
	var params []string
	for _, param := range splitArguments(list) {
		p := strings.TrimSpace(strings.SplitN(strings.SplitN(param, "=", 2)[0], ":", 2)[0])
		p = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(p, "val "), "var "))
		if fields := strings.Fields(p); len(fields) > 1 {
			p = fields[len(fields)-1] // a typed File f
		}
		if identifier.MatchString(p) {
			params = append(params, p)
		}
	}
	return params
}

// helperParamsAround names the parameter of a helper the build declares
// that a call passes the path at to, directly or through a conversion:
// relocate(base) and relocate(file("fixtures")) pass it to p in
// fun relocate(p: File) = p.resolve("../other"). A path another call
// derives first, File(base, name), is not the path at.
func helperParamsAround(build string, at int, literals *literalScan) []boundPath {
	token := ""
	if j := literalAt(literals, at); j >= 0 && literals.spans[j][0] == at {
		token = build[literals.spans[j][0]:literals.spans[j][1]]
	} else if m := leadingName.FindString(build[at:]); m != "" {
		token = m
	}
	if token == "" {
		return nil
	}
	var bounds []boundPath
	for opener := enclosingOpener(literals, at); opener >= 0 && build[opener] == '('; opener = enclosingOpener(literals, opener) {
		end := closerOf(build[opener+1:])
		if end < 0 {
			return bounds
		}
		m := trailingName.FindStringSubmatch(nameTail(build[:opener]))
		if m == nil {
			return bounds
		}
		// file(base) still holds base: look at the call around it.
		if dirWrapper.MatchString(strings.TrimSpace(m[0]) + build[opener:opener+2+end]) {
			continue
		}
		position, named := -1, ""
		for i, arg := range splitArguments(build[opener+1 : opener+1+end]) {
			if n := namedArgument.FindStringSubmatchIndex(arg); n != nil && boundName(arg[n[1]-1:]) == token {
				named = arg[n[2]:n[3]]
				break
			}
			if boundName(arg) == token {
				position = i
				break
			}
		}
		if position < 0 && named == "" {
			return bounds
		}
		for _, h := range literals.settingsHelpers() {
			if build[h[2]:h[3]] != m[1] || h[4]-1 == opener {
				continue
			}
			// The body is the { } block or the expression after =; one
			// this reader cannot bound is the rest of the build.
			body := [2]int{h[5], len(build)}
			if ret := helperReturn.FindStringSubmatchIndex(build[h[5]+1:]); ret != nil {
				open := h[5] + 1 + ret[2]
				if build[open] == '{' {
					if end := closerOf(build[open+1:]); end >= 0 {
						body = [2]int{open + 1, open + 1 + end}
					}
				} else {
					body = [2]int{open + 1, expressionEnd(build, open+1)}
				}
			}
			params := helperParams(build[h[4]:h[5]])
			for i, param := range params {
				if param == named || named == "" && i == position {
					bounds = append(bounds, boundPath{name: param, body: body, parameter: true})
				}
			}
		}
		return bounds
	}
	return bounds
}

// leadingName is the name a use starts with.
var leadingName = regexp.MustCompile(`^[A-Za-z_]\w*`)

// settingsHelper declares a settings helper and its parameters: fun f(a: File) or def f(a).
var settingsHelper = regexp.MustCompile(`\b(?:fun|def)\s+(?:<[^>]*>\s*)?([A-Za-z_]\w*)\s*\(([^()]*)\)`)

func savedSettingsChain(text string) error {
	literals := scanLiterals(text)
	inLiteral := func(at int) bool {
		return literalAt(literals, at) >= 0
	}
	saved := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, m := range settingsBinding.FindAllStringSubmatchIndex(text, -1) {
			name := text[m[2]:m[3]]
			if saved[name] || inLiteral(m[0]) || (m[1] < len(text) && text[m[1]] == '=') {
				continue
			}
			value := text[m[1]:expressionEnd(text, m[1])]
			holds := settingsCall.MatchString(value) || settingsJavaRead.MatchString(value)
			for other := range saved {
				holds = holds || compiled(`\b`+regexp.QuoteMeta(other)+`\b`).MatchString(value)
			}
			if holds {
				saved[name] = true
				changed = true
			}
		}
		// A helper given a settings path holds it in its parameters:
		// readVersion(file("x")) passes x to f in
		// fun readVersion(f: File) = f.parentFile.resolve("y").readText().
		for _, h := range settingsHelper.FindAllStringSubmatchIndex(text, -1) {
			if inLiteral(h[0]) {
				continue
			}
			helper := text[h[2]:h[3]]
			params := helperParams(text[h[4]:h[5]])
			if !slices.ContainsFunc(params, func(p string) bool { return !saved[p] }) {
				continue
			}
			for _, call := range compiled(`\b`+regexp.QuoteMeta(helper)+`\s*\(`).FindAllStringIndex(text, -1) {
				if call[0] == h[2] || inLiteral(call[0]) {
					continue
				}
				end := closerOf(text[call[1]:])
				if end < 0 {
					end = len(text) - call[1]
				}
				arguments := text[call[1] : call[1]+end]
				holds := settingsCall.MatchString(arguments) || settingsJavaRead.MatchString(arguments)
				for other := range saved {
					holds = holds || compiled(`\b`+regexp.QuoteMeta(other)+`\b`).MatchString(arguments)
				}
				if holds {
					for _, p := range params {
						if !saved[p] {
							saved[p] = true
							changed = true
						}
					}
				}
			}
		}
	}
	// In name order, so equal checkouts report one reason.
	for _, name := range slices.Sorted(maps.Keys(saved)) {
		for _, use := range compiled(`\b`+regexp.QuoteMeta(name)+`\b`).FindAllStringIndex(text, -1) {
			if inLiteral(use[0]) || (use[0] > 0 && text[use[0]-1] == '.') {
				continue
			}
			if chainedPath.MatchString(text[use[1]:]) {
				return fmt.Errorf("settings changes the path %s holds with a later call, which is not modelled", name)
			}
		}
	}
	// A path reaches other names in ways the loop above does not follow
	// (g = f, f.let { g -> }, f.run { }), so a move out of the path a read
	// records is refused whatever it is applied to.
	for _, move := range settingsMove.FindAllStringIndex(text, -1) {
		if !inLiteral(move[0]) {
			return fmt.Errorf("settings changes a path with a later call (%s), which is not modelled", strings.TrimSpace(text[move[0]:move[1]]))
		}
	}
	for _, climb := range settingsClimb.FindAllStringSubmatchIndex(text, -1) {
		if climb[2] < 0 && !inLiteral(climb[0]) {
			return fmt.Errorf("settings changes a path with a later call (%s), which is not modelled", strings.TrimSpace(text[climb[0]:climb[1]]))
		}
	}
	return nil
}

// settingsReceiver ends in a receiver whose relative paths start at the root
// directory: file("x") on settings or the root project, and resolve, file or
// dir on the root directory itself.
var settingsReceiver = regexp.MustCompile(`(?:^|[^\w.\s]|[^.\s]\s+|\n\s*)(?:settings|(?:settings\s*\.\s*)?(?:rootProject|(?:rootDir|settingsDir|rootProject\s*\.\s*(?:projectDir|rootDir)|(?:rootProject\s*\.\s*)?layout\s*\.\s*(?:settingsDirectory|rootDirectory|projectDirectory))(?:\s*\.\s*asFile)?(?:\s*\.\s*toPath\s*\(\s*\))?))\s*\.\s*$`)

// scopedReceiver opens a block whose bare calls run on another receiver:
// d.run {, d.apply {, with(d) {.
var scopedReceiver = regexp.MustCompile(`(?:\.\s*(?:run|apply)|\bwith\s*\([^\n]*\))\s*$`)

// settingsRooted reports whether the settings path call at offset at resolves a
// relative path against the root directory. dir("core").file("x"),
// d.let { it.file("x") } and with(d) { file("x") } read under another
// directory, which the literal alone does not place (GMS-V0-004).
func settingsRooted(text string, at int, literals *literalScan) bool {
	before := text[:at]
	if strings.HasSuffix(strings.TrimSpace(before), ".") {
		// The longest modelled receiver is far shorter than this.
		return settingsReceiver.MatchString(before[max(0, len(before)-256):])
	}
	// resolve is a member of a directory, so a bare one has a receiver
	// the text does not name.
	if strings.HasPrefix(text[at:], "resolve") {
		return false
	}
	for opener := enclosingOpener(literals, at); opener >= 0; opener = enclosingOpener(literals, opener) {
		if text[opener] == '{' && scopedReceiver.MatchString(text[max(0, opener-256):opener]) {
			return false
		}
	}
	return true
}

// vouchedAt reports whether offset at of text lies in an occurrence of an
// argument gradle.computedSettings vouches for as a whole. An occurrence does
// not start inside a longer name.
func vouchedAt(text string, at int, vouched []string) bool {
	for _, argument := range vouched {
		if argument == "" {
			continue
		}
		for from := max(0, at-len(argument)); from <= at; {
			i := strings.Index(text[from:], argument)
			if i < 0 || from+i > at {
				break
			}
			if at < from+i+len(argument) && !(from+i > 0 && wordByte(argument[0]) && wordByte(text[from+i-1])) {
				return true
			}
			from += i + 1
		}
	}
	return false
}

// settingsMove names a parent or sibling of the path it is applied to, or
// joins a path with the / operator, which no settings read records.
var settingsMove = regexp.MustCompile(`\b(?:parentFile|getParent\w*|resolveSibling)\b|\.\s*parent\b|/\s*["']`)

// settingsClimb is a resolve whose literal has a .. segment; the first
// group is the root directory, which places it.
var settingsClimb = regexp.MustCompile(`(\b(?:rootDir|settingsDir|rootProject\s*\.\s*projectDir)\s*\.\s*)?\bresolve\b\s*\(?\s*["'](?:[^"'\n]*/)?\.\.(?:/[^"'\n]*)?["']`)

// relativeBase reports whether value, at offset at of the build, may be a
// relative path string: a literal that does not start from a directory
// template ("$projectDir/x"), a template that starts from such a value, a
// conversion (.toString()) of one, a name some assignment gives such a value, a
// helper parameter some call passes such a value, or a name with no
// assignment that a lambda or for loop binds, which can take one. A module directory
// name (projectDir) is not relative.
func (r resolver) relativeBase(value string, at, depth int) bool {
	value = ungroup(value)
	if l := stringLiteral.FindStringIndex(value); l != nil && l[0] == 0 && l[1] == len(value) && !strings.HasPrefix(value[1:], "$") {
		return true
	}
	// "$p" and "${p}/x" start from whatever p holds.
	if t := leadingTemplate.FindStringSubmatch(value); t != nil {
		return r.relativeBase(t[1]+t[2], at, depth+1)
	}
	if depth > 8 {
		return false
	}
	// p.toString(), p.trim() and p.path keep a relative p relative.
	if m := memberRead.FindStringSubmatch(value); m != nil && r.relativeBase(strings.TrimSpace(m[1]), at, depth+1) {
		return true
	}
	if body, args, ok := r.helperResult(value); ok {
		return r.relativeBase(body, at, depth+1) || slices.ContainsFunc(args, func(a string) bool { return r.relativeBase(a, at, depth+1) })
	}
	if !identifier.MatchString(value) || wholeModuleDir.MatchString(value) {
		return false
	}
	if args, bound := r.parameterArguments(value, at); bound {
		return args == nil || slices.ContainsFunc(args, func(a []int) bool {
			return r.relativeBase(strings.TrimSpace(r.build[a[0]:a[1]]), a[0], depth+1)
		})
	}
	assigned := false
	for _, m := range r.literals.matches(r.build, `\b`+regexp.QuoteMeta(value)+`\s*(?::[^=\n]*)?=`) {
		if m[1] < len(r.build) && r.build[m[1]] == '=' {
			continue
		}
		assigned = true
		if r.relativeBase(strings.TrimSpace(r.build[m[1]:expressionEnd(r.build, m[1])]), m[1], depth+1) {
			return true
		}
	}
	return !assigned && r.loopBound(value)
}

// loopBound reports whether name is a lambda's implicit it, a lambda's
// explicit parameter ({ p -> ) or a for loop's variable, which take the
// values the loop iterates.
func (r resolver) loopBound(name string) bool {
	if name == "it" {
		return true
	}
	q := regexp.QuoteMeta(name)
	return compiled(`\{\s*(?:[A-Za-z_]\w*\s*(?::[^,{}>]*)?,\s*)*` + q + `\s*(?::[^,{}>]*)?(?:,|->)|\bfor\s*\(\s*(?:va[lr]\s+|def\s+)?` + q + `\b`).MatchString(r.build)
}

// parameterArguments returns, when name is a parameter of the helper whose
// body holds at, the argument each call passes it, or its default; nil
// with bound true when some use of the helper cannot be read as a call.
func (r resolver) parameterArguments(name string, at int) (args [][]int, bound bool) {
	build := r.build
	var inner *helper
	index := -1
	for _, h := range r.helpers() {
		if at < h.body[0] || at >= h.body[1] || (inner != nil && h.body[0] < inner.body[0]) {
			continue
		}
		i := slices.IndexFunc(h.params, func(p []int) bool {
			return strings.TrimSpace(strings.SplitN(build[p[0]:p[1]], ":", 2)[0]) == name
		})
		if i >= 0 {
			inner, index = &h, i
		}
	}
	if inner == nil {
		return nil, false
	}
	param := build[inner.params[index][0]:inner.params[index][1]]
	var fallback []int
	if eq := strings.IndexByte(param, '='); eq >= 0 {
		fallback = []int{inner.params[index][0] + eq + 1, inner.params[index][1]}
	}
	for _, use := range r.literals.matches(build, `\b`+regexp.QuoteMeta(inner.name)+`\b`) {
		if use[0] == inner.at || literalAt(r.literals, use[0]) >= 0 {
			continue
		}
		open := use[1] + len(build[use[1]:]) - len(strings.TrimLeft(build[use[1]:], " \t"))
		if open >= len(build) || build[open] != '(' || (use[0] > 0 && build[use[0]-1] == '.') {
			return nil, true
		}
		end := closerOf(build[open+1:])
		if end < 0 {
			return nil, true
		}
		argument := r.argument(topLevel(build, open+1, open+1+end), param, index)
		if argument == nil {
			argument = fallback
		}
		if argument == nil {
			return nil, true
		}
		args = append(args, argument)
	}
	if len(args) == 0 {
		return nil, true
	}
	return args, true
}

// helperResult returns the body of a helper with an expression body that
// value calls, as projectDir for fixtures() and fun fixtures() = projectDir,
// and the arguments the call passes it.
func (r resolver) helperResult(value string) (body string, args []string, ok bool) {
	m := helperCall.FindStringSubmatchIndex(value)
	if m == nil || closerOf(value[m[1]:]) != len(value)-m[1]-1 {
		return "", nil, false
	}
	name := value[m[2]:m[3]]
	for _, h := range r.helpers() {
		if h.name == name && h.expression {
			return strings.TrimSpace(r.build[h.body[0]:h.body[1]]), splitArguments(value[m[1] : len(value)-1]), true
		}
	}
	return "", nil, false
}

// helperCall opens a call to a bare name: fixtures(.
var helperCall = regexp.MustCompile(`^([A-Za-z_]\w*)\s*\(`)

// ungroup trims value and drops parentheses that enclose all of it:
// ((projectDir)) is projectDir.
func ungroup(value string) string {
	value = strings.TrimSpace(value)
	for len(value) > 1 && value[0] == '(' && closerOf(value[1:]) == len(value)-2 {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}
	return value
}

// identifier is one bare name.
var identifier = regexp.MustCompile(`^[A-Za-z_]\w*$`)

// childConstructor opens the argument list of a File, Paths.get, Path.of or
// Path call that builds a path from more than one part.
var childConstructor = regexp.MustCompile(`\b(?:File|Paths\s*\.\s*get|Path\s*\.\s*of|Path)\s*\(`)

// namedChild reports whether a constructor in value takes a later
// argument that is not a literal, as File(base, child): the child names a
// path under base that no literal records (a literal child is checked
// where it stands). A file's own name, src.name, stays under base, so it is
// placed when base's own read covers it: not when base is a whole module
// directory, whose nested modules no read records.
func (r resolver) namedChild(value string, at int) bool {
	for _, m := range childConstructor.FindAllStringIndex(value, -1) {
		end := closerOf(value[m[1]:])
		if end < 0 {
			return true
		}
		args := splitArguments(value[m[1] : m[1]+end])
		for _, a := range args[min(1, len(args)):] {
			if a = strings.TrimSpace(a); a == "" {
				continue
			}
			if ownName.MatchString(a) && len(args) == 2 && !r.wholeDir(args[0], 0) && !r.boundWholeDir(args[:1], at) {
				continue
			}
			if l := stringLiteral.FindStringIndex(a); l == nil || l[0] != 0 || l[1] != len(a) {
				return true
			}
		}
	}
	return false
}

// ownName is a file's own name, which holds no separator: src.name.
var ownName = regexp.MustCompile(`^[A-Za-z_]\w*(?:\s*\??\.\s*[A-Za-z_]\w*)*\s*\??\.\s*(?:name|nameWithoutExtension)$`)

// splitArguments splits an argument list at its top-level separators,
// commas unless seps names others.
func splitArguments(list string, seps ...string) []string {
	sep := ","
	if len(seps) > 0 {
		sep = seps[0]
	}
	var args []string
	depth, from, quote := 0, 0, byte(0)
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case depth == 0 && strings.IndexByte(sep, c) >= 0:
			args = append(args, list[from:i])
			from = i + 1
		}
	}
	return append(args, list[from:])
}

// collection reports whether the build declares name only as a
// collection: val abis = listOf("arm64").
func (r resolver) collection(name string) bool {
	q := regexp.QuoteMeta(name)
	all := r.literals.matches(r.build, `\b(?:val|var|def)\s+`+q+`\b[^=\n]*=`)
	lists := r.literals.matches(r.build, `\b(?:val|var|def)\s+`+q+`\b[^=\n]*=\s*(?:listOf|setOf|arrayOf|mutableListOf|mutableSetOf|arrayListOf|emptyList|\[)`)
	return len(all) > 0 && len(all) == len(lists)
}

// joinedOperand reports whether the name at text[from:to], with any member
// chain after it, is an operand of a binary + (not ++ or +=).
func joinedOperand(text string, from, to int) bool {
	// Parentheses group an operand without changing it: (left) + right.
	before := strings.TrimRight(text[:from], " \t\r\n(")
	if strings.HasSuffix(before, "+") && !strings.HasSuffix(before, "++") {
		return true
	}
	after := strings.TrimLeft(text[to:][len(memberChain.FindString(text[to:])):], " \t\r\n)")
	return strings.HasPrefix(after, "+") && !strings.HasPrefix(after, "++") && !strings.HasPrefix(after, "+=")
}

// wholeModuleDir is a module or root directory with nothing below it:
// projectDir, layout.projectDirectory.asFile, rootProject.rootDir.
var wholeModuleDir = regexp.MustCompile(`^(?:(?:project|rootProject|layout)\s*\??\.\s*)?(?:projectDir|projectDirectory|rootDir|rootDirectory)(?:\s*\??\.\s*(?:asFile|getAsFile\(\s*\)|get\(\s*\)))*$`)

// memberChain is the members and argument-less calls after a name:
// .path, ?.toString(), .trim().
var memberChain = regexp.MustCompile(`^(?:\s*\??\.\s*[A-Za-z_]\w*(?:\s*\(\s*\))?)*`)

// member reports whether the name at offset at in text follows a dot, as
// path in x.path or x?.path.
func member(text string, at int) bool {
	before := strings.TrimRight(text[:at], " \t\r\n")
	return strings.HasSuffix(before, ".")
}

// binds reports whether the build binds name where at is: an enclosing
// lambda's or helper's parameter, a for loop's variable, or a value or
// function it declares.
func (r resolver) binds(name string, at int) bool {
	build := r.build
	for opener := enclosingOpener(r.literals, at); opener >= 0; opener = enclosingOpener(r.literals, opener) {
		if build[opener] != '{' {
			continue
		}
		if p := lambdaParams.FindStringSubmatch(build[opener+1:]); p != nil {
			for _, param := range strings.Split(p[1], ",") {
				if strings.TrimSpace(strings.SplitN(param, ":", 2)[0]) == name {
					return true
				}
			}
		}
	}
	if r.literals.boundAnywhere(name) {
		return true
	}
	for _, h := range r.helpers() {
		if at < h.body[0] || at >= h.body[1] {
			continue
		}
		for _, p := range h.params {
			if strings.TrimSpace(strings.SplitN(build[p[0]:p[1]], ":", 2)[0]) == name {
				return true
			}
		}
	}
	return false
}

// boundAnywhere reports whether the script loops over name, or declares it
// as a value or function, wherever that is.
func (s *literalScan) boundAnywhere(name string) bool {
	found, ok := s.bound[name]
	if !ok {
		found = s.findBound(name)
		s.bound[name] = found
	}
	return found
}

func (s *literalScan) findBound(name string) bool {
	quoted := regexp.QuoteMeta(name)
	if compiled(`\bfor\s*\(\s*(?:\w+\s*,\s*)?\(?\s*`+quoted+`\b`).MatchString(s.text) ||
		compiled(`\bfun\s+(?:<[^>]*>\s*)?(?:[\w.]+\.)?`+quoted+`\s*\(`).MatchString(s.text) {
		return true
	}
	for _, use := range compiled(`\b`+quoted+`\b`).FindAllStringIndex(s.text, -1) {
		if literalAt(s, use[0]) >= 0 {
			continue
		}
		if m := declaredValue.FindStringSubmatchIndex(s.text[use[1]:]); m != nil && declared(s.text, use[1]+m[2]+1) == name {
			return true
		}
	}
	return false
}

// inMemory opens a stream over bytes already in memory.
var inMemory = regexp.MustCompile(`\bByteArrayInputStream\s*\(`)

// template is a $name or ${expr} inside a string literal.
var template = regexp.MustCompile(`\$\{([^{}"]*)\}|\$([A-Za-z_]\w*)`)

// typeArgumentsIn is a call's or type's <String> or <List<File>>.
var typeArgumentsIn = regexp.MustCompile(`\b<[\w\s.,?*]*(?:<[\w\s.,?*]*>[\w\s.,?*]*)*>`)

// declaredValue is the = and value after a declared name, as in p = "x"
// or p: File = file("x").
// assignmentTarget reports whether the name at offset at can be assigned
// to: not a named argument (f(p = x), f(a, p = x)) or a member (q.p = x).
// Any other place counts, an unbraced if (x) p += y included.
func assignmentTarget(build string, at int) bool {
	before := strings.TrimRight(build[:at], " \t\r\n")
	return !strings.HasSuffix(before, "(") && !strings.HasSuffix(before, ",") && !member(build, at)
}

// mutators name the calls that put values in a collection, a
// ConfigurableFileCollection's from and setFrom among them.
const mutators = `add|addAll|addFirst|addLast|set|put|putAll|plusAssign|push|offer|offerFirst|offerLast|setAll|from|setFrom`

// mutatorCall is a call that puts values in a collection: dirs.add(.
var mutatorCall = regexp.MustCompile(`^\s*\??\.\s*(?:` + mutators + `)\s*\(`)

// scopedMutation is a scope function whose block can change its receiver
// unseen: dirs.apply { add(x) }.
var scopedMutation = regexp.MustCompile(`^\s*\??\.\s*(?:apply|also|run)\s*\{`)

// declaredFunction names a function or method the build declares:
// fun addDirs(, fun MutableList<String>.addDir(, def addDirs(, void addDirs(.
var declaredFunction = regexp.MustCompile(`\b(?:fun\s+(?:<[^>]*>\s*)?(?:[\w.<>?*, ]+\.)?|def\s+|void\s+)([A-Za-z_]\w*)\s*\(`)

// passedToHelper reports whether name, declared as a collection that can
// change, is handed at use to a function the build declares, which can
// change it unseen: addDirs(dirs) and dirs.addDir() both do.
// A string or file passed to a helper cannot change.
func (r resolver) passedToHelper(name string, use []int) bool {
	build := r.build
	if !r.isMutable(name) {
		return false
	}
	declaredNames := map[string]bool{}
	for _, m := range declaredFunction.FindAllStringSubmatchIndex(build, -1) {
		if literalAt(r.literals, m[0]) < 0 {
			declaredNames[build[m[2]:m[3]]] = true
		}
	}
	if len(declaredNames) == 0 {
		return false
	}
	// dirs.addDir() calls a declared extension on the collection.
	if c := collectionMethod.FindStringSubmatch(build[use[1]:]); c != nil && declaredNames[c[1]] {
		return true
	}
	// addDirs(x, dirs) passes it inside an argument list.
	for opener := enclosingOpener(r.literals, use[0]); opener >= 0; opener = enclosingOpener(r.literals, opener) {
		if build[opener] != '(' {
			continue
		}
		if c := calleeBefore.FindStringSubmatch(build[:opener]); c != nil && declaredNames[c[1]] {
			return true
		}
	}
	return false
}

// followedUse reports whether a use of a collection is one the reader
// follows without losing what goes in it: a read-only member (dirs.size,
// dirs.forEach { }), a for loop over it, or an argument or assigned value
// of a path call (srcDirs(dirs), srcDirs = dirs).
// Anything else, a cast, a scope function or an unknown call, may share
// the collection with code that changes it.
func (r resolver) followedUse(use []int) bool {
	build := r.build
	if readMember.MatchString(build[use[1]:]) {
		return true
	}
	before := strings.TrimRight(build[:use[0]], " \t\r\n")
	if loopIn.MatchString(before) {
		return true
	}
	if m := assignedPathCall.FindStringSubmatch(before); m != nil {
		if isPathCall(m[1]) {
			return true
		}
		// x += dirs only reads dirs, but its paths go on in x: follow it when x
		// is a collection the reader checks itself, whose += resolves dirs's
		// elements, or a property that never feeds a path.
		if strings.HasSuffix(before, "+=") && (nonPathProperties[m[1]] || r.isCollection(m[1])) {
			return true
		}
	}
	if opener := enclosingOpener(r.literals, use[0]); opener >= 0 && build[opener] == '(' {
		if m := trailingName.FindStringSubmatch(nameTail(build[:opener])); m != nil && isPathCall(m[1]) {
			return true
		}
	}
	return false
}

// isCollection reports whether name is a collection a later write can
// change: one a collection call declares, or an alias of one.
func (r resolver) isCollection(name string) bool {
	return r.collections[name] || r.isMutable(name)
}

// isMutable reports whether a collection call that can change declares name.
func (r resolver) isMutable(name string) bool {
	return len(r.literals.matches(r.build, `\b(?:val|var|def)\s+`+regexp.QuoteMeta(name)+`\b[^=\n]*=\s*(?:`+mutableCollection+`)`)) > 0
}

// nonPathProperties are Android DSL properties that hold names, never
// paths, so x += dirs into one cannot take a path anywhere.
var nonPathProperties = map[string]bool{"abiFilters": true, "resourceConfigurations": true}

var (
	// readMember reads a collection without sharing it: dirs.size,
	// dirs.forEach { }, dirs.toList().
	readMember = regexp.MustCompile(`^\s*\??\.\s*(?:size|isEmpty|isNotEmpty|forEach|forEachIndexed|each|eachWithIndex|map|mapNotNull|flatMap|filter|filterNot|collect|find|findAll|any|all|none|contains|containsAll|first|last|firstOrNull|lastOrNull|single|joinToString|join|toList|toSet|toTypedArray|toMutableList|toMutableSet|sorted|sortedBy|count|getAt|getFiles|files|asPath|asFileTree|indices|iterator|withIndex|elementAt|indexOf|length|toByteArray|toString|hashCode|equals)\b`)
	// loopIn ends a for loop header before its collection: for (p in.
	loopIn = regexp.MustCompile(`\bin$`)
	// assignedPathCall ends srcDirs = or srcDirs += before a value.
	assignedPathCall = regexp.MustCompile(`([A-Za-z_]\w*)\s*\+?=$`)
)

// mutableCollection opens a collection a helper can change: a list,
// mutableListOf(, ArrayList(, files(; listOf( too, which a cast makes mutable.
const mutableCollection = `\[|(?:project\s*\.\s*|layout\s*\.\s*|objects\s*\.\s*)?(?:mutableListOf|mutableSetOf|mutableMapOf|arrayListOf|arrayOf|hashSetOf|linkedSetOf|hashMapOf|listOf|setOf|mapOf|files|fileCollection|ArrayList|HashSet|LinkedHashSet|LinkedList|HashMap|LinkedHashMap|TreeSet)\b`

// collectionMethod is a method called on a name: .addDir( or ?.addDir(.
var collectionMethod = regexp.MustCompile(`^\s*\??\.\s*([A-Za-z_]\w*)\s*[({]`)

// calleeBefore is the name a call's ( follows.
var calleeBefore = regexp.MustCompile(`([A-Za-z_]\w*)\s*(?:<[^()]*>\s*)?$`)

// added reports whether a value put in a collection, assigned again or
// passed to a helper, as projectDir in dirs.add(projectDir), resolves and names no whole module
// directory: a value assigned when declared is checked by wholeDir itself.
func (r resolver) added(value string, at int) bool {
	return r.value(value, at) && !r.anyWholeDir(splitArguments(value), 0)
}

// aliasOf names the variable that use is the whole value of, as alias for
// dirs in val alias = dirs or a later alias = dirs.
func (r resolver) aliasOf(use []int) (string, bool) {
	// val alias = (dirs) and val alias = dirs as MutableList<String> are the
	// same alias: unwrap casts and grouping parentheses, not a call's
	// (f(dirs)).
	use = []int{use[0], use[1]}
	for {
		before := strings.TrimRight(r.build[:use[0]], " \t\r\n")
		after := strings.TrimLeft(r.build[use[1]:], " \t\r\n")
		if c := castSuffix.FindStringIndex(after); c != nil {
			use = []int{use[0], len(r.build) - len(after) + c[1]}
			continue
		}
		if !strings.HasSuffix(before, "(") || !strings.HasPrefix(after, ")") {
			break
		}
		if p := strings.TrimRight(before[:len(before)-1], " \t"); p != "" && (isNameByte(p[len(p)-1]) || strings.ContainsRune(")]}>?", rune(p[len(p)-1]))) {
			break
		}
		use = []int{len(before) - 1, len(r.build) - len(after) + 1}
	}
	rest, after, _ := strings.Cut(r.build[use[1]:], "\n")
	if rest = strings.TrimSpace(rest); rest != "" && rest[0] != ';' && rest[0] != '}' {
		return "", false
	}
	if rest == "" && continuedAfter.MatchString(strings.TrimLeft(after, " \t\r\n")) {
		return "", false
	}
	m := aliasTarget.FindStringSubmatch(r.build[:use[0]])
	if m == nil {
		return "", false
	}
	if m[1] == "" && !compiled(`\b(?:var|def)\s+`+regexp.QuoteMeta(m[2])+`\b`).MatchString(r.build) {
		return "", false
	}
	return m[2], true
}

// isNameByte reports whether c can end a name: a letter, digit or _.
func isNameByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// castSuffix is a cast after a value: as MutableList<String>, as? List.
var castSuffix = regexp.MustCompile(`^as\??[ \t]+[A-Za-z_][\w.]*(?:<[^()\n=;]*>)?\??`)

// chainLink is one call chained onto a value: .map, ?.let.
var chainLink = regexp.MustCompile(`^\s*\??\.\s*[A-Za-z_]\w*[ \t]*`)

// aliasTarget ends a declaration or assignment of a bare name that opens a
// statement, after a line break, { , ; or ->: val alias =.
var aliasTarget = regexp.MustCompile(`(?:^|[\n{;]|->)[ \t]*((?:val|var|def)\s+)?([A-Za-z_]\w*)\s*(?::[^=\n]*)?=[ \t]*$`)

// indexAssign is an element assignment: dirs[0] = x.
var indexAssign = regexp.MustCompile(`^\s*\[[^\]\n]*\]\s*=(?:[^=]|$)`)

// withReceiver reports whether the name at at is the receiver of with(.
func withReceiver(build string, at int) bool {
	const space = " \t\n\f\r"
	before, ok := strings.CutSuffix(strings.TrimRight(build[:at], space), "(")
	if !ok {
		return false
	}
	before, ok = strings.CutSuffix(strings.TrimRight(before, space), "with")
	return ok && (before == "" || !isNameByte(before[len(before)-1]))
}

// reassigned is a later assignment to a declared name: p = x, p += x.
var reassigned = regexp.MustCompile(`^[ \t]*[+\-*/%]?=(?:[^=]|$)`)

var declaredValue = regexp.MustCompile(`^\s*(?::\s*[\w.<>?,* ]+?\s*)?(=[^=\n]*)`)

// receiverScope opens a scope function that returns its receiver.
var receiverScope = regexp.MustCompile(`\??\.\s*(?:apply|also)\s*\{`)

// lookupReceiver qualifies a lookup call or reads its value.
var lookupReceiver = map[string]bool{
	"providers": true, "System": true, "orNull": true, "getOrElse": true, "orElse": true,
	"getOrNull": true, "isPresent": true,
}

// name reports whether the name used at offset at is resolved: a lambda
// parameter by the values its call iterates, a helper function's parameter
// by every argument the build passes it, and any other name by every
// declaration of it. A name with no declaration is not resolved.
func (r resolver) name(name string, at int) bool {
	build, literals := r.build, r.literals
	// srcDir(it) inside xs.map { ... } takes each value of xs.
	if receiver, dot := r.lambdaReceiver(name, at); dot >= 0 {
		key := fmt.Sprintf("%s@%d", name, dot)
		if r.seen[key] {
			return true
		}
		r.seen[key] = true
		return r.value(receiver, dot-len(receiver))
	}
	if ok, bound := r.parameter(name, at); bound {
		return ok
	}
	if ok, bound := r.result(name, at); bound {
		return ok
	}
	if r.seen[name] {
		return true
	}
	r.seen[name] = true
	found := false
	collection := r.isCollection(name)
	uses := `\b` + regexp.QuoteMeta(name) + `\b`
	for _, use := range literals.matches(build, uses) {
		if literalAt(literals, use[0]) >= 0 {
			continue
		}
		rest := build[use[1]:]
		m := declaredValue.FindStringSubmatchIndex(rest)
		if m == nil || declared(build, use[1]+m[2]+1) != name {
			// p = x or p += x after the declaration changes the value: each
			// assigned value must resolve too.
			handled := false
			if a := reassigned.FindStringIndex(rest); a != nil && assignmentTarget(build, use[0]) {
				handled = true
				// p += "tures/data" joins onto a value the reader checks apart
				// from it, so it never sees the joined path: only a collection,
				// whose += adds whole elements, is followed.
				if !collection && strings.TrimLeft(rest[a[0]:a[1]], " \t")[0] != '=' {
					return false
				}
				from := use[1] + a[0] + strings.IndexByte(rest[a[0]:], '=') + 1
				if !r.added(build[from:expressionEnd(build, from)], from) {
					return false
				}
			}
			// val alias = dirs shares the collection: what alias.add(x) puts in
			// it must resolve too.
			if alias, ok := r.aliasOf(use); ok {
				if collection {
					r.collections[alias] = true
				}
				if !r.name(alias, use[0]) {
					return false
				}
				handled = true
			}
			// dirs.add(x) and dirs[0] = x put x in the collection: it must
			// resolve too. dirs.apply { add(x) } hides what it adds.
			if member(build, use[0]) {
				continue
			}
			if c := mutatorCall.FindStringIndex(rest); c != nil {
				handled = true
				end := closerOf(rest[c[1]:])
				if end < 0 || !r.added(rest[c[1]:c[1]+end], use[1]+c[1]) {
					return false
				}
			}
			if scopedMutation.MatchString(rest) || withReceiver(build, use[0]) || r.passedToHelper(name, use) {
				return false
			}
			if i := indexAssign.FindStringIndex(rest); i != nil {
				handled = true
				from := use[1] + i[1]
				if !r.added(build[from:expressionEnd(build, from)], from) {
					return false
				}
			}
			// A collection a later write can change fails closed when it goes
			// anywhere the reader cannot follow: these uses are the allow-list.
			if collection && !handled && !r.followedUse(use) {
				return false
			}
			continue
		}
		found = true
		from, to := use[1]+m[2]+1, use[1]+m[3]
		// The value may continue past its first line, as in val p =\n "x" or
		// an if whose else branch is on the next line: read all of it.
		to = expressionEnd(build, from)
		if !r.value(build[from:to], from) {
			return false
		}
	}
	return found
}

// helper is a Kotlin function the build declares: its name, parameters
// and body, a { } block or the expression after =.
type helper struct {
	name       string
	at         int
	params     [][]int
	body       []int
	expression bool
}

// helperStart opens a Kotlin function declaration.
var helperStart = regexp.MustCompile(`\bfun\s+(?:<[^>]*>\s*)?([A-Za-z_]\w*)\s*\(`)

// helperReturn is a declared return type and what opens the body.
var helperReturn = regexp.MustCompile(`^\s*(?::\s*[\w.<>?, ]+?)?\s*([{=])`)

// helpers lists the functions the build declares whose bodies this reader
// can bound.
func (r resolver) helpers() []helper { return r.literals.functions() }

func (s *literalScan) readFunctions() []helper {
	var out []helper
	for _, m := range helperStart.FindAllStringSubmatchIndex(s.text, -1) {
		if literalAt(s, m[0]) >= 0 {
			continue
		}
		end := closerOf(s.text[m[1]:])
		if end < 0 {
			continue
		}
		close := m[1] + end
		ret := helperReturn.FindStringSubmatchIndex(s.text[close+1:])
		if ret == nil {
			continue
		}
		h := helper{name: s.text[m[2]:m[3]], at: m[2], params: topLevel(s.text, m[1], close)}
		open := close + 1 + ret[2]
		if s.text[open] == '{' {
			bodyEnd := closerOf(s.text[open+1:])
			if bodyEnd < 0 {
				continue
			}
			h.body = []int{open + 1, open + 1 + bodyEnd}
		} else {
			h.body, h.expression = []int{open + 1, expressionEnd(s.text, open+1)}, true
		}
		out = append(out, h)
	}
	return out
}

// continuedBefore and continuedAfter are a line end and a line start that
// carry an expression onto the next line: an operator, an elvis, a comma or
// an else.
var (
	continuedBefore = regexp.MustCompile(`(?:[=+\-*/%,]|\?:|&&|\|\||->|\belse)$`)
	continuedAfter  = regexp.MustCompile(`^(?:\??\.|\?:|[+\-*/%]|&&|\|\||else\b)`)
)

// expressionEnd returns where the expression starting at from ends: the
// first newline outside brackets and strings that no operator or dot
// continues.
func expressionEnd(build string, from int) int {
	depth := 0
	for i := from; i < len(build); i++ {
		switch build[i] {
		case '"', '\'':
			if close := strings.IndexByte(build[i+1:], build[i]); close >= 0 {
				i += close + 1
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return i
			}
			depth--
		case '\n':
			if depth > 0 || strings.TrimSpace(build[from:i]) == "" {
				continue
			}
			before := strings.TrimRight(build[from:i], " \t\r")
			after := strings.TrimLeft(build[i:], " \t\r\n")
			if continuedBefore.MatchString(before) || continuedAfter.MatchString(after) {
				continue
			}
			return i
		}
	}
	return len(build)
}

// parameter resolves name when it is a parameter of the helper function
// whose body holds at: bound reports whether it is one, and ok whether
// every call in the build passes it, or leaves it to its default, a
// resolved value. A helper the build names other than in calls, or never
// calls, is not resolved.
func (r resolver) parameter(name string, at int) (ok, bound bool) {
	build, literals := r.build, r.literals
	var inner *helper
	index := -1
	for _, h := range r.helpers() {
		if at < h.body[0] || at >= h.body[1] || (inner != nil && h.body[0] < inner.body[0]) {
			continue
		}
		i := slices.IndexFunc(h.params, func(p []int) bool {
			return strings.TrimSpace(strings.SplitN(build[p[0]:p[1]], ":", 2)[0]) == name
		})
		if i >= 0 {
			inner, index = &h, i
		}
	}
	if inner == nil {
		return false, false
	}
	key := fmt.Sprintf("%s@%d", name, inner.at)
	if r.seen[key] {
		return true, true
	}
	r.seen[key] = true
	param := build[inner.params[index][0]:inner.params[index][1]]
	var fallback []int
	if eq := strings.IndexByte(param, '='); eq >= 0 {
		fallback = []int{inner.params[index][0] + eq + 1, inner.params[index][1]}
	}
	calls := 0
	for _, use := range r.literals.matches(build, `\b`+regexp.QuoteMeta(inner.name)+`\b`) {
		if use[0] == inner.at || literalAt(literals, use[0]) >= 0 {
			continue
		}
		open := use[1] + len(build[use[1]:]) - len(strings.TrimLeft(build[use[1]:], " \t"))
		if open >= len(build) || build[open] != '(' || (use[0] > 0 && build[use[0]-1] == '.') {
			return false, true
		}
		end := closerOf(build[open+1:])
		if end < 0 {
			return false, true
		}
		calls++
		argument := r.argument(topLevel(build, open+1, open+1+end), param, index)
		if argument == nil {
			argument = fallback
		}
		if argument == nil || !r.added(build[argument[0]:argument[1]], argument[0]) {
			return false, true
		}
		// load(file("data"), "../x.json") resolves the child against a base
		// the reader does not join it to: a parent step could leave the
		// recorded base, so it fails closed, also where a helper the
		// argument calls or a name it reads holds it: load(d, child()).
		if r.reachesParentStep(build[argument[0]:argument[1]], map[string]bool{}) {
			return false, true
		}
	}
	return calls > 0, true
}

// parentStep is a .. path segment in an argument.
var parentStep = regexp.MustCompile(`(?:^|["'/\\])\.\.(?:["'/\\]|$)`)

// reachesParentStep reports whether value holds a .. segment, directly or
// in the body of a helper it calls or the value of a name it reads; each
// name is followed once.
func (r resolver) reachesParentStep(value string, seen map[string]bool) bool {
	if parentStep.MatchString(value) {
		return true
	}
	// A name in a plain string is text; one in a template is read.
	for _, name := range identifierUse.FindAllString(codeOnly(value), -1) {
		if seen[name] {
			continue
		}
		seen[name] = true
		for _, h := range r.helpers() {
			if h.name == name && r.reachesParentStep(r.build[h.body[0]:h.body[1]], seen) {
				return true
			}
		}
		for _, m := range r.literals.matches(r.build, `\b(?:val|var|def)\s+`+regexp.QuoteMeta(name)+`\b[^=\n]*=`) {
			if r.reachesParentStep(r.build[m[1]:expressionEnd(r.build, m[1])], seen) {
				return true
			}
		}
	}
	return false
}

// identifierUse is a name a value reads or calls.
var identifierUse = regexp.MustCompile(`[A-Za-z_]\w*`)

// result resolves name when it is called as a helper with an expression
// body: bound reports whether it is one, and ok whether that body is a
// resolved value.
func (r resolver) result(name string, at int) (ok, bound bool) {
	rest := strings.TrimLeft(r.build[min(len(r.build), at+len(name)):], " \t")
	if !strings.HasPrefix(rest, "(") {
		return false, false
	}
	for _, h := range r.helpers() {
		if h.name != name {
			continue
		}
		if !h.expression {
			return false, true
		}
		key := fmt.Sprintf("%s()@%d", name, h.at)
		if r.seen[key] {
			return true, true
		}
		r.seen[key] = true
		return r.value(r.build[h.body[0]:h.body[1]], h.body[0]), true
	}
	return false, false
}

// argument returns the span of the argument a call passes for the helper
// parameter param at index: by its name, else by position; nil when the
// call leaves it to its default.
func (r resolver) argument(args [][]int, param string, index int) []int {
	label := strings.TrimSpace(strings.SplitN(param, ":", 2)[0])
	positional := 0
	for _, a := range args {
		text := r.build[a[0]:a[1]]
		if m := namedArgument.FindStringSubmatchIndex(text); m != nil {
			if text[m[2]:m[3]] == label {
				return []int{a[0] + m[3] + strings.IndexByte(text[m[3]:], '=') + 1, a[1]}
			}
			continue
		}
		if positional == index {
			return a
		}
		positional++
	}
	return nil
}

// namedArgument is the name = of a named argument.
var namedArgument = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*=[^=]`)

// topLevel splits build[from:to] at its top-level commas, skipping
// brackets and strings, and returns each part's span; none when empty.
func topLevel(build string, from, to int) [][]int {
	if strings.TrimSpace(build[from:to]) == "" {
		return nil
	}
	var parts [][]int
	depth, part := 0, from
	for i := from; i < to; i++ {
		switch build[i] {
		case '"', '\'':
			if close := strings.IndexByte(build[i+1:to], build[i]); close >= 0 {
				i += close + 1
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, []int{part, i})
				part = i + 1
			}
		}
	}
	if strings.TrimSpace(build[part:to]) != "" {
		parts = append(parts, []int{part, to})
	}
	return parts
}

// lambdaReceiver returns the expression whose values a lambda around at
// passes to its parameter name, as xs in xs.map { srcDir(it) }, and where
// that lambda's call starts; -1 when no enclosing lambda takes name.
func (r resolver) lambdaReceiver(name string, at int) (string, int) {
	for opener := enclosingOpener(r.literals, at); opener >= 0; opener = enclosingOpener(r.literals, opener) {
		if r.build[opener] != '{' {
			continue
		}
		params := []string{"it"}
		if p := lambdaParams.FindStringSubmatch(r.build[opener+1:]); p != nil {
			params = nil
			for _, param := range strings.Split(p[1], ",") {
				params = append(params, strings.TrimSpace(strings.SplitN(param, ":", 2)[0]))
			}
		}
		if !slices.Contains(params, name) {
			continue
		}
		call := chainedLambda.FindStringIndex(r.build[:opener])
		if call == nil {
			return "", -1
		}
		return receiverBefore(r.build, call[0], r.literals), call[0]
	}
	return "", -1
}

// chainedLambda is the call a lambda is passed to on a value: .map or
// ?.let(x).
var chainedLambda = regexp.MustCompile(`\??\.\s*[A-Za-z_]\w*\s*(?:\([^()\n]*\))?\s*$`)
