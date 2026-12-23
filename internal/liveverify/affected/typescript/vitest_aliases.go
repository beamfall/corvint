// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// vitestAliases is the alias table one Vitest or Vite config declares in the literal form this
// reader accepts (TJAA-V0-1173). refusal is the token of what it could not read, at offset.
type vitestAliases struct {
	name, body string
	keys       []string
	targets    map[string]string
	refusal    string
	offset     int
}

// vitestAliasProof is which Vitest configs are proven to map every observed import as the nearest
// alias config does, and what stopped each one that is not (TJAA-V0-1174, TJAA-V0-1176).
type vitestAliasProof struct {
	proven   map[string]bool
	blockers map[string]runnerBlocker
	// general is a blocker no config of its own names: a script, or a config of another name.
	general *runnerBlocker
	// directories hold the folders of the proven configs, for tests no config names.
	directories []string
}

// covers reports whether a Vitest test's module aliases are decided by proven configs alone.
func (proof vitestAliasProof) covers(test string) bool {
	return proof.any() && slices.ContainsFunc(proof.directories, func(directory string) bool { return inside(test, directory) })
}

// blocker returns what keeps the Vitest configs unproven: the first unproven config, or the
// general blocker.
func (proof vitestAliasProof) blocker() (runnerBlocker, bool) {
	for _, name := range sortedKeys(proof.blockers) {
		return proof.blockers[name], true
	}
	if proof.general != nil {
		return *proof.general, true
	}
	return runnerBlocker{}, false
}

// any reports whether every Vitest config is proven, and there is one.
func (proof vitestAliasProof) any() bool {
	return len(proof.proven) != 0 && len(proof.blockers) == 0 && proof.general == nil
}

// proveVitestAliases reads the config Vitest loads in each folder: a vitest.config, or a
// vite.config that no vitest.config is beside. Every one is held against every bare import of the
// repository, so two that disagree prove neither (TJAA-V0-1174).
func proveVitestAliases(configs []config, observations []observation, bodies map[string]string, aliases []typeScriptAliases) vitestAliasProof {
	proof := vitestAliasProof{proven: map[string]bool{}, blockers: map[string]runnerBlocker{}}
	dedicated := map[string]bool{}
	names := map[string]bool{}
	for _, config := range configs {
		if config.runner == runnerVitest {
			names[config.path] = true
			if prefixedConfig(path.Base(config.path), "vitest.config") {
				dedicated[config.directory] = true
			}
		}
	}
	for _, name := range sortedKeys(bodies) {
		base := path.Base(name)
		switch {
		case prefixedConfig(base, "vite.config"):
			directory := path.Dir(name)
			if dedicated[directory] {
				delete(names, name)
				proof.proven[name] = true // Vitest reads the vitest.config beside it instead.
				continue
			}
			if slices.ContainsFunc(observations, func(test observation) bool {
				return test.test && test.runner == runnerVitest && inside(test.path, directory)
			}) {
				names[name] = true
			}
		case prefixedConfig(base, "vitest.config"):
		case strings.Contains(base, "vitest.") && (strings.Contains(base, "config") || strings.Contains(base, "workspace") || strings.Contains(base, "projects")):
			proof.block(runnerBlocker{site: name, token: runnerVitest})
		case base == "package.json":
			if at, token := vitestConfigFlag(bodies[name]); at >= 0 {
				proof.block(runnerBlocker{site: lineSite(name, bodies[name], at), token: token})
			}
		}
	}
	if len(names) == 0 {
		proof.proven = map[string]bool{}
		return proof
	}
	for _, name := range sortedKeys(names) {
		read := readVitestAliases(name, bodies[name])
		if read.refusal == "" {
			read.compare(observations, bodies, aliases)
		}
		if read.refusal != "" {
			proof.blockers[name] = runnerBlocker{site: lineSite(name, bodies[name], read.offset), token: read.refusal}
			continue
		}
		proof.proven[name] = true
		proof.directories = append(proof.directories, path.Dir(name))
	}
	return proof
}

func (proof *vitestAliasProof) block(blocker runnerBlocker) {
	if proof.general == nil {
		proof.general = &blocker
	}
}

