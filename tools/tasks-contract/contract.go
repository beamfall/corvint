// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

const (
	pinProfile      = "corvint-tasks-contract-pin/1"
	tasksRepository = "beamfall/corvint-tasks"
	fixtureProfile  = "taskman-contract-fixture/1"
	commandsProfile = "taskman-supported-commands/1"

	pinFile      = "pin.json"
	fixtureFile  = "taskman-contract-v1.fixture.json"
	commandsFile = "tasks-supported-commands-v1.json"
)

// schemaIDs are the two schemas of the file contract (TIN-V1-004).
var schemaIDs = []string{"taskman-ticket/1", "taskman-receipt-ref/1"}

//go:embed contract
var embedded embed.FS

// vendored is the copy of the corvint-tasks contract this repository pins. contract/pin.json is the
// only place that names the source commit and the SHA-256 of each file.
func vendored() fs.FS {
	files, err := fs.Sub(embedded, "contract")
	if err != nil {
		panic(err) // the directory is embedded above
	}
	return files
}

type pinnedFile struct {
	File   string `json:"file"`
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
}

type pinDocument struct {
	Profile    string       `json:"profile"`
	Repository string       `json:"repository"`
	Commit     string       `json:"commit"`
	Files      []pinnedFile `json:"files"`
}

type fixtureCase struct {
	Name     string         `json:"name"`
	Schema   string         `json:"schema"`
	Member   string         `json:"member,omitempty"`
	Document jsontext.Value `json:"document"`
}

type fixtureDocument struct {
	Profile     string `json:"profile"`
	Description string `json:"description"`
	Schemas     []struct {
		ID     string `json:"id"`
		File   string `json:"file"`
		SHA256 string `json:"sha256"`
	} `json:"schemas"`
	Valid   []fixtureCase `json:"valid"`
	Invalid []fixtureCase `json:"invalid"`
}

type supportedCommand struct {
	Command   string `json:"command"`
	Arguments string `json:"arguments"`
	Forms     []struct {
		Arguments string `json:"arguments"`
	} `json:"forms"`
}

// flags are the flags the list gives the command.
func (c supportedCommand) flags() []string {
	text := c.Arguments
	for _, form := range c.Forms {
		text += " " + form.Arguments
	}
	return flagName.FindAllString(text, -1)
}

// contract is the verified vendored copy. commands is empty when no list is vendored.
type contract struct {
	pin      pinDocument
	commands []supportedCommand
}

var (
	fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)
	fullDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	flagName   = regexp.MustCompile(`--[a-z][a-z-]*`)
)

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// loadContract verifies the vendored bytes against the pin, the schemas against the fixture that
// names them, and every fixture document against its schema (TIN-V1-004).
func loadContract(files fs.FS) (contract, error) {
	var c contract
	raw, err := fs.ReadFile(files, pinFile)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c.pin, json.RejectUnknownMembers(true)); err != nil {
		return c, fmt.Errorf("%s: %w", pinFile, err)
	}
	if c.pin.Profile != pinProfile || c.pin.Repository != tasksRepository || !fullCommit.MatchString(c.pin.Commit) {
		return c, fmt.Errorf("%s: want profile %s, repository %s and a full commit ID", pinFile, pinProfile, tasksRepository)
	}
	bytesOf, err := pinnedBytes(files, c.pin.Files)
	if err != nil {
		return c, err
	}
	if err := checkFixture(bytesOf); err != nil {
		return c, err
	}
	if raw, ok := bytesOf[commandsFile]; ok {
		c.commands, err = decodeCommands(raw)
	}
	return c, err
}

