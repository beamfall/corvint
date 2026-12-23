// SPDX-License-Identifier: Apache-2.0
package python

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// TestAFPV0880StringLiteralSelectsItsReader: a test that names a tracked data
// file in a string literal is selected when that file changes, whatever form
// the literal takes (AFP-V0-880). The first case has the
// shape of the reported one.
func TestAFPV0880StringLiteralSelectsItsReader(t *testing.T) {
	const costs = ".github/shards/costs.json"
	cases := map[string]struct{ body, dirty string }{
		"shard test":            {"self.assertTrue(m.costs(\".github/shards/costs.json\"))\n", costs},
		"single quotes":         {"open('data/in.json')\n", "data/in.json"},
		"triple quotes":         {"RUN = \"\"\"\ncat data/in.json\n\"\"\"\n", "data/in.json"},
		"raw":                   {"open(r'data/in.json')\n", "data/in.json"},
		"bytes":                 {"open(b'data/in.json')\n", "data/in.json"},
		"f-string":              {"open(f'{root}/data/in.json')\n", "data/in.json"},
		"f-string field":        {"open(f\"{join(root, \"data/in.json\")}\")\n", "data/in.json"},
		"adjacent":              {"open('data/'\n     'in.json')\n", "data/in.json"},
		"adjacent, comment":     {"open('data/'  # it's here\n     'in.json')\n", "data/in.json"},
		"escaped slash":         {"open('data\\x2fin.json')\n", "data/in.json"},
		"octal slash":           {"open('data\\57in.json')\n", "data/in.json"},
		"continued literal":     {"open('data/\\\nin.json')\n", "data/in.json"},
		"file name alone":       {"open(here / 'in.json')\n", "data/in.json"},
		"no extension":          {"open(root / 'Makefile')\n", "Makefile"},
		"relative":              {"open('../data/in.json')\n", "data/in.json"},
		"after a comment":       {"# don't\nopen('data/in.json')\n", "data/in.json"},
		"unterminated":          {"x = 'open\ny = \"data/in.json\"\n", "data/in.json"},
		"conversion":            {"open('%s/data/in.json' % root)\n", "data/in.json"},
		"named conversion":      {"open('%(root)s/in.json' % names)\n", "data/in.json"},
		"conversion prefix":     {"open('%sdata/in.json' % root)\n", "data/in.json"},
		"plain percent":         {"x = '100%data/in.json'\n", "data/in.json"},
		"router brackets":       {"open('web/[id].tsx')\n", "web/[id].tsx"},
		"router group":          {"open(root / 'web/(shop)/$slug.tsx')\n", "web/(shop)/$slug.tsx"},
		"router name alone":     {"open(d / '[...rest].tsx')\n", "web/[...rest].tsx"},
		"deleted by the change": {"open('data/gone.json')\n", "data/gone.json"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			selected, plan := selectedFor(t, map[string]string{
				".github/macos/shard_test.py": test.body, //corvint:fixture-path
				"unrelated_test.py":           "x = 'other/file.json'\n",
				costs:                         "{}\n",
				"data/in.json":                "{}\n",
				"Makefile":                    "all:\n",
			}, test.dirty)
			if want := []string{".github/macos/shard_test.py"}; !slices.Equal(selected, want) { //corvint:fixture-path
				t.Fatalf("selected %q, want %q", selected, want)
			}
			if kind := plan.Selected[0].Witness.Kind; kind != affected.WitnessPathLiteralReader {
				t.Fatalf("witness %q, want %q", kind, affected.WitnessPathLiteralReader)
			}
			// A literal reader removes no unknown: the file may have others.
			if !hasUnknown(plan, affected.UnknownUnownedDirtyPath, "") {
				t.Fatalf("plan lost %s: %+v", affected.UnknownUnownedDirtyPath, plan.Unknown)
			}
		})
	}
}

