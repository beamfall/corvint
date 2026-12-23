// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	jsonv2 "encoding/json/v2"
	"path"
	"slices"
	"strings"
)

// Tokens of a solution config's `references` site (TJAA-V0-1172).
const (
	referencesDiffer   = "references map an alias differently"
	referencesExcluded = "references include no importer"
)

// typeScriptSolution reports whether the config at name only names other configs: it has
// `references`, an empty `files` list and no `include`. Its aliases are those of the configs it
// references (TJAA-V0-1170). Any other config keeps its own.
func typeScriptSolution(name string, bodies map[string]string) bool {
	layer, parsed := parseTypeScriptConfigLayer(name, bodies[name])
	if !parsed || len(layer.references) == 0 || len(layer.include) != 0 {
		return false
	}
	files, ok := typeScriptStrings(layer.files)
	return ok && files != nil && len(files) == 0
}

// typeScriptReferences returns the observed configs the config at name references, in order, and
// whether every reference names one: a relative path inside the repository root to a config file,
// or to a directory whose tsconfig.json it is. missing names the first reference that does not.
func typeScriptReferences(name string, bodies map[string]string) (references []string, missing string) {
	layer, parsed := parseTypeScriptConfigLayer(name, bodies[name])
	if !parsed || len(layer.references) == 0 {
		return nil, ""
	}
	var entries []struct {
		Path string `json:"path"`
	}
	if jsonv2.Unmarshal(layer.references, &entries) != nil {
		return nil, "references"
	}
	for _, entry := range entries {
		target, inside := playwrightJoinInsideRoot(path.Dir(name), entry.Path)
		_, observed := bodies[target]
		if inside && !observed && !strings.HasSuffix(target, ".json") {
			target = path.Join(target, "tsconfig.json")
			_, observed = bodies[target]
		}
		if entry.Path == "" || !inside || !observed {
			if missing == "" {
				missing = "references " + entry.Path
			}
			continue
		}
		references = append(references, target)
	}
	return references, missing
}

// solutionAliases answers for the valid solution config with every config it references, directly
// or through another reference. One that is absent, refused or whose file set cannot be read
// refuses the solution, at its `references` line (TJAA-V0-1172).
func solutionAliases(config typeScriptAliases, bodies map[string]string) typeScriptAliases {
	refused := func(refusal string) typeScriptAliases {
		return typeScriptAliases{directory: config.directory, name: config.name, refusal: refusal, refusalKey: "references"}
	}
	if len(config.paths) != 0 || config.baseURL {
		// Aliases the solution itself declares apply to every file it is nearest to, as before.
		own := config
		own.program = typeScriptProgram{all: true}
		config.members = append(config.members, own)
	}
	visited := map[string]bool{config.name: true}
	for queue := []string{config.name}; len(queue) != 0; queue = queue[1:] {
		references, missing := typeScriptReferences(queue[0], bodies)
		if missing != "" {
			return refused(missing)
		}
		for _, reference := range references {
			if visited[reference] {
				continue
			}
			visited[reference] = true
			member := parseTypeScriptConfigAliases(reference, bodies)
			if !member.valid {
				return refused(strings.TrimSpace("references " + path.Base(reference) + " " + member.refusal))
			}
			if member.program.refusal != "" {
				return refused("references " + path.Base(reference) + " " + member.program.refusal)
			}
			config.members = append(config.members, member)
			queue = append(queue, reference)
		}
	}
	config.paths, config.baseURL = nil, false
	return config
}

// viewFrom returns the solution as owner sees it: it maps the specifiers of a module that is not
// .ts or .tsx only when every member that includes owner allows JavaScript.
func (config typeScriptAliases) viewFrom(owner string) *typeScriptAliases {
	config.owner = owner
	included := false
	config.allowJS = true
	for _, member := range config.members {
		if member.program.includes(owner) {
			included = true
			config.allowJS = config.allowJS && member.allowJS
		}
	}
	config.allowJS = config.allowJS && included
	return &config
}

