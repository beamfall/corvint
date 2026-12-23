package python

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// raisedReasons are the reasons a one-file repository raises, without sites.
func raisedReasons(t *testing.T, body string) []string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "ns/m.py", body)
	var reasons []string
	for _, entry := range pythonUnits(t, root).Frontier {
		reason := reasonOf(entry)
		if !slices.Contains(reasons, reason) {
			reasons = append(reasons, reason)
		}
	}
	return reasons
}

// reasonOf is entry without its site.
func reasonOf(entry string) string {
	return strings.Join(strings.SplitN(entry, ":", 3)[:2], ":")
}

// clearedText lists the only texts whose reason goes away: comments and
// docstrings.
var clearedText = map[string]string{
	"comment above code":         "import sys\nif sys:\n    # See https://github.com/python/importlib_metadata/issues/535\n    # and replaces importlib.metadata in sys.meta_path so that\n    x = 1\n",
	"trailing comment":           "x = 1  # importlib.import_module(x)\n",
	"comment in brackets":        "x = [\n    1,  # don't importlib\n]\n",
	"comment after a string":     "x = 'a # b'  # importlib\n",
	"comment beside a field":     "x = f\"{', '.join(a['b'])} {n:#x} {{it's}}\"  # importlib\n",
	"comment beside an old name": "import re\nx = re.compile('a')  # importlib\n",
	"comment with CRLF":          "x = 1  # importlib\r\ny = 2\r\n",
	"comment after a coding":     "# -*- coding: UTF-8 -*-\nx = 1  # importlib é\n",
	"one-line docstring":         "\"\"\"Uses importlib and __import__.\"\"\"\n",
	"raw docstring":              "r\"\"\"Uses \\d and importlib.\"\"\"\n",
	"multi-line docstring":       "def f():\n    \"\"\"Load it.\n\n    import heavy\n    from .gone import x\n    importlib.import_module(name)\n    don't import it by hand\n    \"\"\"\n",
	"single-quoted docstring":    "'''\nimportlib\n  import heavy\n'''\n",
	"plugins in a docstring":     "'''\npytest_plugins = names()\n'''\n",
}

// TestAFPV0115CommentsAndDocstringsRaiseNoReason: a comment or docstring
// raises no reason, whatever it mentions.
func TestAFPV0115CommentsAndDocstringsRaiseNoReason(t *testing.T) {
	for name, body := range clearedText {
		t.Run(name, func(t *testing.T) {
			if reasons := raisedReasons(t, body); len(reasons) != 0 {
				t.Fatalf("reasons = %v, want none", reasons)
			}
		})
	}
}

