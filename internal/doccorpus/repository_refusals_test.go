package doccorpus

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestDCPV1850AnchorAtUndeclaredRevision: an anchor at a revision the manifest declares nowhere is
// refused with its own code, naming the repository and the revision the anchor gave. An anchor at
// a declared revision that names another repository keeps the DCP-V1-177 refusal.
func TestDCPV1850AnchorAtUndeclaredRevision(t *testing.T) {
	t.Parallel()
	undeclared := strings.Repeat("d", 40)
	refused := func(repository string) string {
		return "corpus-revision-undeclared: anchor at doc.md names repository " + repository + " at revision " + undeclared + ", which the manifest does not declare"
	}
	t.Run("declared additional repository", func(t *testing.T) {
		t.Parallel()
		root, m, extra := additionalRepositoryFixture(t, func(_ *ProviderRecord, a *Anchor) { a.Revision = undeclared })
		if _, err := Build(context.Background(), root, m); corpusCode(err) != refused(extra.ID) {
			t.Fatalf("got %q, want %q", corpusCode(err), refused(extra.ID))
		}
	})
	t.Run("undeclared repository", func(t *testing.T) {
		t.Parallel()
		other := strings.Repeat("e", 40)
		root, m, _ := additionalRepositoryFixture(t, func(_ *ProviderRecord, a *Anchor) { a.Repository, a.Revision = other, undeclared })
		if _, err := Build(context.Background(), root, m); corpusCode(err) != refused(other) {
			t.Fatalf("got %q, want %q", corpusCode(err), refused(other))
		}
	})
	t.Run("primary repository", func(t *testing.T) {
		t.Parallel()
		primary := ""
		root, m, _ := additionalRepositoryFixture(t, func(r *ProviderRecord, a *Anchor) {
			primary = r.Source.ID
			a.Repository, a.Revision = primary, undeclared
		})
		if _, err := Build(context.Background(), root, m); corpusCode(err) != refused(primary) {
			t.Fatalf("got %q, want %q", corpusCode(err), refused(primary))
		}
	})
	t.Run("malformed revision is not echoed", func(t *testing.T) {
		t.Parallel()
		root, m, _ := additionalRepositoryFixture(t, func(_ *ProviderRecord, a *Anchor) { a.Revision = "HEAD" })
		if _, err := Build(context.Background(), root, m); corpusCode(err) != "corpus-refused: invalid anchor identity or reason" {
			t.Fatalf("got %q", corpusCode(err))
		}
	})
	t.Run("undeclared path at a declared revision", func(t *testing.T) {
		t.Parallel()
		root, m, _ := additionalRepositoryFixture(t, func(_ *ProviderRecord, a *Anchor) { a.Path = "other.md" })
		if _, err := Build(context.Background(), root, m); corpusCode(err) != "corpus-refused: anchor input was not declared" {
			t.Fatalf("got %q", corpusCode(err))
		}
	})
}

// TestDCPV1851NativeInputsNameUnsupportedRepository: a native provider or input pinned in an
// additional repository that native inputs do not read is refused with a typed reason.
func TestDCPV1851NativeInputsNameUnsupportedRepository(t *testing.T) {
	t.Parallel()
	app, tests := workspaceRepos(t)
	m := workspaceManifest(t, app, tests)
	extra := m.AdditionalRepositories[0]
	prefix := "corpus-refused: repository-unsupported: "
	at := " additional repository " + extra.ID + " at revision "

	unaliased := m
	unaliased.AdditionalRepositories = []AdditionalRepository{{ID: extra.ID, Revision: extra.Revision, Root: extra.Root}}
	if _, err := Build(context.Background(), app, unaliased); corpusCode(err) != prefix+"native inputs do not support"+at+extra.Revision+": it declares no workspace alias" {
		t.Fatalf("unaliased repository: %q", corpusCode(err))
	}

	further := m
	old := strings.Repeat("0", 39) + "1"
	further.AdditionalRepositories = []AdditionalRepository{{ID: extra.ID, Revision: extra.Revision, Revisions: []string{old}, Root: extra.Root, Alias: extra.Alias}}
	further.Inputs = slices.Clone(m.Inputs)
	further.Scopes = append(slices.Clone(m.Scopes), Scope{"pages", old})
	for i, in := range further.Inputs {
		if in.Revision == extra.Revision {
			further.Inputs[i].Revision = old
		}
	}
	if _, err := Build(context.Background(), app, further); corpusCode(err) != prefix+"native inputs do not support"+at+old+": only its declared revision is read" {
		t.Fatalf("further pinned revision: %q", corpusCode(err))
	}

	provider := m
	provider.Providers = slices.Clone(m.Providers)
	provider.Providers[0].Revision = extra.Revision
	if _, err := Build(context.Background(), app, provider); corpusCode(err) != prefix+"a native provider does not support"+at+extra.Revision+": its revision is the primary repository's" {
		t.Fatalf("native provider revision: %q", corpusCode(err))
	}
}

