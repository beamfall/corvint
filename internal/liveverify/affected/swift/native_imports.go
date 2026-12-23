// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// nativeCode is what a target compiles besides Swift, and what its settings
// add to that (SATS-V0-796). Such a source names a Swift module as `@import
// Kit;`, `<Kit/Kit-Swift.h>` or through a header, a macro or a compiler flag.
// The plugin follows none of that: every mention of a module counts.
type nativeCode struct {
	// files are the listed sources and headers of the target.
	files []string
	// settings are the values of its build settings that name no product.
	settings string
	// headers is set when Swift code may see a header or a module map.
	headers bool
	// astray is set when a header may stand where the source walk does not
	// look, and unread when the target reads a file that is not known.
	astray, unread bool
}

func (code *nativeCode) merge(other nativeCode) {
	code.files = append(code.files, other.files...)
	code.settings += other.settings
	code.headers = code.headers || other.headers
	code.astray = code.astray || other.astray
	code.unread = code.unread || other.unread
}

var (
	// ignoredSettingPattern matches a setting whose value names the target
	// itself, its files or a warning, but nothing that the target reads.
	ignoredSettingPattern = regexp.MustCompile(`^\s*"?(?:isa|name|PRODUCT_NAME|PRODUCT_MODULE_NAME|SWIFT_MODULE_NAME|SWIFT_OBJC_INTERFACE_HEADER_NAME|PRODUCT_BUNDLE_IDENTIFIER|baseConfigurationReference\w*|INFOPLIST\w*|CODE_SIGN\w*|CLANG_WARN\w*|GCC_WARN\w*|ASSETCATALOG\w*|DEVELOPMENT_\w*)(?:\s*\[[^\]]*\])*"?\s*=`)
	// settingPrefixPattern matches the braces and comments before a setting.
	settingPrefixPattern = regexp.MustCompile(`^(?:\s|/\*.*?\*/|\w+\s*=\s*\{|\{|\})*`)
	// settingKeyPattern matches the name of a setting, which names no module.
	settingKeyPattern = regexp.MustCompile(`(?m)^"?\w+(?:\s*\[[^\]\n]*\])*"?\s*=`)
	// libraryPattern matches a library, whose file is `libKit.a`.
	libraryPattern = regexp.MustCompile(`(?:-l|\blib)(\w)`)
	// headerSettingPattern matches a setting or flag that shows Swift code a
	// header or a module map.
	headerSettingPattern = regexp.MustCompile(`(?i)header|module_?-?map|include|\.pch|framework_search|(?:^|[\s"'(,=])-(?:I|F|Xcc|isystem|iquote|idirafter|vfsoverlay)`)
	// headerValuePattern matches the header that a setting or a flag names.
	headerValuePattern = regexp.MustCompile(`(?:BRIDGING_HEADER|GCC_PREFIX_HEADER)(?:\s*\[[^\]\n]*\])*"?\s*=\s*"?([^";\n]+)|-(?:include|imacros|import-objc-header)[\s"',=]+(?:-Xcc[\s"',]+)?([^\s"',]+)`)
	// includePattern matches the file an include, a module map or an assembler
	// names, and macroIncludePattern an include whose file a macro names. A
	// settings file may include one that need not exist, as `#include?`.
	includePattern      = regexp.MustCompile(`(?:include\??|import|include_next|embed|header|incbin)` + nativeGap + `(?:"([^"\n]+)"|<([^>\n]+)>)`)
	macroIncludePattern = regexp.MustCompile(`(?:#|%:|\?\?=)` + nativeGap + `(?:include|import|include_next|embed)` + nativeGap + `[\pL_]`)
)

// nativeGap is what may stand between two tokens of a directive.
const nativeGap = `(?:\s|/\*(?s:.*?)\*/)*`

// settingValues returns the values of a build configuration, or of a
// configuration file, without the settings that say nothing about what the
// target reads. Text it cannot split stays: too many names only add an edge.
func settingValues(text string) string {
	var values strings.Builder
	for _, piece := range strings.FieldsFunc(text, func(char rune) bool { return char == ';' || char == '\n' || char == '\r' }) {
		piece = piece[len(settingPrefixPattern.FindString(piece)):]
		if !ignoredSettingPattern.MatchString(piece) {
			values.WriteString(piece + "\n")
		}
	}
	return values.String()
}

// skipsTheWalk reports whether a value names a directory that the source walk
// does not descend, or every directory below one.
func skipsTheWalk(values string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(values, func(char rune) bool { return strings.ContainsRune("/\\\"'(,= \t\n", char) }), func(name string) bool {
		name = strings.TrimRight(name, ")")
		return name == "**" || affected.SkippedDirectories[name] || strings.HasPrefix(name, ".") && strings.Trim(name, ".") != ""
	})
}

