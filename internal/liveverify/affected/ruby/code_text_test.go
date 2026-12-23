package ruby

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

func rubyFile(t *testing.T, body string) affected.Result {
	t.Helper()
	root := t.TempDir()
	write(t, root, "lib/shop/cart.rb", "class Cart; end\n")
	write(t, root, "lib/shop/loader.rb", body)
	result, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// loadsCart reports an edge from the loader to lib/shop/cart.rb.
func loadsCart(result affected.Result) bool {
	for _, unit := range result.Units {
		if strings.HasSuffix(unit.ID, "lib/shop/loader") {
			return slices.ContainsFunc(unit.Imports, func(id string) bool { return strings.HasSuffix(id, "lib/shop/cart") })
		}
	}
	return false
}

// TestAFPV0117CommentsAndLiteralsRaiseNoReason: text Ruby cannot run raises no
// load reason, whatever it mentions.
func TestAFPV0117CommentsAndLiteralsRaiseNoReason(t *testing.T) {
	for name, body := range map[string]string{
		"rubocop.rb:17":          "x = 1\n# we have to require RuboCop's version, before rubocop-ast's\n",
		"rubocop.rb:42":          "# rubocop:disable Style/RequireOrder -- ordered by load dependency, not alphabetically\n",
		"config_store.rb:21":     "module A\n  # configuration objects so we only need to load them once.\n  x = 1\nend\n",
		"trailing comment":       "x = 1 # require x; autoload :A, b; $LOAD_PATH\n",
		"load in a comment":      "module A\n  #   require 'shop/cart' if x\n  # require_relative 'gone'\nend\n",
		"block comment":          "=begin\nit's fun to require x\nautoload y\n=end\nx = 1\n",
		"data":                   "x = 1\n__END__\nrequire x\n$LOAD_PATH don't\n",
		"quoted strings":         "a = 'please require x'\nb = \"load it, or $LOAD_PATH, \\\" autoload y\"\n",
		"relative in a string":   "a = \"require_relative 'gone'\"\n",
		"percent literals":       "a = %w[to require x]\nb = %q(don't (load) x)\nc = %(we require x)\nd = %i[a load b]\n",
		"regex":                  "a = /to require x's/\nb = x =~ /load \\/ it/i\nc = %r{autoload x}\n",
		"squiggly heredoc":       "a = <<~TEXT.strip\n  don't require x\n  load y\nTEXT\nb = 1\n",
		"quoted heredoc":         "a = <<-'TEXT'\n  require #{x}\n  TEXT\n",
		"two heredocs":           "f(<<A, <<~B)\nrequire x\nA\n  load y\n  B\n",
		"interpolation":          "a = \"to require #{name} and load #{h[:a] || \"b\"} now\"\n",
		"special variables":      "a = $'\nb = $\"\nc = 'to require x'\n",
		"character and ternary":  "a = [?', ?\"]\nb = c ? 'to require x' : \"load y\"\n",
		"division and modulo":    "a = b / 2 # don't require x\nc = d % 3 # don't load x\n",
		"operator names":         "def /(other) = 1\nx = y.inject(:/) # it's to require x\ndef `(command) = 1 # it's to load x\n",
		"byte order and unicode": "a = \"é\" # é to require x\n",
	} {
		t.Run(name, func(t *testing.T) {
			if got := allFrontier(rubyFile(t, body)); len(got) != 0 {
				t.Fatalf("frontier = %v, want none", got)
			}
		})
	}
}

// TestAFPV0118LoadsStayFlagged: text that can load a file keeps
// ruby:dynamic-load.
func TestAFPV0118LoadsStayFlagged(t *testing.T) {
	for name, body := range map[string]string{
		"computed":                       "require name\n",
		"after a string":                 "a = 'b # c'; require name\n",
		"after an apostrophe":            "# don't\nrequire name # it's\n",
		"beside a comment that loads":    "require name # not require 'shop/cart'\n",
		"interpolated path":              "require \"shop/#{name}\"\n",
		"interpolated code":              "a = \"x #{require name} y\"\n",
		"nested interpolation":           "a = \"#{\"#{load(name)}\"}\"\n",
		"heredoc interpolation":          "a = <<~TEXT\n  x #{require name}\nTEXT\n",
		"after a heredoc":                "a = <<~TEXT\n  don't\nTEXT\nrequire name\n",
		"after a heredoc with a comment": "a = <<~TEXT # don't\n  \"\nTEXT\nrequire name\n",
		"after a block comment":          "=begin\ndon't\n=end\nrequire name\n",
		"after a regex":                  "a = b.split(/['\"]/)\nrequire name\n",
		"after a percent literal":        "a = %w[' \"]\nrequire name\n",
		"after a character":              "a = ?'\nrequire name\n",
		"after special variables":        "a = $'\nrequire name\n",
		"load path":                      "$LOAD_PATH.unshift(x)\n",
		"short load path":                "$:.unshift(File.expand_path('.'))\n",
		"private require":                "Kernel.send(:require, name)\n",
		"evaluated string":               "eval('require name')\n",
		"evaluated heredoc":              "Foo.class_eval <<~CODE\n  require name\nCODE\n",
		"template":                       "ERB.new('<% require name %>').result\n",
		"shell command":                  "a = `ruby -e 'require name'`\nb = %x(ruby -e 'load name')\n",
		"string over two lines":          "a = 'x\nrequire name\n'\n",
		"unclosed string":                "a = 'x\nrequire name\n",
		"unclear regex":                  "a.should match /it's/ # '\nrequire name\n",
		"unclear heredoc":                "a = b<<TEXT\nrequire name\nTEXT\n",
		"shift is no heredoc":            "a = items <<Widget\nrequire name\n",
		"setting by name":                "config.send(\"autoload_paths\")\n",
	} {
		t.Run(name, func(t *testing.T) {
			if result := rubyFile(t, body); !raised(result, FrontierDynamicLoad) {
				t.Fatalf("frontier = %v, want %s", allFrontier(result), FrontierDynamicLoad)
			}
		})
	}
}

// TestAFPV0119AutoloadOfAProjectFileIsAnEdge: autoload with a constant path
// that names a project file is an edge; any other autoload stays flagged.
func TestAFPV0119AutoloadOfAProjectFileIsAnEdge(t *testing.T) {
	for name, body := range map[string]string{
		"rubocop server_command.rb": "module A\n  autoload :Cart, 'shop/cart'\nend\n",
		"double quotes and comment": "autoload :Cart, \"shop/cart\" # it's lazy\n",
		"parentheses":               "autoload(:Cart, 'shop/cart.rb')\n",
	} {
		if result := rubyFile(t, body); !loadsCart(result) || len(allFrontier(result)) != 0 {
			t.Errorf("%s: edge %v, frontier %v; want the edge and no reason", name, loadsCart(result), allFrontier(result))
		}
	}
	for name, body := range map[string]string{
		"unresolved":        "autoload :Cart, 'shop/gone'\n",
		"no path":           "autoload :Cart\n",
		"computed path":     "autoload :Cart, path\n",
		"interpolated path": "autoload :Cart, \"shop/#{name}\"\n",
		"joined path":       "autoload :Cart, 'shop/' + 'cart'\n",
		"computed name":     "autoload name, 'shop/cart'\n",
		"working directory": "autoload :Cart, './shop/cart'\n",
		"absolute path":     "autoload :Cart, '/shop/cart'\n",
		"modifier":          "autoload :Cart, 'shop/cart' if x\n",
		"receiver":          "Other.autoload :Cart, 'shop/cart'\n",
		"open list":         "autoload :Cart,\n  'shop/cart'\n",
	} {
		result := rubyFile(t, body)
		if got := allFrontier(result); !slices.Contains(got, FrontierDynamicLoad+":lib/shop/loader.rb:1") {
			t.Errorf("%s: frontier = %v, want the located %s", name, got, FrontierDynamicLoad)
		}
	}
}

// TestAFPV0117LoadInACommentKeepsItsEdge: a load a comment shows stays an
// edge, and real loads beside it keep their reason.
func TestAFPV0117LoadInACommentKeepsItsEdge(t *testing.T) {
	result := rubyFile(t, "# require 'shop/cart'\n")
	if !loadsCart(result) || len(allFrontier(result)) != 0 {
		t.Fatalf("edge %v, frontier %v", loadsCart(result), allFrontier(result))
	}
	result = rubyFile(t, "require 'shop/cart' if x # require 'shop/cart'\n")
	if want := FrontierConditionalLoad + ":lib/shop/loader.rb:1"; !loadsCart(result) || !slices.Contains(allFrontier(result), want) {
		t.Fatalf("edge %v, frontier %v, want %s", loadsCart(result), allFrontier(result), want)
	}
}

// TestAFPV0117LoadTextKeepsItsPlace: blanking moves no byte and no line end.
func TestAFPV0117LoadTextKeepsItsPlace(t *testing.T) {
	body := "a = 'é' # é\r\nb = <<~T\r\n  x #{c}\r\nT\r\nd = 1\r\n"
	text := readLoadText(body)
	for _, got := range []string{text.code, text.plain} {
		if len(got) != len(body) || strings.Count(got, "\n") != strings.Count(body, "\n") || strings.Index(got, "d = 1") != strings.Index(body, "d = 1") {
			t.Fatalf("text = %q", got)
		}
	}
	if strings.Contains(text.code, "x") || !strings.Contains(text.code, "c") || !strings.Contains(text.plain, "x #{c}") {
		t.Fatalf("code = %q, plain = %q", text.code, text.plain)
	}
}
