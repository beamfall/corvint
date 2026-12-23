package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/doccorpus"
)

// corpusWorkspaceRepos commits an application checkout and a separate end-to-end test checkout
// and declares both in app/.corvint/workspace.json.
func corpusWorkspaceRepos(t *testing.T) (string, string) {
	t.Helper()
	parent := t.TempDir()
	app, tests := filepath.Join(parent, "app"), filepath.Join(parent, "tests")
	cemWrite(t, app, "docs/login.md", "# Login\n\nUsers sign in with a password.\n")
	cemWrite(t, tests, "pages/login.md", "# Login page\n\nThe login page object opens the form.\n")
	cemWrite(t, tests, "pages/empty.md", "")
	for _, root := range []string{app, tests} {
		cemGit(t, root, "init", "-q")
		cemGit(t, root, "config", "user.name", "Corpus test")
		cemGit(t, root, "config", "user.email", "corpus@example.invalid")
		cemGit(t, root, "add", ".")
		cemGit(t, root, "commit", "-qm", "init")
	}
	cemWrite(t, app, ".corvint/workspace.json", `{"profile":"corvint-workspace/0","repos":{"app":{"root":".."},"e2e":{"root":"../../tests"}}}`)
	return app, tests
}

func corpusCLICode(t *testing.T, root string, args ...string) (string, string) {
	t.Helper()
	code, out, stderr := corpusCLI(t, root, append([]string{"docs", "corpus"}, args...)...)
	if code == 0 {
		return out, ""
	}
	var envelope struct{ Code string }
	if err := json.Unmarshal([]byte(stderr), &envelope); err != nil || envelope.Code == "" {
		t.Fatalf("%v: exit %d, stderr %s", args, code, stderr)
	}
	return "", envelope.Code
}