var vitestScriptFlag = regexp.MustCompile(`(?:^|\s)(--config|-c|--root|-r|--alias|--workspace|--project)(?:[\s=.]|$)`)

// vitestConfigFlag returns the offset and spelling of the first flag of a package script that runs
// Vitest with a config, folder or alias other than the one it finds itself.
func vitestConfigFlag(body string) (int, string) {
	for start := 0; ; {
		found := strings.Index(body[start:], "vitest")
		if found < 0 {
			return -1, ""
		}
		at := start + found
		opened := strings.LastIndexByte(body[:at], '"')
		end := strings.IndexByte(body[at:], '"')
		if opened < 0 || end < 0 {
			return -1, ""
		}
		if match := vitestScriptFlag.FindStringSubmatch(body[opened+1 : at+end]); match != nil {
			return at, match[1]
		}
		start = at + end
	}
}

// vitestAliasBlockers are the names whose presence can add an alias, or load a config, this reader
// does not follow. `resolve.alias` itself and an empty `plugins` list are taken out first.
var vitestAliasBlockers = []string{"alias", "plugins", "environments", "extends", "projects", "workspace", "tsconfigPaths", "tsconfig", "customResolver", "resolveId"}

// readVitestAliases reads the literal alias table of a config that exports one object, directly or
// through defineConfig of vitest/config or vite. Everything else is refused by name
// (TJAA-V0-1173).
func readVitestAliases(name, body string) *vitestAliases {
	read := &vitestAliases{name: name, body: body, targets: map[string]string{}, offset: -1}
	refuse := func(at int, token string) *vitestAliases {
		read.refusal, read.offset = token, at
		return read
	}
	clean, err := stripComments(body, false)
	if err != nil || len(clean) != len(body) || ambiguousSlash(body, clean, false) >= 0 {
		return refuse(-1, "syntax")
	}
	// An escape could spell any key below.
	if escaped := regexp.MustCompile(`\\[ux]`).FindStringIndex(clean); escaped != nil {
		return refuse(escaped[0], "escape")
	}
	start, end, commonJS, ok := playwrightConfigExport(clean)
	if !ok || commonJS {
		return refuse(max(start, -1), "export")
	}
	exported := clean[end:]
	object, ok := playwrightConfigObject(exported)
	imports := vitestImports(clean)
	if ok && strings.HasPrefix(strings.TrimSpace(exported), "defineConfig") {
		origin := imports["defineConfig"]
		ok = origin == "vitest/config#defineConfig" || origin == "vite#defineConfig"
	}
	if !ok {
		return refuse(start, "export")
	}
	properties, ok := playwrightObjectProperties(object)
	if !ok || !vitestPlainKeys(properties) {
		return refuse(start, "export")
	}
	at := func(token string) int {
		if offsets := playwrightTokenOffsets(clean[start:], token); len(offsets) != 0 {
			return start + offsets[0]
		}
		return start
	}
	rest := clean[start:]
	without := func(value string) { rest = strings.Replace(rest, value, strings.Repeat(" ", len(value)), 1) }
	resolve, declared := properties["resolve"]
	table := map[string]string{}
	if declared {
		members, ok := playwrightObjectProperties(resolve)
		if !ok || !vitestPlainKeys(members) {
			return refuse(at("resolve"), "resolve")
		}
		for _, key := range sortedKeys(members) {
			if key != "alias" && key != "dedupe" && key != "conditions" {
				return refuse(at(key), key)
			}
		}
		if alias, ok := members["alias"]; ok {
			table, ok = playwrightObjectProperties(alias)
			if !ok || !vitestPlainKeys(table) {
				return refuse(at("alias"), "alias")
			}
			if len(playwrightTokenOffsets(resolve, "alias")) != 1 {
				return refuse(at("alias"), "alias")
			}
			without(resolve)
		}
	}
	if plugins, ok := properties["plugins"]; ok && strings.TrimSpace(strings.Trim(plugins, "[]")) == "" && strings.HasPrefix(plugins, "[") {
		if found := regexp.MustCompile(`["']?plugins["']?\s*:\s*\[\s*\]`).FindString(rest); found != "" {
			without(found)
		}
	}
	if test, ok := properties["test"]; ok {
		members, plain := playwrightObjectProperties(test)
		if !plain || !vitestPlainKeys(members) {
			return refuse(at("test"), "test")
		}
	}
	for _, key := range vitestAliasBlockers {
		if offsets := playwrightTokenOffsets(rest, key); len(offsets) != 0 {
			return refuse(start+offsets[0], key)
		}
	}
	directory := path.Dir(name)
	for _, key := range sortedKeys(table) {
		_, rooted := properties["root"]
		target, ok := vitestAliasTarget(table[key], directory, clean, imports, rooted)
		if key == "" || strings.HasPrefix(key, ".") || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") || !ok {
			return refuse(at("alias"), "alias")
		}
		for _, other := range read.keys {
			// The first of two overlapping keys wins, an order the table does not keep.
			if strings.HasPrefix(key, other+"/") || strings.HasPrefix(other, key+"/") {
				return refuse(at("alias"), "alias")
			}
		}
		read.keys = append(read.keys, key)
		read.targets[key] = target
	}
	if len(read.keys) == 0 {
		return refuse(-1, runnerVitest)
	}
	read.offset = at("alias")
	return read
}

