// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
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
			if importsUndeclared(string(text), reads, modules) {
				return refuse("undeclared import")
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

// importsUndeclared reports whether text imports a module of the repository
// that reads omits. It reads the raw and the masked text, each statement of a
// `;` line on its own, so neither a quote the mask misreads nor a leading
// comment hides an import.
func importsUndeclared(text string, reads map[string]bool, modules map[string][]string) bool {
	split := strings.ReplaceAll(text+"\n"+swiftCodeMask(text), ";", "\n")
	for _, match := range importPattern.FindAllStringSubmatch(split, -1) {
		for module := range modules {
			if !reads[module] && moduleIdentifier(module) == match[1] {
				return true
			}
		}
	}
	return false
}

// moduleIdentifier is the name an import uses for a target name: SwiftPM
// replaces each character an identifier cannot hold with an underscore.
func moduleIdentifier(name string) string {
	return strings.Map(func(char rune) rune {
		if char < utf8.RuneSelf && !identifierByte(byte(char)) {
			return '_'
		}
		return char
	}, name)
}
