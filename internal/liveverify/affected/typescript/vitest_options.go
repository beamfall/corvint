// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"regexp"
	"strings"
)

// The options of a Vitest or Vite config that name no file Vitest loads for a test and choose no
// test (TJAA-V0-1189). It is an allow-list: a key that is not here, a future one included, keeps
// the suite. Every value has to be a plain literal (vitestLiteral), but for the named forms that
// are read on their own: the alias table, the argument-free call of a listed plugin and the
// membership keys. The value of a key in vitestCheckedOptions is read further.
var (
	vitestInertKeys = stringSet([]string{
		"define", "server", "build", "base", "cacheDir", "publicDir", "optimizeDeps", "logLevel", "clearScreen", "preview", "mode", "appType", "envPrefix",
	})
	vitestInertTestKeys = stringSet([]string{
		"globals", "passWithNoTests", "maxWorkers", "minWorkers", "testTimeout", "hookTimeout", "teardownTimeout", "outputFile", "environmentOptions",
		"retry", "isolate", "fileParallelism", "maxConcurrency", "silent", "restoreMocks", "clearMocks", "mockReset", "unstubEnvs", "unstubGlobals",
		"watch", "name", "slowTestThreshold", "bail", "logHeapUsage", "allowOnly", "printConsoleTrace", "dangerouslyIgnoreUnhandledErrors",
		"disableConsoleIntercept", "testNamePattern", "hideSkippedTests", "snapshotFormat",
	})
	// vitestEvaluatedKeys are read by the literal evaluation of SLF-V1-005, when it is on.
	vitestEvaluatedKeys = stringSet([]string{"include", "exclude", "setupFiles", "globalSetup", "dir", "root", "projects"})

	vitestEnvironments = stringSet([]string{"node", "jsdom", "happy-dom", "edge-runtime"})
	vitestPools        = stringSet([]string{"threads", "forks", "vmThreads", "vmForks"})
	vitestReporters    = stringSet([]string{
		"default", "basic", "verbose", "tree", "dot", "json", "junit", "html", "blob", "tap", "tap-flat", "hanging-process", "github-actions",
	})
	vitestCoverageReporters = stringSet([]string{
		"clover", "cobertura", "html-spa", "html", "json", "json-summary", "lcov", "lcovonly", "none", "teamcity", "text", "text-lcov", "text-summary",
	})
	// vitestCoverageKeys pass with any literal; provider and reporter only with a built-in name.
	vitestCoverageKeys = stringSet([]string{
		"enabled", "include", "exclude", "extension", "thresholds", "reportsDirectory", "all", "clean", "cleanOnRerun", "reportOnFailure",
		"skipFull", "perFile", "allowExternal", "excludeAfterRemap", "watermarks", "processingConcurrency", "ignoreEmptyLines",
		"ignoreClassMethods",
	})
	// vitestPlugins are the packages whose plugin, called without arguments, only transforms the
	// module it is given.
	vitestPlugins = stringSet([]string{"@vitejs/plugin-react", "@vitejs/plugin-react-swc", "@vitejs/plugin-vue", "@vitejs/plugin-vue-jsx"})

	vitestCheckedOptions = map[string]func(value string) bool{
		"environment": func(value string) bool { return vitestNamed(value, vitestEnvironments) },
		"pool":        func(value string) bool { return vitestNamed(value, vitestPools) },
		"reporters":   func(value string) bool { return vitestNamedList(value, vitestReporters) },
		"coverage":    vitestPlainCoverage,
		"css":         func(value string) bool { return value == "false" },
		"env":         func(value string) bool { return strings.HasPrefix(value, "{") && !strings.Contains(value, "NODE_") },
		"sequence":    func(value string) bool { return vitestWithout(value, "sequencer") },
		"poolOptions": vitestNoText,
		"deps":        vitestNoText,
	}
	vitestPluginCall = regexp.MustCompile(`^([\w$]+)\(\s*\)$`)
	vitestScalar     = regexp.MustCompile("^(?:true|false|null|-?\\d[\\d_]*(?:\\.\\d+)?|\"[^\"\\\\\n]*\"|'[^'\\\\\n]*'|`[^`$\\\\]*`)$")
	// vitestConfigModules are the modules a config may import: what the named forms are made of.
	vitestConfigModules = stringSet([]string{"vitest/config", "vite", "url", "path"})
	vitestConfigImport  = regexp.MustCompile(`^import\s+(type\s)?([^;"'(]*?)\s*from\s*["']([^"']+)["'][ \t]*(?:;|\n|$)`)
)

