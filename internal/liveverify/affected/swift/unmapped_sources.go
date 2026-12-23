// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// UnmappedSourcesPath is the repository's declaration of what its `.swift`
// files outside every target read (SATS-V0-772).
const UnmappedSourcesPath = ".corvint/swift-unmapped-sources.json"

// UnmappedSourcesProfile is that declaration's closed profile name.
const UnmappedSourcesProfile = "corvint-swift-unmapped-sources/0"

// FrontierUnmappedDeclaration prefixes the plugin-wide entry of a refused
// declaration, suffixed with the defect. FrontierUnmappedSource stays beside
// it, so a refused declaration narrows nothing.
const FrontierUnmappedDeclaration = "swift:unmapped-declaration-refused"

const (
	maxUnmappedDeclarationBytes   = 64 << 10
	maxUnmappedDeclarationEntries = 256
	maxUnmappedDeclarationText    = 512
)

type unmappedDeclaration struct {
	Profile     string              `json:"profile"`
	Directories []unmappedDirectory `json:"directories"`
}

type unmappedDirectory struct {
	Directory string   `json:"directory"`
	Reads     []string `json:"reads"`
	Command   string   `json:"command"`
	Reason    string   `json:"reason"`
}

// declaredDirectories turns the declaration into one unit per entry and marks
// the unmapped files no entry covers with the plugin-wide entry
// (SATS-V0-772, SATS-V0-773). modules maps a module name to its unit ids. Any
// defect refuses the whole declaration, which leaves every file uncovered.
func declaredDirectories(root *affected.Source, unmapped []string, modules map[string][]string, frontier map[string]bool) []affected.Unit {
	if len(unmapped) == 0 {
		return nil
	}
	units, uncovered, defect := readUnmappedDeclaration(root, unmapped, modules)
	if defect != "" {
		frontier[FrontierUnmappedDeclaration+":"+defect] = true
	}
	if defect != "" || uncovered {
		frontier[FrontierUnmappedSource] = true
	}
	return units
}

// readUnmappedDeclaration returns the units of an accepted declaration and
// whether it leaves an unmapped file uncovered, or the defect that refuses
// it. A defect is a fixed text with an entry's position: the refused input is
// never repeated.
func readUnmappedDeclaration(root *affected.Source, unmapped []string, modules map[string][]string) ([]affected.Unit, bool, string) {
	body, err := root.ReadBounded(UnmappedSourcesPath, maxUnmappedDeclarationBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, ""
	}
	if err != nil {
		return nil, true, "unreadable file"
	}
	var declared unmappedDeclaration
	if err := json.UnmarshalRead(bytes.NewReader(body), &declared, json.RejectUnknownMembers(true)); err != nil {
		return nil, true, "malformed file"
	}
	if declared.Profile != UnmappedSourcesProfile {
		return nil, true, "unknown profile"
	}
	if len(declared.Directories) == 0 || len(declared.Directories) > maxUnmappedDeclarationEntries {
		return nil, true, "entry count"
	}
	covered := map[string]bool{}
	units := make([]affected.Unit, 0, len(declared.Directories))
	previous := ""
	for index, entry := range declared.Directories {
		refuse := func(defect string) ([]affected.Unit, bool, string) {
			return nil, true, fmt.Sprintf("directories[%d]: %s", index, defect)
		}
		if !validUnmappedDirectory(entry.Directory) {
			return refuse("invalid directory")
		}
		// Every path below a directory sorts right after it, so a nested
		// entry always follows the entry that contains it.
		if entry.Directory <= previous || previous != "" && strings.HasPrefix(entry.Directory, previous) {
			return refuse("unsorted or nested directory")
		}
		previous = entry.Directory
		if !validDeclarationText(entry.Command) || !validDeclarationText(entry.Reason) {
			return refuse("invalid command or reason")
		}
		imports := map[string]bool{}
		reads := make(map[string]bool, len(entry.Reads))
		last := ""
		for _, module := range entry.Reads {
			if module <= last {
				return refuse("unsorted or empty module name")
			}
			last = module
			if len(modules[module]) == 0 {
				return refuse("unknown module")
			}
			reads[module] = true
			for _, id := range modules[module] {
				imports[id] = true
			}
		}
		if len(reads) == 0 {
			return refuse("no module")
		}
		files := filterPaths(unmapped, func(file string) bool {
			return strings.HasPrefix(file, entry.Directory) && !packageManifestName(path.Base(file))
		})
		if len(files) == 0 {
			return refuse("covers no unmapped file")
		}
		for _, file := range files {
			covered[file] = true
			text, err := root.Read(file)
			if err != nil {
				return refuse("unreadable source")
			}
			if defect := importDefect(string(text), imports, modules); defect != "" {
				return refuse(defect)
			}
		}
		units = append(units, affected.Unit{
			ID:       "swift:unmapped:" + entry.Directory,
			Imports:  sortedKeys(imports),
			Frontier: []string{FrontierUnmappedSource + ":" + entry.Directory + ":check=" + entry.Command},
			// The unit owns no path: a changed file of the directory keeps its
			// own unknown, and the token only makes the entry bear as well.
			PathTokens: files,
		})
	}
	return units, len(covered) != len(unmapped), ""
}