// TestAFPV0881OnlyAFileNameIsARead: a comment, code, a word that names no
// file, and a literal that names only a directory are no read (AFP-V0-881),
// and the changed path keeps its unknown.
func TestAFPV0881OnlyAFileNameIsARead(t *testing.T) {
	for name, body := range map[string]string{
		"comment":            "# open('data/in.json')\nx = 1\n",
		"code":               "x = data/in_json\n",
		"directory":          "walk('data/sets')\n",
		"directory, slash":   "walk('data/sets/')\n",
		"unlisted directory": "walk('.hidden/sets/')\n",
		"part of a name":     "x = 'data'\n",
		"number":             "x = '1.5'\n",
		"conversion letter":  "x = 'import \"%s/i\"' % module\n",
	} {
		t.Run(name, func(t *testing.T) {
			for _, dirty := range []string{"data/sets/in.json", "data/in.json"} {
				selected, plan := selectedFor(t, map[string]string{
					"a_test.py":         body,
					"data/in.json":      "{}\n",
					"data/sets/in.json": "{}\n",
				}, dirty)
				if len(selected) != 0 || !hasUnknown(plan, affected.UnknownUnownedDirtyPath, "") {
					t.Fatalf("%s: selected %q, unknown %+v", dirty, selected, plan.Unknown)
				}
			}
		})
	}
}

// TestAFPV0881DirectoryAndFileOfOneName: a literal that names a file at one
// depth and a directory at another keeps its token.
func TestAFPV0881DirectoryAndFileOfOneName(t *testing.T) {
	selected, _ := selectedFor(t, map[string]string{
		"a_test.py":         "open(root / 'conf/x.d')\n",
		"conf/x.d/one":      "",
		"sub/conf/x.d":      "",
		"unrelated_test.py": "x = 1\n",
	}, "sub/conf/x.d")
	if want := []string{"a_test.py"}; !slices.Equal(selected, want) {
		t.Fatalf("selected %q, want %q", selected, want)
	}
}

// TestAFPV0880BothFilesOfOneUnitGiveTokens: pkg.py and pkg/__init__.py share a
// unit, and each one's literals count.
func TestAFPV0880BothFilesOfOneUnitGiveTokens(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pkg.py", "x = 'one.json'\n")
	write(t, root, "pkg/__init__.py", "x = 'two.json'\n")
	units := pythonUnits(t, root).Units
	if len(units) != 1 || !slices.Equal(units[0].PathTokens, []string{"one.json", "two.json"}) {
		t.Fatalf("units %+v", units)
	}
}

// TestAFPV0880TokenBoundWidens: a unit over the bound keeps no token and is
// reported as a frontier for any change that does not reach it.
func TestAFPV0880TokenBoundWidens(t *testing.T) {
	defer func(bound int) { maxPathTokens = bound }(maxPathTokens)
	maxPathTokens = 3
	var body strings.Builder
	for index := range 4 {
		fmt.Fprintf(&body, "x = 'f%d.json'\n", index)
	}
	_, plan := selectedFor(t, map[string]string{"a_test.py": body.String(), "other.json": "{}\n"}, "other.json")
	want := affected.Unknown{Reason: affected.UnknownLanguageFrontier, Detail: "python:" + affected.PathTokenBound + ":python:a_test"}
	if !slices.Contains(plan.Unknown, want) {
		t.Fatalf("unknown %+v, want %+v", plan.Unknown, want)
	}
}

// astStrings is run by python3 -I: it reads a JSON list of sources and prints,
// for each, the value of every string and bytes constant ast finds, or null
// for a source this Python refuses.
const astStrings = `import ast, json, sys, warnings
warnings.simplefilter("ignore")
out = []
for source in json.load(sys.stdin):
    try:
        tree = ast.parse(source)
    except SyntaxError:
        out.append(None)
        continue
    out.append([n.value if isinstance(n.value, str) else n.value.decode("latin-1")
                for n in ast.walk(tree)
                if isinstance(n, ast.Constant) and isinstance(n.value, (str, bytes))])
json.dump(out, sys.stdout)
`

