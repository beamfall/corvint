// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// RunScriptPhasesPath is the repository's declaration of the files its Xcode
// run-script build phases read (SATS-V0-776).
const RunScriptPhasesPath = ".corvint/swift-run-script-phases.json"

// RunScriptPhasesProfile is that declaration's closed profile name.
const RunScriptPhasesProfile = "corvint-swift-run-script-phases/0"

// FrontierRunScriptDeclaration prefixes the plugin-wide entry of a refused
// declaration, suffixed with the defect. Every phase keeps the entry it has
// without the declaration, so a refused one narrows nothing.
const FrontierRunScriptDeclaration = "swift:run-script-declaration-refused"

const (
	maxPhaseDeclarationBytes   = 256 << 10
	maxPhaseDeclarationEntries = 256
	maxPhaseReads              = 1024
	maxFileListBytes           = 256 << 10
	maxInputBytes              = 1 << 20
	// defaultPhaseName is what Xcode shows for a phase with no name.
	defaultPhaseName = "Run Script"
	// legacyToolName stands for the phase of an external build system target.
	legacyToolName = "external build tool"
	scriptSandbox  = "ENABLE_USER_SCRIPT_SANDBOXING"
)

// runScriptPhase is one run-script build phase of a test target or of a target
// another one depends on: a build step that may register tests.
type runScriptPhase struct {
	project   string // the `.xcodeproj` bundle
	directory string // the directory the bundle stands in
	owner     string // the target's object id
	id        string // the phase's object id
	target    string
	name      string
	body      pbxObject
	// reads are the repository files that decide what the phase does, known
	// only when proven: by the project file, or by the declaration.
	reads  []string
	proven bool
}

// entry is the frontier entry of the phase (SATS-V0-774).
func (phase runScriptPhase) entry() string { return discoveryEntry(phase.target, phase.name) }

// discoveryEntry names the target and the build step that raise the entry.
// Neither name may add a field to it, look like the path of a site, or hold a
// character that no plain text prints.
func discoveryEntry(target, step string) string {
	return FrontierDynamicTestDiscovery + ":" + entryName(target) + ":" + entryName(step)
}

func entryName(name string) string {
	name = strings.Map(func(char rune) rune {
		if char == ':' || char == '/' || char == '\\' || char == '`' || char == unicode.ReplacementChar || !unicode.IsPrint(char) {
			return '_'
		}
		return char
	}, name)
	if strings.HasPrefix(name, "+") {
		name = "_" + name[1:]
	}
	return name
}

// observedProject is what the run-script phases of a project are found from.
// depended holds the ids of its test targets and of each target that another
// one declares as a dependency.
type observedProject struct {
	bundle   string
	depended map[string]bool
	objects  map[string]pbxObject
}

// scripted returns the targets of project whose run-script phases count
// (SATS-V0-774): depended, and the targets that a depended target of any of
// projects, or a test, reaches by an import, a product or a mention.
func (project observedProject) scripted(projects []observedProject, candidates []candidate) map[string]bool {
	reached := map[string]bool{}
	follows := func(candidate candidate) bool {
		return reached[candidate.module] || len(candidate.unit.Tests) != 0 || slices.ContainsFunc(projects, func(other observedProject) bool {
			return candidate.project == other.bundle && other.depended[candidate.target]
		})
	}
	for grew := true; grew; {
		grew = false
		for _, candidate := range candidates {
			if !follows(candidate) {
				continue
			}
			for name := range candidate.rawImports {
				grew = grew || !reached[name]
				reached[name] = true
			}
		}
	}
	targets := maps.Clone(project.depended)
	for _, candidate := range candidates {
		if candidate.project == project.bundle && reached[candidate.module] {
			targets[candidate.target] = true
		}
	}
	return targets
}

// runScriptPhases returns the run-script phases of targets, ids of an Xcode
// project's targets, and raises the entry of an external build tool: its
// command has no declared inputs, so it is never proven.
func runScriptPhases(root *affected.Source, bundle string, targets map[string]bool, objects map[string]pbxObject, everyFile []string, links linkedSources, frontier map[string]bool) []runScriptPhase {
	var phases []runScriptPhase
	for _, owner := range sortedKeys(targets) {
		target := objects[owner]
		name := target.field("name")
		if target.field("isa") == "PBXLegacyTarget" {
			frontier[discoveryEntry(name, legacyToolName)] = true
		}
		for _, id := range uniqueSorted(target.listIDs("buildPhases")) {
			if objects[id].field("isa") != "PBXShellScriptBuildPhase" {
				continue
			}
			phase := runScriptPhase{project: bundle, directory: path.Dir(bundle), owner: owner, id: id, target: name, name: defaultPhaseName, body: objects[id]}
			fields, readable := phase.body.dictionary()
			label, _ := fields["name"].(string)
			if !readable {
				label = phase.body.field("name")
			}
			if label != "" {
				phase.name = label
			}
			if readable && phase.directory == "." && sandboxed(target, objects) {
				phase.reads, phase.proven = declaredInputs(root, fields, everyFile, links)
			}
			phases = append(phases, phase)
		}
	}
	return phases
}

