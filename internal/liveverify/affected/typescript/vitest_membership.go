package typescript

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// vitestMembership answers one question: is a path outside every set of tests Vitest can collect
// in this repository (TJAA-V0-1184)? It never says that Vitest runs a path. The configs keep
// their executable-config-unresolved frontier, so no plan narrows on this reading alone
// (SLF-V1-006).
type vitestMembership struct {
	// includes holds the include patterns of every Vitest config by its directory.
	includes map[string][]*regexp.Regexp
	// open lists the directories whose Vitest run is not proven: a vite.config with no
	// vitest.config beside it, or a package.json that names Vitest and finds no proven config.
	open []string
}

var (
	// vitestIncludeGlob is the part of the glob grammar globRegexp reads as picomatch does.
	vitestIncludeGlob = regexp.MustCompile(`^[\w@./*?{},\- ]+$`)
	// vitestMembershipFlag matches a script flag that changes which files a Vitest run collects.
	vitestMembershipFlag = regexp.MustCompile(`(?:^|\s)(?:--(?:config|root|dir|workspace|project|typecheck|browser|configLoader)|-c|-r)(?:[\s=.]|$)`)
	// vitestOtherSuffix matches the names that Vitest's benchmark and type-check modes collect.
	vitestOtherSuffix = regexp.MustCompile(`(?i)\.bench(?:mark)?\.|-d\.`)
)

// vitestConfigKeys and vitestTestKeys are the options that cannot change which files are tests.
// Any other key, `root`, `plugins`, `projects`, `dir`, `includeSource`, `typecheck` or a future
// one, leaves the config unread.
var (
	vitestConfigKeys = stringSet([]string{"test", "resolve", "define", "css", "esbuild", "server", "build", "base", "cacheDir", "publicDir", "optimizeDeps"})
	vitestTestKeys   = stringSet([]string{
		"include", "exclude", "environment", "environmentOptions", "globals", "passWithNoTests", "setupFiles", "maxWorkers", "minWorkers",
		"testTimeout", "hookTimeout", "teardownTimeout", "reporters", "outputFile", "coverage", "css", "env", "retry", "pool", "isolate",
		"fileParallelism", "maxConcurrency", "sequence", "silent", "restoreMocks", "clearMocks", "mockReset", "unstubEnvs", "unstubGlobals",
	})
)

// readVitestMembership reads every Vitest config of the repository, or returns nil when one of
// them, or a file that could be one, is not a literal the adapter reads.
func readVitestMembership(root *affected.Source, files []string, configs []config, bodies map[string]string) *vitestMembership {
	read := &vitestMembership{includes: map[string][]*regexp.Regexp{}}
	dedicated := map[string]bool{}
	for _, config := range configs {
		if config.runner == runnerVitest && prefixedConfig(path.Base(config.path), "vitest.config") {
			dedicated[config.directory] = true
		}
	}
	if len(dedicated) == 0 {
		return nil
	}
	// A workspace file, JSON included, adds projects with patterns of their own.
	workspaces, err := root.Files(affected.ByName(func(name string) bool {
		return strings.HasPrefix(name, "vitest.workspace.") || strings.HasPrefix(name, "vitest.projects.")
	}))
	if err != nil || len(workspaces) != 0 {
		return nil
	}
	for _, name := range files {
		base, directory := path.Base(name), path.Dir(name)
		body, readable := bodies[name]
		switch {
		case strings.HasPrefix(base, "vitest.config."):
			patterns, literal := vitestLiteralInclude(name, body)
			if !readable || !literal {
				return nil
			}
			read.includes[directory] = append(read.includes[directory], patterns...)
		case strings.HasPrefix(base, "vite.config."):
			// Vitest reads the vitest.config beside it instead.
			if !dedicated[directory] {
				read.open = append(read.open, directory)
			}
		case base != "package.json" && (strings.Contains(body, "vitest/config") || strings.Contains(body, "vitest/node")):
			return nil // a config under another name, or a program that starts Vitest itself
		}
	}
	for _, name := range files {
		if path.Base(name) != "package.json" {
			continue
		}
		body, readable := bodies[name]
		if !readable || strings.Contains(body, `\u`) || vitestMembershipScript(body) {
			return nil
		}
		if strings.Contains(body, "vitest") && !read.configured(path.Dir(name)) {
			read.open = append(read.open, path.Dir(name))
		}
	}
	return read
}

// vitestMembershipScript reports whether a string of a package.json that names Vitest also holds
// a flag that changes the files it collects.
func vitestMembershipScript(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.Contains(line, "vitest") && vitestMembershipFlag.MatchString(line) {
			return true
		}
	}
	return false
}

// configured reports whether Vitest started in directory finds one of the read configs, as it
// looks in that directory and then in each one above it.
func (read *vitestMembership) configured(directory string) bool {
	for {
		if _, found := read.includes[directory]; found {
			return true
		}
		if directory == "." || slices.Contains(read.open, directory) {
			return false
		}
		directory = path.Dir(directory)
	}
}

