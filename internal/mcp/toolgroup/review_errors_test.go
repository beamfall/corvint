// SPDX-License-Identifier: Apache-2.0
package toolgroup

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/Beamfall/corvint/internal/capcatalog"
	"github.com/Beamfall/corvint/internal/repoenvelope"
	"github.com/Beamfall/corvint/internal/reviewcheck"
)

var reviewBase = strings.Repeat("a", 40)

// reviewStdout is a CLEAN body, or the body of one finding with the given subject.
func reviewStdout(t *testing.T, subject string) string {
	t.Helper()
	inputs := []reviewcheck.Input{}
	for _, kind := range []string{reviewcheck.InputPlan, reviewcheck.InputChecks, reviewcheck.InputReceipts, reviewcheck.InputFlows, reviewcheck.InputInventory} {
		inputs = append(inputs, reviewcheck.Input{Kind: kind, State: reviewcheck.StateObserved})
	}
	inputs = append(inputs, reviewcheck.Input{Kind: reviewcheck.InputReceipt, Path: "saved.json", State: reviewcheck.StateObserved})
	findings := []reviewcheck.Finding{}
	if subject != "" {
		findings = append(findings, reviewcheck.Finding{Kind: reviewcheck.FindingSelectedNotRun, Subject: subject, Reason: "not-run"})
	}
	raw, err := reviewcheck.Encode(reviewcheck.New(reviewBase, strings.Repeat("b", 40), inputs, findings, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// reviewRun answers every call with fixed streams and an exit code.
func reviewRun(exit int, stdout, stderr string) ReviewRunner {
	return settledRun(exit, stdout, stderr, "")
}

// settledRun is reviewRun with the step the runner names for a refusal that repeating cannot change.
func settledRun(exit int, stdout, stderr, next string) ReviewRunner {
	return func(_ context.Context, _ string, _ ReviewRequest, out, diagnostics io.Writer) (int, string) {
		_, _ = io.WriteString(out, stdout)
		_, _ = io.WriteString(diagnostics, stderr)
		return exit, next
	}
}

// MTT-V1-001, RVE-V1-010: the table advertises exactly the codes corvint.review answers, and every
// failure path of the tool answers one of them. A body that is not one, that is cut short, or whose
// verdict disagrees with the exit code is internal-error and never a verdict.
func TestMTTV1001ReviewErrorsAreAdvertised(t *testing.T) {
	rows := capcatalog.MCPTools()
	index := slices.IndexFunc(rows, func(row capcatalog.MCPTool) bool { return row.Name == ReviewTool })
	if index < 0 {
		t.Fatal("no corvint.review table row")
	}
	want := append(ReviewErrors(), capcatalog.ErrorServerBusy)
	slices.Sort(want)
	if advertised := slices.Sorted(slices.Values(rows[index].Errors)); !slices.Equal(advertised, want) {
		t.Fatalf("table advertises %q, the tool answers %q", advertised, want)
	}
	root, binding := boundRoot(t)
	moved, _ := boundRoot(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	clean, found := reviewStdout(t, ""), reviewStdout(t, "example.test/m/lib")
	failing := func(stderr string) Review { return NewReview(root, binding, reviewRun(2, "", stderr)) }
	printing := func(exit int, stdout string) Review { return NewReview(root, binding, reviewRun(exit, stdout, "")) }
	type path struct {
		group   Review
		ctx     context.Context
		code    string
		message string
	}
	live := context.Background()
	paths := map[string]path{
		"no runner":           {Review{Root: root, Binding: binding}, live, reviewFailedCode, "served only by corvint mcp"},
		"moved root":          {NewReview(moved, binding, reviewRun(0, clean, "")), live, "invalid-root", "repository unavailable"},
		"cancelled":           {NewReview(root, binding, reviewRun(0, clean, "")), cancelled, CancelledCode, ""},
		"silent":              {failing(""), live, reviewFailedCode, "corvint review failed"},
		"raw stderr":          {failing("panic: review\n"), live, reviewFailedCode, "panic: review"},
		"unlisted code":       {failing(`{"code":"unsupported-repository-guidance","error":"no such commit"}`), live, reviewFailedCode, "unsupported-repository-guidance: no such commit"},
		"unknown switch":      {failing(`{"code":"kill-switch-value-unknown","error":"CORVINT_SELECTION"}`), live, reviewFailedCode, "kill-switch-value-unknown: CORVINT_SELECTION"},
		"collision":           {printing(1, reviewStdout(t, repoenvelope.Terminator)), live, repoenvelope.CollisionCode, ""},
		"oversized":           {printing(1, reviewStdout(t, strings.Repeat("u", 2<<20))), live, reviewFailedCode, "run corvint review in the repository"},
		"no body":             {printing(0, ""), live, reviewFailedCode, ""},
		"another document":    {printing(0, `{"verdict":"CLEAN"}`), live, reviewFailedCode, ""},
		"cut short":           {printing(0, clean[:len(clean)-3]), live, reviewFailedCode, ""},
		"clean, exit 1":       {printing(1, clean), live, reviewFailedCode, ""},
		"findings, exit 0":    {printing(0, found), live, reviewFailedCode, ""},
		"clean, exit refused": {printing(2, clean), live, reviewFailedCode, ""},
	}
	for _, code := range reviewCommandCodes {
		paths["command "+code] = path{failing(fmt.Sprintf(`{"code":%q,"error":"refused","ok":false}`, code)), live, code, "refused"}
	}
	reached := map[string]bool{}
	for name, test := range paths {
		result, failure := test.group.Call(test.ctx, ReviewTool, map[string]any{"base": reviewBase})
		if failure != nil {
			t.Fatalf("%s: %#v", name, failure)
		}
		value := errorObject(t, result)
		code, _ := value["code"].(string)
		message, _ := value["error"].(string)
		if code != test.code || !strings.Contains(message, test.message) || value["profile"] != ReviewErrorProfile || value["mutates"] != false {
			t.Errorf("%s: %#v, want %s %q", name, value, test.code, test.message)
		}
		if !slices.Contains(rows[index].Errors, code) {
			t.Errorf("%s: %q is not in the table row", name, code)
		}
		reached[code] = true
	}
	for _, code := range ReviewErrors() {
		if !reached[code] {
			t.Errorf("no path drove %q", code)
		}
	}
}

// RVE-V1-010: a FINDINGS body is a successful result with the body as the parsed object.
func TestRVEV1010ReviewVerdictIsNotAnError(t *testing.T) {
	root, binding := boundRoot(t)
	for verdict, run := range map[string]ReviewRunner{
		reviewcheck.VerdictClean:    reviewRun(0, reviewStdout(t, ""), ""),
		reviewcheck.VerdictFindings: reviewRun(1, reviewStdout(t, "example.test/m/lib"), ""),
	} {
		result, failure := NewReview(root, binding, run).Call(context.Background(), ReviewTool, map[string]any{"base": reviewBase})
		structured, _ := result["structuredContent"].(map[string]any)
		if failure != nil || result["isError"] != false || structured["verdict"] != verdict {
			t.Errorf("%s: %#v %#v", verdict, result, failure)
		}
	}
}

// RVE-V1-010: receipt and docs_check come from the client. A name that leaves the repository, or
// passes a symbolic link, is review-input-invalid before the review runs, even when the file it
// reaches exists; a name inside the repository reaches the review as given, with the checked path.
func TestRVEV1010ReviewPathsStayInsideTheRepository(t *testing.T) {
	root, binding := boundRoot(t)
	outside := t.TempDir()
	for _, directory := range []string{root, outside, filepath.Join(root, ".git", "corvint"), filepath.Join(root, "sub")} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "saved.json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		"link.json": filepath.Join(outside, "saved.json"), "linked": outside, "inner.json": filepath.Join(root, "saved.json"),
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skipf("symbolic links: %v", err)
		}
	}
	up, err := filepath.Rel(root, filepath.Join(outside, "saved.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got *ReviewRequest
	clean := reviewStdout(t, "")
	group := NewReview(root, binding, func(_ context.Context, _ string, request ReviewRequest, stdout, _ io.Writer) (int, string) {
		got = &request
		_, _ = io.WriteString(stdout, clean)
		return 0, ""
	})
	call := func(file string) map[string]map[string]any {
		t.Helper()
		results := map[string]map[string]any{}
		for argument, value := range map[string]any{"receipt": []any{file}, "docs_check": file} {
			got = nil
			result, failure := group.Call(context.Background(), ReviewTool, map[string]any{"base": reviewBase, argument: value})
			if failure != nil {
				t.Fatalf("%s %q: %#v", argument, file, failure)
			}
			results[argument] = result
			if ran := got != nil; ran == (result["isError"] == true) {
				t.Errorf("%s %q: the review ran: %v; result %#v", argument, file, ran, result)
			}
		}
		return results
	}
	refused := map[string]string{
		"parent":              up,
		"parent and back":     "../" + filepath.Base(root) + "/saved.json",
		"parent inside":       "sub/../saved.json",
		"only the parent":     "..",
		"absolute outside":    filepath.Join(outside, "saved.json"),
		"absolute and parent": root + "/sub/../../" + filepath.Base(outside) + "/saved.json",
		"sibling prefix":      root + "-other/saved.json",
		"linked file":         "link.json",
		"linked directory":    "linked/saved.json",
		"link inside":         "inner.json",
		"absolute link":       filepath.Join(root, "link.json"),
		"directory":           "sub",
		"the root":            ".",
		"file as directory":   "saved.json/x",
		"not a path":          "saved\x00.json",
	}
	for name, file := range refused {
		for argument, result := range call(file) {
			value := errorObject(t, result)
			if message, _ := value["error"].(string); value["code"] != reviewInputInvalidCode || !strings.HasPrefix(message, argument+" ") {
				t.Errorf("%s: %s %q: %#v", name, argument, file, value)
			}
		}
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	for file, location := range map[string]string{
		"saved.json":                                 "saved.json",
		"./sub/saved.json":                           "sub/saved.json",
		".git/corvint/saved.json":                    ".git/corvint/saved.json",
		filepath.Join(root, "saved.json"):            "saved.json",
		filepath.Join(resolved, "sub", "saved.json"): "sub/saved.json",
		"absent.json":                                "absent.json",     // the command's own refusal
		"absent/new.json":                            "absent/new.json", // the same
	} {
		want := map[string]string{file: filepath.Join(resolved, filepath.FromSlash(location))}
		for argument, result := range call(file) {
			if result["isError"] != false || got == nil {
				t.Errorf("%s %q: %#v", argument, file, result)
				continue
			}
			if !reflect.DeepEqual(got.Files, want) {
				t.Errorf("%s %q: opens %q, want %q", argument, file, got.Files, want)
			}
		}
	}
}

// RVE-V1-010: arguments outside the closed schema are a JSON-RPC invalid-params error and the review
// does not run.
func TestRVEV1010ReviewArgumentsAreClosed(t *testing.T) {
	root, binding := boundRoot(t)
	group := NewReview(root, binding, func(context.Context, string, ReviewRequest, io.Writer, io.Writer) (int, string) {
		t.Error("the review ran")
		return 2, ""
	})
	many := make([]any, reviewReceiptsLimit+1)
	for i := range many {
		many[i] = "saved.json"
	}
	for name, arguments := range map[string]map[string]any{
		"no base":        {},
		"empty base":     {"base": ""},
		"base type":      {"base": 7},
		"long base":      {"base": strings.Repeat("a", reviewBaseLimit+1)},
		"unknown":        {"base": reviewBase, "root": "/"},
		"empty ticket":   {"base": reviewBase, "ticket": ""},
		"long ticket":    {"base": reviewBase, "ticket": strings.Repeat("a", reviewTicketLimit+1)},
		"receipt type":   {"base": reviewBase, "receipt": "saved.json"},
		"no receipt":     {"base": reviewBase, "receipt": []any{}},
		"empty receipt":  {"base": reviewBase, "receipt": []any{"saved.json", ""}},
		"receipt item":   {"base": reviewBase, "receipt": []any{1}},
		"many receipts":  {"base": reviewBase, "receipt": many},
		"docs type":      {"base": reviewBase, "docs_check": []any{"saved.json"}},
		"long docs path": {"base": reviewBase, "docs_check": strings.Repeat("a", reviewPathLimit+1)},
	} {
		if result, failure := group.Call(context.Background(), ReviewTool, arguments); failure == nil || failure.Code != -32602 {
			t.Errorf("%s: %#v %#v", name, result, failure)
		}
	}
	if _, failure := group.Call(context.Background(), AffectedTool, map[string]any{"base": reviewBase}); failure == nil {
		t.Error("the group answered another tool's name")
	}
}

// RVE-V1-010, DMF-V1-010: a refusal that repeating the call cannot change is not retryable and says
// what to do; one that may pass on a later call stays retryable. A code of the table row keeps its
// own answer, and a next beside a body that is not a review never turns into one.
func TestRVEV1010ReviewSaysWhetherToRepeat(t *testing.T) {
	root, binding := boundRoot(t)
	const step = "commit the listed paths"
	const dirty = `{"code":"unsupported-repository-guidance","error":"dirty worktree"}`
	run := func(run ReviewRunner) Review { return NewReview(root, binding, run) }
	_, _, staleNext := Detail(AffectedStaleCode, "")
	for name, test := range map[string]struct {
		group     Review
		code      string
		retryable bool
		next      string
	}{
		"settled refusal":   {run(settledRun(2, "", dirty, step)), reviewFailedCode, false, step},
		"passing refusal":   {run(settledRun(2, "", dirty, "")), reviewFailedCode, true, ""},
		"raw stderr":        {run(reviewRun(2, "", "panic: review\n")), reviewFailedCode, true, ""},
		"silent":            {run(reviewRun(2, "", "")), reviewFailedCode, true, ""},
		"cut short":         {run(reviewRun(0, reviewStdout(t, "")[:40], "")), reviewFailedCode, true, ""},
		"code with its own": {run(settledRun(2, "", `{"code":"self-binary-stale","error":"stale"}`, step)), AffectedStaleCode, false, staleNext},
		"no runner":         {Review{Root: root, Binding: binding}, reviewFailedCode, false, "call it on corvint mcp --tool-profile review"},
		"oversized":         {run(reviewRun(1, reviewStdout(t, strings.Repeat("u", 2<<20)), "")), reviewFailedCode, false, "run corvint review in the repository"},
	} {
		result, failure := test.group.Call(context.Background(), ReviewTool, map[string]any{"base": reviewBase})
		if failure != nil {
			t.Fatalf("%s: %#v", name, failure)
		}
		value := errorObject(t, result)
		if value["code"] != test.code || value["retryable"] != test.retryable || value["next"] != test.next {
			t.Errorf("%s: %#v, want %s retryable %v next %q", name, value, test.code, test.retryable, test.next)
		}
	}
}

// RVE-V1-010, DMF-V1-010: a call cancelled while the review runs is cancelled, whatever the review
// printed: a CLEAN body is not passed on.
func TestRVEV1010ReviewCancelledDuringTheRun(t *testing.T) {
	root, binding := boundRoot(t)
	for name, run := range map[string]ReviewRunner{
		"clean body": reviewRun(0, reviewStdout(t, ""), ""),
		"refusal":    settledRun(2, "", `{"code":"unsupported-repository-guidance","error":"git-read-failed"}`, "fetch it"),
	} {
		ctx, cancel := context.WithCancel(context.Background())
		group := NewReview(root, binding, func(ctx context.Context, root string, request ReviewRequest, stdout, stderr io.Writer) (int, string) {
			cancel()
			return run(ctx, root, request, stdout, stderr)
		})
		result, failure := group.Call(ctx, ReviewTool, map[string]any{"base": reviewBase})
		if failure != nil {
			t.Fatalf("%s: %#v", name, failure)
		}
		if value := errorObject(t, result); value["code"] != CancelledCode || value["verdict"] != nil {
			t.Errorf("%s: %#v", name, value)
		}
	}
}

// RVE-V1-010: one review runs at a time for a root, and a call that waits for its turn can be
// cancelled without running.
func TestRVEV1010OneReviewAtATime(t *testing.T) {
	root, binding := boundRoot(t)
	clean := reviewStdout(t, "")
	synctest.Test(t, func(t *testing.T) {
		var running, runs atomic.Int32
		release := make(chan struct{})
		group := NewReview(root, binding, func(_ context.Context, _ string, _ ReviewRequest, stdout, _ io.Writer) (int, string) {
			runs.Add(1)
			if now := running.Add(1); now != 1 {
				t.Errorf("%d reviews run at once", now)
			}
			defer running.Add(-1)
			<-release
			_, _ = io.WriteString(stdout, clean)
			return 0, ""
		})
		call := func(ctx context.Context) <-chan map[string]any {
			done := make(chan map[string]any, 1)
			go func() {
				result, _ := group.Call(ctx, ReviewTool, map[string]any{"base": reviewBase})
				done <- result
			}()
			synctest.Wait()
			return done
		}
		waiting, cancel := context.WithCancel(t.Context())
		defer cancel()
		first, second, third := call(t.Context()), call(waiting), call(t.Context())
		if runs.Load() != 1 {
			t.Errorf("%d reviews started before the first ended", runs.Load())
		}
		cancel()
		synctest.Wait()
		select {
		case result := <-second:
			if value := errorObject(t, result); value["code"] != CancelledCode {
				t.Errorf("the cancelled call answered %#v", value)
			}
		default:
			t.Error("the cancelled call still waits")
		}
		close(release)
		for _, done := range []<-chan map[string]any{first, third} {
			if result := <-done; result["isError"] != false {
				t.Errorf("%#v", result)
			}
		}
		if runs.Load() != 2 {
			t.Errorf("%d reviews ran, want 2", runs.Load())
		}
	})
}