// buildLocations are the build directories a phase may write to, and the
// settings they are made of.
var (
	buildLocations  = []string{"DERIVED_FILE_DIR", "DERIVED_SOURCES_DIR", "TARGET_TEMP_DIR", "BUILT_PRODUCTS_DIR", "TARGET_BUILD_DIR"}
	locationSetting = append([]string{"SRCROOT", "PROJECT_DIR", "SYMROOT", "OBJROOT", "BUILD_DIR", "BUILD_ROOT", "TEMP_DIR", "TEMP_ROOT",
		"PROJECT_TEMP_DIR", "PROJECT_TEMP_ROOT", "CONFIGURATION_BUILD_DIR", "CONFIGURATION_TEMP_DIR"}, buildLocations...)
)

// sandboxed reports whether the project file proves that Xcode runs target's
// scripts in its sandbox in every configuration, which denies a script the
// content of each undeclared file below the project directory (SATS-V0-775). An `.xcconfig`
// file, a conditional value and a moved build directory prove nothing.
func sandboxed(target pbxObject, objects map[string]pbxObject) bool {
	var project map[string]any
	for _, object := range objects {
		if object.field("isa") != "PBXProject" {
			continue
		}
		fields, ok := object.dictionary()
		if !ok || project != nil {
			return false
		}
		project = fields
	}
	for _, moved := range []string{"projectDirPath", "projectRoot"} {
		if value, present := project[moved]; present && value != "" {
			return false
		}
	}
	list, _ := project["buildConfigurationList"].(string)
	inherited, ok := sandboxSettings(list, objects)
	if !ok {
		return false
	}
	fields, ok := target.dictionary()
	list, _ = fields["buildConfigurationList"].(string)
	own, readable := sandboxSettings(list, objects)
	if !ok || !readable {
		return false
	}
	for name, value := range own {
		if value == "" {
			value = inherited[name]
		}
		if value != "YES" {
			return false
		}
	}
	return true
}

// sandboxSettings returns the sandbox setting of each configuration of a list,
// by configuration name and empty where it is not set, and false when the
// project file does not decide it.
func sandboxSettings(list string, objects map[string]pbxObject) (map[string]string, bool) {
	fields, ok := objects[list].dictionary()
	ids, readable := textList(fields, "buildConfigurations")
	if !ok || !readable || len(ids) == 0 {
		return nil, false
	}
	values := make(map[string]string, len(ids))
	for _, id := range ids {
		configuration, ok := objects[id].dictionary()
		name, _ := configuration["name"].(string)
		settings, isDictionary := configuration["buildSettings"].(map[string]any)
		if _, repeated := values[name]; !ok || !isDictionary || name == "" || repeated {
			return nil, false
		}
		for field := range configuration {
			if strings.HasPrefix(field, "baseConfigurationReference") {
				return nil, false
			}
		}
		for setting := range settings {
			base, _, conditional := strings.Cut(setting, "[")
			if slices.Contains(locationSetting, base) || base == scriptSandbox && conditional {
				return nil, false
			}
		}
		value, present := settings[scriptSandbox]
		text, isText := value.(string)
		if present && (!isText || text == "") {
			return nil, false
		}
		values[name] = text
	}
	return values, true
}

