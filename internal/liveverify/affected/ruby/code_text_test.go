package ruby

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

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

// clearedText lists the only texts whose reason goes away: comments.
var clearedText = map[string]string{
	"rubocop.rb:17":            "x = 1\n# we have to require RuboCop's version, before rubocop-ast's\n",
	"rubocop.rb:42":            "# rubocop:disable Style/RequireOrder -- ordered by load dependency, not alphabetically\n",
	"config_store.rb:21":       "module A\n  # configuration objects so we only need to load them once.\n  x = 1\nend\n",
	"trailing comment":         "x = 1 # require x; autoload :A, b; $LOAD_PATH\n",
	"load in a comment":        "module A\n  #   require 'shop/cart' if x\n  # require_relative 'gone'\nend\n",
	"beside plain strings":     "a = 'it # is'\nb = \"a \\\" # #{a} b\" # to require x\n",
	"beside special variables": "a = $'\nb = $\"\nc = 1 # to require x\n",
	"beside a conditional":     "b = c.nil? ? 'a' : \"b\" # to require x\n",
	"beside a division":        "a = b / 2 # don't require x\nc = d % 3 # don't load x\n",
	"beside a regex":           "a = b.split(/['\"#]/) # to require x\n",
	"beside a word list":       "a = %w[' \"] # to require x\n",
	"beside heredocs":          "f(<<A, <<~'B') # to require x\n  don't #{a}\nA\n  \"\n  B\nb = 1 # to load x\n",
	"unicode":                  "a = \"é\" # é to require x\n",
	"CRLF":                     "a = 1 # to require x\r\nb = 1\r\n",
	"encoding comment":         "# encoding: UTF-8\n# to require x\n",
}

// TestAFPV0117CommentsRaiseNoReason: a comment raises no load reason, whatever
// it mentions.
func TestAFPV0117CommentsRaiseNoReason(t *testing.T) {
	for name, body := range clearedText {
		t.Run(name, func(t *testing.T) {
			if got := allFrontier(rubyFile(t, body)); len(got) != 0 {
				t.Fatalf("frontier = %v, want none", got)
			}
		})
	}
}

// flaggedText lists texts that keep ruby:dynamic-load: a load Ruby runs, or
// text the reader cannot prove to be a comment.
var flaggedText = map[string]string{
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

	// Text in a literal stays, whatever may run it.
	"quoted strings":          "a = 'please require x'\nb = \"load it, or $LOAD_PATH, \\\" autoload y\"\n",
	"percent literals":        "a = %w[to require x]\nb = %q(don't (load) x)\nc = %(we require x)\nd = %i[a load b]\n",
	"regex":                   "a = /to require x's/\nb = x =~ /load \\/ it/i\nc = %r{autoload x}\n",
	"squiggly heredoc":        "a = <<~TEXT.strip\n  don't require x\n  load y\nTEXT\nb = 1\n",
	"quoted heredoc":          "a = <<-'TEXT'\n  require #{x}\n  TEXT\n",
	"two heredocs":            "f(<<A, <<~B)\nrequire x\nA\n  load y\n  B\n",
	"interpolation":           "a = \"to require #{name} and load #{h[:a] || \"b\"} now\"\n",
	"eval by send":            "send(\"eval\", \"require name\")\n",
	"eval by public_send":     "binding.public_send(\"eval\", \"require name\")\n",
	"settings by a word list": "%w[autoload_paths eager_load_paths].each { |m| config.send(m) << \"x\" }\n",
	"settings by symbol list": "%i[autoload_paths eager_load_paths].each { |m| config.send(m) << \"x\" }\n",
	"setter by name":          "config.send(\"autoload_paths=\", x)\n",
	"setter by quoted symbol": "config.send(:\"autoload_paths=\", x)\n",
	"setter by list of one":   "config.public_send(*%w[autoload_paths=], x)\n",

	// Text the file can read back stays.
	"block comment":           "=begin\nit's fun to require x\nautoload y\n=end\nx = 1\n",
	"evaluated block comment": "=begin\nrequire name\n=end\neval File.read(__FILE__)[/^=begin\\n(.*?)^=end/m, 1]\n",
	"data":                    "x = 1\n__END__\nrequire x\n$LOAD_PATH don't\n",
	"evaluated data":          "eval DATA.read\n__END__\nrequire name\n",
	"template in the data":    "ERB.new(DATA.read).result\n__END__\n<% require name %>\n",

	// Text whose literals the reader is not certain about stays.
	"slash on a continued line":   "x = total \\\n  / count\nrequire name\ny = 4 / 2\n",
	"percent on a continued line": "x = total \\\n  %-2\nrequire name\ny = 4 %-2\n",
	"slash as a symbol":           "z = :/.to_proc\nrequire name\ny = 4 / 2\n",
	"slash as a method name":      "def /(other) = 1\nrequire name\ny = 4 / 2\n",
	"percent before a minus":      "a %-b; require name; c -d\n",
	"slash after a name":          "a /b; require name; c /d\n",
	"heredoc id with a space":     "a = <<~\"END X\"\n  #{require name}\nEND X\n",
	"heredoc id with a dash":      "a = <<~\"END-X\"\n  #{require name}\nEND-X\n",
	"heredoc id with a dot":       "a = <<~\"MSG.\"\n  #{require name}\nMSG.\n",
	"heredoc id beyond ASCII":     "a = <<~ÉND\n  #{require name}\nÉND\n",
	"shift by a constant":         "x = 1\nx <<B\nrequire name\nB\n",
	"control escape":              "a = \"\\c\"\" # \"; require name\n",
	"special variable in text":    "a = \"#$\"\" # \"; require name\n",
	"operator names":              "def /(other) = 1\nx = y.inject(:/) # it's to require x\n",
	"character":                   "a = [?', ?\"] # to require x\n",
	"backquote":                   "a = `ls` # to require x\n",
	"comment like interpolation":  "x = 1 #{require name}\n",
	"lone carriage return":        "# c\rrequire name\n",
	"encoding in ASCII bytes":     "# encoding: utf-7\n# to require x\n",
	"interpreter options":         "#!/usr/bin/ruby -Ks\n# to require x\n",
}