// vitestPlainKeys refuses a computed key and a method, whose names the reader would misread.
func vitestPlainKeys(properties map[string]string) bool {
	for key := range properties {
		if strings.ContainsAny(key, "[](){}`$") {
			return false
		}
	}
	return true
}

var (
	vitestImport     = regexp.MustCompile(`(?m)^[\t ]*import\s+([^;"']*?)\s*from\s*["']([^"']+)["']`)
	vitestURLValue   = regexp.MustCompile(`^fileURLToPath\(\s*new\s+URL\(\s*("[^"\\]*"|'[^'\\]*')\s*,\s*import\.meta\.url\s*,?\s*\)\s*,?\s*\)$`)
	vitestJoinValue  = regexp.MustCompile(`^([\w$]+(?:\.(?:resolve|join))?)\(\s*__dirname\s*((?:,\s*(?:"[^"\\]*"|'[^'\\]*')\s*)+),?\s*\)$`)
	vitestJoinString = regexp.MustCompile(`"[^"\\]*"|'[^'\\]*'`)
	vitestNewURL     = regexp.MustCompile(`new\s+$`)
	vitestDirnameUse = regexp.MustCompile(`\(\s*$`)
)

// vitestImports maps each binding of the module's static imports to `module#name`.
func vitestImports(clean string) map[string]string {
	imports := map[string]string{}
	for _, match := range vitestImport.FindAllStringSubmatch(clean, -1) {
		clause, module := match[1], strings.TrimPrefix(match[2], "node:")
		if strings.HasPrefix(clause, "type ") {
			continue
		}
		if open := strings.IndexByte(clause, '{'); open >= 0 {
			if closed := strings.IndexByte(clause, '}'); closed > open {
				for _, member := range strings.Split(clause[open+1:closed], ",") {
					fields := strings.Fields(member)
					switch {
					case len(fields) == 1:
						imports[fields[0]] = module + "#" + fields[0]
					case len(fields) == 3 && fields[1] == "as":
						imports[fields[2]] = module + "#" + fields[0]
					}
				}
				clause = clause[:open]
			}
		}
		for _, member := range strings.Split(clause, ",") {
			switch fields := strings.Fields(member); {
			case len(fields) == 1:
				imports[fields[0]] = module + "#default"
			case len(fields) == 3 && fields[0] == "*" && fields[1] == "as":
				imports[fields[2]] = module + "#*"
			}
		}
	}
	return imports
}