// TestDCPV1851PrimaryOnlyAnchorsNameUnsupportedRepository: test-knowledge, flow-relation and
// claim-audit anchors read only the primary repository, so one naming a declared additional
// repository is refused with a typed reason, wherever in the record it is.
func TestDCPV1851PrimaryOnlyAnchorsNameUnsupportedRepository(t *testing.T) {
	t.Parallel()
	id, revision := strings.Repeat("a", 40), strings.Repeat("b", 40)
	primary := Repository{ID: strings.Repeat("1", 40), Revision: strings.Repeat("2", 40)}
	c := &compiler{manifest: Manifest{Schema: ManifestSchemaV2, Repository: primary, AdditionalRepositories: []AdditionalRepository{{ID: id, Revision: revision, Root: "../lib"}}}}
	anchor := func(repository, rev string) Anchor {
		digest := strings.Repeat("c", 64)
		return Anchor{Repository: repository, Revision: rev, Path: "doc.md", Blob: strings.Repeat("d", 40), SHA256: digest, Start: 1, End: 1, SpanSHA256: digest, Authority: "external-provider", Kind: "declared", Reason: "reviewed example"}
	}
	local, foreign := anchor(primary.ID, primary.Revision), anchor(id, revision)
	knowledge := func(edit func(*TestKnowledgeRecord)) error {
		r := TestKnowledgeRecord{ID: "tk:one", Kind: "unit", Framework: "go test", Title: "one", Entry: "one", Actor: "caller", Behavior: "one", Setup: []string{}, Asserted: []string{"one"}, Verdict: "bound", Docs: TestKnowledgeDocs{State: "consistent"}, Trust: "run-unreviewed", Test: local, Sources: []Anchor{local}, Receipt: &local, Reviews: []string{}, Flows: []string{}, Stubs: []TestKnowledgeStub{}}
		edit(&r)
		return c.admitTestKnowledge(Provider{ID: "tk"}, ProviderRecord{TestKnowledge: &TestKnowledgeSet{Revision: primary.Revision, Records: []TestKnowledgeRecord{r}}})
	}
	if err := knowledge(func(*TestKnowledgeRecord) {}); err != nil {
		t.Fatalf("primary anchors refused: %v", err)
	}
	want := func(what string) string {
		return "corpus-refused: repository-unsupported: " + what + " anchors do not support additional repository " + id + " at revision " + revision + ": only the primary repository is read"
	}
	for name, edit := range map[string]func(*TestKnowledgeRecord){
		"test":    func(r *TestKnowledgeRecord) { r.Test = foreign },
		"source":  func(r *TestKnowledgeRecord) { r.Sources = []Anchor{foreign} },
		"receipt": func(r *TestKnowledgeRecord) { r.Receipt = &foreign },
	} {
		if got := corpusCode(knowledge(edit)); got != want("test-knowledge") {
			t.Fatalf("%s: got %q, want %q", name, got, want("test-knowledge"))
		}
	}
	relation := FlowRelationRecord{ID: "fr:one", Kind: "external", Flow: "adapter:flow", System: "mail", Review: "unreviewed", Source: &foreign}
	for review := range flowRelationReviews {
		relation.Review = review
	}
	if got := corpusCode(c.admitFlowRelations(Provider{ID: "fr"}, ProviderRecord{FlowRelations: &FlowRelationSet{Revision: primary.Revision, Records: []FlowRelationRecord{relation}}})); got != want("flow-relation") {
		t.Fatalf("flow relation: %q", got)
	}
	audit := ClaimAuditRecord{ID: "ca:one", ClaimID: "adapter:claim", SpanSHA256: local.SpanSHA256, Reviewer: "reviewer", Evidence: []Anchor{foreign}}
	for verdict := range claimAuditVerdicts {
		audit.Verdict = verdict
	}
	for method := range claimAuditMethods {
		audit.Method = method
	}
	if got := corpusCode(c.admitClaimAudits(Provider{ID: "ca"}, ProviderRecord{ClaimAudits: &ClaimAuditSet{Records: []ClaimAuditRecord{audit}}})); got != want("claim-audit") {
		t.Fatalf("claim audit: %q", got)
	}
}