// TestAFPV0118LoadsStayFlagged: everything else that names a load keeps
// ruby:dynamic-load.
func TestAFPV0118LoadsStayFlagged(t *testing.T) {
	for name, body := range flaggedText {
		t.Run(name, func(t *testing.T) {
			if result := rubyFile(t, body); !raised(result, FrontierDynamicLoad) {
				t.Fatalf("frontier = %v, want %s", allFrontier(result), FrontierDynamicLoad)
			}
		})
	}
}

// TestAFPV0118OnlyCommentsLoseTheirReason compares the scan with one that
// blanks nothing, over every listed text: only clearedText loses a reason, no
// load goes, and a load after any of them is raised.
func TestAFPV0118OnlyCommentsLoseTheirReason(t *testing.T) {
	for _, table := range []map[string]string{clearedText, flaggedText} {
		for name, body := range table {
			_, cleared := clearedText[name]
			beforeLoads, before := scanLoadLines("lib/m.rb", body, body)
			afterLoads, after := scanLoads("lib/m.rb", body)
			if len(before) == 0 && len(beforeLoads) == 0 {
				t.Errorf("%s: raised nothing before", name)
			}
			for _, site := range before {
				if !cleared && !slices.Contains(after, site) {
					t.Errorf("%s: %v is gone", name, site)
				}
			}
			if len(afterLoads) != len(beforeLoads) {
				t.Errorf("%s: %d loads, want %d", name, len(afterLoads), len(beforeLoads))
			}
			if strings.Contains(body, "__END__") {
				continue
			}
			if _, loaded := scanLoads("lib/m.rb", body+"\nrequire name\n"); len(loaded) <= len(after) {
				t.Errorf("%s: a load after it raises nothing", name)
			}
		}
	}
}

// TestAFPV0118OtherEncodingStaysComplete: in another encoding a byte that looks
// like a quote or a backslash can be half of a character.
func TestAFPV0118OtherEncodingStaysComplete(t *testing.T) {
	body := "x = [\"\x95\\\", require(name)] # 5\" wide\n"
	for _, text := range []string{body, "# encoding: shift_jis\n" + body} {
		if got := readLoadText(text); got != text {
			t.Errorf("text = %q, want %q", got, text)
		}
	}
}

// TestAFPV0118ReadingIsLinear: the reader never goes back, so a file near the
// read bound is read at once.
func TestAFPV0118ReadingIsLinear(t *testing.T) {
	for _, unit := range []string{
		"x <<B\n", "f(<<B)\n", "f(<<B, ", "a /b ", "a / b ", "a = /b/\n", "%w[a", "a = %w[a]\n", "'a' ", "\"#{a}\" ", "\"#{", "# a\n", "        ", "a %-b;", "[/",
	} {
		start := time.Now()
		readLoadText(strings.Repeat(unit, 2<<20/len(unit)))
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%q repeated to 2 MiB took %v", unit, took)
		}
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
	text := "a = 'é' # é\r\nb = <<~T # c\r\n  # #{d}\r\nT\r\ne = 1\r\n"
	want := "a = 'é'     \r\nb = <<~T    \r\n  # #{d}\r\nT\r\ne = 1\r\n"
	if got := readLoadText(text); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}