// literalCorpus holds inputs where a scanner can lose a literal's end.
var literalCorpus = []string{
	"x = 'a/one.json'; y = \"b/two.json\"\n",
	"x = 'it\\'s a/one.json'; y = 'b/two.json'\n",
	"x = r'a\\'; y = 'b/two.json'\n",
	"x = r'\\' a/one.json'; y = 'b/two.json'\n",
	"x = '''a/one.json ' '' \"\"\" ''' ; y = 'b/two.json'\n",
	"x = \"\"\"a/one.json \\\"\"\"\"; y = 'b/two.json'\n",
	"x = ''; y = \"\"; z = 'b/two.json'\n",
	"x = f'{a}/a/one.json'; y = 'b/two.json'\n",
	"x = f'{{a/one.json}}'; y = 'b/two.json'\n",
	"x = f'{a!r:>{width}}a/one.json'; y = 'b/two.json'\n",
	"x = f\"{d['a/one.json']}\"; y = 'b/two.json'\n",
	"x = f'{d['a/one.json']}'; y = 'b/two.json'\n",
	"x = f'{f'{'a/one.json'}'}'; y = 'b/two.json'\n",
	"x = f'{ {'k': 'a/one.json'}['k'] }'; y = 'b/two.json'\n",
	"x = rf'\\{a}/a/one.json'; y = 'b/two.json'\n",
	"x = f'''{\n  d['a/one.json']  # it's\n}'''; y = 'b/two.json'\n",
	"x = Rb'a/one.json'; y = BR'b/two.json'; z = u'c/three.json'\n",
	"x = 'a/' 'one.json' \\\n  'x'; y = 'b/two.json'\n",
	"x = ('a/'  # it's\n     f'{q}/one.json')\n",
	"x = 'a\\u002fone.json\\tb/two.json\\U0000002ec/three.json\\56d/four.json'\n",
	"x = 'a/\\\none.json'\n",
	"x = if_ if 'a/one.json'else'b/two.json'\n",
	"# it's\nx = 'a/one.json'  # \"\ny = 'b/two.json'\n",
	"def f():\n    '''Read a/one.json.'''\n    return 'b/two.json'\n",
	"x = 'caf\u00e9/one.json'; y = 'b/two.json'\n",
}

// TestAFPV0880LiteralsAgreeWithAst: every path token of every string constant
// Python's own parser finds is one the scan reads (AFP-V0-880).
func TestAFPV0880LiteralsAgreeWithAst(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	input, err := json.Marshal(literalCorpus)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(python, "-I", "-c", astStrings)
	command.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("python3 ast: %v: %s", err, stderr.String())
	}
	var constants [][]string
	if err := json.Unmarshal(output, &constants); err != nil {
		t.Fatal(err)
	}
	compared := 0
	for index, source := range literalCorpus {
		if constants[index] == nil {
			t.Logf("this Python refuses %q", source)
			continue
		}
		compared++
		read := make(map[string]bool)
		literalTokens(source, nil, read)
		for _, constant := range constants[index] {
			for _, token := range pathLexicon.FindAllString(constant, -1) {
				if pathShaped(token) && !read[token] {
					t.Errorf("%q: token %q of constant %q is not read; read %v", source, token, constant, sortedKeys(read))
				}
			}
		}
	}
	// Python before 3.12 refuses the f-strings that reuse their quote.
	if compared < len(literalCorpus)-5 {
		t.Errorf("only %d of %d inputs were compared", compared, len(literalCorpus))
	}
}

// TestAFPV0880LiteralScanTerminates: damaged input neither panics nor hides a
// later literal.
func TestAFPV0880LiteralScanTerminates(t *testing.T) {
	for _, damaged := range []string{
		"'", "\"\"\"", "'\\", "f'{", "f'{'", "f'{a:", "f'{{", "x = '\\x", "x = '\\8'", "x = '\\400'", "#", "'\\N{SOLIDUS}'",
		strings.Repeat("f'{", 5000), strings.Repeat("f'{a:{", 5000),
	} {
		read := make(map[string]bool)
		literalTokens(damaged+"\ny = 'data/in.json'\n", nil, read)
		if !read["data/in.json"] {
			t.Errorf("%.40q hides a later literal: %v", damaged, sortedKeys(read))
		}
		literalTokens(damaged, nil, read)
	}
}