// flaggedText lists texts that keep python:dynamic-import: a load Python runs,
// or text the reader cannot prove to be a comment or docstring.
var flaggedText = map[string]string{
	"poetry application.py:7":    "from contextlib import suppress\nfrom importlib import import_module\nfrom pathlib import Path\n",
	"toolz _build_tlz.py:4":      "import types\nimport toolz\nfrom importlib import import_module\n",
	"toolz _build_tlz.py:5":      "import types\nfrom importlib.machinery import ModuleSpec\n",
	"toolz __init__.py:27":       "def __getattr__(name):\n    if name == \"__version__\":\n        from importlib.metadata import version\n        rv = version(\"toolz\")\n",
	"toolz _signatures.py:19":    "import functools\nimport importlib\n",
	"toolz _signatures.py:231":   "table = dict(\n    __build_class__=[\n        (2, lambda func, name: None, ('metaclass',))],\n    __import__=[\n        (0, lambda name, globals=None: None)],\n)\n",
	"toolz functoolz.py:5":       "from operator import attrgetter, not_\nfrom importlib import import_module\n",
	"call":                       "x = __import__(name)\n",
	"after a string":             "x = \"a # b\"; y = __import__(name)\n",
	"after a docstring":          "\"\"\"doc\n\"\"\"; y = __import__(name)\n",
	"after an apostrophe":        "# don't\ny = __import__(name)  # it's\n",
	"exec of a literal":          "exec(\"import importlib; importlib.import_module(n)\")\n",
	"exec of a variable":         "SRC = '''\nimportlib.import_module(n)\n'''\nexec(SRC)\n",
	"eval":                       "eval(\"__import__('os')\")\n",
	"compile":                    "code = compile(\"importlib.x\", \"f\", \"exec\")\n",
	"exec under another name":    "run = exec\nrun('importlib.x')\n",
	"exec in builtins":           "import builtins\nrun = getattr(builtins, NAME)\nrun('importlib.x')\n",
	"timeit":                     "import timeit\ntimeit.timeit('importlib.x')\n",
	"interpreter":                "shell.runsource('importlib.x')\n",
	"replacement field":          "a = f\"{importlib.import_module(n)}\"\n",
	"nested replacement field":   "a = f\"{f'{__import__(n)}'}\"\n",
	"field across lines":         "a = f'''\n{\n  __import__(n)}\n'''\n",
	"field after escaped braces": "a = f\"{{x}} {__import__(n)}\"\n",
	"loader fetched by name":     "load = getattr(module, \"__import__\")\n",
	"doctest":                    "def f():\n    \"\"\"\n    >>> importlib.import_module(n)\n    \"\"\"\n",
	"unclosed literal":           "x = 'importlib\n",

	// A string that is a value stays, whatever may run it.
	"program text of a command": "cmd = [\n    (\n        \"import sys; \"\n        \"from importlib import import_module; \"\n        f\"sys.argv = {args!r}; \"\n    )\n]\n",
	"data string":               "package.add_dependency(\n    make(\"importlib-resources\", {\"version\": \"*\"})\n)\n",
	"raw and byte strings":      "a = r\"\\\" importlib\"\nb = b'importlib.x'\n",
	"formatted text":            "a = f\"importlib {{importlib}} {name} importlib\"\n",
	"method named compile":      "import re\nP = re.compile(\"importlib\\\\.x\")\n",
	"string after a colon":      "def f(): 'importlib'\n",
	"string after a backslash":  "x = \\\n'importlib'\nrun(x)\n",
	"string in brackets":        "run(\n'__import__(n)'\n)\n",
	"console push":              "import code\ncode.InteractiveConsole().push(\"__import__(n)\")\n",
	"profiler run":              "import cProfile\ncProfile.run(\"__import__(n)\")\n",
	"trace run":                 "import trace\ntrace.Trace().run(\"__import__(n)\")\n",
	"debugger run":              "import bdb\nbdb.Bdb().run(\"__import__(n)\")\n",
	"exec with a suffix":        "six.exec_(\"__import__(n)\")\n",
	"exec of a module table":    "import sys\nsys.modules[\"builtins\"].exec(\"__import__(n)\")\n",
	"exec by subscript":         "vars(table)[\"exec\"](\"__import__(n)\")\n",
	"name resolved by pkgutil":  "import pkgutil\npkgutil.resolve_name(\"importlib:import_module\")(n)\n",
	"name resolved by pydoc":    "import pydoc\npydoc.locate(\"importlib.import_module\")(n)\n",
	"name in a logging table":   "import logging.config\nlogging.config.dictConfig({\"version\": 1, \"handlers\": {\"h\": {\"()\": \"importlib.import_module\", \"name\": N}}})\n",
	"child process":             "import subprocess, sys\nsubprocess.run([sys.executable, \"-c\", \"import importlib; importlib.import_module('m')\"])\n",

	// A docstring stays where code can reach it.
	"exec of the docstring":     "\"\"\"importlib.import_module(n)\"\"\"\nexec(__doc__)\n",
	"push of the docstring":     "\"\"\"importlib.import_module(n)\"\"\"\nconsole.push(__doc__)\n",
	"docstring by function":     "def f():\n    \"\"\"importlib.import_module(n)\"\"\"\nrun(inspect.getdoc(f))\n",
	"docstring by name in text": "def f():\n    \"\"\"importlib.import_module(n)\"\"\"\nrun(getattr(f, \"__doc__\"))\n",
	"docstring by constant":     "def f():\n    \"\"\"importlib.import_module(n)\"\"\"\nrun(f.__code__.co_consts[0])\n",
	"docstring example":         "\"\"\"\n>>> __import__(n)\n\"\"\"\n",
	"formatted docstring":       "f\"\"\"importlib\"\"\"\n",

	// Text whose literals or lines the reader is not certain about stays.
	"quote in a format":          "x = f\"{d:'{__import__(n).W}'}\"\n",
	"apostrophe in a format":     "x = f\"{d:it's {__import__(n).W} o'clock}\"\n",
	"loader by name in a format": "assert f\"{day:'{getattr(__import__(NAME), 'fmt').FMT}'}\"\n",
	"same quote in a field":      "x = f\"{a[\"# \"]}\"; __import__(n)\n",
	"comment in a field":         "x = f'''{a # '''\n}'''; __import__(n) #'''\n",
	"backslash in a field":       "x = f\"{a['\\\"']}\"; __import__(n)\n",
	"lone carriage return":       "# c\r__import__(n)\n",
	"only carriage returns":      "# c\r__import__(n)\rx = 1\r",
	"shift_jis":                  "# -*- coding: shift_jis -*-\nx = [\"\x95\\\", __import__(n)]  # 5\" wide\n",
	"utf-7":                      "# coding: utf-7\n# c+AAo-__import__(n)\n",
	"coding on the second line":  "#!/usr/bin/python\n# vim: set fileencoding=gbk :\n# importlib\n",
	"invalid UTF-8":              "# \xff importlib\n",
	"byte order mark inside":     "x = 1\n\ufeff# importlib\n",
	"NUL":                        "x = 1\n# \x00 importlib\n",
	"unclosed docstring":         "\"\"\"\nimportlib\n",
	"unbalanced bracket":         "x = (\n'''importlib'''\n",
	"backslash inside a line":    "x = 1 \\ # importlib\n",
	"word before a quote":        "x = 1if y else\"a\" # importlib\n",
}

