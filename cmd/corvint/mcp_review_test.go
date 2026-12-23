// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gokernel"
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
		// None of these refusals passes when the same call is repeated, so each says what to do.
		if next, _ := structured["next"].(string); structured["retryable"] != false || next == "" {
			t.Errorf("%s: retryable %v next %q", name, structured["retryable"], next)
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

// RVE-V1-010, DMF-V1-010: the review names the step that settles a refusal repeating cannot change,
// and none for a refusal that may pass on a later call. The command's own refusal is unchanged.
func TestRVEV1010ReviewNamesTheStepOfASettledRefusal(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	run := func(base string) (string, string) {
		t.Helper()
		var stdout, stderr, command bytes.Buffer
		exit, next := mcpReviewRunner(context.Background(), root, toolgroup.ReviewRequest{Base: base}, &stdout, &stderr)
		if exit != 2 || stdout.Len() != 0 {
			t.Fatalf("exit %d %s%s", exit, &stdout, &stderr)
		}
		if code := runReview(context.Background(), reviewInvocation{Root: root, Base: base}, &stdout, &command); code != 2 || command.String() != stderr.String() {
			t.Fatalf("the command: exit %d %s, the tool's runner: %s", code, &command, &stderr)
		}
		return next, stderr.String()
	}
	settled := func(name, base, message, step string) {
		t.Helper()
		if next, stderr := run(base); !strings.Contains(stderr, message) || next != step {
			t.Errorf("%s: next %q, want %q; %s", name, next, step, stderr)
		}
	}
	git := func(arguments ...string) string { return shopGit(t, root, arguments...) }
	head := git("rev-parse", "HEAD")
	const unread = "git-read-failed"
	settled("unknown base", strings.Repeat("1", 40), unread, reviewNextBaseUnknown)
	settled("a tree as base", git("rev-parse", "HEAD^{tree}"), unread, reviewNextBaseUnknown)
	settled("no common history", git("commit-tree", "-m", "other", "HEAD^{tree}"), unread, reviewNextBaseNotAncestor)
	settled("a sibling", git("commit-tree", "-p", base, "-m", "sibling", "HEAD^{tree}"), "base must be an ancestor of target", reviewNextBaseNotAncestor)

	shopWrite(t, root, map[string]string{"new.txt": "x\n"})
	settled("dirty worktree", base, "dirty worktree or status drift", reviewNextDirty)
	if err := os.Remove(filepath.Join(root, "new.txt")); err != nil {
		t.Fatal(err)
	}
	for name, step := range map[string]string{"shallow": reviewNextShallow, "info/grafts": reviewNextGrafts} {
		file := filepath.Join(root, ".git", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		settled(name, base, "unsupported ancestry metadata", step)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("unknown selection value", func(t *testing.T) {
		t.Setenv("CORVINT_SELECTION", "fastest")
		settled("unknown selection value", base, "kill-switch-value-unknown", reviewNextSelection)
	})
	shopWrite(t, root, map[string]string{sessiontest.CommandsPath: "not a declaration\n"})
	shopCommit(t, root, "declaration")
	settled("test commands", base, "test-commands-invalid", reviewNextTestCommands)

	// Each of these may pass when the call is repeated. The base is good, so git-read-failed is Git's.
	in := reviewInvocation{Root: root, Base: base}
	guidance := func(message string) error {
		return &gokernel.Error{Code: "unsupported-repository-guidance", Message: message}
	}
	for _, err := range []error{
		guidance("HEAD drift"), guidance("the worktree changed during the review"), guidance("git-timeout"),
		guidance("git-budget-exceeded"), guidance("git-unavailable"), guidance(unread), guidance("exit status 128"),
		&gokernel.Error{Code: "output-failed", Message: "cannot write the review check"}, errors.New("anything else"), nil,
	} {
		if next := reviewNext(context.Background(), in, err); next != "" {
			t.Errorf("%v: next %q", err, next)
		}
	}
	if next := reviewNext(context.Background(), reviewInvocation{Root: root, Base: head}, guidance(unread)); next != "" {
		t.Errorf("HEAD as base: next %q", next)
	}
	// A probe that cannot run settles nothing.
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if next := reviewNext(stopped, reviewInvocation{Root: root, Base: strings.Repeat("1", 40)}, guidance(unread)); next != "" {
		t.Errorf("a stopped probe: next %q", next)
	}
	if next := reviewNext(context.Background(), in, &gokernel.Error{Code: "repository-ownership-refused"}); next != reviewNextOwnership {
		t.Errorf("ownership: next %q", next)
	}
}

// RVE-V1-010: the tool opens a named receipt at its checked path below the root. The server runs in
// another directory that holds a passing receipt under the same name; that file is never read.
func TestRVEV1010ReviewToolReadsNamesBelowTheRoot(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	sessionRun(t, root, base)
	raw, err := os.ReadFile(filepath.Join(root, ".git", "corvint", "test-run.json"))
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	t.Chdir(elsewhere)
	const name = ".git/corvint/saved.json"
	named := func(directory string) map[string]any {
		t.Helper()
		file := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		result := mcpReview(t, root, nil, map[string]any{"base": base, "receipt": []any{name}})[0]
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		structured, _ := result["structuredContent"].(map[string]any)
		return structured
	}
	if got := named(elsewhere); got["code"] != reviewInputInvalid || got["verdict"] != nil {
		t.Errorf("a receipt only in the server's directory: %#v", got)
	}
	if got := named(root); got["verdict"] != reviewcheck.VerdictClean {
		t.Errorf("a receipt only below the root: %#v", got)
	}
}

// RVE-V1-010, DMF-V1-010, WSD-V0-146: a repository with a workspace declaration is refused on every
// call, so the refusal is settled. Its message leaves out --no-workspace, which the tool cannot be
// given; the next step names the command that takes it, and that command answers.
func TestRVEV1010ReviewToolInAWorkspace(t *testing.T) {
	root, base := reviewGoRepo(t, nil)
	refusal := func() (string, map[string]any) {
		t.Helper()
		var emitted struct{ Code, Error string }
		_, _, stderr := review(t, root, base)
		if err := json.Unmarshal([]byte(stderr), &emitted); err != nil {
			t.Fatalf("CLI: %v %s", err, stderr)
		}
		structured, _ := mcpReview(t, root, nil, map[string]any{"base": base})[0]["structuredContent"].(map[string]any)
		if structured["code"] != "internal-error" || structured["retryable"] != false || structured["verdict"] != nil {
			t.Errorf("%s: %#v", emitted.Code, structured)
		}
		return emitted.Code + ": " + emitted.Error, structured
	}
	shopWrite(t, root, map[string]string{".corvint/workspace.json": "{}\n"})
	command, value := refusal()
	if !strings.HasPrefix(command, "workspace-invalid: ") || value["error"] != command ||
		value["next"] != "correct or remove the workspace declaration the message names, commit the change if the file is tracked, then call again" {
		t.Errorf("invalid: MCP %#v\nCLI %s", value, command)
	}
	shopWrite(t, root, map[string]string{".corvint/workspace.json": `{"profile":"corvint-workspace/0","repos":{"tests":{"root":"/tests"}}}`})
	shopCommit(t, root, "workspace")
	command, value = refusal()
	const flag = "; --no-workspace runs review on --root alone"
	if !strings.HasPrefix(command, "workspace-unsupported: ") || !strings.Contains(command, flag) || value["error"] != strings.Replace(command, flag, "", 1) ||
		value["message"] != value["error"] || value["next"] != "run corvint review --base FULL_SHA --no-workspace in the repository" {
		t.Errorf("unsupported: MCP %#v\nCLI %s", value, command)
	}
	if code, body, stderr := review(t, root, base, "--no-workspace"); code == 2 || body.Verdict == "" {
		t.Errorf("the named command: exit %d %s", code, stderr)
	}
}