// leavesOut reports whether no Vitest run the repository configures can collect relative. A run
// started below a config still uses its patterns from the lower directory, so a pattern is tried
// on every tail of the path; one that matches a parent directory counts, and case is ignored.
func (read *vitestMembership) leavesOut(relative string) bool {
	if read == nil || vitestOtherSuffix.MatchString(path.Base(relative)) {
		return false
	}
	for _, directory := range read.open {
		if inside(relative, directory) {
			return false
		}
	}
	covered := false
	for directory, patterns := range read.includes {
		if !inside(relative, directory) {
			continue
		}
		covered = true
		segments := strings.Split(strings.TrimPrefix(relative, directory+"/"), "/")
		for start := range segments {
			for end := start + 1; end <= len(segments); end++ {
				candidate := strings.Join(segments[start:end], "/")
				if slices.ContainsFunc(patterns, func(pattern *regexp.Regexp) bool { return pattern.MatchString(candidate) }) {
					return false
				}
			}
		}
	}
	return covered
}

// vitestLiteralInclude reads `test.include` of a config that exports one object literal, directly
// or through defineConfig of vitest/config or vite, and holds only options that cannot change
// which files are tests.
func vitestLiteralInclude(name, body string) ([]*regexp.Regexp, bool) {
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) || ambiguousSlash(body, clean, false) >= 0 || strings.ContainsRune(clean, '\\') {
		return nil, false
	}
	scan := scanImportSites(name, body)
	if scan.err != nil || scan.dynamic >= 0 || scan.literalImport >= 0 || scan.unresolved >= 0 {
		return nil, false
	}
	_, end, commonJS, ok := playwrightConfigExport(clean)
	if !ok || commonJS {
		return nil, false
	}
	exported := clean[end:]
	object, ok := playwrightConfigObject(exported)
	if ok && strings.HasPrefix(strings.TrimSpace(exported), "defineConfig") {
		origin := vitestImports(clean)["defineConfig"]
		ok = origin == "vitest/config#defineConfig" || origin == "vite#defineConfig"
	}
	if !ok {
		return nil, false
	}
	properties, ok := vitestKnownKeys(object, vitestConfigKeys)
	if !ok {
		return nil, false
	}
	test, ok := vitestKnownKeys(properties["test"], vitestTestKeys)
	if !ok {
		return nil, false
	}
	globs, ok := playwrightStringArray(test["include"])
	if !ok {
		return nil, false
	}
	patterns := make([]*regexp.Regexp, 0, len(globs))
	for _, glob := range globs {
		glob = strings.TrimPrefix(glob, "./")
		if !vitestIncludeGlob.MatchString(glob) || strings.HasPrefix(glob, "/") || strings.Contains(glob, "..") || strings.Contains(glob, "./") {
			return nil, false
		}
		source, translated := globSource(strings.TrimSuffix(glob, "/"))
		if !translated {
			return nil, false
		}
		pattern, err := regexp.Compile("(?i)^" + source + "$")
		if err != nil {
			return nil, false
		}
		patterns = append(patterns, pattern)
	}
	return patterns, true
}

// vitestKnownKeys returns the properties of an object literal whose keys are all in known, each
// written once.
func vitestKnownKeys(object string, known map[string]bool) (map[string]string, bool) {
	properties, ok := playwrightObjectProperties(object)
	if !ok {
		return nil, false
	}
	for key := range properties {
		if !known[key] {
			return nil, false
		}
	}
	return properties, true
}

// playwrightSoleTestDir returns the directory of a Playwright config's one `testDir`, a literal at
// the top of the object it exports, directly or as one const (TJAA-V0-1186). The const may be
// read and have members assigned, as in `config.projects = ...`, but not passed on or replaced.
// A config that names testDir twice, imports a repository module, spells an escape or spreads a
// value after testDir has none.
func playwrightSoleTestDir(config config) (string, bool) {
	clean, err := stripComments(config.body, false)
	if err != nil || len(clean) != len(config.body) || playwrightNameEscape.MatchString(clean) {
		return "", false
	}
	scan := scanImportSites(config.path, config.body)
	if scan.err != nil || scan.dynamic >= 0 || scan.literalImport >= 0 || scan.unresolved >= 0 ||
		slices.ContainsFunc(scan.refs, func(ref string) bool { return strings.HasPrefix(ref, ".") }) {
		return "", false
	}
	lexed, ok := playwrightLex(clean)
	at := playwrightTokenOffsets(clean, "testDir")
	if !ok || len(at) != 1 || !lexed.code[at[0]] {
		return "", false
	}
	match := playwrightTestDirValue.FindStringSubmatch(clean[at[0]:])
	open := lexed.parent[at[0]]
	if match == nil || open < 0 || !playwrightExportsObject(clean, lexed, open) {
		return "", false
	}
	for index := at[0]; index < lexed.closes[open]; index++ {
		if lexed.parent[index] == open && lexed.code[index] && strings.HasPrefix(clean[index:], "...") {
			return "", false
		}
	}
	value, literal := playwrightString(match[1])
	if !literal || value == "" || strings.HasPrefix(value, "/") || strings.ContainsAny(value, `\:`) {
		return "", false
	}
	directory := path.Join(config.directory, value)
	return directory, directory != ".." && !strings.HasPrefix(directory, "../")
}