// headerFile reports whether the name is one of a header or a module map.
func headerFile(name string) bool {
	extension := strings.ToLower(path.Ext(name))
	return slices.Contains(cFamilyHeaders, extension) || extension == ".pch" || extension == ".modulemap"
}

// generatedHeader reports whether the name is the one Xcode gives the header
// of a Swift module: no file of the tree, and its text says the module.
func generatedHeader(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), "-swift.h")
}

// nativeScan finds the modules that files name. A module is found by its words:
// any character but a letter or a digit ends one, and case does not matter, so
// `<Kit/Kit-Swift.h>`, `Kit_Swift` and a comment about the kit all name Kit.
type nativeScan struct {
	root      *affected.Source
	links     linkedSources
	everyFile []string
	// names lists the modules by the first word of a name.
	names map[string][]moduleWords
	bases map[string][]string
	found map[string]nativeFile
	tree  *nativeFile
}

// moduleWords is one name of the module of a candidate.
type moduleWords struct {
	words  []string
	module string
}

// nativeFile is what one file says: the modules it names and the files it
// includes. ok is false when it was not read.
type nativeFile struct {
	modules  []string
	includes []string
	// directives holds the names after an import, an include and the like.
	directives string
	// imports is set when there is such a name, and foreign when one of them
	// may be a module that no known target makes and the toolchain does not.
	imports, foreign bool
	ok               bool
}

// configure reads what the build configurations of an Xcode target add.
func (code *nativeCode) configure(root *affected.Source, everyFile []string, settings moduleSettings) {
	texts := slices.Clone(settings.texts)
	if settings.open {
		// Which file an include or a setting not followed leads to is open, so
		// every configuration file of the tree counts.
		for _, name := range filterPaths(everyFile, func(file string) bool { return strings.ToLower(path.Ext(file)) == ".xcconfig" }) {
			body, err := root.Read(name)
			code.unread = code.unread || err != nil
			texts = append(texts, string(body))
		}
	}
	for _, text := range texts {
		code.settings += settingValues(text)
		for _, match := range includePattern.FindAllStringSubmatch(text, -1) {
			base := path.Base(match[1] + match[2])
			if strings.HasSuffix(base, ".xcconfig") && !slices.ContainsFunc(everyFile, func(file string) bool { return path.Base(file) == base }) {
				code.unread = true
			}
		}
	}
	code.unread = code.unread || settings.missing
	code.headers = code.headers || headerSettingPattern.MatchString(code.settings)
	code.astray = skipsTheWalk(code.settings)
}

// linkNative gives a target an edge to each target whose module its C-family
// sources, a header they or Swift may see, or its build settings name
// (SATS-V0-796). Where one of those was not read, the target gets an entry and
// an edge to each target it may mean: see doubtful. It also gets the entry for
// a name that no known target makes and that is not the toolchain's.
//
// SwiftPM shows a C-family target the modules of its declared dependencies
// only, so there no header is searched and a directive has to name the module.
func linkNative(candidates []candidate, scan *nativeScan) {
	scan.names, scan.found = map[string][]moduleWords{}, map[string]nativeFile{}
	for _, candidate := range candidates {
		for _, name := range uniqueSorted(append([]string{candidate.module}, candidate.modules...)) {
			scan.add(name, candidate.module)
		}
	}
	unresolved := slices.ContainsFunc(scan.links, func(link *linkedSource) bool { return !link.resolved })
	open, every := doubtful(candidates)
	for _, candidate := range candidates {
		code := candidate.native
		if candidate.project == "" {
			for _, name := range code.files {
				for _, module := range scan.mentions(scan.file(name).directives) {
					candidate.rawImports[module] = true
				}
			}
			continue
		}
		read := scan.reached(code)
		values := settingKeyPattern.ReplaceAllString(code.settings, "")
		read.modules = append(read.modules, scan.mentions(values+"\n"+libraryPattern.ReplaceAllString(values, " $1"))...)
		if read.imports || code.headers || slices.ContainsFunc(sortedKeys(candidate.imports), scan.maps) {
			tree := scan.headers()
			read.modules, read.imports = append(read.modules, tree.modules...), true
			read.foreign = read.foreign || tree.foreign
			read.ok = read.ok && tree.ok && !code.astray && !unresolved
		}
		var may []string
		if read.imports {
			may = open
		}
		if code.unread || !read.ok {
			may, read.foreign = every, true
		}
		if read.foreign {
			candidate.frontier[FrontierXcodeModuleUnresolved] = true
		}
		for _, name := range append(read.modules, may...) {
			candidate.rawImports[name] = true
		}
	}
}

