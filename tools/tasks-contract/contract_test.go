// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Beamfall/corvint/internal/testsupport"
)

func TestMain(m *testing.M) {
	testsupport.IsolateGit()
	os.Exit(m.Run())
}

func vendoredContract(t *testing.T) contract {
	t.Helper()
	c, err := loadContract(vendored())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestTINV1004VendoredContractHolds is the shared fixture check on this side of the contract.
func TestTINV1004VendoredContractHolds(t *testing.T) {
	c := vendoredContract(t)
	if len(c.pin.Files) < 3 || c.pin.Repository != "beamfall/corvint-tasks" {
		t.Fatalf("pin: %+v", c.pin)
	}
	if !listed(c.commands, "receipt put") || !listed(c.commands, "receipt audit") {
		t.Fatalf("the I1 commands are not listed: %+v", c.commands)
	}
}

// contractCopy is the vendored contract as files a test may change.
type contractCopy struct {
	t *testing.T
	fstest.MapFS
}

func copyContract(t *testing.T) contractCopy {
	t.Helper()
	files := contractCopy{t, fstest.MapFS{}}
	entries, err := fs.ReadDir(vendored(), ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		raw, err := fs.ReadFile(vendored(), e.Name())
		if err != nil {
			t.Fatal(err)
		}
		files.MapFS[e.Name()] = &fstest.MapFile{Data: raw}
	}
	return files
}

// replace changes the first old in a file; repin also records the new digest in pin.json.
func (c contractCopy) replace(name, old, new string) {
	c.t.Helper()
	raw := c.MapFS[name].Data
	if !bytes.Contains(raw, []byte(old)) {
		c.t.Fatalf("%s holds no %q", name, old)
	}
	c.MapFS[name] = &fstest.MapFile{Data: bytes.Replace(raw, []byte(old), []byte(new), 1)}
}

func (c contractCopy) repin(name, old, new string) {
	c.t.Helper()
	before := digest(c.MapFS[name].Data)
	c.replace(name, old, new)
	c.replace(pinFile, before, digest(c.MapFS[name].Data))
}

// drop removes a file and its pin.
func (c contractCopy) drop(name string) {
	c.t.Helper()
	var pin map[string]any
	if err := json.Unmarshal(c.MapFS[pinFile].Data, &pin); err != nil {
		c.t.Fatal(err)
	}
	var kept []any
	for _, f := range pin["files"].([]any) {
		if f.(map[string]any)["file"] != name {
			kept = append(kept, f)
		}
	}
	pin["files"] = kept
	raw, err := json.Marshal(pin)
	if err != nil {
		c.t.Fatal(err)
	}
	delete(c.MapFS, name)
	c.MapFS[pinFile] = &fstest.MapFile{Data: raw}
}

// empty removes every case of one fixture list and records the new digest in pin.json.
func (c contractCopy) empty(member string) {
	c.t.Helper()
	var fixture map[string]json.RawMessage
	if err := json.Unmarshal(c.MapFS[fixtureFile].Data, &fixture); err != nil || fixture[member] == nil {
		c.t.Fatalf("the fixture holds no list %q: %v", member, err)
	}
	fixture[member] = json.RawMessage("[]")
	raw, err := json.Marshal(fixture)
	if err != nil {
		c.t.Fatal(err)
	}
	before := digest(c.MapFS[fixtureFile].Data)
	c.MapFS[fixtureFile] = &fstest.MapFile{Data: raw}
	c.replace(pinFile, before, digest(raw))
}

func TestTINV1004DriftIsRefused(t *testing.T) {
	ticket := "taskman-ticket-v1.schema.json"
	for name, test := range map[string]struct {
		change func(contractCopy)
		want   string
	}{
		"changed schema bytes": {func(c contractCopy) { c.replace(ticket, "{", "{ ") }, ticket + ": SHA-256 is"},
		"schema the fixture was not written for": {func(c contractCopy) { c.repin(ticket, "{", "{ ") },
			"the fixture was written for"},
		"missing file":  {func(c contractCopy) { delete(c.MapFS, ticket) }, ticket},
		"unpinned file": {func(c contractCopy) { c.MapFS["extra.json"] = &fstest.MapFile{Data: []byte("{}")} }, "extra.json: not pinned"},
		"no fixture":    {func(c contractCopy) { c.drop(fixtureFile) }, "not pinned"},
		"short commit": {func(c contractCopy) { c.replace(pinFile, `"commit": "`, `"commit": "x`) },
			"a full commit ID"},
		"unknown pin member": {func(c contractCopy) { c.replace(pinFile, `"commit"`, `"note": "", "commit"`) }, "note"},
		"valid document that is refused": {func(c contractCopy) { c.repin(fixtureFile, `"title"`, `"titel"`) },
			"is refused at"},
		"invalid document refused elsewhere": {func(c contractCopy) { c.repin(fixtureFile, `"member": "`, `"member": "other.`) },
			"is not refused at member"},
		"no valid document":       {func(c contractCopy) { c.empty("valid") }, "needs a valid and an invalid document"},
		"no invalid document":     {func(c contractCopy) { c.empty("invalid") }, "needs a valid and an invalid document"},
		"list of another profile": {func(c contractCopy) { c.repin(commandsFile, commandsProfile, "other/1") }, "profile is"},
	} {
		t.Run(name, func(t *testing.T) {
			files := copyContract(t)
			test.change(files)
			if _, err := loadContract(files); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want an error with %q, got %v", test.want, err)
			}
		})
	}
}
