// SPDX-License-Identifier: Apache-2.0
package python

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// CTI-V1-012: TestFiles resolves every planned unit to the test files the
// provider gave it, including a module and a package that share one unit.
func TestCTIV1012TestFilesMatchPlannedUnits(t *testing.T) {
	root := t.TempDir()
	files := []string{"conftest.py", "pkg/__init__.py", "pkg/mod.py", "pkg/mod_test.py", "tests/__init__.py", "tests/conftest.py", "tests/unit.py", "tests/unit/__init__.py", "tests/unit/test_a.py"}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, f), []byte("X = 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	graph, err := affected.Build(context.Background(), root, Language{})
	if err != nil {
		t.Fatal(err)
	}
	resolved := TestFiles(append(slices.Clone(files), "README.md"))
	planned := map[string][]string{}
	for _, s := range affected.Select(graph, files).Selected {
		planned[s.UnitID] = s.Tests
	}
	if len(planned) == 0 || !reflect.DeepEqual(planned, resolved) {
		t.Errorf("planned units hold %v, TestFiles gives %v", planned, resolved)
	}
	if got := resolved["python:tests.unit"]; len(got) != 2 {
		t.Errorf("a shared unit holds %v", got)
	}
}
