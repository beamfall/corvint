// SPDX-License-Identifier: Apache-2.0
package linecov

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// V1-5647: the window overlay must keep a //go:embed directive directly above
// its var declaration. The Linecov index workflow failed to build
// tools/deadcode-ratchet with "misplaced go:embed directive" when the overlay
// moved the directive away from the var it embeds into.
func TestWindowOverlayKeepsEmbedDirective(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"p.go":     "package p\n\nfunc F() int { return 1 }\n",
		"data.txt": "data\n",
		// The shapes of tools/deadcode-ratchet's tests: a directive closing a
		// doc comment right after the imports, and one below a const's long
		// doc comment.
		"p_test.go": "// SPDX-License-Identifier: Apache-2.0\n\npackage p\n\nimport (\n\t\"embed\"\n\t\"testing\"\n)\n\n" +
			"// The tests read only these embedded fixtures: they never run the\n// analyzer or load the module.\n//\n//go:embed data.txt\nvar fixtures embed.FS\n\n" +
			"// want is the size of data.txt. It changes only in the commit that\n// changes the file; a\n// long comment spans\n// several lines.\nconst want = 5\n\n" +
			"//go:embed data.txt\nvar data []byte\n\n// TestData reads the embedded file.\nfunc TestData(t *testing.T) {\n\tb, _ := fixtures.ReadFile(\"data.txt\")\n\tif len(data) != want || len(b) != want || F() != 1 {\n\t\tt.Fatal(len(data))\n\t}\n}\n",
	})
	overlay, reason, err := windowOverlay(dir, t.TempDir())
	if err != nil || reason != "" {
		t.Fatalf("overlay: %q %v", reason, err)
	}
	raw, err := os.ReadFile(overlay)
	if err != nil {
		t.Fatal(err)
	}
	var mapping struct{ Replace map[string]string }
	if err := json.Unmarshal(raw, &mapping); err != nil {
		t.Fatal(err)
	}
	if len(mapping.Replace) != 1 {
		t.Fatalf("overlay replaces %d files, want 1", len(mapping.Replace))
	}
	for _, path := range mapping.Replace {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, path, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("window source does not parse: %v\n%s", err, src)
		}
		varLines := map[int]bool{}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR {
				varLines[fs.Position(g.Pos()).Line] = true
			}
		}
		directives := 0
		for _, group := range f.Comments {
			for _, c := range group.List {
				if !strings.HasPrefix(c.Text, "//go:embed") {
					continue
				}
				directives++
				if line := fs.Position(c.Pos()).Line; !varLines[line+1] {
					t.Fatalf("//go:embed on line %d is not directly above a var: the directive is misplaced\n%s", line, src)
				}
			}
		}
		if directives != 2 {
			t.Fatalf("window source keeps %d //go:embed directives, want 2\n%s", directives, src)
		}
	}
}