// vitestLiteral reports whether value is made of literals alone: numbers, booleans, null, strings
// without an escape or an expression, and arrays and objects of these. A call, a name, a member
// access, a spread or a regular expression is not one, whatever it stands for.
func vitestLiteral(value string) bool {
	if value = strings.TrimSpace(value); vitestScalar.MatchString(value) {
		return true
	}
	if items, ok := playwrightArrayItems(value); ok {
		for index, item := range items {
			if !vitestLiteral(item) && (len(items) != 1 || index != 0 || strings.TrimSpace(item) != "") {
				return false
			}
		}
		return true
	}
	members, ok := playwrightObjectProperties(value)
	if !ok || !vitestPlainKeys(members) {
		return false
	}
	for _, member := range members {
		if !vitestLiteral(member) {
			return false
		}
	}
	return true
}

// vitestPreamble returns the offset of the first statement before the export that is not an import of
// vitestConfigModules, of a listed plugin or of types, or -1. Any other statement runs code.
func vitestPreamble(source string) int {
	for offset := 0; ; {
		rest := strings.TrimLeft(source[offset:], " \t\r\n;")
		if offset = len(source) - len(rest); rest == "" {
			return -1
		}
		statement := vitestConfigImport.FindStringSubmatch(rest)
		if statement == nil {
			return offset
		}
		if module := strings.TrimPrefix(statement[3], "node:"); statement[1] == "" && !vitestConfigModules[module] && !vitestPlugins[module] {
			return offset
		}
		offset += len(statement[0])
	}
}

// vitestUnreadOption returns the offset and token of the first part of a Vitest or Vite config that
// could load a file, or choose tests, in a way this reader does not follow (TJAA-V0-1189). evaluated
// says the config's membership markers are literal and already read, and aliased that its alias
// table is proven to agree with the nearest alias config.
func vitestUnreadOption(body string, evaluated, aliased bool) (int, string, bool) {
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) || ambiguousSlash(body, clean, false) >= 0 {
		return -1, "syntax", true
	}
	// An escape could spell any key below.
	if escaped := playwrightNameEscape.FindStringIndex(clean); escaped != nil {
		return escaped[0], "escape", true
	}
	start, end, commonJS, ok := playwrightConfigExport(clean)
	if !ok || commonJS {
		return max(start, -1), "export", true
	}
	object, ok := playwrightConfigObject(clean[end:])
	imports := vitestImports(clean)
	if ok && strings.HasPrefix(strings.TrimSpace(clean[end:]), "defineConfig") {
		origin := imports["defineConfig"]
		ok = origin == "" && !strings.Contains(clean[:start], "defineConfig") || origin == "vitest/config#defineConfig" || origin == "vite#defineConfig"
	}
	if !ok {
		return start, "export", true
	}
	properties, ok := playwrightObjectProperties(object)
	if !ok || !vitestPlainKeys(properties) {
		return start, "export", true
	}
	if at := vitestPreamble(clean[:start]); at >= 0 {
		return at, "statement", true
	}
	unread := func(key string) (int, string, bool) {
		if offsets := playwrightTokenOffsets(clean[start:], key); len(offsets) != 0 {
			return start + offsets[0], key, true
		}
		return start, key, true
	}
	for _, key := range sortedKeys(properties) {
		value := strings.TrimSpace(properties[key])
		switch {
		case vitestInertKeys[key] && vitestLiteral(value) || evaluated && vitestEvaluatedKeys[key]:
		case key == "test":
			members, plain := playwrightObjectProperties(value)
			if !plain || !vitestPlainKeys(members) {
				return unread(key)
			}
			for _, option := range sortedKeys(members) {
				check, checked := vitestCheckedOptions[option]
				literal := vitestLiteral(members[option])
				switch {
				case vitestInertTestKeys[option] && literal || evaluated && vitestEvaluatedKeys[option]:
				case checked && literal && check(strings.TrimSpace(members[option])):
				default:
					return unread(option)
				}
			}
		case key == "resolve":
			members, plain := playwrightObjectProperties(value)
			if !plain || !vitestPlainKeys(members) {
				return unread(key)
			}
			for _, option := range sortedKeys(members) {
				if (option != "dedupe" || !vitestLiteral(members[option])) && (option != "alias" || !aliased) {
					return unread(option)
				}
			}
		case key == "esbuild" && vitestLiteral(value) && (value == "false" || vitestWithout(value, "jsxInject", "jsxImportSource", "plugins", "tsconfigRaw", "banner", "footer")):
		case key == "css" && vitestLiteral(value) && vitestNoText(value) && !strings.Contains(value, "postcss"):
		case key == "plugins" && vitestPlainPlugins(value, imports):
		default:
			return unread(key)
		}
	}
	return -1, "", false
}