// resolveMembers resolves ref through every member. The members that claim it must agree on its
// target and one of them must include the importer; refusal says which rule failed
// (TJAA-V0-1171, TJAA-V0-1172).
func (config typeScriptAliases) resolveMembers(ref string, bodies map[string]string) (target string, claimed bool, refusal string) {
	included := false
	for _, member := range config.members {
		candidate, claims := member.resolve(ref, bodies)
		if !claims && candidate == "" {
			continue
		}
		if claimed && candidate != target {
			return "", true, referencesDiffer
		}
		target, claimed = candidate, true
		included = included || member.program.includes(config.owner)
	}
	if claimed && !included {
		return "", true, referencesExcluded
	}
	if claimed && target == "" && !config.sameCandidates(ref, bodies) {
		return "", true, referencesDiffer
	}
	return target, claimed, ""
}

// sameCandidates reports whether every member that claims ref substitutes it into one path set.
func (config typeScriptAliases) sameCandidates(ref string, bodies map[string]string) bool {
	var first []string
	for _, member := range config.members {
		if candidate, claims := member.resolve(ref, bodies); !claims && candidate == "" {
			continue
		}
		candidates := member.candidates(ref)
		if first != nil && !slices.Equal(first, candidates) {
			return false
		}
		first = candidates
	}
	return true
}

// memberRefusal is why a solution leaves ref unresolved, or "" for any other config.
func (config typeScriptAliases) memberRefusal(ref string, bodies map[string]string) string {
	if len(config.members) == 0 {
		return ""
	}
	_, _, refusal := config.resolveMembers(ref, bodies)
	return refusal
}

// typeScriptProgram is the file set `files`, `include` and `exclude` give one config
// (TJAA-V0-1171). A module that a program holds only because another module imports it is not in
// the set, so an alias it uses is refused rather than guessed.
type typeScriptProgram struct {
	all              bool
	files            map[string]bool
	include, exclude [][]string
	allowJS          bool
	// refusal is the key whose value cannot be read as repository paths.
	refusal string
}

// typeScriptChainProgram reads the file set of an `extends` chain: the nearest config that sets
// files, include or exclude wins for that key, and its paths resolve against that config.
func typeScriptChainProgram(chain []typeScriptConfigLayer, allowJS bool) typeScriptProgram {
	program := typeScriptProgram{allowJS: allowJS, files: map[string]bool{}}
	read := func(key string, of func(typeScriptConfigLayer) []byte) (string, []string, bool) {
		for _, layer := range chain {
			raw := of(layer)
			if len(raw) == 0 {
				continue
			}
			values, ok := typeScriptStrings(raw)
			if !ok || values == nil {
				program.refusal = key
				return "", nil, false
			}
			return path.Dir(layer.name), values, true
		}
		return "", nil, false
	}
	patterns := func(key, directory string, values []string) [][]string {
		var parsed [][]string
		for _, value := range values {
			segments, ok := typeScriptPattern(directory, value)
			if !ok {
				program.refusal = key
				return nil
			}
			parsed = append(parsed, segments)
		}
		return parsed
	}
	directory, files, hasFiles := read("files", func(layer typeScriptConfigLayer) []byte { return layer.files })
	for _, file := range files {
		target, inside := playwrightJoinInsideRoot(directory, file)
		if !inside || strings.Contains(file, "${") {
			program.refusal = "files"
			continue
		}
		program.files[target] = true
	}
	directory, include, hasInclude := read("include", func(layer typeScriptConfigLayer) []byte { return layer.include })
	if !hasInclude && !hasFiles && program.refusal == "" {
		directory, include = path.Dir(chain[0].name), []string{"**/*"}
	}
	for _, segments := range patterns("include", directory, include) {
		// A last segment without a dot or wildcard names a directory and all it holds; a last
		// `**` names no file.
		if last := segments[len(segments)-1]; last == "**" {
			continue
		} else if !strings.ContainsAny(last, ".*?") {
			segments = append(segments, "**", "*")
		}
		program.include = append(program.include, segments)
	}
	directory, exclude, hasExclude := read("exclude", func(layer typeScriptConfigLayer) []byte { return layer.exclude })
	if !hasExclude {
		exclude = nil
	}
	program.exclude = patterns("exclude", directory, exclude)
	return program
}

