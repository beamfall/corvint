package ruby

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// bareRails is the plugin as it was before AFP-V0-120: the Rails autoload
// reason of a helper names no site.
type bareRails struct{ Language }

func (language bareRails) UnitsSource(root *affected.Source) (affected.Result, error) {
	result, err := language.Language.UnitsSource(root)
	for index, entry := range result.Frontier {
		if helperSite(entry) {
			result.Frontier[index] = FrontierRailsAutoload
		}
	}
	return result, err
}

func helperSite(entry string) bool {
	return strings.HasPrefix(entry, FrontierRailsAutoload+":") && strings.Contains(entry, "`")
}

func railsDetails(plan affected.Plan) []string {
	var details []string
	for _, unknown := range plan.Unknown {
		detail := unknown.Detail
		if helperSite(detail) {
			detail = FrontierRailsAutoload
		}
		details = append(details, string(unknown.Reason)+" "+detail)
	}
	return details
}

// TestAFPV0120RailsHelperSiteChangesNoDecision: naming the helper load that
// raises the coarse Rails reason changes no plan.
func TestAFPV0120RailsHelperSiteChangesNoDecision(t *testing.T) {
	root := t.TempDir()
	write(t, root, "spec/rails_helper.rb", "require \"config/environment\"\nRSpec.configure do |config|\nend\n")
	write(t, root, "spec/system/checkout_spec.rb", "require \"json\"\nrequire \"rails_helper\"\nRSpec.describe \"checkout\" do\n  it { true }\nend\n")
	write(t, root, "lib/cart.rb", "class Cart\nend\n")
	write(t, root, "Makefile", "all:\n")
	located, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	bare, err := affected.Build(context.Background(), root, bareRails{New()})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(located.Frontier(), bare.Frontier()) {
		t.Fatal("both graphs hold the same reasons, so the case compares nothing")
	}
	named := false
	for _, dirty := range [][]string{{"lib/cart.rb"}, {"spec/rails_helper.rb"}, {"spec/system/checkout_spec.rb"}, {"Makefile"}, {"lib/gone.rb"}} {
		got, want := affected.Select(located, dirty), affected.Select(bare, dirty)
		for _, unknown := range got.Unknown {
			named = named || strings.HasPrefix(unknown.Detail, FrontierRailsAutoload+":spec/system/checkout_spec.rb:2 `")
		}
		if got.Scope != want.Scope || !slices.Equal(got.SelectedTests(), want.SelectedTests()) || !slices.Equal(railsDetails(got), railsDetails(want)) {
			t.Errorf("dirty %v: %s %v %v\nwant %s %v %v", dirty, got.Scope, got.SelectedTests(), got.Unknown, want.Scope, want.SelectedTests(), want.Unknown)
		}
	}
	if !named {
		t.Fatal("no plan named the helper load")
	}
}
