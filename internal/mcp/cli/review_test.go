// SPDX-License-Identifier: Apache-2.0
package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/capcatalog"
	"github.com/Beamfall/corvint/internal/mcp/rootbind"
	"github.com/Beamfall/corvint/internal/mcp/toolgroup"
	"github.com/Beamfall/corvint/internal/reviewcheck"
)

// stubHooks are the services the corvint binary holds, for a test that needs its whole tool list.
var stubHooks = Hooks{Affected: stubAffectedRunner, Review: stubReviewRunner}

// stubReviewRunner stands in for `corvint review`: a CLEAN body whose head names the root's base
// directory, so a test sees which root was reviewed.
func stubReviewRunner(_ context.Context, root string, request toolgroup.ReviewRequest, stdout, _ io.Writer) (int, string) {
	inputs := []reviewcheck.Input{}
	for _, kind := range []string{reviewcheck.InputPlan, reviewcheck.InputChecks, reviewcheck.InputReceipts, reviewcheck.InputFlows, reviewcheck.InputInventory} {
		inputs = append(inputs, reviewcheck.Input{Kind: kind, State: reviewcheck.StateObserved})
	}
	inputs = append(inputs, reviewcheck.Input{Kind: reviewcheck.InputReceipt, Path: root, State: reviewcheck.StateObserved})
	body := reviewcheck.New(request.Base, strings.Repeat("b", 40), inputs, []reviewcheck.Finding{}, 1, 1)
	raw, err := reviewcheck.Encode(body)
	if err != nil {
		return 2, ""
	}
	_, _ = stdout.Write(raw)
	return body.Exit(), ""
}

var reviewCall = map[string]any{"base": strings.Repeat("a", 40)}

// RVE-V1-010, MTT-V1-003, MTT-V1-005: corvint.review is served only with --tool-profile review,
// labelled a preview, and what is served is its accepted table row: the same server, opt-in,
// inputs and required base.
func TestRVEV1010ReviewToolMatchesItsRow(t *testing.T) {
	root, _, _ := followRootsFixture(t)
	rows := capcatalog.MCPToolsFor(capcatalog.ServerCore)
	index := slices.IndexFunc(rows, func(row capcatalog.MCPTool) bool { return row.Name == toolgroup.ReviewTool })
	if index < 0 {
		t.Fatal("corvint mcp has no corvint.review row")
	}
	row := rows[index]
	option, profile, _ := strings.Cut(row.OptIn, " ")
	if option != "--tool-profile" || profile != toolProfileReview {
		t.Fatalf("opt-in %q", row.OptIn)
	}
	for _, arguments := range [][]string{nil, {"--tool-profile", "flows,test-evidence,affected"}} {
		if names := toolNames(listedWith(t, append([]string{"--root", root}, arguments...))); slices.Contains(names, row.Name) {
			t.Fatalf("%v lists %s: %q", arguments, row.Name, names)
		}
	}
	listed := listedWith(t, []string{"--root", root, option, profile})
	found := slices.IndexFunc(listed, func(tool map[string]any) bool { return tool["name"] == row.Name })
	if found < 0 {
		t.Fatalf("%s does not list %s: %q", row.OptIn, row.Name, toolNames(listed))
	}
	tool := listed[found]
	schema := tool["inputSchema"].(map[string]any)
	inputs := []string{}
	for _, input := range row.Inputs {
		inputs = append(inputs, input.Name)
	}
	properties := []string{}
	for name := range schema["properties"].(map[string]any) {
		properties = append(properties, name)
	}
	slices.Sort(inputs)
	slices.Sort(properties)
	required, _ := schema["required"].([]any)
	if !slices.Equal(properties, inputs) || schema["additionalProperties"] != false || len(required) != 1 || required[0] != "base" {
		t.Fatalf("schema %#v, row inputs %q", schema, inputs)
	}
	description, _ := tool["description"].(string)
	annotations, _ := tool["annotations"].(map[string]any)
	if row.Availability != capcatalog.AvailabilityPreview || !strings.HasPrefix(description, "Preview: ") || !strings.Contains(description, row.OutputProfile) ||
		annotations["readOnlyHint"] != true || annotations["idempotentHint"] != true {
		t.Fatalf("description %q annotations %#v", description, annotations)
	}
	// Without the group a call is an unknown tool.
	_, responses, _ := hookedSession(t, stubHooks, []string{"--root", root}, toolCall(1, row.Name, reviewCall))
	if responses[1]["error"] == nil {
		t.Fatalf("called without the profile: %#v", responses[1])
	}
}