// typeScriptStrings decodes a JSON string array; nil with true is an absent value.
func typeScriptStrings(raw []byte) ([]string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	values := []string{}
	if jsonv2.Unmarshal(raw, &values) != nil {
		return nil, false
	}
	return values, true
}

// typeScriptPattern splits an include or exclude pattern into repository-relative segments. A
// template, a backslash, an absolute path, a `..` after a wildcard or an escape from the root is
// not read.
func typeScriptPattern(directory, value string) ([]string, bool) {
	if value == "" || strings.Contains(value, "${") || strings.ContainsAny(value, "\\") || strings.HasPrefix(value, "/") {
		return nil, false
	}
	wild := false
	segments := strings.Split(strings.TrimSuffix(value, "/"), "/")
	for _, segment := range segments {
		if segment == ".." && wild {
			return nil, false
		}
		wild = wild || strings.ContainsAny(segment, "*?")
	}
	joined := path.Clean(path.Join(directory, value))
	if joined == ".." || strings.HasPrefix(joined, "../") {
		return nil, false
	}
	if joined == "." {
		return []string{"**", "*"}, true
	}
	return strings.Split(joined, "/"), true
}

func (program typeScriptProgram) includes(file string) bool {
	if program.all || program.files[file] {
		return true
	}
	switch path.Ext(file) {
	case ".ts", ".tsx", ".mts", ".cts":
	case ".js", ".jsx", ".mjs", ".cjs":
		if !program.allowJS {
			return false
		}
	default:
		return false
	}
	name := strings.Split(file, "/")
	matches := func(pattern []string) bool { return typeScriptPatternMatch(pattern, name, false) }
	if !slices.ContainsFunc(program.include, matches) {
		return false
	}
	return !slices.ContainsFunc(program.exclude, func(pattern []string) bool { return typeScriptPatternMatch(pattern, name, true) })
}

// typeScriptPatternMatch matches name against one include pattern, or, for exclude, against one
// exclude pattern that also holds everything below a directory it names. As in TypeScript, an
// include wildcard never opens a dot directory or a package directory.
func typeScriptPatternMatch(pattern, name []string, exclude bool) bool {
	if len(pattern) == 0 {
		return len(name) == 0 || exclude
	}
	if pattern[0] == "**" {
		if exclude && len(pattern) == 1 {
			return true
		}
		for skip := 0; ; skip++ {
			if typeScriptPatternMatch(pattern[1:], name[skip:], exclude) {
				return true
			}
			if skip == len(name) || !exclude && typeScriptHiddenDirectory(name[skip]) {
				return false
			}
		}
	}
	if len(name) == 0 {
		return false
	}
	if !exclude && strings.IndexAny(pattern[0], "*?") == 0 && typeScriptHiddenDirectory(name[0]) {
		return false
	}
	return typeScriptSegmentMatch(pattern[0], name[0]) && typeScriptPatternMatch(pattern[1:], name[1:], exclude)
}

func typeScriptHiddenDirectory(segment string) bool {
	return strings.HasPrefix(segment, ".") || segment == "node_modules" || segment == "bower_components" || segment == "jspm_packages"
}

// typeScriptSegmentMatch matches one path segment against `*` (any run) and `?` (one byte).
func typeScriptSegmentMatch(pattern, segment string) bool {
	star, resume, at := -1, 0, 0
	index := 0
	for index < len(segment) {
		switch {
		case at < len(pattern) && pattern[at] == '*':
			star, resume = at, index
			at++
		case at < len(pattern) && (pattern[at] == '?' || pattern[at] == segment[index]):
			at++
			index++
		case star >= 0:
			resume++
			at, index = star+1, resume
		default:
			return false
		}
	}
	return strings.Trim(pattern[at:], "*") == ""
}