// TestDCPV1852BehaviorRepositoryGapNamesAdditionalRepository: a /2 behavior member that the
// manifest declares as an additional repository keeps its gap kind, and the reason names the
// repository and revision instead of claiming that no declaration exists.
func TestDCPV1852BehaviorRepositoryGapNamesAdditionalRepository(t *testing.T) {
	t.Parallel()
	member := BehaviorRepository{strings.Repeat("1", 40), strings.Repeat("8", 40)}
	reason := func(additional []AdditionalRepository) string {
		root, m, data := behaviorV2Fixture(t, nil, nil)
		_ = root
		var p ProviderRecord
		if err := decode(data, &p); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(p.BehaviorContracts.Repositories, member) {
			t.Fatalf("fixture lost its external member: %+v", p.BehaviorContracts.Repositories)
		}
		m.AdditionalRepositories = additional
		c := &compiler{root: root, manifest: m, artifact: &Artifact{}}
		// The primary anchors are not pinned here; the member gaps come first.
		_ = c.importBehaviorV2(p)
		for _, g := range c.artifact.Gaps {
			if g.Subject == member.RootCommit && g.Kind == "repository-evidence-unavailable" {
				return g.Reason
			}
		}
		t.Fatalf("no gap for the external member: %+v", c.artifact.Gaps)
		return ""
	}
	if got := reason(nil); got != "external repository bytes and live revision were not observed by this local corpus" {
		t.Fatalf("undeclared member reason changed: %q", got)
	}
	want := "repository-unsupported: /2 behavior repositories do not support additional repository " + member.RootCommit + " at revision " + member.Revision + ": only the primary repository is read"
	if got := reason([]AdditionalRepository{{ID: member.RootCommit, Revision: member.Revision, Root: "../lib"}}); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestDCPV1853GetByPathInEitherRepository: get takes a path and a repository, so one path held by
// two repositories selects one record in each, aliased or not.
func TestDCPV1853GetByPathInEitherRepository(t *testing.T) {
	t.Parallel()
	app, tests := workspaceRepos(t)
	// The same path in both repositories.
	if err := os.WriteFile(filepath.Join(app, "docs/shared.md"), []byte("# Shared\n\nThe app copy.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tests, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tests, "docs/shared.md"), []byte("# Shared\n\nThe tests copy.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{app, tests} {
		git(t, root, "add", ".")
		git(t, root, "commit", "-qm", "shared path")
	}
	m, err := InventoryWorkspace(context.Background(), app, git(t, app, "rev-parse", "HEAD"), []string{"docs", "src"}, ManifestSchema, "2026-10-28T00:00:00Z", []WorkspaceRepository{{Alias: "e2e", Root: tests, Scopes: []string{"docs", "pages"}}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := Build(context.Background(), app, m)
	if err != nil {
		t.Fatal(err)
	}
	extra := m.AdditionalRepositories[0]
	for _, c := range []struct{ repository, id string }{
		{"", "native:file:docs/shared.md"},
		{m.Repository.ID, "native:file:docs/shared.md"},
		{"e2e", "native:file:e2e:docs/shared.md"},
		{extra.ID, "native:file:e2e:docs/shared.md"},
	} {
		r, err := Query(a, Request{Operation: "get", Path: "docs/shared.md", Repository: c.repository}, "fresh", nil)
		if err != nil {
			t.Fatal(err)
		}
		owner := m.Repository.ID
		if strings.Contains(c.id, "e2e") {
			owner = extra.ID
		}
		if r.State != "ready" || r.PathResolution == nil || *r.PathResolution != (PathResolution{Repository: owner, Path: "docs/shared.md", ID: c.id}) {
			t.Fatalf("get in %q: state %s resolution %+v", c.repository, r.State, r.PathResolution)
		}
		byID, err := Query(a, Request{Operation: "get", ID: c.id}, "fresh", nil)
		if err != nil {
			t.Fatal(err)
		}
		if byID.PathResolution != nil || !slices.Contains(receiptIDs(r), c.id) || !slices.Equal(receiptIDs(r), receiptIDs(byID)) {
			t.Fatalf("get by path returned %v, by id %v", receiptIDs(r), receiptIDs(byID))
		}
		for _, citation := range r.Citations {
			if citation.Repository != owner {
				t.Fatalf("get in %q cited %s", c.repository, citation.Repository)
			}
		}
	}
	for name, request := range map[string]Request{
		"qualified id and path": {Operation: "get", ID: "native:file:docs/shared.md", Path: "docs/shared.md", Repository: "e2e"},
		"undeclared repository": {Operation: "get", Path: "docs/shared.md", Repository: strings.Repeat("e", 40)},
		"qualified id":          {Operation: "get", ID: "native:file:docs/shared.md", Repository: "e2e"},
	} {
		if _, err := Query(a, request, "fresh", nil); !strings.HasPrefix(corpusCode(err), "corpus-refused: ") {
			t.Fatalf("%s: %q", name, corpusCode(err))
		}
	}
	// A get by ID has always ignored a path; it still does.
	both, err := Query(a, Request{Operation: "get", ID: "native:file:docs/shared.md", Path: "docs/absent.md"}, "fresh", nil)
	if err != nil || both.PathResolution != nil || !slices.Contains(receiptIDs(both), "native:file:docs/shared.md") {
		t.Fatalf("get by id with a path: %+v %v", both, err)
	}
	missing, err := Query(a, Request{Operation: "get", Path: "docs/absent.md", Repository: "e2e"}, "fresh", nil)
	if err != nil || len(missing.Results) != 0 || missing.State == "ready" {
		t.Fatalf("absent path: %+v %v", missing, err)
	}
}

// TestDCPV1853GetByPathWithoutAlias: an additional repository without an alias holds no native
// file subject, so the path selects the one subject anchored there; several are refused by name.
func TestDCPV1853GetByPathWithoutAlias(t *testing.T) {
	t.Parallel()
	root, m, extra := additionalRepositoryFixture(t, nil)
	a, err := Build(context.Background(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ReadQuery(context.Background(), root, data, Request{Operation: "get", Path: "doc.md", Repository: extra.ID})
	if err != nil {
		t.Fatal(err)
	}
	if r.PathResolution == nil || r.PathResolution.ID != "adapter:lib" || r.PathResolution.Repository != extra.ID || !slices.Contains(receiptIDs(r), "adapter:lib") {
		t.Fatalf("resolution %+v results %v", r.PathResolution, receiptIDs(r))
	}
	absent, err := ReadQuery(context.Background(), root, data, Request{Operation: "get", Path: "absent.md", Repository: extra.ID})
	if err != nil || len(absent.Results) != 0 || absent.State == "ready" || absent.PathResolution == nil || absent.PathResolution.ID != "" {
		t.Fatalf("absent path: %+v %v", absent, err)
	}

	root, m, extra, _ = multiRevisionFixture(t)
	if a, err = Build(context.Background(), root, m); err != nil {
		t.Fatal(err)
	}
	_, err = Query(a, Request{Operation: "get", Path: "src/value.go", Repository: extra.ID}, "fresh", nil)
	if got, want := corpusCode(err), "corpus-path-ambiguous: 2 subjects are anchored at src/value.go in repository "+extra.ID+"; get one by id: adapter:lib, adapter:lib-old"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestDCPV1850DeclaredRevisions: the revision of a scope or an input counts as declared, as do the
// primary revision and every pinned revision of an additional repository.
func TestDCPV1850DeclaredRevisions(t *testing.T) {
	t.Parallel()
	oid := func(c string) string { return strings.Repeat(c, 40) }
	m := Manifest{Repository: Repository{ID: oid("1"), Revision: oid("2")},
		AdditionalRepositories: []AdditionalRepository{{ID: oid("3"), Revision: oid("4"), Revisions: []string{oid("5")}, Root: "../lib"}},
		Scopes:                 []Scope{{"docs", oid("6")}}, Inputs: []Input{{Path: "a.md", Revision: oid("7")}}}
	for name, revision := range map[string]string{"primary": oid("2"), "additional": oid("4"), "further pinned": oid("5"), "scope": oid("6"), "input": oid("7")} {
		if !m.declaresRevision(revision) {
			t.Errorf("%s revision is not declared", name)
		}
	}
	for name, revision := range map[string]string{"primary root commit": oid("1"), "additional root commit": oid("3"), "unknown": oid("8")} {
		if m.declaresRevision(revision) {
			t.Errorf("%s counts as a declared revision", name)
		}
	}
}

// TestDCPV1853PathNeverAnswersWithAnotherFile: an alias and a path that contains a colon can spell
// another file's native ID. A get, trace or gaps path answers only for the file at exactly that
// path in that repository, so such a request is a miss without an ID.
func TestDCPV1853PathNeverAnswersWithAnotherFile(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a colon is not a file name character on Windows")
	}
	app, tests := workspaceRepos(t)
	// The primary repository holds two paths that begin with the alias of the other repository:
	// one with a subject, one with only a gap.
	for name, content := range map[string]string{"docs/e2e/keep.md": "# Keep\n\nKept.\n", "e2e:docs/only.md": "# Only\n\nThe app copy.\n", "e2e:docs/blank.md": ""} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(app, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(app, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, app, "add", ".")
	git(t, app, "commit", "-qm", "colon paths")
	m, err := InventoryWorkspace(context.Background(), app, git(t, app, "rev-parse", "HEAD"), []string{"docs", "src", "e2e:docs"}, ManifestSchema, "2026-10-28T00:00:00Z", []WorkspaceRepository{{Alias: "e2e", Root: tests, Scopes: []string{"pages"}}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := Build(context.Background(), app, m)
	if err != nil {
		t.Fatal(err)
	}
	extra := m.AdditionalRepositories[0].ID
	for name, c := range map[string]struct{ repository, path, other string }{
		"case A: a primary path spells an aliased file": {"", "e2e:pages/login.md", "native:file:e2e:pages/login.md"},
		"case B: an aliased path spells a primary file": {"e2e", "docs/only.md", "native:file:e2e:docs/only.md"},
		"aliased file with only a gap":                  {"", "e2e:pages/empty.md", "native:file:e2e:pages/empty.md"},
		"primary file with only a gap":                  {extra, "docs/blank.md", "native:file:e2e:docs/blank.md"},
		"a path spells a claim":                         {"", "docs/login.md:excerpt", "native:file:docs/login.md:excerpt"},
	} {
		repository := m.Repository.ID
		if c.repository != "" {
			repository = extra
		}
		for _, operation := range []string{"get", "trace", "gaps"} {
			r, err := Query(a, Request{Operation: operation, Path: c.path, Repository: c.repository}, "fresh", nil)
			if err != nil {
				t.Fatalf("%s: %s: %v", name, operation, err)
			}
			if len(r.Results) != 0 || len(r.Citations) != 0 || r.State == "ready" || r.PathResolution == nil || *r.PathResolution != (PathResolution{Repository: repository, Path: c.path}) {
				t.Errorf("%s: %s: state %s resolution %+v results %v", name, operation, r.State, r.PathResolution, r.Results)
			}
			byID, err := Query(a, Request{Operation: operation, ID: c.other}, "fresh", nil)
			if err != nil {
				t.Fatal(err)
			}
			if operation != "gaps" && !strings.HasSuffix(c.path, "/empty.md") && !strings.HasSuffix(c.path, "/blank.md") && len(byID.Results) == 0 {
				t.Errorf("%s: %s by id lost %s", name, operation, c.other)
			}
		}
	}
	// Each of those files still answers for its own path, a gap included.
	for _, c := range []struct{ operation, repository, path, id string }{
		{"get", "", "e2e:docs/only.md", "native:file:e2e:docs/only.md"},
		{"trace", "", "e2e:docs/only.md", "native:file:e2e:docs/only.md"},
		{"gaps", "", "e2e:docs/blank.md", "native:file:e2e:docs/blank.md"},
		{"get", "e2e", "pages/login.md", "native:file:e2e:pages/login.md"},
		{"gaps", "e2e", "pages/empty.md", "native:file:e2e:pages/empty.md"},
	} {
		r, err := Query(a, Request{Operation: c.operation, Path: c.path, Repository: c.repository}, "fresh", nil)
		if err != nil || len(r.Results) == 0 || r.PathResolution == nil || r.PathResolution.ID != c.id {
			t.Errorf("%s %s in %q: %+v %v", c.operation, c.path, c.repository, r.PathResolution, err)
		}
	}
}

// TestDCPV1853UncanonicalPathIsAMiss: a path is compared as given. One spelled another way is an
// ordinary miss that echoes it, not a refusal and not the file it might mean.
func TestDCPV1853UncanonicalPathIsAMiss(t *testing.T) {
	t.Parallel()
	app, tests := workspaceRepos(t)
	a, err := Build(context.Background(), app, workspaceManifest(t, app, tests))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../docs/login.md", "/docs/login.md", "./docs/login.md", "docs//login.md", "docs/Login.md", "docs"} {
		r, err := Query(a, Request{Operation: "get", Path: path}, "fresh", nil)
		if err != nil || len(r.Results) != 0 || r.Miss != "evidence-not-found" || r.PathResolution == nil || r.PathResolution.ID != "native:file:"+path || r.PathResolution.Path != path {
			t.Errorf("%s: miss %q resolution %+v results %v: %v", path, r.Miss, r.PathResolution, receiptIDs(r), err)
		}
	}
}

// TestDCPV1853PathSelection: the native file subject wins over any other subject anchored at the
// path, an ambiguity names at most eight subjects, and a path without an ID matches no record.
func TestDCPV1853PathSelection(t *testing.T) {
	t.Parallel()
	root, m := providerFixture(t, nil)
	a, err := Build(context.Background(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	others := 0
	for _, s := range a.Subjects {
		if s.ID != "native:file:src/value.go" && anchoredAt(s, m.Repository.ID, "src/value.go") {
			others++
		}
	}
	if id, err := getPathID(a, m.Repository.ID, "src/value.go"); others == 0 || err != nil || id != "native:file:src/value.go" {
		t.Fatalf("with %d other anchored subjects got %q %v", others, id, err)
	}

	lib := strings.Repeat("a", 40)
	many := &Artifact{Manifest: Manifest{Repository: m.Repository, AdditionalRepositories: []AdditionalRepository{{ID: lib, Revision: lib}}}}
	for _, n := range []string{"9", "8", "7", "6", "5", "4", "3", "2", "1"} {
		many.Subjects = append(many.Subjects, Subject{ID: "adapter:" + n, Evidence: Evidence{Anchors: []Anchor{{Repository: lib, Path: "doc.md"}}}})
	}
	want := "corpus-path-ambiguous: 9 subjects are anchored at doc.md in repository " + lib + "; get one by id: adapter:1, adapter:2, adapter:3, adapter:4, adapter:5, adapter:6, adapter:7, adapter:8"
	if _, err := getPathID(many, lib, "doc.md"); corpusCode(err) != want {
		t.Fatalf("got %q, want %q", corpusCode(err), want)
	}

	unnamed := *a
	unnamed.Claims = append(slices.Clone(a.Claims), Claim{Text: "a record without an ID"})
	unnamed.Manifest.AdditionalRepositories = []AdditionalRepository{{ID: lib, Revision: lib}}
	unnamed.RuntimeIndex = nil
	r, err := Query(&unnamed, Request{Operation: "get", Path: "absent.md", Repository: lib}, "fresh", nil)
	if err != nil || len(r.Results) != 0 || r.PathResolution == nil || r.PathResolution.ID != "" {
		t.Fatalf("a path without an ID returned %+v %v", r.Results, err)
	}
}

// TestDCPV1854SingleRepositoryGetUnchanged: a single-repository corpus and a get by id carry
// nothing new. The digests are those of the build before DCP-V1-850, over the bytes without the
// builder's own identity, which every new derivation changes.
func TestDCPV1854SingleRepositoryGetUnchanged(t *testing.T) {
	fixedCommits(t)
	root, m := providerFixture(t, nil)
	a, err := Build(context.Background(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ReadQuery(context.Background(), root, data, Request{Operation: "get", ID: "adapter:count"})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{"path_resolution", "additional_repositories", "result_repositories"} {
		if bytes.Contains(receipt, []byte(member)) || bytes.Contains(data, []byte(member)) {
			t.Fatalf("single-repository bytes gained %s", member)
		}
	}
	normal := *a
	normal.Builder, normal.SHA256 = Builder{}, ""
	if data, err = Encode(normal); err != nil {
		t.Fatal(err)
	}
	if got, want := Digest(data), "186f9c3ad4393ea6e0ab875c44b1c012e2e27d3158495bd74fa53f458ef715a7"; got != want {
		t.Errorf("single-repository artifact digest %s, want %s", got, want)
	}
	r.ArtifactSHA256, r.Envelope.CorpusRevision, r.Envelope.Builder = "", "", Builder{}
	if receipt, err = Encode(r); err != nil {
		t.Fatal(err)
	}
	if got, want := Digest(receipt), "50c9b73564da799bf64f25c16468fd081938a442c81400d8280aebcd6f15e064"; got != want {
		t.Errorf("get by id receipt digest %s, want %s", got, want)
	}
}