// doubtful returns the Xcode targets whose module name is open, and every
// target that a reader which is not known may mean: each Xcode target, and
// whatever shares a source or a module name with another target.
func doubtful(candidates []candidate) (open, every []string) {
	shared := map[string][]string{}
	for _, candidate := range candidates {
		if candidate.project != "" {
			every = append(every, candidate.module)
			if candidate.evidence != moduleNamed {
				open = append(open, candidate.module)
			}
		}
		for _, file := range uniqueSorted(slices.Concat(candidate.unit.Sources, candidate.unit.Tests)) {
			shared["file "+file] = append(shared["file "+file], candidate.module)
		}
		for _, name := range uniqueSorted(append(slices.Clone(candidate.modules), moduleIdentifier(candidate.module))) {
			shared["module "+name] = append(shared["module "+name], candidate.module)
		}
	}
	for _, modules := range shared {
		if len(modules) > 1 {
			every = append(every, modules...)
		}
	}
	return open, uniqueSorted(every)
}

func (scan *nativeScan) add(name, module string) {
	words := nativeWords(name)
	if len(words) != 0 {
		scan.names[words[0]] = append(scan.names[words[0]], moduleWords{words: words, module: module})
	}
}

func nativeWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) })
}

// mentions returns the modules that text names.
func (scan *nativeScan) mentions(text string) []string {
	found := map[string]bool{}
	words := nativeWords(text)
	for index, word := range words {
		for _, name := range scan.names[word] {
			if rest := words[index:]; len(rest) >= len(name.words) && slices.Equal(rest[:len(name.words)], name.words) {
				found[name.module] = true
			}
		}
	}
	return sortedKeys(found)
}

func (scan *nativeScan) file(name string) nativeFile {
	if known, seen := scan.found[name]; seen {
		return known
	}
	body, err := scan.root.Read(name)
	// A backslash joins two lines, also inside a name.
	text := strings.NewReplacer("\\\r\n", "", "\\\n", "", "\\\r", "").Replace(string(body))
	file := nativeFile{modules: scan.mentions(text), ok: err == nil && !macroIncludePattern.MatchString(text)}
	names := importedNames(text)
	for _, match := range includePattern.FindAllStringSubmatch(text, -1) {
		header := match[1] + match[2]
		if framework, _, nested := strings.Cut(header, "/"); nested && match[2] != "" && len(scan.named(header)) == 0 {
			names = append(names, framework)
		} else if generatedHeader(header) {
			names = append(names, header[:len(header)-len("-swift.h")])
		}
		if match[1] != "" {
			file.includes = append(file.includes, `"`+match[1])
		} else {
			file.includes = append(file.includes, match[2])
		}
	}
	file.directives = strings.Join(slices.Concat(names, file.includes), "\n")
	file.imports = file.directives != ""
	file.foreign = slices.ContainsFunc(names, func(name string) bool {
		return !slices.Contains(toolchainModules, name) && len(scan.mentions(name)) == 0
	})
	scan.found[name] = file
	return file
}