// declaredInputs returns the repository files a phase declares as inputs, its
// file lists included, and whether that is everything a sandboxed run reads
// (SATS-V0-775): each input is a file of the tree, each output lies in a build
// directory, the phase does not run on every build, and no text the run can
// read names another file. The last one stands for what the sandbox lets
// through: a script may run an undeclared program of the repository and see
// that an undeclared file exists.
func declaredInputs(root *affected.Source, fields map[string]any, everyFile []string, links linkedSources) ([]string, bool) {
	if value, present := fields["alwaysOutOfDate"]; present && value != "0" {
		return nil, false
	}
	if _, present := fields["dependencyFile"]; present {
		return nil, false
	}
	if shell, present := fields["shellPath"]; present {
		if program, _ := shell.(string); !strings.HasPrefix(program, "/") || strings.Contains(program, "$") {
			return nil, false
		}
	}
	script, isText := fields["shellScript"].(string)
	inputs, ok := phasePaths(root, fields, "input", everyFile)
	outputs, readable := phasePaths(root, fields, "output", everyFile)
	if !isText || !ok || !readable || len(inputs.paths) == 0 || len(outputs.paths) == 0 {
		return nil, false
	}
	if !every(outputs.paths, inBuildDirectory) {
		return nil, false
	}
	reads := append(inputs.lists, outputs.lists...)
	texts := []string{script}
	for _, input := range inputs.paths {
		file, ok := projectFile(input, everyFile)
		if !ok {
			return nil, false
		}
		body, err := root.ReadBounded(file, maxInputBytes)
		if err != nil {
			return nil, false
		}
		reads, texts = append(reads, file), append(texts, string(body))
	}
	reads = uniqueSorted(reads)
	return reads, len(undeclaredNames(texts, ".", reads, everyFile, true)) == 0 && !links.named(root, everyFile, texts, ".", reads, true)
}

func every(values []string, holds func(string) bool) bool {
	return !slices.ContainsFunc(values, func(value string) bool { return !holds(value) })
}

// textPaths returns the words of texts as paths from directory, and those of
// them that are written as a path. Anywhere adds each word without directory.
func textPaths(texts []string, directory string, anywhere bool) (names, paths map[string]bool) {
	names, paths = map[string]bool{}, map[string]bool{}
	for _, text := range texts {
		for _, word := range strings.FieldsFunc(text, func(char rune) bool { return !isPathRune(char) }) {
			rooted := word
			for _, prefix := range []string{"SRCROOT", "PROJECT_DIR"} {
				rooted = strings.TrimPrefix(rooted, prefix)
			}
			word = path.Join(directory, strings.TrimLeft(rooted, "/"))
			names[word] = true
			// A bare word is no directory: `script` is prose.
			paths[word] = paths[word] || strings.Contains(rooted, "/")
			if anywhere {
				rooted = path.Clean(strings.TrimLeft(rooted, "/"))
				for strings.HasPrefix(rooted, "../") {
					rooted = rooted[len("../"):]
				}
				names[rooted] = true
			}
		}
	}
	return names, paths
}

// undeclaredNames returns the files that texts name and reads do not cover. A
// word names the file at that path from directory, and every file below it
// when it is written as a path. Anywhere also takes a word for the file name,
// or the last components, of a file in any directory, as a script that first
// changes its directory would write it. A name a text computes is not found.
func undeclaredNames(texts []string, directory string, reads, everyFile []string, anywhere bool) []string {
	names, paths := textPaths(texts, directory, anywhere)
	return slices.DeleteFunc(slices.Clone(everyFile), func(file string) bool {
		if slices.ContainsFunc(reads, func(read string) bool { return covers(read, file) }) {
			return true
		}
		if names[file] {
			return false
		}
		for parent := path.Dir(file); parent != "."; parent = path.Dir(parent) {
			if paths[parent] {
				return false
			}
		}
		if !anywhere {
			return true
		}
		for rest, more := file, true; more; {
			if _, rest, more = strings.Cut(rest, "/"); more && names[rest] {
				return false
			}
		}
		// A name with a blank or another character no word holds is looked for
		// as it stands.
		base := path.Base(file)
		return !strings.ContainsFunc(base, func(char rune) bool { return !isPathRune(char) }) ||
			!slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, base) })
	})
}

// isPathRune reports whether a word of a script that may be a path holds char.
func isPathRune(char rune) bool {
	return unicode.IsLetter(char) || unicode.IsDigit(char) || strings.ContainsRune("_./+@-", char)
}

// phaseFiles are the paths a phase declares on one side, as written, and the
// repository files that list some of them.
type phaseFiles struct{ paths, lists []string }

