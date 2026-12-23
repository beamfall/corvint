// SPDX-License-Identifier: Apache-2.0

package corpusbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/mcp/protocol"
)

// docsGetFixture builds the same corpus on every run: fixed contents, dates and identities, so its
// commits, artifact and receipts are byte-stable. The primary repository and the additional one,
// declared under the alias e2e, both hold docs/shared.md. It returns the primary root and the
// additional repository's root commit.
func docsGetFixture(t *testing.T) (string, string) {
	t.Helper()
	parent := t.TempDir()
	git := func(root string, args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.autocrlf=false", "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)...)
		c.Env = append(os.Environ(), "GIT_AUTHOR_DATE=2026-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T00:00:00Z")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	files := map[string]map[string]string{
		"app":   {"docs/login.md": "# Login\n\nUsers sign in with a password.\n\n## Reset\n\nA link resets it.\n", "docs/shared.md": "# Shared\n\nThe app copy.\n"},
		"tests": {"docs/shared.md": "# Shared\n\nThe tests copy.\n"},
	}
	revisions := map[string]string{}
	for name, contents := range files {
		root := filepath.Join(parent, name)
		for path, content := range contents {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git(root, "init", "-q", "--object-format=sha1")
		git(root, "add", ".")
		git(root, "commit", "-qm", name)
		revisions[name] = git(root, "rev-parse", "HEAD")
	}
	app := filepath.Join(parent, "app")
	m, err := doccorpus.InventoryWorkspace(context.Background(), app, revisions["app"], []string{"docs"}, doccorpus.ManifestSchemaV2, "2026-10-28T00:00:00Z",
		[]doccorpus.WorkspaceRepository{{Alias: "e2e", Root: filepath.Join(parent, "tests"), Scopes: []string{"docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := doccorpus.Build(context.Background(), app, m)
	if err != nil {
		t.Fatal(err)
	}
	data, err := doccorpus.Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "corpus.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return app, revisions["tests"]
}

func docsGetRegistry(t *testing.T, root string) *Registry {
	t.Helper()
	registry, err := New(root, "corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

// docsGetByIDCases are the calls recorded in testdata/docs-get-by-id.jsonl.
var docsGetByIDCases = []string{
	`{"id":"native:file:docs/login.md"}`,
	`{"id":"native:file:docs/shared.md"}`,
	`{"id":"native:file:e2e:docs/shared.md"}`,
	`{"id":"native:file:docs/login.md","limit":1}`,
	`{"id":"native:file:docs/login.md","limit":1,"offset":1}`,
	`{"id":"native:file:docs/login.md","retirement":{"evaluated_at":"2026-10-29T00:00:00Z","max_age_seconds":60}}`,
	`{"id":"native:file:docs/login.md","caller_revision":"0123456789012345678901234567890123456789"}`,
	`{"id":"docs/login.md"}`,
	`{"id":"no-such-subject"}`,
	`{"id":""}`,
	`{"id":7}`,
	`{"id":"native:file:docs/login.md","query":"login"}`,
	`{"id":"native:file:docs/login.md","limit":0}`,
}

// TestDCPV1856DocsGetByIDKeepsItsBytes: a call with an ID returns the whole result it returned
// before docs_get took a path. The recording was made with the code of commit 303ad6304, which
// had no path form; only the timing in _meta is left out. It was made at the bridge, where a
// refusal's error data is still null: the server adds that data, and its list of allowed arguments
// now holds path and repository (TestDCPV1856MCPGetByIDOverTheWire in cmd/corvint-docs).
func TestDCPV1856DocsGetByIDKeepsItsBytes(t *testing.T) {
	t.Parallel()
	root, _ := docsGetFixture(t)
	group := Group{Registry: docsGetRegistry(t, root)}
	var got bytes.Buffer
	for _, raw := range docsGetByIDCases {
		var arguments map[string]any
		if err := json.Unmarshal([]byte(raw), &arguments); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := group.Call(context.Background(), "corvint.docs_get", arguments)
		delete(result, "_meta")
		line, err := json.Marshal(map[string]any{"arguments": raw, "result": result, "error": rpcErr})
		if err != nil {
			t.Fatal(err)
		}
		got.Write(append(line, '\n'))
	}
	want, err := os.ReadFile(filepath.Join("testdata", "docs-get-by-id.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := bytes.Split(got.Bytes(), []byte("\n")), bytes.Split(want, []byte("\n"))
	if len(gotLines) != len(wantLines) {
		t.Fatalf("%d calls, %d recorded", len(gotLines)-1, len(wantLines)-1)
	}
	for i := range wantLines {
		if !bytes.Equal(gotLines[i], wantLines[i]) {
			t.Errorf("call %d differs from its recording\ngot  %s\nwant %s", i, gotLines[i], wantLines[i])
		}
	}
}

// docsGetReceipt is what the path tests read of an answer.
type docsGetReceipt struct {
	State          string
	Miss           string
	Results        []struct{ ID string }
	PathResolution *doccorpus.PathResolution `json:"path_resolution"`
}

func (r docsGetReceipt) ids() []string {
	ids := []string{}
	for _, result := range r.Results {
		ids = append(ids, result.ID)
	}
	return ids
}

// docsGet calls the tool and returns its receipt with its whole text, or its refusal,
// a tool failure included.
func docsGet(t *testing.T, r *Registry, arguments string) (docsGetReceipt, string, *Error) {
	t.Helper()
	structured, text, failure, refused := r.Call(context.Background(), "corvint.docs_get", []byte(arguments))
	if refused != nil {
		return docsGetReceipt{}, "", refused
	}
	if failure != nil {
		return docsGetReceipt{}, "", &Error{failure.Code + ": " + failure.Message}
	}
	raw, err := json.Marshal(structured)
	if err != nil {
		t.Fatal(err)
	}
	var receipt docsGetReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt, text, nil
}

// TestDCPV1856DocsGetByPath: the path form answers with the record its ID names, in the primary
// repository or in one named by alias or root commit; one path in two repositories is not
// ambiguous.
func TestDCPV1856DocsGetByPath(t *testing.T) {
	t.Parallel()
	root, tests := docsGetFixture(t)
	registry := docsGetRegistry(t, root)
	for name, c := range map[string]struct{ arguments, id string }{
		"primary":     {`{"path":"docs/shared.md"}`, "native:file:docs/shared.md"},
		"alias":       {`{"path":"docs/shared.md","repository":"e2e"}`, "native:file:e2e:docs/shared.md"},
		"root commit": {`{"path":"docs/shared.md","repository":"` + tests + `"}`, "native:file:e2e:docs/shared.md"},
	} {
		byPath, _, refused := docsGet(t, registry, c.arguments)
		if refused != nil {
			t.Fatalf("%s: %s", name, refused.Code)
		}
		byID, _, refused := docsGet(t, registry, `{"id":"`+c.id+`"}`)
		if refused != nil {
			t.Fatalf("%s by id: %s", name, refused.Code)
		}
		if byPath.State != "ready" || !slices.Contains(byPath.ids(), c.id) || !slices.Equal(byPath.ids(), byID.ids()) {
			t.Errorf("%s: state %s results %v, by id %v", name, byPath.State, byPath.ids(), byID.ids())
		}
		if byPath.PathResolution == nil || byPath.PathResolution.Path != "docs/shared.md" || byPath.PathResolution.ID != c.id || byID.PathResolution != nil {
			t.Errorf("%s: path resolution %+v, by id %+v", name, byPath.PathResolution, byID.PathResolution)
		}
	}
	first, _, refused := docsGet(t, registry, `{"path":"docs/login.md","limit":1,"offset":1}`)
	if refused != nil || len(first.Results) != 1 {
		t.Errorf("limit and offset with a path: %+v %v", first, refused)
	}
}

// TestDCPV1856DocsGetPathStaysInTheCorpus: a path is only compared with the paths the corpus
// records, so one that is absent, spelled otherwise or leads out of the root finds nothing and
// no file is opened for it.
func TestDCPV1856DocsGetPathStaysInTheCorpus(t *testing.T) {
	t.Parallel()
	const secret = "quokka-outside-the-root"
	root, _ := docsGetFixture(t)
	outside := filepath.Join(filepath.Dir(root), "outside.md")
	if err := os.WriteFile(outside, []byte("# "+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "docs", "escape.md")); err != nil {
		t.Fatal(err)
	}
	registry := docsGetRegistry(t, root)
	for name, path := range map[string]string{
		"missing file":                 "docs/absent.md",
		"outside the root":             "../outside.md",
		"dot-dot back into the root":   "docs/../docs/login.md",
		"leading dot":                  "./docs/login.md",
		"symlink out of the root":      "docs/escape.md",
		"directory":                    "docs",
		"directory with slash":         "docs/",
		"absolute, outside the root":   outside,
		"absolute, inside the root":    filepath.Join(root, "docs", "login.md"),
		"wrong case":                   "docs/Login.md",
		"blank":                        " ",
		"only in the other repository": "tests/docs/shared.md",
	} {
		argument, err := json.Marshal(map[string]string{"path": path})
		if err != nil {
			t.Fatal(err)
		}
		receipt, text, refused := docsGet(t, registry, string(argument))
		if refused != nil {
			t.Errorf("%s: %s", name, refused.Code)
			continue
		}
		if receipt.State != "empty" || receipt.Miss != "no-match" || len(receipt.Results) != 0 {
			t.Errorf("%s: state %s miss %s results %v", name, receipt.State, receipt.Miss, receipt.ids())
		}
		if receipt.PathResolution == nil || receipt.PathResolution.Path != path {
			t.Errorf("%s: path resolution %+v", name, receipt.PathResolution)
		}
		if strings.Contains(text, secret) {
			t.Errorf("%s: the answer holds the content of a file outside the root", name)
		}
	}
}

// TestDCPV1856DocsGetPathWithSeveralRecords: a path at which several subjects are anchored is
// refused with their IDs; it never answers with one of them.
func TestDCPV1856DocsGetPathWithSeveralRecords(t *testing.T) {
	t.Parallel()
	root, additional := multiRepositoryFixture(t, [3]int{1, 1, 2})
	head, err := exec.Command("git", "-C", additional[1], "rev-list", "--max-parents=0", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	repository := strings.TrimSpace(string(head))
	registry := docsGetRegistry(t, root)
	_, _, refused := docsGet(t, registry, `{"path":"guide2/p00001.md","repository":"`+repository+`"}`)
	if refused == nil || !strings.HasPrefix(refused.Code, "corpus-path-ambiguous: 2 subjects are anchored at guide2/p00001.md") || !strings.HasSuffix(refused.Code, "get one by id: adapter:lib2-1, adapter:test-0") {
		t.Fatalf("got %+v", refused)
	}
	one, _, refused := docsGet(t, registry, `{"path":"guide2/p00000.md","repository":"`+repository+`"}`)
	if refused != nil || one.PathResolution == nil || one.PathResolution.ID != "adapter:lib2-0" {
		t.Fatalf("one record: %+v %+v", one, refused)
	}
}

// TestDCPV1856DocsGetTakesExactlyOneSelector: both and neither are refused by name in the closed
// -32602 data, as is a repository without a path; the transport code stays invalid-arguments.
func TestDCPV1856DocsGetTakesExactlyOneSelector(t *testing.T) {
	t.Parallel()
	root, _ := docsGetFixture(t)
	registry := docsGetRegistry(t, root)
	group := Group{Registry: registry}
	const id, path = `"id":"native:file:docs/login.md"`, `"path":"docs/login.md"`
	for name, c := range map[string]struct{ arguments, reason, field, message string }{
		"both":                      {`{` + id + `,` + path + `}`, "invalid-argument", "arguments", "exactly one of id or path; both were given"},
		"both, empty id":            {`{"id":"",` + path + `}`, "invalid-argument", "arguments", "exactly one of id or path; both were given"},
		"both, empty path":          {`{` + id + `,"path":""}`, "invalid-argument", "arguments", "exactly one of id or path; both were given"},
		"neither":                   {`{}`, "missing-argument", "arguments.id", "exactly one of id or path; neither was given"},
		"neither, repository":       {`{"repository":"e2e"}`, "missing-argument", "arguments.id", "exactly one of id or path; neither was given"},
		"repository without a path": {`{` + id + `,"repository":"e2e"}`, "invalid-argument", "arguments", "repository only with path"},
		"path over the bound":       {`{"path":"` + strings.Repeat("a", 1025) + `"}`, "invalid-argument", "arguments.path", "at most 1024 bytes"},
		"path over it in bytes":     {`{"path":"` + strings.Repeat("\u00e9", 600) + `"}`, "invalid-argument", "arguments.path", "at most 1024 bytes"},
		"empty path":                {`{"path":""}`, "", "", ""},
		"path of another type":      {`{"path":7}`, "", "", ""},
		"empty repository":          {`{` + path + `,"repository":""}`, "", "", ""},
		"paths":                     {`{"paths":["docs/login.md"]}`, "", "", ""},
	} {
		if _, _, refused := docsGet(t, registry, c.arguments); refused == nil || refused.Code != "invalid-arguments" {
			t.Errorf("%s: %+v", name, refused)
		}
		var arguments map[string]any
		if err := json.Unmarshal([]byte(c.arguments), &arguments); err != nil {
			t.Fatal(err)
		}
		_, rpcErr := group.Call(context.Background(), "corvint.docs_get", arguments)
		if rpcErr == nil || rpcErr.Code != -32602 || rpcErr.Message != "Invalid params" {
			t.Errorf("%s: %+v", name, rpcErr)
			continue
		}
		data, _ := rpcErr.Data.(protocol.InvalidParamsData)
		if data.Reason != c.reason || data.Field != c.field || !strings.Contains(data.Message, c.message) || c.message != "" && data.Next == "" {
			t.Errorf("%s: %+v", name, rpcErr.Data)
		}
	}
	// The path bound counts bytes: 1,024 of them are an ordinary miss, in any number of characters.
	for _, long := range []string{strings.Repeat("a", 1024), strings.Repeat("\u00e9", 512)} {
		if receipt, _, refused := docsGet(t, registry, `{"path":"`+long+`"}`); refused != nil || receipt.Miss != "no-match" {
			t.Errorf("path of 1,024 bytes: %s %+v", receipt.Miss, refused)
		}
	}
	// An over-long id keeps the refusal it had, and an undeclared repository has the CLI's.
	for name, arguments := range map[string]string{
		"id over the bound":      `{"id":"` + strings.Repeat("a", 1025) + `"}`,
		"undeclared alias":       `{` + path + `,"repository":"web"}`,
		"undeclared root commit": `{` + path + `,"repository":"` + strings.Repeat("9", 40) + `"}`,
	} {
		if _, _, refused := docsGet(t, registry, arguments); refused == nil || !strings.HasPrefix(refused.Code, "corpus-refused: ") {
			t.Errorf("%s: %+v", name, refused)
		}
	}
}