// pinnedBytes reads every pinned file and refuses a changed, missing or unpinned one.
func pinnedBytes(files fs.FS, pins []pinnedFile) (map[string][]byte, error) {
	bytesOf := map[string][]byte{}
	for _, p := range pins {
		if _, dup := bytesOf[p.File]; dup || p.Source == "" || !fullDigest.MatchString(p.SHA256) {
			return nil, fmt.Errorf("%s: malformed or repeated entry for %q", pinFile, p.File)
		}
		raw, err := fs.ReadFile(files, p.File)
		if err != nil {
			return nil, err
		}
		if got := digest(raw); got != p.SHA256 {
			return nil, fmt.Errorf("%s: SHA-256 is %s, %s pins %s", p.File, got, pinFile, p.SHA256)
		}
		bytesOf[p.File] = raw
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if _, ok := bytesOf[e.Name()]; !ok && e.Name() != pinFile {
			return nil, fmt.Errorf("%s: not pinned in %s", e.Name(), pinFile)
		}
	}
	return bytesOf, nil
}

func checkFixture(bytesOf map[string][]byte) error {
	raw, ok := bytesOf[fixtureFile]
	if !ok {
		return fmt.Errorf("%s: not pinned in %s", fixtureFile, pinFile)
	}
	var fixture fixtureDocument
	if err := json.Unmarshal(raw, &fixture, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%s: %w", fixtureFile, err)
	}
	if fixture.Profile != fixtureProfile {
		return fmt.Errorf("%s: profile is %q, want %s", fixtureFile, fixture.Profile, fixtureProfile)
	}
	schemas := schemaSet{}
	for _, s := range fixture.Schemas {
		raw, ok := bytesOf[s.File]
		if !ok {
			return fmt.Errorf("%s: schema %s names %s, which is not pinned", fixtureFile, s.ID, s.File)
		}
		if got := digest(raw); got != s.SHA256 {
			return fmt.Errorf("%s: SHA-256 is %s, but the fixture was written for %s", s.File, got, s.SHA256)
		}
		if err := schemas.add(s.ID, raw); err != nil {
			return fmt.Errorf("%s: %w", s.File, err)
		}
	}
	for _, id := range schemaIDs {
		if schemas[id] == nil {
			return fmt.Errorf("%s: names no schema %s", fixtureFile, id)
		}
	}
	return checkCases(schemas, fixture)
}

func checkCases(schemas schemaSet, fixture fixtureDocument) error {
	covered := map[string]int{}
	for _, c := range fixture.Valid {
		found, err := schemas.check(c.Schema, c.Document)
		if err != nil {
			return fmt.Errorf("%s: valid document %q: %w", fixtureFile, c.Name, err)
		}
		if len(found) > 0 {
			return fmt.Errorf("%s: valid document %q is refused at %s", fixtureFile, c.Name, found[0])
		}
		covered["valid "+c.Schema]++
	}
	for _, c := range fixture.Invalid {
		found, err := schemas.check(c.Schema, c.Document)
		if err != nil {
			return fmt.Errorf("%s: invalid document %q: %w", fixtureFile, c.Name, err)
		}
		if !slices.ContainsFunc(found, func(v violation) bool { return v.path == c.Member }) {
			return fmt.Errorf("%s: invalid document %q is not refused at member %q; found %v", fixtureFile, c.Name, c.Member, found)
		}
		covered["invalid "+c.Schema]++
	}
	for _, id := range schemaIDs {
		if covered["valid "+id] == 0 || covered["invalid "+id] == 0 {
			return fmt.Errorf("%s: needs a valid and an invalid document for %s", fixtureFile, id)
		}
	}
	return nil
}

func decodeCommands(raw []byte) ([]supportedCommand, error) {
	// Members this check does not use may be added by the owner of the list, so they are not refused.
	var list struct {
		Profile  string             `json:"profile"`
		Commands []supportedCommand `json:"commands"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("%s: %w", commandsFile, err)
	}
	if list.Profile != commandsProfile {
		return nil, fmt.Errorf("%s: profile is %q, want %s", commandsFile, list.Profile, commandsProfile)
	}
	seen := map[string]bool{}
	for _, c := range list.Commands {
		if words := strings.Fields(c.Command); len(words) < 1 || len(words) > 2 || seen[c.Command] {
			return nil, fmt.Errorf("%s: malformed or repeated command %q", commandsFile, c.Command)
		}
		seen[c.Command] = true
	}
	if len(seen) == 0 {
		return nil, errors.New(commandsFile + ": lists no command")
	}
	return list.Commands, nil
}