// phasePaths reads the `inputPaths` and `inputFileListPaths`, or the output
// ones, of a phase. A list this cannot read makes the side unknown.
func phasePaths(root *affected.Source, fields map[string]any, side string, everyFile []string) (phaseFiles, bool) {
	paths, ok := textList(fields, side+"Paths")
	lists, readable := textList(fields, side+"FileListPaths")
	if !ok || !readable {
		return phaseFiles{}, false
	}
	declared := phaseFiles{paths: slices.Clone(paths)}
	for _, list := range lists {
		file, ok := projectFile(list, everyFile)
		if !ok {
			return phaseFiles{}, false
		}
		body, err := root.ReadBounded(file, maxFileListBytes)
		if err != nil {
			return phaseFiles{}, false
		}
		declared.lists = append(declared.lists, file)
		for line := range strings.Lines(string(body)) {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				declared.paths = append(declared.paths, line)
			}
		}
	}
	return declared, len(declared.paths)+len(declared.lists) <= maxPhaseReads
}

// belowVariable returns the rest of value after a leading reference to the
// build variable name.
func belowVariable(value, name string) (string, bool) {
	for _, reference := range []string{"$(" + name + ")/", "${" + name + "}/", "$" + name + "/"} {
		if rest, ok := strings.CutPrefix(value, reference); ok {
			return rest, true
		}
	}
	return value, false
}

// projectFile returns the file of the tree that value, a path of a project in
// the root directory, names without any other build variable.
func projectFile(value string, everyFile []string) (string, bool) {
	rest, below := belowVariable(value, "SRCROOT")
	if !below {
		rest, _ = belowVariable(value, "PROJECT_DIR")
	}
	return rest, !strings.Contains(rest, "$") && printable(rest) && slices.Contains(everyFile, rest)
}

// inBuildDirectory reports whether value is a plain path below a build
// directory, so writing it changes no file of the repository.
func inBuildDirectory(value string) bool {
	return slices.ContainsFunc(buildLocations, func(location string) bool {
		rest, below := belowVariable(value, location)
		return below && affected.ValidRelativePath(rest) && !strings.Contains(rest, "$")
	})
}

// linkRunScriptPhases gives each phase whose reads are known a unit of its own
// that names them and carries the entry, imported by the phase's target: the
// entry then bears, and the target is selected, only when a change touches a
// read (SATS-V0-775, SATS-V0-776). Every other phase raises the plugin-wide
// entry.
func linkRunScriptPhases(root *affected.Source, candidates []candidate, phases []runScriptPhase, links linkedSources, frontier map[string]bool) ([]candidate, error) {
	if len(phases) == 0 {
		return candidates, nil
	}
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		return nil, err
	}
	declared, defect := readPhaseDeclaration(root, phases, everyFile, links)
	if defect != "" {
		frontier[FrontierRunScriptDeclaration+":"+defect] = true
	}
	for index, phase := range phases {
		reads, vouched := declared[index]
		if !vouched {
			reads = phase.reads
		}
		owner := slices.IndexFunc(candidates, func(candidate candidate) bool {
			return candidate.project == phase.project && candidate.target == phase.owner
		})
		if !vouched && !phase.proven || owner < 0 {
			frontier[phase.entry()] = true
			continue
		}
		unit := affected.Unit{ID: "swift:phase:" + phase.project + "/" + phase.owner + "/" + phase.id}
		for _, read := range reads {
			// A leading slash makes a directory of one component match the
			// paths below it.
			if directory, isDirectory := strings.CutSuffix(read, "/"); isDirectory {
				read = "/" + directory
			} else if !vouched {
				// The sandbox lets a script list the directories above an input.
				for parent := path.Dir(read); parent != "."; parent = path.Dir(parent) {
					unit.NameListings = append(unit.NameListings, "/"+parent)
				}
			}
			unit.PathTokens = append(unit.PathTokens, read)
		}
		unit.NameListings = uniqueSorted(unit.NameListings)
		unit.PathTokens = uniqueSorted(append(unit.PathTokens, unit.NameListings...))
		candidates[owner].rawImports[unit.ID] = true
		candidates = append(candidates, candidate{unit: unit, module: unit.ID, priority: 1, partial: true, project: phase.project,
			frontier: map[string]bool{phase.entry(): true}})
	}
	return candidates, nil
}

type phaseDeclaration struct {
	Profile string          `json:"profile"`
	Phases  []declaredPhase `json:"phases"`
}

type declaredPhase struct {
	Project string   `json:"project"`
	Target  string   `json:"target"`
	Phase   string   `json:"phase"`
	SHA256  string   `json:"sha256"`
	Reads   []string `json:"reads"`
	Reason  string   `json:"reason"`
}