// TestAFPV0882ChangeEvidenceIsPlaced: a unit without tests reads the CEM
// sidecar only when its literals can place it in this repository; a unit with
// tests, and any other file, keep the plain relation (AFP-V0-882).
func TestAFPV0882ChangeEvidenceIsPlaced(t *testing.T) {
	const cem = affected.ChangeEvidencePath
	for name, test := range map[string]struct {
		file, body, dirty string
		reads             bool
	}{
		"harness of other repositories": {"bench/harness.py", "open(repo / '.corvint/change.cem.json')\nx = '/go.mod'\n", cem, false},
		"revision range":                {"bench/harness.py", "run(f'{a}..{b}')\nopen(repo / '.corvint/change.cem.json')\n", cem, false},
		"file name alone":               {"bench/harness.py", "open(repo / 'change.cem.json')\n", cem, false},
		"climbs in the literal":         {"bench/harness.py", "open('../.corvint/change.cem.json')\n", cem, true},
		"climbs in another literal":     {"bench/harness.py", "open(join(here, '..', '.corvint/change.cem.json'))\n", cem, true},
		"at the root":                   {"harness.py", "open('.corvint/change.cem.json')\n", cem, true},
		"unit with tests":               {"bench/harness_test.py", "open('.corvint/change.cem.json')\n", cem, true},
		"another file":                  {"bench/harness.py", "open(repo / 'data/in.json')\n", "data/in.json", true},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, body := range map[string]string{test.file: test.body, cem: "{}\n", "data/in.json": "{}\n"} {
				write(t, root, file, body)
			}
			graph, err := affected.Build(context.Background(), root, New())
			if err != nil {
				t.Fatal(err)
			}
			readers := graph.Readers([]string{test.dirty})
			reads := len(readers) != 0
			if reads != test.reads {
				t.Fatalf("read = %v, want %v; readers %+v", reads, test.reads, readers)
			}
		})
	}
}

// TestAFPV0883LoneNameIsPlaced: a module without tests that nothing imports
// reads a path it names only by file name where its literals can place it; an
// imported module, a module with tests and a literal with a directory keep the
// plain relation (AFP-V0-883).
func TestAFPV0883LoneNameIsPlaced(t *testing.T) {
	const dirty = "integrations/host/README.md"
	for name, test := range map[string]struct {
		files map[string]string
		dirty string
		reads bool
	}{
		"other directory":        {map[string]string{"bench/run.py": "x = 'README.md\\t1:3'\n"}, dirty, false},
		"at the root":            {map[string]string{"bench/run.py": "x = 'README.md\\t1:3'\n"}, "README.md", true},
		"in its own directory":   {map[string]string{"bench/run.py": "open('README.md')\n"}, "bench/README.md", true},
		"directory in the token": {map[string]string{"bench/run.py": "open('host/README.md')\n"}, dirty, true},
		"unit with tests":        {map[string]string{"bench/run_test.py": "open(d + '/README.md')\n"}, dirty, true},
		"imported by a test": {map[string]string{
			"bench/run.py":      "def load(d): return open(d + '/README.md')\n",
			"bench/test_run.py": "import run\n",
		}, dirty, true},
		"run by a make target": {map[string]string{
			"bench/run.py": "x = 'README.md'\n",
			"Makefile":     "docs:\n\tpython3 bench/run.py\n",
		}, dirty, true},
		"built by a make target": {map[string]string{
			"bench/run.py": "x = 'README.md'\n",
			"Makefile":     "vet:\n\tgo vet ./...\n",
		}, dirty, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for _, file := range []string{"README.md", "bench/README.md", dirty} {
				write(t, root, file, "# Title\n")
			}
			for file, body := range test.files {
				write(t, root, file, body)
			}
			graph, err := affected.Build(context.Background(), root, New(), affected.Driver{})
			if err != nil {
				t.Fatal(err)
			}
			readers := graph.Readers([]string{test.dirty})
			if reads := len(readers) != 0; reads != test.reads {
				t.Fatalf("read = %v, want %v; readers %+v", reads, test.reads, readers)
			}
		})
	}
}