// named returns the files of the tree with the base name of a header, whatever
// directory the compiler would take first.
func (scan *nativeScan) named(header string) []string {
	if scan.bases == nil {
		scan.bases = map[string][]string{}
		for _, file := range scan.everyFile {
			base := strings.ToLower(path.Base(file))
			scan.bases[base] = append(scan.bases[base], file)
		}
		for _, link := range scan.links {
			base := strings.ToLower(path.Base(link.path))
			scan.bases[base] = append(scan.bases[base], link.files...)
		}
	}
	return scan.bases[strings.ToLower(header[strings.LastIndexAny(header, `/\`)+1:])]
}

// headers reads every header and module map of the tree: which of them a
// compiler finds depends on its search paths, which this does not follow.
func (scan *nativeScan) headers() nativeFile {
	if scan.tree != nil {
		return *scan.tree
	}
	files := filterPaths(scan.everyFile, headerFile)
	for _, link := range scan.links {
		if headerFile(link.path) {
			files = append(files, link.files...)
		}
	}
	tree := nativeFile{ok: true}
	for _, name := range uniqueSorted(files) {
		file := scan.file(name)
		tree.modules, tree.ok = append(tree.modules, file.modules...), tree.ok && file.ok
		tree.foreign = tree.foreign || file.foreign
	}
	tree.modules = uniqueSorted(tree.modules)
	scan.tree = &tree
	return tree
}

// maps reports whether a module map of the tree names the module.
func (scan *nativeScan) maps(name string) bool {
	words := nativeWords(name)
	return slices.ContainsFunc(scan.everyFile, func(file string) bool {
		if strings.ToLower(path.Ext(file)) != ".modulemap" {
			return false
		}
		body, err := scan.root.Read(file)
		text := nativeWords(string(body))
		return err != nil || slices.ContainsFunc(words, func(word string) bool { return slices.Contains(text, word) })
	})
}

// reached reads the target's own files and the files they include. ok is false
// when one of them is not known: a quoted name that no listed file has, one
// that a macro gives, or one in a directory the walk skips. A name in angle
// brackets that no file has is the SDK's.
func (scan *nativeScan) reached(code nativeCode) nativeFile {
	reached := nativeFile{ok: true}
	var pending []string
	seen := map[string]bool{}
	include := func(header string, required bool) {
		files := scan.named(header)
		if skipsTheWalk(header) || len(files) == 0 && required && !generatedHeader(header) {
			reached.ok = false
		}
		pending = append(pending, files...)
	}
	for _, match := range headerValuePattern.FindAllStringSubmatch(code.settings, -1) {
		include(strings.TrimSpace(match[1]+match[2]), true)
	}
	pending = append(pending, code.files...)
	for len(pending) != 0 {
		name := pending[0]
		pending = pending[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		file := scan.file(name)
		reached.modules = append(reached.modules, file.modules...)
		reached.imports = reached.imports || file.imports
		reached.foreign = reached.foreign || file.foreign
		reached.ok = reached.ok && file.ok
		for _, header := range file.includes {
			quoted, isQuoted := strings.CutPrefix(header, `"`)
			include(quoted, isQuoted)
		}
	}
	return reached
}

// importedNames returns the name after every `import` of Swift text: behind a
// semicolon, a comment, an attribute or a modifier, on the next line, and also
// in a comment or a string, where it only adds an edge (SATS-V0-796).
func importedNames(text string) []string {
	var names []string
	for offset := 0; ; {
		index := strings.Index(text[offset:], "import")
		if index < 0 {
			return names
		}
		start := offset + index
		offset = start + len("import")
		if before, _ := utf8.DecodeLastRuneInString(text[:start]); start != 0 && identifierRune(before) {
			continue
		}
		name, rest := nextIdentifier(text[offset:])
		if rest == text[offset:] {
			// The word goes on, as in `imported`.
			continue
		}
		switch name {
		case "":
			continue
		case "typealias", "struct", "class", "enum", "protocol", "let", "var", "func":
			name, _ = nextIdentifier(rest)
		case "actor", "macro":
			// Both are also names that a module may have.
			names = append(names, name)
			name, _ = nextIdentifier(rest)
		}
		if name != "" {
			names = append(names, name)
		}
	}
}

func identifierRune(char rune) bool {
	return char == '_' || unicode.IsLetter(char) || unicode.IsDigit(char) || unicode.IsMark(char)
}

// nextIdentifier returns the identifier after white space, comments and a
// backquote, and the text behind it. A NUL is white space to Swift. Without
// anything between, text goes on with the word before it, and comes back whole.
func nextIdentifier(text string) (string, string) {
	rest := text
	for {
		trimmed := strings.TrimLeftFunc(rest, func(char rune) bool { return unicode.IsSpace(char) || strings.ContainsRune("`\ufeff\x00", char) })
		switch {
		case strings.HasPrefix(trimmed, "//"):
			end := strings.IndexAny(trimmed, "\r\n")
			if end < 0 {
				return "", ""
			}
			trimmed = trimmed[end:]
		case strings.HasPrefix(trimmed, "/*"):
			trimmed = trimmed[commentEnd(trimmed):]
		}
		if trimmed == rest {
			break
		}
		rest = trimmed
	}
	if len(rest) == len(text) {
		return "", text
	}
	end := strings.IndexFunc(rest, func(char rune) bool { return !identifierRune(char) })
	if end < 0 {
		end = len(rest)
	}
	return rest[:end], rest[end:]
}

// commentEnd returns the length of the block comment text starts with. Swift
// nests them.
func commentEnd(text string) int {
	depth := 0
	for index := 0; index < len(text); {
		switch {
		case strings.HasPrefix(text[index:], "/*"):
			depth, index = depth+1, index+2
		case strings.HasPrefix(text[index:], "*/"):
			if depth, index = depth-1, index+2; depth == 0 {
				return index
			}
		default:
			index++
		}
	}
	return len(text)
}