var (
	playwrightNameEscape   = regexp.MustCompile(`\\[ux]`)
	playwrightTestDirValue = regexp.MustCompile(`^testDir\s*:\s*("[^"\n]*"|'[^'\n]*')\s*[,}]`)
	// playwrightExportHead matches the text before the brace of an exported or named config object.
	playwrightExportHead = regexp.MustCompile(`(?:^|\n)(?:export\s+default|const\s+(\w+)(?:\s*:\s*\w+)?\s*=)\s*(?:defineConfig\s*\(\s*)?\{$`)
	playwrightExportName = regexp.MustCompile(`(?:^|\n)export\s+default\s+(\w+)\s*;?\s*$`)
)

// playwrightExportsObject reports whether the object literal whose brace is at open is the default
// export of a config, or the value of the one const it exports.
func playwrightExportsObject(clean string, lexed playwrightLexed, open int) bool {
	head := playwrightExportHead.FindStringSubmatchIndex(clean[:open+1])
	if head == nil || strings.Contains(clean[head[0]:open], "defineConfig") && vitestImports(clean)["defineConfig"] != "@playwright/test#defineConfig" {
		return false
	}
	if head[2] < 0 {
		return true
	}
	name := clean[head[2]:head[3]]
	exported := playwrightExportName.FindStringSubmatchIndex(clean)
	if exported == nil || clean[exported[2]:exported[3]] != name {
		return false
	}
	for _, at := range playwrightTokenOffsets(clean, name) {
		if !lexed.code[at] || at == head[2] || at == exported[2] || at > 0 && clean[at-1] == '.' {
			continue
		}
		if next := playwrightNextCode(clean, at+len(name)); next >= len(clean) || clean[next] != '.' {
			return false
		}
	}
	return true
}

// playwrightNoMatcherOwns reports whether every `testMatch` a config spells is a matcher the
// adapter compiles and none of them matches relative.
func playwrightNoMatcherOwns(config config, relative string) bool {
	return !playwrightPathOutsideMatcherModel(relative) &&
		playwrightMatcherAt(config.body, "testMatch", func(items []string) bool {
			for _, item := range items {
				matcher, compiled := compilePlaywrightMatcher(item)
				if !compiled || playwrightAnyMatcher([]playwrightMatcher{matcher}, "/"+relative) {
					return true
				}
			}
			return len(items) == 0
		}) < 0
}

// withoutVitest narrows the possible runners of a file that imports none and that Vitest leaves
// out (TJAA-V0-1185, TJAA-V0-1186). source reports a module no runner collects: a story, or a
// helper in the directory of the Playwright tests.
func (read *vitestMembership) withoutVitest(relative string, possible map[string]bool, configs []config, scopes []packageScope) (runners map[string]bool, source bool) {
	if read == nil {
		return possible, false
	}
	owners := configuredRunners(relative, configs, scopes)
	if !owners[runnerVitest] || !read.leavesOut(relative) {
		return possible, false
	}
	delete(owners, runnerVitest)
	delete(owners, runnerPlaywright)
	if len(owners) != 0 {
		return possible, false
	}
	story := strings.Contains(path.Base(relative), ".stories.")
	nearest := nearestConfigs(relative, runnerPlaywright, configs)
	helper := false
	for _, config := range configs {
		if config.runner != runnerPlaywright || !inside(relative, config.directory) {
			continue
		}
		directory, literal := playwrightSoleTestDir(config)
		switch {
		case !literal:
			return possible, false
		case story:
			if directory == "." || inside(relative, directory) {
				return possible, false
			}
		case len(nearest) != 1 || config.path != nearest[0]:
			return possible, false
		case directory != "." && !inside(relative, directory):
			return possible, false
		case !playwrightDefaultTest(relative):
			if isTestCandidate(relative) || !playwrightNoMatcherOwns(config, relative) {
				return possible, false
			}
			helper = true
		}
	}
	if story {
		return possible, storyOnly(relative, scopes)
	}
	if helper {
		return possible, true
	}
	if len(possible) == 2 && possible[runnerVitest] && possible[runnerPlaywright] {
		return map[string]bool{runnerPlaywright: true}, false
	}
	return possible, false
}

// storyOnly reports whether the `.stories.` marker is the one thing that makes relative a test
// candidate, and no package.json of the repository installs a Storybook test runner.
func storyOnly(relative string, scopes []packageScope) bool {
	renamed := strings.Replace(relative, ".stories.", ".", 1)
	installed := map[string]bool{}
	for _, scope := range scopes {
		for runner := range scope.runners {
			installed[runner] = true
		}
	}
	return !installed[runnerStorybook] && !installed[runnerStorybookVitest] && !isTestCandidate(renamed) && !conventionCandidate(renamed, installed)
}