// vitestAliasTarget reads one alias value as a repository path: a URL of the config module, a
// node:path join from __dirname, or a "/" path from the default project root.
func vitestAliasTarget(value, directory, clean string, imports map[string]string, rooted bool) (string, bool) {
	value = strings.TrimSpace(value)
	if literal, ok := playwrightString(value); ok {
		if rooted || !strings.HasPrefix(literal, "/") || strings.HasPrefix(literal, "//") {
			return "", false
		}
		return vitestInside(directory, strings.TrimPrefix(literal, "/"))
	}
	if match := vitestURLValue.FindStringSubmatch(value); match != nil {
		literal, ok := playwrightString(match[1])
		if !ok || imports["fileURLToPath"] != "url#fileURLToPath" || !vitestGlobalURL(clean, imports) {
			return "", false
		}
		if !strings.HasPrefix(literal, "./") && !strings.HasPrefix(literal, "../") || strings.ContainsAny(literal, "?#%") || strings.HasSuffix(literal, "/") {
			return "", false
		}
		return vitestInside(directory, literal)
	}
	if match := vitestJoinValue.FindStringSubmatch(value); match != nil {
		callee, _, dotted := strings.Cut(match[1], ".")
		origin := imports[callee]
		switch {
		case dotted && (origin == "path#default" || origin == "path#*" || origin == "path#posix"):
		case !dotted && (origin == "path#resolve" || origin == "path#join"):
		default:
			return "", false
		}
		for _, at := range playwrightTokenOffsets(clean, "__dirname") {
			if !vitestDirnameUse.MatchString(clean[:at]) {
				return "", false
			}
		}
		joined := ""
		for _, raw := range vitestJoinString.FindAllString(match[2], -1) {
			literal, ok := playwrightString(raw)
			if !ok || literal == "" || strings.HasPrefix(literal, "/") {
				return "", false
			}
			joined = path.Join(joined, literal)
		}
		return vitestInside(directory, joined)
	}
	return "", false
}

// vitestGlobalURL reports whether URL is the platform's: imported from node:url, or never bound.
func vitestGlobalURL(clean string, imports map[string]string) bool {
	if origin, imported := imports["URL"]; imported {
		return origin == "url#URL"
	}
	for _, at := range playwrightTokenOffsets(clean, "URL") {
		if !vitestNewURL.MatchString(clean[:at]) {
			return false
		}
	}
	return true
}

func vitestInside(directory, value string) (string, bool) {
	if value == "" || strings.Contains(value, "\\") {
		return "", false
	}
	joined := path.Clean(path.Join(directory, value))
	return joined, playwrightRelativeDirectory(joined)
}

// target maps ref as Vite's string aliases do: a key claims itself and everything below it.
func (read *vitestAliases) target(ref string) (key, target string, claimed bool) {
	for _, key := range read.keys {
		if ref == key {
			return key, read.targets[key], true
		}
		if strings.HasPrefix(ref, key+"/") {
			return key, path.Clean(path.Join(read.targets[key], ref[len(key):])), true
		}
	}
	return "", "", false
}

// compare holds the table against the nearest alias config of every module, import by import. A
// specifier only one side claims, or that the two map to different paths, refuses the table with
// the alias key, or the specifier when no key claims it (TJAA-V0-1174).
func (read *vitestAliases) compare(observations []observation, bodies map[string]string, aliases []typeScriptAliases) {
	refuse := func(token string) {
		if read.refusal == "" {
			read.refusal = token
		}
	}
	for _, observation := range observations {
		nearest := nearestTypeScriptAliases(observation.path, aliases)
		typeScript := strings.HasSuffix(observation.path, ".ts") || strings.HasSuffix(observation.path, ".tsx")
		for _, ref := range observation.refs {
			if strings.HasPrefix(ref, ".") || externalScheme(ref) {
				continue
			}
			key, target, claimed := read.target(ref)
			if nearest == nil || !nearest.valid || !typeScript && !nearest.allowJS {
				if claimed {
					refuse(key)
				}
				continue
			}
			resolved, claims := nearest.resolve(ref, bodies)
			if claims = claims || resolved != ""; !claimed && !claims {
				continue
			}
			candidates := sortedUnique(nearest.candidates(ref))
			if !claimed {
				refuse(sourceToken(strconv.Quote(ref)))
			} else if !claims || len(candidates) != 1 || candidates[0] != target {
				refuse(key)
			}
		}
	}
}

// aliasedAsset returns the one path an aliased asset names. A path with a source extension, or
// none, stays an unresolved alias.
func aliasedAsset(candidates []string) string {
	unique := sortedUnique(candidates)
	if len(unique) != 1 {
		return ""
	}
	file, _, _ := strings.Cut(filepath.ToSlash(unique[0]), "?")
	if path.Ext(file) == "" || hasSourceExtension(file) {
		return ""
	}
	return unique[0]
}
