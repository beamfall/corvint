// SPDX-License-Identifier: Apache-2.0
package appflows

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// citedRepo commits the checkout flow and its declaration and returns that commit.
func citedRepo(t *testing.T) (root, commit string) {
	t.Helper()
	root = intentRepo(t)
	writeRaw(t, root, FlowsDeclarationPath, []byte(`{"profile":"corvint-flows/0","flows":"flows"}`))
	return root, commitAll(t, root, "declare")
}

func refusedCitation(t *testing.T, err error, reason, id string) {
	t.Helper()
	var refusal *CitationRefusal
	if !errors.As(err, &refusal) || refusal.Reason != reason || refusal.ID != id || !strings.Contains(err.Error(), "T-1") || !strings.Contains(err.Error(), id) {
		t.Fatalf("want %s for %q naming ticket T-1, got %v", reason, id, err)
	}
}

func TestTINV1007CitationsResolveAtTheRecordedCommit(t *testing.T) {
	root, commit := citedRepo(t)
	cited := []string{"checkout", "checkout/checkout.happy"}
	if err := ResolveCitations(t.Context(), root, "T-1", commit, cited); err != nil {
		t.Fatal(err)
	}

	flow := sampleIntent("checkout")
	flow.Variations[0].VariationID, flow.Links[0].From = "checkout.guest", "checkout.guest"
	writeIntent(t, root, "flows/checkout.json", flow)
	removed := commitAll(t, root, "remove the variation")
	refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", removed, cited), CitationUnknown, "checkout/checkout.happy")
	refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", removed, []string{"refund"}), CitationUnknown, "refund")
	if err := ResolveCitations(t.Context(), root, "T-1", commit, cited); err != nil {
		t.Fatalf("a later commit changed the result for the recorded one: %v", err)
	}
}

func TestTINV1007RetiredIDIsUnknown(t *testing.T) {
	root, commit := citedRepo(t)
	if err := os.Remove(filepath.Join(root, "flows/checkout.json")); err != nil {
		t.Fatal(err)
	}
	flow := sampleIntent("payment")
	flow.Variations[0].VariationID, flow.Links[0].From = "payment.happy", "payment.happy"
	writeIntent(t, root, "flows/payment.json", flow)
	writeRaw(t, root, "flows/retired.json", []byte(`{"schema":"application-flow-retired/1","flow_ids":["checkout"],"variation_ids":["checkout.happy"]}`))
	retired := commitAll(t, root, "retire the flow")
	if err := ResolveCitations(t.Context(), root, "T-1", retired, []string{"payment/payment.happy"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"checkout", "checkout/checkout.happy", "payment/checkout.happy"} {
		refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", retired, []string{id}), CitationUnknown, id)
		if id != "payment/checkout.happy" {
			if err := ResolveCitations(t.Context(), root, "T-1", commit, []string{id}); err != nil {
				t.Fatalf("%s was live at the recorded commit: %v", id, err)
			}
		}
	}
}

func TestTINV1007BadDeclarationRefusesEveryCitation(t *testing.T) {
	root, _ := citedRepo(t)
	cited := []string{"checkout"}
	writeRaw(t, root, E2EFlowsPath, []byte(`{}`))
	both := commitAll(t, root, "both files")
	refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", both, cited), affected.UnknownE2EFlowsInvalid, "")

	declaration := filepath.Join(root, FlowsDeclarationPath)
	if err := os.Remove(declaration); err != nil {
		t.Fatal(err)
	}
	older := commitAll(t, root, "older file only")
	refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", older, cited), affected.UnknownFlowsDeclarationInvalid, "")

	if err := os.Remove(filepath.Join(root, E2EFlowsPath)); err != nil {
		t.Fatal(err)
	}
	writeRaw(t, root, FlowsDeclarationPath, []byte(`{"profile":"corvint-flows/0"}`))
	malformed := commitAll(t, root, "malformed")
	refusedCitation(t, ResolveCitations(t.Context(), root, "T-1", malformed, cited), affected.UnknownFlowsDeclarationInvalid, "")

	writeRaw(t, root, FlowsDeclarationPath, []byte(`{"profile":"corvint-flows/0","flows":"flows"}`))
	if err := ResolveCitations(t.Context(), root, "T-1", malformed, cited); err == nil {
		t.Fatal("the working tree answered for the recorded commit")
	}
}

func TestTINV1007IncompleteRequestIsAnError(t *testing.T) {
	root, commit := citedRepo(t)
	for name, check := range map[string]func() error{
		"no ticket":   func() error { return ResolveCitations(t.Context(), root, "", commit, []string{"checkout"}) },
		"no citation": func() error { return ResolveCitations(t.Context(), root, "T-1", commit, nil) },
		"unknown commit": func() error {
			return ResolveCitations(t.Context(), root, "T-1", strings.Repeat("0", 40), []string{"checkout"})
		},
	} {
		if check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
