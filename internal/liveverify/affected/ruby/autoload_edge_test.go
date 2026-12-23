// SPDX-License-Identifier: Apache-2.0

package ruby

import (
	"context"
	"slices"
	"strconv"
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

// TestAFPV0119AutoloadOfAProjectFileIsAnEdge: autoload with a constant path
// that names a project file is an edge; any other autoload stays flagged.
func TestAFPV0119AutoloadOfAProjectFileIsAnEdge(t *testing.T) {
	for name, body := range map[string]string{
		"rubocop server_command.rb": "module A\n  autoload :Cart, 'shop/cart'\nend\n",
		"double quotes and comment": "autoload :Cart, \"shop/cart\" # it's lazy\n",
		"parentheses":               "autoload(:Cart, 'shop/cart.rb')\n",
		"parentheses double quotes": "autoload(:Cart, \"shop/cart\")\n",
		"followed by if statement":  "module A\n  autoload :Cart, 'shop/cart'\n  if true\n    puts :ok\n  end\nend\n",
	} {
		if result := rubyFile(t, body); !loadsCart(result) || len(allFrontier(result)) != 0 {
			t.Errorf("%s: edge %v, frontier %v; want the edge and no reason", name, loadsCart(result), allFrontier(result))
		}
	}
	root := t.TempDir()
	write(t, root, "lib/shop/cart.rb", "class Cart; end\n")
	write(t, root, "lib/shop/order.rb", "class Order; end\n")
	write(t, root, "lib/shop/item.rb", "class Item; end\n")
	write(t, root, "lib/shop/loader.rb", "module Shop\n  autoload :Cart, 'shop/cart'\n  autoload :Order, \"shop/order\"\n  autoload(:Item, 'shop/item')\nend\n")
	threeResult, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(allFrontier(threeResult)) != 0 {
		t.Errorf("three consecutive autoloads: frontier = %v, want none", allFrontier(threeResult))
	}
	for _, wantSuffix := range []string{"lib/shop/cart", "lib/shop/order", "lib/shop/item"} {
		found := false
		for _, unit := range threeResult.Units {
			if strings.HasSuffix(unit.ID, "lib/shop/loader") {
				found = slices.ContainsFunc(unit.Imports, func(id string) bool { return strings.HasSuffix(id, wantSuffix) })
			}
		}
		if !found {
			t.Errorf("three consecutive autoloads: missing edge to %s", wantSuffix)
		}
	}
	for name, body := range map[string]string{
		"closed literals above":     "NAMES = %w[a b]\nx = 7 % 2\ny = \"it's\" + %(b)\nclass <<self\nend\n# don't\nautoload :Cart, 'shop/cart'\n",
		"comment after quoted load": "require 'json' # before autoload (see below)\nautoload :Cart, 'shop/cart'\n",
	} {
		if result := rubyFile(t, body); !loadsCart(result) || slices.ContainsFunc(allFrontier(result), func(got string) bool {
			return strings.HasPrefix(got, FrontierDynamicLoad+":")
		}) {
			t.Errorf("%s: edge %v, frontier %v; want the edge and no dynamic load", name, loadsCart(result), allFrontier(result))
		}
	}
	for name, body := range map[string]string{
		"quoted require in comment":  "autoload :Cart, 'shop/cart' # needs require 'json'\n",
		"quoted require in modifier": "autoload :Cart, 'shop/cart' if require 'json'\n",
		"quoted require before":      "require 'json' and autoload :Cart, 'shop/cart'\n",
		"computed beside require":    "autoload :Cart, name if require 'json'\n",
		"unresolved":                 "autoload :Cart, 'shop/gone'\n",
		"no path":                    "autoload :Cart\n",
		"computed path":              "autoload :Cart, path\n",
		"interpolated path":          "autoload :Cart, \"shop/#{name}\"\n",
		"joined path":                "autoload :Cart, 'shop/' + 'cart'\n",
		"computed name":              "autoload name, 'shop/cart'\n",
		"working directory":          "autoload :Cart, './shop/cart'\n",
		"absolute path":              "autoload :Cart, '/shop/cart'\n",
		"modifier":                   "autoload :Cart, 'shop/cart' if x\n",
		"receiver":                   "Other.autoload :Cart, 'shop/cart'\n",
		"open list":                  "autoload :Cart,\n  'shop/cart'\n",
	} {
		result := rubyFile(t, body)
		if got := allFrontier(result); !slices.Contains(got, FrontierDynamicLoad+":lib/shop/loader.rb:1") {
			t.Errorf("%s: frontier = %v, want the located %s", name, got, FrontierDynamicLoad)
		}
	}
	for name, tc := range map[string]struct {
		body string
		line int
	}{
		"unclosed paren continued by plus":       {body: "autoload(:Cart, 'shop/cart'\n  + suffix)\n", line: 1},
		"unmatched closing paren":                {body: "autoload :Cart, 'shop/cart')\n", line: 1},
		"continued by leading dot":               {body: "autoload :Cart, 'shop/cart'\n  .sub('cart', dynamic_name)\n", line: 1},
		"continued by leading dot after comment": {body: "autoload :Cart, 'shop/cart'\n# comment\n  .sub('cart', dynamic_name)\n", line: 1},
		"continued by safe navigation":           {body: "autoload :Cart, 'shop/cart'\n  &.freeze\n", line: 1},
		"continued by and":                       {body: "autoload :Cart, 'shop/cart'\n  and something\n", line: 1},
		"continued by or":                        {body: "autoload :Cart, 'shop/cart'\n  or something\n", line: 1},
		"preceded by dot receiver":               {body: "Other.\n  autoload :Cart, 'shop/cart'\n", line: 2},
		"preceded by dot receiver with comment":  {body: "Other. # note\n  autoload :Cart, 'shop/cart'\n", line: 2},
		"preceded by trailing operator":          {body: "x = a +\n  autoload :Cart, 'shop/cart'\n", line: 2},
		"preceded by logical and":                {body: "ok and\n  autoload :Cart, 'shop/cart'\n", line: 2},
		"inside squiggly heredoc":                {body: "s = <<~EOF\n  autoload :Cart, 'shop/cart'\nEOF\n", line: 2},
		"inside dash heredoc":                    {body: "s = <<-EOF\n  autoload :Cart, 'shop/cart'\nEOF\n", line: 2},
		"inside quoted heredoc":                  {body: "s = <<'EOF'\n  autoload :Cart, 'shop/cart'\nEOF\n", line: 2},
		"inside uppercase heredoc":               {body: "s = <<EOF\n  autoload :Cart, 'shop/cart'\nEOF\n", line: 2},
		"inside begin comment":                   {body: "=begin\nautoload :Cart, 'shop/cart'\n=end\n", line: 2},
		"after __END__":                          {body: "__END__\nautoload :Cart, 'shop/cart'\n", line: 2},
		"inside lowercase heredoc":               {body: "eval <<ruby.sub('cart', 'order')\n  autoload :Cart, 'shop/cart'\nruby\n", line: 2},
		"inside double-quoted string":            {body: "eval \"\n  autoload :Cart, 'shop/cart'\n\".sub('cart', 'order')\n", line: 2},
		"inside string opened lines before":      {body: "eval \"\n  x\n  y\n  autoload :Cart, 'shop/cart'\n\"\n", line: 4},
		"inside percent literal":                 {body: "eval %q(\n  x\n  autoload :Cart, 'shop/cart'\n)\n", line: 3},
		"inside bare percent literal":            {body: "eval %{a\n  x\n  autoload :Cart, 'shop/cart'\n}\n", line: 3},
		"semicolon before autoload":              {body: "x = 1; autoload :Cart, 'shop/cart'\n", line: 1},
		"semicolon after autoload":               {body: "autoload :Cart, 'shop/cart'; x = 1\n", line: 1},
	} {
		result := rubyFile(t, tc.body)
		want := FrontierDynamicLoad + ":lib/shop/loader.rb:" + strconv.Itoa(tc.line)
		if loadsCart(result) || !slices.Contains(allFrontier(result), want) {
			t.Errorf("%s: edge %v, frontier = %v, want no edge and %s", name, loadsCart(result), allFrontier(result), want)
		}
	}
}

// TestCommentLoadRaisesDynamicLoad pins that the load scanner reads raw source
// text, so a loader named only in a comment still raises ruby:dynamic-load.
func TestCommentLoadRaisesDynamicLoad(t *testing.T) {
	for name, body := range map[string]string{
		"require in comment":             "# require name\n",
		"autoload in comment":            "# autoload :Cart, 'shop/cart'\n",
		"require in comment on autoload": "autoload :Cart, 'shop/cart' # require name\n",
	} {
		t.Run(name, func(t *testing.T) {
			result := rubyFile(t, body)
			if got, want := allFrontier(result), FrontierDynamicLoad+":lib/shop/loader.rb:1"; !slices.Contains(got, want) {
				t.Fatalf("frontier = %v, want %s", got, want)
			}
		})
	}
}
