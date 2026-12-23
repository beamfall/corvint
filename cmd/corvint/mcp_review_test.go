// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/mcp/toolgroup"
	"github.com/Beamfall/corvint/internal/repoenvelope"
	"github.com/Beamfall/corvint/internal/reviewcheck"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// mcpReview serves `corvint mcp --tool-profile review` for root in a child of this test binary,
// calls corvint.review once with each arguments object, and returns the results in order.
func mcpReview(t *testing.T, root string, extra []string, calls ...map[string]any) []map[string]any {
	t.Helper()
	requests := []string{}
	for index, arguments := range calls {
		raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": index + 1, "method": "tools/call",
			"params": map[string]any{"name": toolgroup.ReviewTool, "arguments": arguments}})
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, string(raw))
	}
	responses := mcpAffectedChildWith(t, root, append([]string{"--tool-profile", "review"}, extra...), requests...)
	results := []map[string]any{}
	for index := range calls {
		response := responses[fmt.Sprint(index+1)]
		result, ok := response["result"].(map[string]any)
		if !ok {
			t.Fatalf("call %v: %#v", calls[index], response)
		}
		results = append(results, result)
	}
	return results
}

// wantReviewBody requires a tool result to carry the exact bytes a review printed.
func wantReviewBody(t *testing.T, result map[string]any, cli string) {
	t.Helper()
	framed, err := repoenvelope.Frame(cli)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal([]byte(cli), &want); err != nil {
		t.Fatalf("%v: %s", err, cli)
	}
	if text := result["content"].([]any)[0].(map[string]any)["text"]; result["isError"] != false || text != framed {
		t.Fatalf("text block:\n%v\nwant the framed CLI bytes:\n%s", text, framed)
	}
	if !reflect.DeepEqual(result["structuredContent"], want) {
		t.Fatalf("structuredContent %#v\nwant %#v", result["structuredContent"], want)
	}
}

