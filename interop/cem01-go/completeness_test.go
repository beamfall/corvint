package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestCCPV0009PortableCompletenessVectors runs every public vector of
// protocol/cem-completeness-1 through the portable reader. The native
// verifier asserts the same vectors, so both implementations agree on the
// outcome, the independence label and every explicit entry (CCP-V0-009).
func TestCCPV0009PortableCompletenessVectors(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("stable artifact roots are only supported on Darwin/Linux")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate completeness_test.go")
	}
	dir := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "protocol", "cem-completeness-1"))
	var packet struct {
		CompletenessProfile string `json:"completenessProfile"`
		ArtifactRoot        string `json:"artifactRoot"`
		Vectors             []struct {
			Name         string              `json:"name"`
			Map          string              `json:"map"`
			Inventory    *string             `json:"inventory"`
			MapProducer  string              `json:"mapProducer"`
			Target       string              `json:"target"`
			Outcome      string              `json:"outcome"`
			Independence *string             `json:"independence"`
			Missing      []completenessEntry `json:"missing"`
			NotObserved  []completenessEntry `json:"notObserved"`
		} `json:"vectors"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "VECTORS.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &packet); err != nil {
		t.Fatal(err)
	}
	if packet.CompletenessProfile != completenessProfile || len(packet.Vectors) < 5 {
		t.Fatalf("packet profile %q with %d vectors", packet.CompletenessProfile, len(packet.Vectors))
	}
	for _, v := range packet.Vectors {
		raw, err := os.ReadFile(filepath.Join(dir, v.Map))
		if err != nil {
			t.Fatal(err)
		}
		var inventory []byte
		if v.Inventory != nil {
			if inventory, err = os.ReadFile(filepath.Join(dir, *v.Inventory)); err != nil {
				t.Fatal(err)
			}
		}
		r := verifyCompleteness(context.Background(), raw, filepath.Join(dir, packet.ArtifactRoot), inventory, v.MapProducer, v.Target)
		b, _ := json.Marshal(r)
		want := func(e []completenessEntry) []completenessEntry {
			if e == nil {
				return []completenessEntry{}
			}
			return e
		}
		if r.Profile != completenessResultProfile || r.ReferenceIntegrity != "NOT_EVALUATED" || r.MapSHA256 != shaHex(raw) || r.Outcome != v.Outcome || !reflect.DeepEqual(r.Missing, want(v.Missing)) || !reflect.DeepEqual(r.NotObserved, want(v.NotObserved)) {
			t.Fatalf("%s: got %s, want outcome %s missing %+v notObserved %+v", v.Name, b, v.Outcome, v.Missing, v.NotObserved)
		}
		if (v.Independence == nil) != (r.Inventory == nil) || r.Inventory != nil && (r.Inventory.Independence != *v.Independence || r.Inventory.Authentication != "NOT_OBSERVED" || r.Inventory.MapProducer != v.MapProducer) {
			t.Fatalf("%s: inventory provenance %s, want independence %v", v.Name, b, v.Independence)
		}
		if r.Outcome == "PASS" && r.Inventory.Independence != "INDEPENDENT" {
			t.Fatalf("%s: PASS without an independent inventory: %s", v.Name, b)
		}
	}
}

// TestCCPV0005PortableReceiptMustNameTheCitedPlan cites a plan whose inputs and
// selection were rewritten to what the inventory expects, beside the receipt of
// the plan that really ran. The receipt still names the original plan by
// planSha256, so its row is not readable and the check never passes
// (CCP-V0-005).
func TestCCPV0005PortableReceiptMustNameTheCitedPlan(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("stable artifact roots are only supported on Darwin/Linux")
	}
	const receipt = "5e0af7807953ff823e91bb5a8eea2b0681b11a7e46dfc7b3e05641c79a052d30"
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate completeness_test.go")
	}
	dir := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "protocol", "cem-completeness-1"))
	read := func(path string) []byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	type vector struct {
		Name        string `json:"name"`
		Map         string `json:"map"`
		Inventory   string `json:"inventory"`
		MapProducer string `json:"mapProducer"`
		Target      string `json:"target"`
	}
	var packet struct {
		ArtifactRoot string   `json:"artifactRoot"`
		Vectors      []vector `json:"vectors"`
	}
	if err := json.Unmarshal(read(filepath.Join(dir, "VECTORS.json")), &packet); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(packet.Vectors, func(v vector) bool {
		return v.Name == "source-identity-mismatch"
	})
	if at < 0 {
		t.Fatal("no source-identity-mismatch vector")
	}
	v := packet.Vectors[at]
	inventory := read(filepath.Join(dir, v.Inventory))
	var expected runInventory
	if err := json.Unmarshal(inventory, &expected); err != nil {
		t.Fatal(err)
	}
	// The artifact root refuses a symlinked ancestor, and macOS temporary paths have one.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(root, os.DirFS(filepath.Join(dir, packet.ArtifactRoot))); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, "artifacts", "runner-plan-0.json")
	genuine := read(name)
	var plan map[string]any
	if err := json.Unmarshal(genuine, &plan); err != nil {
		t.Fatal(err)
	}
	request := plan["request"].(map[string]any)
	for _, run := range expected.Runs {
		if run.ReceiptSHA256 == receipt {
			request["inputFiles"] = run.InputFiles
		}
	}
	selection := []string{}
	for _, required := range expected.RequiredTests {
		if required.Runner == "go-test" {
			selection = append(selection, required.ID)
		}
	}
	request["expectedTests"] = selection
	forged, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, forged, 0o644); err != nil {
		t.Fatal(err)
	}
	raw := bytes.ReplaceAll(read(filepath.Join(dir, v.Map)), []byte(shaHex(genuine)), []byte(shaHex(forged)))
	r := verifyCompleteness(context.Background(), raw, root, inventory, v.MapProducer, v.Target)
	unreadable := slices.ContainsFunc(r.NotObserved, func(e completenessEntry) bool {
		return e.Reason == "receipt-not-readable" && e.ReceiptSHA256 == receipt
	})
	if r.Outcome == "PASS" || !unreadable {
		b, _ := json.Marshal(r)
		t.Fatalf("a receipt naming another plan was read against the cited one: %s", b)
	}
}

// TestCCPV0005PortablePlanIdentityIsTheRunners respells the cited plan. The runner
// names a plan by its own serialization, so member order, spacing and escapes
// change nothing, while a value, an unknown member or a second spelling of a
// member does (CCP-V0-005).
func TestCCPV0005PortablePlanIdentityIsTheRunners(t *testing.T) {
	dir := filepath.Join("..", "..", "protocol", "cem-completeness-1", "artifacts")
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	genuine, receipt := string(read("runner-plan-0.json")), read("runner-receipt-0.json")
	var members map[string]any
	if err := json.Unmarshal([]byte(genuine), &members); err != nil {
		t.Fatal(err)
	}
	sorted, err := json.MarshalIndent(members, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	replaced := func(old, new string) string {
		if !strings.Contains(genuine, old) {
			t.Fatalf("the plan has no %q", old)
		}
		return strings.Replace(genuine, old, new, 1)
	}
	for name, test := range map[string]struct {
		plan string
		want bool
	}{
		"as written":        {genuine, true},
		"members sorted":    {string(sorted), true},
		"escaped":           {replaced("/fixture/repo", `\/fixture\u002frepo`), true},
		"default left out":  {replaced(`"target":"",`, ""), true},
		"default spelled":   {replaced(`"timeoutSeconds":120`, `"timeoutSeconds":120,"formatter":""`), true},
		"other value":       {replaced(`"timeoutSeconds":120`, `"timeoutSeconds":121`), false},
		"unknown member":    {replaced(`"target":"",`, `"target":"","extra":1,`), false},
		"unknown tool name": {replaced(`"tools":null`, `"tools":{"x":{"path":""}}`), false},
		"other case":        {replaced(`"target":"",`, `"Target":"",`), false},
		"repeated member":   {replaced(`"target":"",`, `"target":"","target":"",`), false},
		"trailing value":    {genuine + "{}", false},
	} {
		plan := test.plan
		if got := adaptCompletenessReceipt(stableRunner{Profile: "corvint-test-runner-receipt/0"}, receipt, []byte(plan)).readable; got != test.want {
			t.Errorf("%s: readable %t, want %t", name, got, test.want)
		}
	}
}

// TestCCPV0005PortablePlanHasEveryMember reads a plan that sets every member the
// runner writes and gets the runner's identity for it. The native test of the
// same fixture fails when the runner gains a member (CCP-V0-005).
func TestCCPV0005PortablePlanHasEveryMember(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "runner-plan", "every-member.json"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := decodeRunnerPlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.identity(); got != shaHex(raw) {
		t.Errorf("identity %s, want the digest of the fixture", got)
	}
}
