// SPDX-License-Identifier: Apache-2.0

package python

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
	"github.com/Beamfall/corvint/internal/liveverify/affected/shell"
)

// TestAFPV0884LaunchesAreFollowed: a change to a program reached through any
// number of launched files selects the test that launches the first one, also
// when the launches form a cycle (AFP-V0-884). The last file of each case is
// the changed one.
func TestAFPV0884LaunchesAreFollowed(t *testing.T) {
	type file struct{ name, body string }
	for name, files := range map[string][]file{
		"script":          {{"tool/gen.py", "run(['python', 'lib/y.py'])\n"}, {"lib/y.py", "x = 1\n"}},
		"joined path":     {{"tool/gen.py", "run([python, f'{ROOT}/lib/y.py'])\n"}, {"lib/y.py", "x = 1\n"}},
		"file name alone": {{"tool/gen.py", "run([python, 'y.py'], cwd='lib')\n"}, {"lib/y.py", "x = 1\n"}},
		"container path":  {{"tool/gen.py", "run([python, '/work/lib/y.py'])\n"}, {"lib/y.py", "x = 1\n"}},
		"command text":    {{"tool/gen.py", "os.system('python3 lib/y.py --all')\n"}, {"lib/y.py", "x = 1\n"}},
		"through a helper": {{"tool/gen.py", "from run import launch\nlaunch('lib/y.py')\n"},
			{"tool/run.py", "def launch(name): run([python, name])\n"}, {"lib/y.py", "x = 1\n"}},
		"imported after": {{"tool/gen.py", "run([python, 'tool/two.py'])\n"},
			{"tool/two.py", "import helper\n"}, {"tool/helper.py", "x = 1\n"}},
		"four launches": {{"tool/gen.py", "run([python, 'a/b.py'])\n"}, {"a/b.py", "run([python, 'a/c.py'])\n"},
			{"a/c.py", "run([python, 'a/d.py'])\n"}, {"a/d.py", "run([python, 'a/e.py'])\n"}, {"a/e.py", "x = 1\n"}},
		"cycle": {{"tool/gen.py", "run([python, 'a/b.py'])\n"},
			{"a/b.py", "run([python, 'tool/gen.py', 'a/c.py'])\n"}, {"a/c.py", "run([python, 'a/b.py'])\n"}},
		"module":             {{"tool/gen.py", "run([python, '-m', 'pack.mod'])\n"}, {"pack/mod.py", "x = 1\n"}},
		"module in text":     {{"tool/gen.py", "os.system('python -m pack.mod')\n"}, {"pack/mod.py", "x = 1\n"}},
		"module attached":    {{"tool/gen.py", "run([python, '-mpack.mod'])\n"}, {"pack/mod.py", "x = 1\n"}},
		"module without dot": {{"tool/gen.py", "run([python, '-um', 'mod'])\n"}, {"mod.py", "x = 1\n"}},
		"package":            {{"tool/gen.py", "run([python, '-m', 'pack'])\n"}, {"pack/__main__.py", "x = 1\n"}},
		"package below":      {{"tool/gen.py", "run([python, '-m', 'pack.sub'])\n"}, {"pack/sub/__main__.py", "x = 1\n"}},
		"directory":          {{"tool/gen.py", "run([python, './pack'])\n"}, {"pack/__main__.py", "x = 1\n"}},
		"run_module":         {{"tool/gen.py", "runpy.run_module('mod')\n"}, {"mod.py", "x = 1\n"}},
		"program text":       {{"tool/gen.py", "run([python, '-c', 'import mod; mod.main()'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, from": {{"tool/gen.py", "run([python, '-c', 'from pack import mod; mod.main()'])\n"}, {"pack/mod.py", "x = 1\n"}},
		"program text, from two": {{"tool/gen.py", "run([python, '-c', 'from pack import one as o, mod'])\n"},
			{"pack/mod.py", "x = 1\n"}},
		"program text, brackets": {{"tool/gen.py", "run([python, '-c', 'from pack import (one, mod)'])\n"},
			{"pack/mod.py", "x = 1\n"}},
		"program text, a list": {{"tool/gen.py", "run([python, '-c', 'import sys, mod'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, renamed": {{"tool/gen.py", "run([python, '-c', 'import sys as s, pack.mod as m'])\n"},
			{"pack/mod.py", "x = 1\n"}},
		"program text, lines":            {{"tool/gen.py", "run([python, '-c', 'import sys\\nimport mod'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, star":             {{"tool/gen.py", "run([python, '-c', 'from mod import *; main()'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, star, joined":     {{"tool/gen.py", "run([python, '-c', 'from mod import*'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, joined bracket":   {{"tool/gen.py", "run([python, '-c', 'from mod import(main)'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, f-string":         {{"tool/gen.py", "run([python, '-c', f'from mod import {name}; {name}()'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, percent":          {{"tool/gen.py", "run([python, '-c', 'from mod import %s' % name])\n"}, {"mod.py", "x = 1\n"}},
		"program text, added":            {{"tool/gen.py", "run([python, '-c', 'from mod import ' + name])\n"}, {"mod.py", "x = 1\n"}},
		"program text, next literal":     {{"tool/gen.py", "run([python, '-c', 'from mod import '\n    'main; main()'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, escaped line end": {{"tool/gen.py", "run([python, '-c', 'from mod import (\\n main)'])\n"}, {"mod.py", "x = 1\n"}},
		"program text, comment":          {{"tool/gen.py", "run([python, '-c', '''from mod import ( # c\n    main)'''])\n"}, {"mod.py", "x = 1\n"}},
		"program text, name on the next line": {{"tool/gen.py", "run([python, '-c', 'from pack import (\\n one,\\n mod)'])\n"},
			{"pack/mod.py", "x = 1\n"}},
		"shell script":        {{"tool/gen.py", "run(['bash', 'ci/x.sh'])\n"}, {"ci/x.sh", "echo x\n"}},
		"shell script's":      {{"tool/gen.py", "run(['bash', 'ci/x.sh'])\n"}, {"ci/x.sh", ". ci/lib.sh\n"}, {"ci/lib.sh", "x=1\n"}},
		"script without type": {{"tool/gen.py", "run(['ci/check'])\n"}, {"ci/check", "#!/bin/sh\necho x\n"}},
		"hidden helper":       {{"tool/gen.py", "run([python, '.github/ci/y.py'])\n"}, {".github/ci/y.py", "x = 1\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "tests/test_gen.py", "def test(): run([sys.executable, 'tool/gen.py'])\n")
			write(t, root, "tests/test_other.py", "def test(): pass\n")
			for _, file := range files {
				write(t, root, file.name, file.body)
			}
			graph, err := affected.Build(context.Background(), root, New(), shell.New(), affected.Driver{})
			if err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				got := affected.Select(graph, []string{file.name}).SelectedTests()
				if want := []string{"tests/test_gen.py"}; !slices.Equal(got, want) {
					t.Errorf("%s: selected %q, want %q", file.name, got, want)
				}
			}
		})
	}
}

// TestAFPV0884DeletedProgramSelects: the change deletes the launched file.
func TestAFPV0884DeletedProgramSelects(t *testing.T) {
	selected, _ := selectedFor(t, map[string]string{
		"tests/test_gen.py": "def test(): run([python, 'tool/gen.py'])\n",
		"tool/gen.py":       "run([python, 'lib/y.py'])\n",
	}, "lib/y.py")
	if want := []string{"tests/test_gen.py"}; !slices.Equal(selected, want) {
		t.Fatalf("selected %q, want %q", selected, want)
	}
}

// TestAFPV0884LaunchBoundFailsClosed: a unit that names more programs than
// the bound is linked to every owned file.
func TestAFPV0884LaunchBoundFailsClosed(t *testing.T) {
	previous := maxLaunchedFiles
	maxLaunchedFiles = 3
	defer func() { maxLaunchedFiles = previous }()
	for count, want := range map[int][]string{3: nil, 4: {"tests/test_gen.py"}} {
		files := map[string]string{"tests/test_gen.py": "run([python, 'tool/gen.py'])\n", "far/away.py": "x = 1\n"}
		body := ""
		for index := range count {
			name := fmt.Sprintf("lib/y%d.py", index)
			files[name] = "x = 1\n"
			body += "run([python, '" + name + "'])\n"
		}
		files["tool/gen.py"] = body
		if selected, _ := selectedFor(t, files, "far/away.py"); !slices.Equal(selected, want) {
			t.Errorf("%d programs: selected %q, want %q", count, selected, want)
		}
	}
}

// TestAFPV0884NamesThatLaunchNothing: a data file, an `__init__.py`, a
// file of the same name elsewhere, a module name nothing launches, a Go test
// file without a directory and, where no go command is named, any Go file
// without one add no edge.
func TestAFPV0884NamesThatLaunchNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pack/__init__.py", "import helper\n")
	write(t, root, "helper.py", "x = 1\n")
	write(t, root, "data/in.json", "{}\n")
	write(t, root, "other/main.py", "x = 1\n")
	write(t, root, "other/path_test.go", "package other\n")
	write(t, root, "cmd/x/main.go", "package main\n")
	write(t, root, "tests/test_a.py", "x = ['__init__.py', 'data/in.json', 'cmd/app/main.py', 'helper', 'path_test.go', 'main.go', '/fixture/main.go', 'from helper import x']\n")
	result, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range result.Units {
		if len(unit.Tests) != 0 && (len(unit.Imports) != 0 || len(unit.PathImports) != 0) {
			t.Errorf("%s: imports %q, paths %q", unit.ID, unit.Imports, unit.PathImports)
		}
	}
}

// TestAFPV0884WhatNamesAProgram: a comment and a docstring launch nothing. A
// Go file name without a directory names a program only next to a go command
// or for a file beside the module: Go fixtures use the same names.
func TestAFPV0884WhatNamesAProgram(t *testing.T) {
	const y, command, beside = "lib/y.py", "cmd/x/main.go", "tool/main.go"
	for body, want := range map[string][]string{
		"'''Run lib/y.py.'''\n":                        nil,
		"def f():\n    r'''Run lib/y.py.'''  # doc\n":  nil,
		"# python3 -m lib.y\n":                         nil,
		"'''Run python3 -m y.'''\n":                    nil,
		"'''\n>>> run('lib/y.py')\n'''\n":              {y},
		"run(\n    'lib/y.py'\n)\n":                    {y},
		"run([\n  python,\n  'lib/y.py'\n])\n":         {y},
		"name = \\\n    'lib/y.py'\n":                  {y},
		"name = \\\r\n    'lib/y.py'\r\n":              {y},
		"'lib/y.py'.split()\n":                         {y},
		"'lib/y.py' \\\n  .split()\n":                  {y},
		"x = '('\nrun(\n'lib/y.py'\n)\n":               {y},
		"'''Doc.'''\nrun('lib/y.py')\n":                {y},
		"'unclosed\n'''lib/y.py'''\n":                  {y},
		"run(['go', 'run', 'main.go'], cwd='cmd/x')\n": {command, beside},
		"run([GO, 'build', 'main.go'], cwd=d)\n":       {command, beside},
		"os.system('cd cmd/x && go run main.go')\n":    {command, beside},
		"'''Calls go run.'''\nwrite('main.go', '')\n":  {beside},
		"write('main.go', '')\n":                       {beside},
		"launch('cmd/x/main.go')\n":                    {command},
		"open('file:///fixture/main.go')\n":            {beside},
	} {
		root := t.TempDir()
		write(t, root, y, "x = 1\n")
		write(t, root, command, "package main\n")
		write(t, root, beside, "package main\n")
		write(t, root, "tool/gen.py", body)
		result, err := New().Units(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		for _, unit := range result.Units {
			if unit.ID == "python:tool.gen" && !slices.Equal(unit.PathImports, want) {
				t.Errorf("%q: paths %q, want %q", body, unit.PathImports, want)
			}
		}
	}
}