func validUnmappedDirectory(directory string) bool {
	return strings.HasSuffix(directory, "/") && affected.ValidReadScopeEntry(directory) &&
		!strings.HasPrefix(directory, ".corvint/") && printable(directory)
}

func validDeclarationText(text string) bool {
	return strings.TrimSpace(text) != "" && len(text) <= maxUnmappedDeclarationText && printable(text)
}

func printable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(char rune) bool {
		return char == '`' || !unicode.IsPrint(char)
	})
}

// packageManifestName reports a SwiftPM manifest, version-specific ones
// included. The plugin does not parse the latter, so no entry may cover one.
func packageManifestName(name string) bool {
	return name == "Package.swift" || strings.HasPrefix(name, "Package@swift-")
}

var (
	// importStatement matches a line that is one whole import declaration and
	// captures its module. A backquoted name keeps its quotes.
	importStatement = regexp.MustCompile(`^(?:.*\*/)?\s*(?:@[A-Za-z_][A-Za-z0-9_]*(?:\(.*?\))?[ \t]+)*` +
		`(?:(?:private|fileprivate|internal|package|public|open)[ \t]+)?import[ \t]+` +
		`(?:(?:typealias|struct|class|enum|protocol|let|var|func|actor|macro)[ \t]+)?` +
		`(` + importName + `)(?:\.` + importName + `)*[ \t]*(?://.*|/\*.*)?$`)
	// importOpening matches a line that starts as an import declaration, after
	// a comment, attributes or modifiers.
	importOpening = regexp.MustCompile(`^(?:.*\*/)?\s*(?:@.*\s)?(?:[a-z]+(?:\([a-z]+\))?\s+)*import(?:[^\p{L}\p{N}_]|$)`)
	// importKeyword matches the word in code where it is no member name and no
	// quoted identifier, wherever it stands on the line.
	importKeyword = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_.\x60])import(?:[^\p{L}\p{N}_\x60:]|$)`)
)

// importName is a Swift identifier, backquoted or not.
const importName = `(?:[\p{L}_][\p{L}\p{N}_]*|\x60[^\x60]+\x60)`

// importDefect returns why text cannot stand under reads: it imports a module
// with a unit that covered lacks, or holds an import this cannot read whole. It
// reads the raw and the masked text, each statement of a `;` line on its own,
// so neither a quote the mask misreads nor a comment hides an import.
func importDefect(text string, covered map[string]bool, modules map[string][]string) string {
	lines := func(text string) []string {
		return strings.FieldsFunc(text, func(char rune) bool { return char == ';' || char == '\n' || char == '\r' })
	}
	defect := ""
	check := func(line string) {
		match := importStatement.FindStringSubmatch(line)
		if match == nil {
			defect = "unreadable import"
			return
		}
		for module, units := range modules {
			if moduleIdentifier(module) == moduleIdentifier(strings.Trim(match[1], "`")) &&
				slices.ContainsFunc(units, func(id string) bool { return !covered[id] }) {
				defect = "undeclared import"
			}
		}
	}
	for _, line := range lines(text) {
		if defect == "" && importOpening.MatchString(line) {
			check(line)
		}
	}
	for _, line := range lines(swiftCodeMask(text)) {
		if defect == "" && importKeyword.MatchString(line) {
			check(line)
		}
	}
	return defect
}

// moduleIdentifier folds a target name and the name an import uses for it to
// one spelling: SwiftPM replaces each character an identifier cannot hold with
// an underscore and may put one in front.
func moduleIdentifier(name string) string {
	return strings.TrimLeft(strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			return char
		}
		return '_'
	}, name), "_")
}