// RVE-V1-010: a binary without the review check refuses the group before any MCP byte.
func TestRVEV1010ReviewGroupNeedsTheCheck(t *testing.T) {
	root, _, _ := followRootsFixture(t)
	for _, list := range []string{"review", "flows,review"} {
		var stdout, stderr bytes.Buffer
		exit := ServeWithHooks(context.Background(), "test", []string{"--root", root, "--tool-profile", list}, strings.NewReader(""), &stdout, &stderr, Hooks{Affected: stubAffectedRunner})
		if exit != 2 || stdout.Len() != 0 || stderr.String() != "corvint-mcp: invalid arguments: "+reviewReasonUnserved+"\n" {
			t.Fatalf("%s: exit %d stdout %q stderr %q", list, exit, &stdout, &stderr)
		}
	}
}

// RVE-V1-010 with MMR-V0-013 and MCPV0-950: under aliased roots the review runs for the root of
// the named alias, and an unusable root keeps the tool listed and answers invalid-root.
func TestRVEV1010ReviewGroupRoots(t *testing.T) {
	app, e2e := filepath.Clean(t.TempDir()), filepath.Clean(t.TempDir())
	gitInit(t, app)
	gitInit(t, e2e)
	routed := map[string]any{"base": reviewCall["base"], "repository": "e2e"}
	exit, responses, stderr := hookedSession(t, stubHooks, []string{"--root", "app=" + app, "--root", "e2e=" + e2e, "--tool-profile", "review"},
		toolCall(1, toolgroup.ReviewTool, routed), toolCall(2, toolgroup.ReviewTool, reviewCall))
	if exit != 0 || stderr != "" {
		t.Fatalf("exit %d stderr %q", exit, stderr)
	}
	result := resultOf(t, responses[1])
	structured, _ := result["structuredContent"].(map[string]any)
	inputs, _ := structured["inputs"].([]any)
	if result["isError"] != false || len(inputs) == 0 || !slices.ContainsFunc(inputs, func(raw any) bool { return raw.(map[string]any)["path"] == e2e }) {
		t.Fatalf("routed %#v", result)
	}
	if rpc, _ := responses[2]["error"].(map[string]any); rpc["code"] != float64(-32602) {
		t.Fatalf("missing alias: %#v", responses[2])
	}

	scratch := filepath.Clean(t.TempDir())
	plain := filepath.Join(scratch, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, inside := launchWorktreeCandidate(scratch); inside {
		t.Skip("the temporary directory is inside a Git worktree")
	}
	t.Chdir(scratch)
	exit, responses, stderr = hookedSession(t, stubHooks, []string{"--root", plain, "--tool-profile", "review"},
		map[string]any{"method": "tools/list", "params": map[string]any{}}, toolCall(2, toolgroup.ReviewTool, reviewCall))
	if exit != 0 || !strings.Contains(stderr, rootbind.ReasonNoWorktree) {
		t.Fatalf("exit %d stderr %q", exit, stderr)
	}
	if names := toolNames(resultTools(t, responses[1])); !slices.Contains(names, toolgroup.ReviewTool) {
		t.Fatalf("unavailable root lists %q", names)
	}
	result = resultOf(t, responses[2])
	structured, _ = result["structuredContent"].(map[string]any)
	if result["isError"] != true || structured["code"] != invalidRoot || structured["profile"] != toolgroup.ReviewErrorProfile {
		t.Fatalf("unavailable root: %#v", result)
	}
}

func resultTools(t *testing.T, response map[string]any) []map[string]any {
	t.Helper()
	tools := []map[string]any{}
	for _, tool := range resultOf(t, response)["tools"].([]any) {
		tools = append(tools, tool.(map[string]any))
	}
	return tools
}