// TestAFPV0116LoadsStayFlagged: everything else that names a loader keeps
// python:dynamic-import, the forms of poetry and toolz among them.
func TestAFPV0116LoadsStayFlagged(t *testing.T) {
	for name, body := range flaggedText {
		t.Run(name, func(t *testing.T) {
			if reasons := raisedReasons(t, body); !slices.Contains(reasons, FrontierDynamicImport) {
				t.Fatalf("reasons = %v, want %s", reasons, FrontierDynamicImport)
			}
		})
	}
}

// TestAFPV0116OnlyListedTextLosesItsReason compares the scan with one that
// blanks nothing, over every listed text: only clearedText loses a reason, no
// reference goes, and a load after any of them is raised on its own line.
func TestAFPV0116OnlyListedTextLosesItsReason(t *testing.T) {
	values := map[string]string{
		"plugins in a value string": "text = '''\npytest_plugins = names()\n'''\n",
		"import in a value string":  "text = '''\n  import heavy\n'''\n",
	}
	for _, table := range []map[string]string{clearedText, flaggedText, values} {
		for name, body := range table {
			_, cleared := clearedText[name]
			before := scanModuleLines("m.py", body, codeText{text: body, code: []byte(body)})
			after := scanModule("m.py", body)
			if len(before.reasons) == 0 {
				t.Errorf("%s: raised nothing before", name)
			}
			for reason := range before.reasons {
				if len(after.reasons[reason]) == 0 && !cleared {
					t.Errorf("%s: %s is gone", name, reason)
				}
			}
			if len(after.refs) != len(before.refs) {
				t.Errorf("%s: %d references, want %d", name, len(after.refs), len(before.refs))
			}
			loaded := scanModule("m.py", body+"\ny = __import__(n)\n")
			if line := strings.Count(body, "\n") + 2; !slices.Contains(loaded.reasons[FrontierDynamicImport], line) {
				t.Errorf("%s: the load on line %d raises nothing: %v", name, line, loaded.reasons)
			}
		}
	}
}

// TestAFPV0116DocstringHidesNoLaterLine: a statement a docstring shows and
// leaves open does not reach the code after the docstring.
func TestAFPV0116DocstringHidesNoLaterLine(t *testing.T) {
	scan := scanModule("m.py", "def f():\n    '''\n    from x import (\n    '''\n    import heavy\n")
	if got := scan.reasons[FrontierConditionalImport]; !slices.Equal(got, []int{5}) {
		t.Errorf("conditional imports on %v, want line 5", got)
	}
	scan = scanModule("m.py", "'''\npytest_plugins = [\n'''\n__import__(n)\n")
	if got := scan.reasons[FrontierDynamicImport]; !slices.Equal(got, []int{4}) {
		t.Errorf("dynamic imports on %v, want line 4", got)
	}
}

// TestAFPV0116ReadingIsLinear: the reader never goes back, so a file near the
// read bound is read at once.
func TestAFPV0116ReadingIsLinear(t *testing.T) {
	for _, unit := range []string{"'a' ", "f'{a}' ", "x = 'a' # b\n", "'''a'''\n", "f\"{x!r:#", "\"\"\"a\n", "[", "        "} {
		start := time.Now()
		readCode(strings.Repeat(unit, 2<<20/len(unit)))
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%q repeated to 2 MiB took %v", unit, took)
		}
	}
}

// TestAFPV0115ImportInADocstringKeepsItsEdge: an import a docstring shows is still
// an edge, and one in code raises its reason beside a docstring that shows the
// same one.
func TestAFPV0115ImportInADocstringKeepsItsEdge(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ns/lib.py", "X = 1\n")
	write(t, root, "ns/m.py", "'''\n  import ns.lib\n'''\n")
	result := pythonUnits(t, root)
	if imports, _ := unitImports(result, "python:ns.m"); !slices.Contains(imports, "python:ns.lib") || len(result.Frontier) != 0 {
		t.Fatalf("imports %v, frontier %v; want the edge and no reason", imports, result.Frontier)
	}
	for _, body := range []string{
		"'''\nfrom .gone import x\n'''\nfrom .gone import x\n",
		"from .gone import x\n'''\nfrom .gone import x\n'''\n",
	} {
		if reasons := raisedReasons(t, body); !slices.Equal(reasons, []string{FrontierRelativeImport}) {
			t.Errorf("%q: reasons = %v, want %s", body, reasons, FrontierRelativeImport)
		}
	}
	if reasons := raisedReasons(t, "'''\ntext '''; import heavy\nif x:\n    import heavy\n"); !slices.Contains(reasons, FrontierConditionalImport) {
		t.Errorf("reasons = %v, want %s", reasons, FrontierConditionalImport)
	}
}

// TestAFPV0115CodeKeepsItsPlace: blanking moves no byte and no line end.
func TestAFPV0115CodeKeepsItsPlace(t *testing.T) {
	text := "'''x\r\ny'''\r\na = 1  # é\r\nb = f\"q{c}\"\n"
	want := "    \r\n    \r\na = 1      \r\nb = f\"q{c}\"\n"
	if code := string(readCode(text).code); code != want {
		t.Fatalf("code = %q, want %q", code, want)
	}
}
