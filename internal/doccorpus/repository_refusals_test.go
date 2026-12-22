package doccorpus

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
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

// TestDCPV1854SingleRepositoryGetUnchanged: a single-repository corpus and a get by id carry
// nothing new.
func TestDCPV1854SingleRepositoryGetUnchanged(t *testing.T) {
	t.Parallel()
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
}
