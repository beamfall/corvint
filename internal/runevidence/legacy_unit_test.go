// SPDX-License-Identifier: Apache-2.0

package runevidence

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const legacyUnit = "go:example.test/m/internal/items"

// itemsResolver establishes the module example.test/m at commitA only. A test-file unit needs no
// module.
func itemsResolver(commit, unit string) (string, bool) {
	if unit == "typescript:vitest:a.test.ts" {
		return "vitest:a.test.ts", true
	}
	if !strings.HasPrefix(unit, "go:") {
		return "", true
	}
	if commit != commitA {
		return "", false
	}
	if unit == legacyUnit {
		return "go:internal/items", true
	}
	return "", true
}

// CTI-V1-012, RVD-V1-006: a receipt outcome without testId reads as the package-level ID when the
// caller establishes the module at the receipt's commit; otherwise the row keeps the unit, marked
// unresolved, and never a guessed ID.
func TestCTIV1012LegacyReceiptUnitReadsAsPackageID(t *testing.T) {
	plain := receipt(commitA, treeA, legacyUnit+"=PASS")
	dirty := func(paths string) []byte {
		return bytes.Replace(plain, []byte(`"paths":[]`), []byte(`"paths":[`+paths+`]`), 1)
	}
	for _, tc := range []struct {
		name       string
		data       []byte
		resolve    UnitResolver
		id, unit   string
		unresolved bool
	}{
		{"established module", plain, itemsResolver, "go:internal/items", legacyUnit, false},
		{"no resolver", plain, nil, legacyUnit, "", false},
		{"module not established", receipt(commitB, treeB, legacyUnit+"=PASS"), itemsResolver, legacyUnit, legacyUnit, true},
		{"other module", receipt(commitA, treeA, "go:example.test/other/internal/items=PASS"), itemsResolver,
			"go:example.test/other/internal/items", "go:example.test/other/internal/items", false},
		{"unrelated dirty path", dirty(`{"path":"internal/items/a.go","digest":"d"}`), itemsResolver, "go:internal/items", legacyUnit, false},
		{"dirty go.mod", dirty(`{"path":"go.mod","digest":"d"}`), itemsResolver, legacyUnit, legacyUnit, true},
		{"dirty nested go.mod", dirty(`{"path":"internal/items/go.mod","digest":"d"}`), itemsResolver, legacyUnit, legacyUnit, true},
		{"unreadable dirty path", dirty(`7`), itemsResolver, legacyUnit, legacyUnit, true},
		{"receipt testId wins", bytes.Replace(plain, []byte(`"unit":`), []byte(`"testId":"go:elsewhere","unit":`), 1), itemsResolver, "go:elsewhere", "", false},
		{"test-file unit", receipt(commitB, treeB, "typescript:vitest:a.test.ts=PASS"), itemsResolver, "vitest:a.test.ts", "", false},
		{"test-file unit, dirty go.mod", bytes.Replace(receipt(commitA, treeA, "typescript:vitest:a.test.ts=PASS"), []byte(`"paths":[]`), []byte(`"paths":[{"path":"go.mod","digest":"d"}]`), 1),
			itemsResolver, "vitest:a.test.ts", "", false},
		{"unit without an ID", receipt(commitB, treeB, "python:pkg.mod=PASS"), itemsResolver, "python:pkg.mod", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := ParseWith(tc.data, tc.resolve)
			if err != nil || len(parsed.Rows) != 1 {
				t.Fatalf("%+v %v", parsed, err)
			}
			if row := parsed.Rows[0]; row.TestID != tc.id || row.Unit != tc.unit || row.Unresolved != tc.unresolved {
				t.Fatalf("row %q unit %q unresolved %v, want %q %q %v", row.TestID, row.Unit, row.Unresolved, tc.id, tc.unit, tc.unresolved)
			}
		})
	}
}

// RVD-V1-001, RVD-V1-010: resolution happens on read. The stored bytes and the log keep the unit the
// receipt named, and a skipped record carries the commit its names are read at.
func TestRVDV1010ResolvedReadLeavesStoreAndNamesCorruptCommit(t *testing.T) {
	store := Store{Dir: Locate(t.TempDir()), ResolveUnit: itemsResolver}
	id, err := store.Append(receipt(commitA, treeA, legacyUnit+"=PASS"))
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(store.Dir, "log.jsonl"))
	if err != nil || !strings.Contains(string(log), legacyUnit) {
		t.Fatalf("log %s %v", log, err)
	}
	snapshot, err := store.Read()
	if err != nil || len(snapshot.Records) != 1 || snapshot.Records[0].Rows[0].TestID != "go:internal/items" ||
		snapshot.Records[0].Entry.Tests[0] != legacyUnit {
		t.Fatalf("%+v %v", snapshot, err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, recordsDir, id+".json"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, err = store.Read()
	if err != nil || len(snapshot.Corrupt) != 1 || snapshot.Corrupt[0].Commit != commitA || snapshot.Corrupt[0].Tests[0] != legacyUnit {
		t.Fatalf("%+v %v", snapshot, err)
	}
}
