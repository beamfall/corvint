package python

import (
	"slices"
	"strings"
	"testing"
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

// TestAFPV0115CommentsAndStringsRaiseNoReason: text Python cannot run raises
// no reason, whatever it mentions.
func TestAFPV0115CommentsAndStringsRaiseNoReason(t *testing.T) {
	for name, body := range map[string]string{
		"comment above code":        "import sys\nif sys:\n    # See https://github.com/python/importlib_metadata/issues/535\n    # and replaces importlib.metadata in sys.meta_path so that\n    x = 1\n",
		"trailing comment":          "x = 1  # importlib.import_module(x)\n",
		"program text of a command": "cmd = [\n    (\n        \"import sys; \"\n        \"from importlib import import_module; \"\n        f\"sys.argv = {args!r}; \"\n        f\"sys.exit(import_module('{module}').{callable_}())\"\n    )\n]\n",
		"data string":               "package.add_dependency(\n    make(\"importlib-resources\", {\"version\": \"*\", \"markers\": 'python_version < \"3.7\"'})\n)\n",
		"one-line docstring":        "\"\"\"Uses importlib and __import__.\"\"\"\n",
		"multi-line docstring":      "def f():\n    \"\"\"Load it.\n\n    import heavy\n    from .gone import x\n    importlib.import_module(name)\n    don't import it by hand\n    \"\"\"\n",
		"single-quoted docstring":   "'''\nimportlib\n  import heavy\n'''\n",
		"plugins in a string":       "text = '''\npytest_plugins = names()\n'''\n",
		"raw and byte strings":      "a = r\"\\\" importlib\"\nb = b'importlib.x'\nc = rb'''\nimportlib.x\n'''\n",
		"continued string":          "a = 'x \\\n  importlib.y'\n",
		"formatted text":            "a = f\"importlib {{importlib}} {name} importlib\"\n",
		"method named compile":      "import re\nP = re.compile(\"importlib\\\\.x\")\nq = frame.eval(\"importlib + 1\")\n",
	} {
		t.Run(name, func(t *testing.T) {
			if reasons := raisedReasons(t, body); len(reasons) != 0 {
				t.Fatalf("reasons = %v, want none", reasons)
			}
		})
	}
}

// TestAFPV0116LoadsStayFlagged: text that can load a module keeps
// python:dynamic-import, the forms of poetry and toolz among them.
func TestAFPV0116LoadsStayFlagged(t *testing.T) {
	for name, body := range map[string]string{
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
	} {
		t.Run(name, func(t *testing.T) {
			if reasons := raisedReasons(t, body); !slices.Contains(reasons, FrontierDynamicImport) {
				t.Fatalf("reasons = %v, want %s", reasons, FrontierDynamicImport)
			}
		})
	}
}

// TestAFPV0115ImportInAStringKeepsItsEdge: an import a string shows is still
// an edge, and one in code raises its reason beside a string that shows the
// same one.
func TestAFPV0115ImportInAStringKeepsItsEdge(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ns/lib.py", "X = 1\n")
	write(t, root, "ns/m.py", "TEXT = '''\n  import ns.lib\n'''\n")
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
	text := "a = 1  # é\r\nb = '''x\ny''' + f\"q{c}\"\n"
	code := string(readCode(text).code)
	if len(code) != len(text) || strings.Count(code, "\n") != 3 || strings.Index(code, "+") != strings.Index(text, "+") || !strings.Contains(code, "{c}") {
		t.Fatalf("code = %q", code)
	}
}