// MTT-V1-009, RVE-V1-010: corvint.review answers with the bytes `corvint review` prints for the
// same root and arguments, for a CLEAN, a FINDINGS and an INCOMPLETE change, and the calls leave
// the worktree and the Git directory with its receipts as they were. The tool is listed only with
// its group.
func TestMTTV1009ReviewToolMatchesCLI(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	compare := func(verdict string, arguments map[string]any, options ...string) {
		t.Helper()
		_, stdout, stderr := runCLI(t, append([]string{"--root", root, "review", "--base", base}, options...)...)
		if !strings.Contains(stdout, `"verdict":"`+verdict+`"`) {
			t.Fatalf("CLI verdict, want %s: %s%s", verdict, stdout, stderr)
		}
		arguments["base"] = base
		before := fullTreeDigest(t, root)
		results := mcpReview(t, root, nil, arguments, arguments)
		if after := fullTreeDigest(t, root); after != before {
			t.Fatalf("%s: the call changed the repository", verdict)
		}
		for _, result := range results {
			wantReviewBody(t, result, stdout)
		}
	}
	if err := os.Mkdir(filepath.Join(root, ".git", "corvint"), 0o700); err != nil {
		t.Fatal(err)
	}
	compare(reviewcheck.VerdictIncomplete, map[string]any{})
	complete := sessionRun(t, root, base)
	compare(reviewcheck.VerdictClean, map[string]any{})

	// Named files, read below the root and shown under the client's name. The CLI reads them from the
	// repository root.
	docs := filepath.Join(root, ".git", "corvint", "docs-check.json")
	if err := os.WriteFile(docs, reviewDocsCheck(t, shopGit(t, root, "rev-parse", "HEAD"), "stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	const receipt, check = ".git/corvint/test-run.json", ".git/corvint/docs-check.json"
	named := map[string]any{"receipt": []any{receipt}, "docs_check": check}
	compare(reviewcheck.VerdictClean, named, "--receipt", receipt, "--docs-check", check)

	complete.Invocations[0].Outcomes[0].Outcome = sessiontest.OutcomeFail
	complete.Invocations[0].Exit, complete.Result = 1, sessiontest.ResultFail
	saveReceipt(t, root, "test-run.json", complete)
	compare(reviewcheck.VerdictFindings, map[string]any{})
	compare(reviewcheck.VerdictFindings, map[string]any{"receipt": []any{receipt}}, "--receipt", receipt)

	if listed := toolNamesOfMCPList(t, root, nil); slices.Contains(listed, toolgroup.ReviewTool) {
		t.Fatalf("the default surface lists %s: %q", toolgroup.ReviewTool, listed)
	}
	if listed := toolNamesOfMCPList(t, root, []string{"--tool-profile", "review"}); !slices.Contains(listed, toolgroup.ReviewTool) {
		t.Fatalf("the review group lists %q", listed)
	}
}

// RVE-V1-010: corvint.review refuses where the command refuses, with the command's own code and
// message; a code the table row does not list is internal-error with that code leading the message.
func TestRVEV1010ReviewToolRefusesWhereTheCommandDoes(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	sessionRun(t, root, base)
	shopWrite(t, filepath.Join(root, ".git", "corvint"), map[string]string{"garbage.json": "{}\n"})
	t.Chdir(root)
	const garbage, absent = ".git/corvint/garbage.json", ".git/corvint/absent.json"
	refused := func(name, code string, extra []string, arguments map[string]any, options ...string) {
		t.Helper()
		exit, stdout, stderr := runCLI(t, append([]string{"--root", root, "review"}, options...)...)
		var emitted struct{ Code, Error string }
		if exit != 2 || stdout != "" || json.Unmarshal([]byte(stderr), &emitted) != nil || emitted.Code == "" {
			t.Fatalf("%s: CLI exit %d stdout %q stderr %q", name, exit, stdout, stderr)
		}
		message := emitted.Error
		if code == "internal-error" {
			message = emitted.Code + ": " + message
		} else if emitted.Code != code {
			t.Fatalf("%s: CLI code %s, want %s", name, emitted.Code, code)
		}
		result := mcpReview(t, root, extra, arguments)[0]
		structured, _ := result["structuredContent"].(map[string]any)
		if result["isError"] != true || structured["profile"] != toolgroup.ReviewErrorProfile || structured["code"] != code || structured["error"] != message {
			t.Errorf("%s: MCP %#v\nCLI %#v", name, structured, emitted)
		}
	}
	unknown := strings.Repeat("1", 40)
	refused("short base", "invalid-arguments", nil, map[string]any{"base": base[:12]}, "--base", base[:12])
	refused("option-like base", "invalid-arguments", nil, map[string]any{"base": "--ticket"}, "--base=--ticket")
	refused("ticket", "invalid-arguments", nil, map[string]any{"base": base, "ticket": "../x"}, "--base", base, "--ticket", "../x")
	refused("not a receipt", reviewInputInvalid, nil, map[string]any{"base": base, "receipt": []any{garbage}}, "--base", base, "--receipt", garbage)
	refused("absent receipt", reviewInputInvalid, nil, map[string]any{"base": base, "receipt": []any{absent}}, "--base", base, "--receipt", absent)
	refused("not a docs check", reviewInputInvalid, nil, map[string]any{"base": base, "docs_check": garbage}, "--base", base, "--docs-check", garbage)
	refused("absent docs check", reviewInputInvalid, nil, map[string]any{"base": base, "docs_check": absent}, "--base", base, "--docs-check", absent)
	refused("unknown base", "internal-error", nil, map[string]any{"base": unknown}, "--base", unknown)
	shopWrite(t, root, map[string]string{"new.txt": "x\n"})
	refused("dirty worktree", "internal-error", nil, map[string]any{"base": base}, "--base", base)
	if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	t.Run("unknown selection value", func(t *testing.T) {
		t.Setenv("CORVINT_SELECTION", "fastest")
		refused("unknown selection value", "internal-error", nil, map[string]any{"base": base}, "--base", base)
	})
	stubSelfBuildInfo(t, selfBinaryInfo("example.test/m", base))
	refused("stale binary", selfBinaryStaleCode, []string{"--v15254-stale", "example.test/m", base}, map[string]any{"base": base}, "--base", base)
}

// RVE-V1-010: through the real server a name that leaves the repository is refused, although the
// command run by a person reads the same file.
func TestRVEV1010ReviewToolRefusesAPathEscape(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	sessionRun(t, root, base)
	raw, err := os.ReadFile(filepath.Join(root, ".git", "corvint", "test-run.json"))
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "saved.json")
	if err := os.WriteFile(outside, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, body, stderr := review(t, root, base, "--receipt", outside); code != 0 || body.Verdict != reviewcheck.VerdictClean {
		t.Fatalf("CLI: exit %d %s", code, stderr)
	}
	up, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".git", "corvint", "link.json")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symbolic links: %v", err)
	}
	calls := []map[string]any{}
	for _, name := range []string{outside, filepath.ToSlash(up), ".git/corvint/link.json", link} {
		calls = append(calls, map[string]any{"base": base, "receipt": []any{name}}, map[string]any{"base": base, "docs_check": name})
	}
	for index, result := range mcpReview(t, root, nil, calls...) {
		structured, _ := result["structuredContent"].(map[string]any)
		if result["isError"] != true || structured["code"] != reviewInputInvalid || structured["verdict"] != nil {
			t.Errorf("%v: %#v", calls[index], structured)
		}
	}
}
