// SPDX-License-Identifier: Apache-2.0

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