// vitestNamed reports whether value is one literal name of known.
func vitestNamed(value string, known map[string]bool) bool {
	name, literal := playwrightString(value)
	return literal && known[name]
}

// vitestNamedList reports whether value is a literal name of known, or an array of them, each
// alone or first in a pair with its options.
func vitestNamedList(value string, known map[string]bool) bool {
	if vitestNamed(value, known) {
		return true
	}
	items, ok := playwrightArrayItems(value)
	if !ok {
		return false
	}
	for _, item := range items {
		if pair, isPair := playwrightArrayItems(item); isPair {
			item = pair[0]
			if len(pair) > 2 || len(pair) == 2 && !strings.HasPrefix(strings.TrimSpace(pair[1]), "{") {
				return false
			}
		}
		if strings.TrimSpace(item) != "" && !vitestNamed(item, known) {
			return false
		}
	}
	return true
}

// vitestPlainCoverage accepts a coverage object with a built-in provider and built-in reporters.
func vitestPlainCoverage(value string) bool {
	members, ok := playwrightObjectProperties(value)
	if !ok || !vitestPlainKeys(members) {
		return false
	}
	for key, member := range members {
		switch key {
		case "provider":
			if name, literal := playwrightString(member); !literal || name != "v8" && name != "istanbul" {
				return false
			}
		case "reporter":
			if !vitestNamedList(member, vitestCoverageReporters) {
				return false
			}
		default:
			if !vitestCoverageKeys[key] {
				return false
			}
		}
	}
	return true
}

// vitestWithout reports whether value is an object literal with plain keys and none of names.
func vitestWithout(value string, names ...string) bool {
	members, ok := playwrightObjectProperties(value)
	if !ok || !vitestPlainKeys(members) {
		return false
	}
	for _, name := range names {
		if _, declared := members[name]; declared {
			return false
		}
	}
	return true
}

// vitestNoText reports whether value is an object literal that holds no text, so it names nothing.
func vitestNoText(value string) bool {
	return strings.HasPrefix(value, "{") && !strings.ContainsAny(value, "'\"`(") && !strings.Contains(value, "...") && !strings.Contains(value, "execArgv")
}

// vitestPlainPlugins accepts an empty list, or calls without arguments of the plugins in vitestPlugins.
func vitestPlainPlugins(value string, imports map[string]string) bool {
	items, ok := playwrightArrayItems(value)
	if !ok {
		return false
	}
	for _, item := range items {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		call := vitestPluginCall.FindStringSubmatch(item)
		if call == nil {
			return false
		}
		module, _, _ := strings.Cut(imports[call[1]], "#")
		if !vitestPlugins[module] {
			return false
		}
	}
	return true
}

// foundVitestConfig reports the name of a config that Vitest finds by itself, so that it reads no
// vite.config beside it. A longer one, `vitest.config.e2e.ts`, is read only when a run names it.
func foundVitestConfig(base string) bool {
	switch base {
	case "vitest.config.ts", "vitest.config.mts", "vitest.config.cts", "vitest.config.js", "vitest.config.mjs", "vitest.config.cjs":
		return true
	}
	return false
}

// vitestConfigsRead raises the config frontier for every option Vitest would read that
// vitestUnreadOption does not, and gives each governed test an edge to the config, so closing the
// frontier selects them all. The vite.config Vitest falls back to is a governing config as well.
func vitestConfigsRead(configs []config, observations []observation, bodies map[string]string, proven map[string]bool, frontier frontierSet) {
	dedicated := map[string]bool{}
	known := map[string]config{}
	for _, config := range configs {
		if config.runner == runnerVitest {
			known[config.path] = config
			dedicated[config.directory] = dedicated[config.directory] || foundVitestConfig(path.Base(config.path))
		}
	}
	for _, name := range sortedKeys(bodies) {
		directory, vite := path.Dir(name), prefixedConfig(path.Base(name), "vite.config")
		config, isConfig := known[name]
		if !isConfig && !vite || vite && dedicated[directory] {
			continue
		}
		var governed []int
		for index, test := range observations {
			if test.test && test.runner == runnerVitest && inside(test.path, directory) {
				governed = append(governed, index)
			}
		}
		if len(governed) == 0 {
			continue
		}
		unread := false
		if !config.membership || config.literal != nil {
			var offset int
			var token string
			if offset, token, unread = vitestUnreadOption(bodies[name], config.literal != nil, proven[name]); unread {
				frontier.raiseToken(FrontierConfig, lineSite(name, bodies[name], offset), token)
			}
		}
		if unread || !isConfig {
			for _, index := range governed {
				observations[index].loads = append(observations[index].loads, name)
			}
		}
	}
}