// readPhaseDeclaration returns the reads of each declared phase by its index in
// phases, or the defect that refuses the whole declaration (SATS-V0-776). A
// defect is a fixed text with an entry's position: the refused input is never
// repeated. Only the digest of the phase as it stands is added, which is what
// a reader who checked the phase again has to write.
func readPhaseDeclaration(root *affected.Source, phases []runScriptPhase, everyFile []string, links linkedSources) (map[int][]string, string) {
	body, err := root.ReadBounded(RunScriptPhasesPath, maxPhaseDeclarationBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		return nil, "unreadable file"
	}
	var declaration phaseDeclaration
	if err := json.UnmarshalRead(bytes.NewReader(body), &declaration, json.RejectUnknownMembers(true)); err != nil {
		return nil, "malformed file"
	}
	if declaration.Profile != RunScriptPhasesProfile {
		return nil, "unknown profile"
	}
	if len(declaration.Phases) == 0 || len(declaration.Phases) > maxPhaseDeclarationEntries {
		return nil, "entry count"
	}
	reads := make(map[int][]string, len(declaration.Phases))
	var previous []string
	for position, entry := range declaration.Phases {
		key := []string{entry.Project, entry.Target, entry.Phase}
		if slices.Compare(key, previous) <= 0 {
			return nil, fmt.Sprintf("phases[%d]: unsorted or repeated phase", position)
		}
		previous = key
		index, defect := entry.match(phases)
		if defect == "" {
			defect = entry.defect(root, phases[index], everyFile, links)
		}
		if defect != "" {
			return nil, fmt.Sprintf("phases[%d]: %s", position, defect)
		}
		reads[index] = entry.Reads
	}
	return reads, ""
}

// match returns the index of the one phase the entry names.
func (entry declaredPhase) match(phases []runScriptPhase) (int, string) {
	found := -1
	for index, phase := range phases {
		if phase.project != entry.Project || phase.target != entry.Target || phase.name != entry.Phase {
			continue
		}
		if found >= 0 {
			return found, "ambiguous phase"
		}
		found = index
	}
	if found < 0 {
		return found, "no such phase of a test target or a dependency"
	}
	return found, ""
}

// defect returns why the entry cannot vouch for phase.
func (entry declaredPhase) defect(root *affected.Source, phase runScriptPhase, everyFile []string, links linkedSources) string {
	if !validDeclarationText(entry.Reason) {
		return "invalid reason"
	}
	if digest := sha256.Sum256([]byte(phase.body)); entry.SHA256 != hex.EncodeToString(digest[:]) {
		return "sha256 of the phase is " + hex.EncodeToString(digest[:])
	}
	if entry.Reads == nil || len(entry.Reads) > maxPhaseReads {
		return "missing or oversized reads"
	}
	last := ""
	for _, read := range entry.Reads {
		if read <= last || !affected.ValidReadScopeEntry(read) || !printable(read) {
			return "invalid, unsorted or repeated read"
		}
		last = read
		if !slices.ContainsFunc(everyFile, func(file string) bool { return covers(read, file) }) {
			return "read names no file"
		}
	}
	fields, ok := phase.body.dictionary()
	if !ok {
		return "unreadable phase"
	}
	texts := phase.texts(root, fields, everyFile)
	if len(undeclaredNames(texts, phase.directory, entry.Reads, everyFile, false)) != 0 || links.named(root, everyFile, texts, phase.directory, entry.Reads, false) {
		return "undeclared path that the phase names"
	}
	return ""
}

// covers reports whether read, a file or a directory with a closing slash,
// names file.
func covers(read, file string) bool {
	return read == file || strings.HasSuffix(read, "/") && strings.HasPrefix(file, read)
}

// texts returns what the phase says itself: its declared inputs, the lists of
// them, and its script. Looking for paths there is a check on the declaration,
// never a proof that the phase reads nothing else.
func (phase runScriptPhase) texts(root *affected.Source, fields map[string]any, everyFile []string) []string {
	inputs, _ := textList(fields, "inputPaths")
	lists, _ := textList(fields, "inputFileListPaths")
	texts := append(inputs, lists...)
	for _, list := range lists {
		rest, below := belowVariable(list, "SRCROOT")
		if !below {
			rest, _ = belowVariable(list, "PROJECT_DIR")
		}
		if file := path.Join(phase.directory, rest); slices.Contains(everyFile, file) {
			if body, err := root.ReadBounded(file, maxFileListBytes); err == nil {
				texts = append(texts, string(body))
			}
		}
	}
	script, _ := fields["shellScript"].(string)
	return append(texts, script)
}
