package linecov

import (
	"os"
	"path/filepath"
	"testing"
)

// TestModulePathReadsTheDeclaredPath: ModulePath gives the path the go tool
// reads, decoding a quoted one.
func TestModulePathReadsTheDeclaredPath(t *testing.T) {
	t.Parallel()
	for content, want := range map[string]string{
		"module example.com/m\n":                  "example.com/m",
		"module example.com/m // note\n":          "example.com/m",
		"module \"example.com/m\"// note\n":       "example.com/m",
		"module \"example.com/esc\\x61ped\"\n":    "example.com/escaped",
		"module (\n\texample.com/m\n)\n":          "example.com/m",
		"// module example.com/no\n\ngo 1.27.0\n": "",
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ModulePath(root)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("ModulePath(%q) = %q, %v, want %q", content, got, err, want)
		}
	}
}