// TestDCPV1604DocsCorpusWorkspaceManifest: manifest reads the discovered, named or --repo
// workspace alike, scopes each alias by ALIAS:PATH, refuses an unscoped alias and a workspace
// combined with --repo, and with --no-workspace stays the single-root manifest byte for byte
// (DCP-V1-603, DCP-V1-604).
func TestDCPV1604DocsCorpusWorkspaceManifest(t *testing.T) {
	t.Parallel()
	app, tests := corpusWorkspaceRepos(t)
	revision := cemGit(t, app, "rev-parse", "HEAD")
	base := []string{"manifest", "--revision", revision, "--scope", "docs", "--timestamp", "2026-10-28T00:00:00Z"}
	discovered, code := corpusCLICode(t, app, append(base, "--scope", "e2e:pages")...)
	if code != "" || !strings.Contains(discovered, `"alias":"e2e"`) || !strings.Contains(discovered, `"root":"../tests"`) {
		t.Fatalf("discovered workspace manifest: %s %s", code, discovered)
	}
	named, _ := corpusCLICode(t, app, append(base, "--scope", "e2e:pages", "--workspace", filepath.Join(app, ".corvint/workspace.json"))...)
	flagged, _ := corpusCLICode(t, app, append(base, "--scope", "e2e:pages", "--repo", "e2e="+tests)...)
	if named != discovered || flagged != discovered {
		t.Fatalf("named or --repo workspace differs from the discovered one:\n%s\n%s\n%s", discovered, named, flagged)
	}
	single, code := corpusCLICode(t, app, append(base, "--no-workspace")...)
	m, err := doccorpus.InventoryScopes(context.Background(), app, revision, []string{"docs"}, doccorpus.ManifestSchema, "2026-10-28T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := doccorpus.Encode(m)
	if code != "" || single != string(want) {
		t.Fatalf("--no-workspace manifest is not the single-root manifest: %s", code)
	}
	for name, c := range map[string]struct {
		args []string
		code string
	}{
		"unscoped alias":          {base, "corpus-refused"},
		"workspace with --repo":   {append(base, "--workspace", filepath.Join(app, ".corvint/workspace.json"), "--repo", "e2e="+tests), "invalid-arguments"},
		"workspace with --no":     {append(base, "--workspace", filepath.Join(app, ".corvint/workspace.json"), "--no-workspace"), "invalid-arguments"},
		"malformed --repo":        {append(base, "--repo", "E2E="+tests), "invalid-arguments"},
		"extract without alias":   {[]string{"extract", "--profile", "p.json", "--revision", revision, "--repository", "e2e", "--no-workspace"}, "invalid-arguments"},
		"trace --id and --path":   {[]string{"trace", "--artifact", "corpus.json", "--id", "x", "--path", "docs/login.md"}, "invalid-arguments"},
		"trace qualifier no path": {[]string{"trace", "--artifact", "corpus.json", "--id", "x", "--repository", "e2e"}, "invalid-arguments"},
	} {
		if _, code := corpusCLICode(t, app, c.args...); code != c.code {
			t.Fatalf("%s: code %q, want %q", name, code, c.code)
		}
	}
}

// TestDCPV1604DocsCorpusWorkspaceTraceAndGaps: a corpus built from the workspace manifest answers
// trace and gaps for a path in either checkout, takes a matching named workspace, and refuses
// one whose alias it does not declare (DCP-V1-602, DCP-V1-604).
func TestDCPV1604DocsCorpusWorkspaceTraceAndGaps(t *testing.T) {
	t.Parallel()
	app, tests := corpusWorkspaceRepos(t)
	revision := cemGit(t, app, "rev-parse", "HEAD")
	manifest, code := corpusCLICode(t, app, "manifest", "--revision", revision, "--scope", "docs", "--scope", "e2e:pages", "--timestamp", "2026-10-28T00:00:00Z")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus-input.json", manifest)
	artifact, code := corpusCLICode(t, app, "build", "--manifest", "corpus-input.json")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus.json", artifact)
	type receipt struct {
		State          string
		PathResolution struct{ ID string } `json:"path_resolution"`
		Results        []struct {
			ID, Subject, Kind string
		}
	}
	read := func(op string, args ...string) receipt {
		t.Helper()
		out, code := corpusCLICode(t, app, append([]string{op, "--artifact", "corpus.json"}, args...)...)
		if code != "" {
			t.Fatalf("%v: %s", args, code)
		}
		var r receipt
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := read("trace", "--path", "docs/login.md"); r.State != "ready" || r.PathResolution.ID != "native:file:docs/login.md" {
		t.Fatalf("primary trace: %+v", r)
	}
	if r := read("trace", "--path", "pages/login.md", "--repository", "e2e", "--workspace", filepath.Join(app, ".corvint/workspace.json")); r.State != "ready" || r.PathResolution.ID != "native:file:e2e:pages/login.md" {
		t.Fatalf("test repository trace: %+v", r)
	}
	if r := read("gaps", "--path", "pages/empty.md", "--repository", "e2e"); len(r.Results) != 1 || r.Results[0].Subject != "native:file:e2e:pages/empty.md" {
		t.Fatalf("test repository gaps: %+v", r)
	}
	if err := os.MkdirAll(app+"-web", 0700); err != nil {
		t.Fatal(err)
	}
	if _, code := corpusCLICode(t, app, "info", "--artifact", "corpus.json", "--repo", "e2e="+tests); code != "" {
		t.Fatalf("matching --repo workspace: %q", code)
	}
	if _, code := corpusCLICode(t, app, "info", "--artifact", "corpus.json", "--repo", "e2e="+tests, "--repo", "web="+app+"-web"); code != "corpus-refused" {
		t.Fatalf("undeclared alias: %q, want corpus-refused", code)
	}
}

// TestDCPV1853DocsCorpusGetByPath: get answers for a file in either checkout, named by alias or
// root commit, takes exactly one of --id or --path, and by --id returns the bytes it always did.
func TestDCPV1853DocsCorpusGetByPath(t *testing.T) {
	t.Parallel()
	app, tests := corpusWorkspaceRepos(t)
	// One path in both repositories: neither read is ambiguous.
	for _, root := range []string{app, tests} {
		if err := os.MkdirAll(filepath.Join(root, "shared"), 0700); err != nil {
			t.Fatal(err)
		}
		cemWrite(t, root, "shared/same.md", "# Same path in "+filepath.Base(root)+"\n")
		cemGit(t, root, "add", "shared/same.md")
		cemGit(t, root, "commit", "-qm", "shared")
	}
	revision := cemGit(t, app, "rev-parse", "HEAD")
	manifest, code := corpusCLICode(t, app, "manifest", "--revision", revision, "--scope", "shared", "--scope", "e2e:shared", "--timestamp", "2026-10-28T00:00:00Z")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus-input.json", manifest)
	artifact, code := corpusCLICode(t, app, "build", "--manifest", "corpus-input.json")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus.json", artifact)
	base := []string{"get", "--artifact", "corpus.json"}
	lib := cemGit(t, tests, "rev-list", "--max-parents=0", "HEAD")
	for name, c := range map[string]struct {
		args []string
		id   string
	}{
		"primary":          {[]string{"--path", "shared/same.md"}, "native:file:shared/same.md"},
		"alias":            {[]string{"--path", "shared/same.md", "--repository", "e2e"}, "native:file:e2e:shared/same.md"},
		"root commit":      {[]string{"--path", "shared/same.md", "--repository", lib}, "native:file:e2e:shared/same.md"},
		"id, as it always": {[]string{"--id", "native:file:e2e:shared/same.md"}, "native:file:e2e:shared/same.md"},
	} {
		out, code := corpusCLICode(t, app, append(slices.Clone(base), c.args...)...)
		var r struct {
			State          string
			PathResolution *struct{ ID string } `json:"path_resolution"`
			Results        []struct{ ID string }
		}
		if code != "" || json.Unmarshal([]byte(out), &r) != nil {
			t.Fatalf("%s: %s", name, code)
		}
		if r.State != "ready" || len(r.Results) == 0 || r.Results[0].ID != c.id {
			t.Errorf("%s: %+v, want %s", name, r, c.id)
		}
		if byPath := slices.Contains(c.args, "--path"); byPath != (r.PathResolution != nil) || byPath && r.PathResolution.ID != c.id {
			t.Errorf("%s: path resolution %+v", name, r.PathResolution)
		}
	}
	for name, c := range map[string]struct {
		args []string
		code string
	}{
		"id and path":             {[]string{"--id", "native:file:shared/same.md", "--path", "shared/same.md"}, "invalid-arguments"},
		"path and an empty id":    {[]string{"--id=", "--path", "shared/same.md"}, "invalid-arguments"},
		"id and an empty path":    {[]string{"--id", "native:file:shared/same.md", "--path="}, "invalid-arguments"},
		"repository without path": {[]string{"--id", "native:file:shared/same.md", "--repository", "e2e"}, "invalid-arguments"},
		"neither":                 {nil, "invalid-arguments"},
		"empty path":              {[]string{"--path", " "}, "invalid-arguments"},
		"undeclared alias":        {[]string{"--path", "shared/same.md", "--repository", "web"}, "corpus-refused"},
		"undeclared repository":   {[]string{"--path", "shared/same.md", "--repository", strings.Repeat("9", 40)}, "corpus-refused"},
	} {
		if out, code := corpusCLICode(t, app, append(slices.Clone(base), c.args...)...); code != c.code {
			t.Errorf("%s: code %q, want %q: %s", name, code, c.code, out)
		}
	}
	// Without --id and --path the refusal is the one a missing --id always had.
	exit, out, stderr := corpusCLI(t, app, append([]string{"docs", "corpus"}, base...)...)
	if exit != 2 || out != "" || !strings.Contains(stderr, "missing required corpus option") {
		t.Errorf("get without --id or --path: exit %d, stdout %q, stderr %q", exit, out, stderr)
	}
}

// docsGetWireCorpus writes app's corpus.json, which declares the additional repository e2e.
func docsGetWireCorpus(t *testing.T, app string) {
	t.Helper()
	revision := cemGit(t, app, "rev-parse", "HEAD")
	manifest, code := corpusCLICode(t, app, "manifest", "--revision", revision, "--scope", "docs", "--scope", "e2e:pages", "--timestamp", "2026-10-28T00:00:00Z")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus-input.json", manifest)
	artifact, code := corpusCLICode(t, app, "build", "--manifest", "corpus-input.json")
	if code != "" {
		t.Fatal(code)
	}
	cemWrite(t, app, "corpus.json", artifact)
}

// docsGetWireCall is one tools/call request of corvint.docs_get.
func docsGetWireCall(id, arguments string) string {
	return `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{"name":"corvint.docs_get","arguments":` + arguments + `}}`
}

// TestDCPV1856MCPGetByPathMatchesTheCLI: corvint.docs_get by path answers over the wire with the
// receipt `docs corpus get --path` prints, and names the broken rule of a wrong selection in its
// -32602 data.
func TestDCPV1856MCPGetByPathMatchesTheCLI(t *testing.T) {
	t.Parallel()
	app, _ := corpusWorkspaceRepos(t)
	docsGetWireCorpus(t, app)
	responses := docsMCPChild(t, []string{"--root", app, "--corpus-artifact", "corpus.json"},
		docsGetWireCall("1", `{"path":"docs/login.md"}`),
		docsGetWireCall("2", `{"path":"docs/absent.md"}`),
		docsGetWireCall("3", `{"id":"native:file:docs/login.md","path":"docs/login.md"}`),
		docsGetWireCall("4", `{}`),
		docsGetWireCall("5", `{"id":"native:file:docs/login.md","repository":"e2e"}`),
		docsGetWireCall("6", `{"path":"pages/login.md","repository":"e2e"}`),
	)
	for id, c := range map[string][]string{"1": {"docs/login.md"}, "2": {"docs/absent.md"}, "6": {"pages/login.md", "--repository", "e2e"}} {
		path := c[0]
		out, code := corpusCLICode(t, app, append([]string{"get", "--artifact", "corpus.json", "--path"}, c...)...)
		if code != "" {
			t.Fatalf("%s: %s", path, code)
		}
		result, _ := responses[id]["result"].(map[string]any)
		raw, err := json.Marshal(result["structuredContent"])
		var cli, mcp doccorpus.Receipt
		if err != nil || json.Unmarshal(raw, &mcp) != nil || json.Unmarshal([]byte(out), &cli) != nil {
			t.Fatalf("%s: %v %v", path, err, responses[id])
		}
		if !reflect.DeepEqual(cli, mcp) || mcp.PathResolution == nil || mcp.PathResolution.Path != path {
			t.Errorf("%s: the tool differs from the CLI:\nmcp %+v\ncli %+v", path, mcp, cli)
		}
	}
	for id, want := range map[string][3]string{
		"3": {"invalid-argument", "arguments", "both were given"},
		"4": {"missing-argument", "arguments.id", "neither was given"},
		"5": {"invalid-argument", "arguments", "repository only with path"},
	} {
		failure, _ := responses[id]["error"].(map[string]any)
		data, _ := failure["data"].(map[string]any)
		message, _ := data["message"].(string)
		if failure["code"] != float64(-32602) || data["reason"] != want[0] || data["code"] != want[0] || data["field"] != want[1] || !strings.Contains(message, want[2]) || data["retryable"] != false {
			t.Errorf("call %s: %v", id, responses[id])
		}
	}
}

// TestDCPV1856MCPGetByIDOverTheWire: over the wire a valid call by ID still answers with the receipt
// of `docs corpus get --id`, and names no path. A refused one is not byte-identical to what it was:
// the arguments its -32602 data allows now include path and repository.
func TestDCPV1856MCPGetByIDOverTheWire(t *testing.T) {
	t.Parallel()
	app, _ := corpusWorkspaceRepos(t)
	docsGetWireCorpus(t, app)
	responses := docsMCPChild(t, []string{"--root", app, "--corpus-artifact", "corpus.json"},
		docsGetWireCall("1", `{"id":"native:file:docs/login.md"}`),
		docsGetWireCall("2", `{"id":"native:file:docs/login.md","bogus":1}`),
	)
	out, code := corpusCLICode(t, app, "get", "--artifact", "corpus.json", "--id", "native:file:docs/login.md")
	if code != "" {
		t.Fatal(code)
	}
	result, _ := responses["1"]["result"].(map[string]any)
	raw, err := json.Marshal(result["structuredContent"])
	var cli, mcp doccorpus.Receipt
	if err != nil || json.Unmarshal(raw, &mcp) != nil || json.Unmarshal([]byte(out), &cli) != nil {
		t.Fatalf("%v %v", err, responses["1"])
	}
	if !reflect.DeepEqual(cli, mcp) || mcp.State != "ready" || strings.Contains(string(raw), "path_resolution") {
		t.Errorf("the tool differs from the CLI:\nmcp %s\ncli %s", raw, out)
	}
	failure, _ := responses["2"]["error"].(map[string]any)
	data, _ := failure["data"].(map[string]any)
	allowed := []any{"caller_revision", "id", "limit", "path", "repository", "retirement"}
	if failure["code"] != float64(-32602) || data["reason"] != "unknown-argument" || data["field"] != "arguments.bogus" || !reflect.DeepEqual(data["allowed"], allowed) {
		t.Errorf("unknown member: %v", responses["2"])
	}
}
