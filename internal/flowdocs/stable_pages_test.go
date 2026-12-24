package flowdocs

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/doccorpus"
)

const stableInventory = `{"schema":"corvint-flow-inventory/1","flows":[{"id":"view","title":"View","members":[{"path":"app/view.ts"}]}]}`

// commitFiles writes files, commits them and returns the new revision.
func commitFiles(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "add", "--", ".")
	git(t, root, "commit", "-qm", "change")
	return git(t, root, "rev-parse", "HEAD")
}

// journeyCorpus builds a corpus at rev whose journey, in a provider committed later, cites the
// first declaration of app/view.ts.
func journeyCorpus(t *testing.T, root, rev, name string) []byte {
	t.Helper()
	ctx := context.Background()
	bare, err := Generate(ctx, root, Options{Revision: rev, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	var ev doccorpus.Evidence
	for _, f := range bare.Manifest.Flows {
		if f.Path == "app/view.ts" {
			ev = evidence(f.Paragraphs[0].Anchor)
		}
	}
	provider := doccorpus.ProviderRecord{Schema: doccorpus.AdoptionProviderSchema, ID: "original", Version: "1", Source: bare.Manifest.Source,
		Subjects: []doccorpus.Subject{{ID: "original:screen", Kind: "ui_surface", Name: "screen", Provider: "original", Evidence: ev}},
		Claims:   []doccorpus.Claim{{ID: "original:claim", Subject: "original:screen", Text: "Declared fixture behavior", Provider: "original", Evidence: ev}},
		Journeys: []doccorpus.Journey{{ID: "original:journey", Subject: "original:screen", Provider: "original", Status: "generated_not_verified", Cleanup: "not-run", Steps: []doccorpus.Step{{ID: "original:step", Action: "navigate", Operation: "click", Expected: "counter", Evidence: ev}}, Evidence: ev}},
		Details:  map[string]doccorpus.RecordDetails{"original:claim": {ClaimKind: "behavior"}},
	}
	for _, capability := range []string{"subjects", "claims", "journeys"} {
		provider.Capabilities = append(provider.Capabilities, doccorpus.CapabilityDeclaration{Name: capability, State: "present", Reason: "declared fixture"})
	}
	raw, err := doccorpus.Encode(provider)
	if err != nil {
		t.Fatal(err)
	}
	at := commitFiles(t, root, map[string]string{name: string(raw)})
	m, err := doccorpus.Inventory(ctx, root, rev, "app/view.ts", "2026-09-28T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	m.Schema = doccorpus.ManifestSchemaV2
	m.Providers = append(m.Providers, doccorpus.Provider{ID: "original", Kind: "records", Version: "1", Revision: at, Record: name})
	m.Scopes = append(m.Scopes, doccorpus.Scope{Path: name, Revision: at})
	m.Inputs = append(m.Inputs, doccorpus.Input{Path: name, Revision: at, Blob: git(t, root, "rev-parse", at+":"+name), SHA256: doccorpus.Digest(raw), Provider: "original", Purpose: "provider"})
	artifact, err := doccorpus.Build(ctx, root, m)
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := doccorpus.Encode(artifact)
	if err != nil {
		t.Fatal(err)
	}
	return corpus
}

// changedPages names the Markdown pages that differ between two generations.
func changedPages(before, after *Result) []string {
	changed := []string{}
	for name, page := range before.Files {
		if strings.HasSuffix(name, ".md") && !bytes.Equal(page, after.Files[name]) {
			changed = append(changed, name)
		}
	}
	for name := range after.Files {
		if _, ok := before.Files[name]; !ok && strings.HasSuffix(name, ".md") {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

// TestAFUV1045PagesAreStableAcrossRevisions (AFU-V1-045, V1-5599): a generation at a later
// revision that changes no flow content leaves every page byte-identical; the revision moves only
// in generation.json and provider.json. A gitlink bump is not flow content.
func TestAFUV1045PagesAreStableAcrossRevisions(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name      string
		inventory []byte
		corpus    bool
	}{
		{name: "declaration flows"},
		{name: "declared inventory", inventory: []byte(stableInventory)},
		{name: "corpus context", corpus: true},
		{name: "declared inventory with corpus context", inventory: []byte(stableInventory), corpus: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, _ := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n", "app/other.rb": "class C\n def run\n  save!\n end\nend\n"})
			git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+git(t, root, "rev-parse", "HEAD")+",app/opaque")
			git(t, root, "commit", "-qm", "gitlink")
			first := git(t, root, "rev-parse", "HEAD")
			generate := func(rev, provider string) *Result {
				o := Options{Revision: rev, Scope: "app", Flows: c.inventory}
				if c.corpus {
					o.Corpus = journeyCorpus(t, root, rev, provider)
				}
				r, err := Generate(ctx, root, o)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			before := generate(first, "first.json")
			git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+git(t, root, "rev-parse", "HEAD")+",app/opaque")
			// commitFiles would drop the gitlink, whose directory does not exist, so commit the index.
			// The new file adds a gap to the scope and no declaration.
			for name, text := range map[string]string{"notes.txt": "unrelated\n", "app/routes.rb": "get dynamic_path\n"} {
				if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				git(t, root, "add", name)
			}
			git(t, root, "commit", "-qm", "unrelated")
			second := git(t, root, "rev-parse", "HEAD")
			after := generate(second, "second.json")
			if changed := changedPages(before, after); len(changed) != 0 {
				t.Fatalf("pages changed with the revision alone: %v\n%s\n---\n%s", changed, before.Files[changed[0]], after.Files[changed[0]])
			}
			if gap := "dynamic Ruby route unresolved"; slices.Contains(before.Manifest.Gaps, gap) || !slices.Contains(after.Manifest.Gaps, gap) {
				t.Fatal("fixture added no scope gap")
			}
			for _, name := range []string{"generation.json", "provider.json"} {
				if !bytes.Contains(before.Files[name], []byte(first)) || !bytes.Contains(after.Files[name], []byte(second)) {
					t.Fatalf("%s does not carry its source revision", name)
				}
			}
			for name, page := range after.Files {
				if strings.HasSuffix(name, ".md") && (bytes.Contains(page, []byte(second)) || bytes.Contains(page, []byte(first))) {
					t.Fatalf("%s carries a source revision", name)
				}
			}
			if c.corpus {
				all := bytes.Join(slices.Collect(maps.Values(after.Files)), nil)
				if !bytes.Contains(all, []byte("original:journey")) {
					t.Fatal("fixture imported no corpus context")
				}
			}
			for _, r := range []*Result{before, after} {
				if _, err := Open(ctx, root, r.Files["generation.json"]); err != nil {
					t.Fatalf("a generation does not rederive: %v", err)
				}
			}
		})
	}
}

// TestAFUV1045StablePagesStillReportDrift (AFU-V1-045, V1-5599): pages without a revision keep
// every drift check: an edited, missing or extra page, a stale record and a changed member.
func TestAFUV1045StablePagesStillReportDrift(t *testing.T) {
	ctx := context.Background()
	root, first := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n", "app/other.ts": "export function Other() {\n fetch('/other');\n}\n"})
	old, err := Generate(ctx, root, Options{Revision: first, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	second := commitFiles(t, root, map[string]string{"notes.txt": "unrelated\n"})
	current, err := Generate(ctx, root, Options{Revision: second, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	page := ""
	for name := range current.Files {
		if strings.HasSuffix(name, "/README.md") && (page == "" || name < page) {
			page = name
		}
	}
	check := func(t *testing.T, record *Result, rev string, edit func(t *testing.T, out string)) Check {
		t.Helper()
		out := filepath.Join(t.TempDir(), "output")
		if err := Materialize(out, current); err != nil {
			t.Fatal(err)
		}
		if edit != nil {
			edit(t, out)
		}
		checked, err := CheckRevision(ctx, root, record.Files["generation.json"], rev, out)
		if err != nil {
			t.Fatal(err)
		}
		return checked
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked := check(t, current, second, nil); !checked.Clean {
		t.Fatalf("an untouched generation is not clean: %+v", checked)
	}
	for _, c := range []struct {
		name   string
		record *Result
		edit   func(t *testing.T, out string)
		want   []string
	}{
		{"edited page", current, func(t *testing.T, out string) {
			must(t, os.WriteFile(filepath.Join(out, filepath.FromSlash(page)), append(slices.Clone(current.Files[page]), "edited\n"...), 0o600))
		}, []string{page}},
		{"missing page", current, func(t *testing.T, out string) {
			must(t, os.Remove(filepath.Join(out, filepath.FromSlash(page))))
		}, []string{page}},
		{"extra page", current, func(t *testing.T, out string) {
			must(t, os.WriteFile(filepath.Join(out, "extra.md"), []byte("# Extra\n"), 0o600))
		}, []string{"extra.md"}},
		// The pages match the older record too, so only the record and provider files tell them apart.
		{"stale record", old, nil, []string{"generation.json", "provider.json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checked := check(t, c.record, second, c.edit)
			if checked.Clean || !slices.Equal(checked.OutputDifferences, c.want) {
				t.Fatalf("clean=%v differences=%v, want %v", checked.Clean, checked.OutputDifferences, c.want)
			}
		})
	}
	third := commitFiles(t, root, map[string]string{"app/view.ts": "export function View(props) {\n fetch('/api');\n}\n"})
	checked := check(t, current, third, nil)
	stale := 0
	for _, row := range checked.Bindings {
		if row.State == "stale" {
			stale++
		}
	}
	if checked.Clean || stale == 0 {
		t.Fatalf("a changed member is not drift: %+v", checked)
	}
	changed, err := Generate(ctx, root, Options{Revision: third, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	view := strings.TrimPrefix(identity("flow", "app/view.ts:View"), "flowdocs:flow:") + "/"
	pages := changedPages(current, changed)
	if len(pages) == 0 {
		t.Fatal("a changed member left its pages unchanged")
	}
	for _, name := range pages {
		if !strings.HasPrefix(name, view) {
			t.Fatalf("a change to one flow changed %s", name)
		}
	}
}

// TestAFUV1045PreviousVersionRecordStillReads (AFU-V1-045, V1-5599): a version 6 generation
// rederives with its own page bytes, so it checks clean, still reports drift and finalizes.
func TestAFUV1045PreviousVersionRecordStillReads(t *testing.T) {
	ctx := context.Background()
	root, first := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n"})
	corpus := journeyCorpus(t, root, first, "first.json")
	for _, withCorpus := range []bool{false, true} {
		o := Options{Revision: first, Scope: "app"}
		if withCorpus {
			o.Corpus = corpus
		}
		previous, err := generateVersion(ctx, root, o, "6")
		if err != nil {
			t.Fatal(err)
		}
		pages := 0
		for name, page := range previous.Files {
			if !strings.HasSuffix(name, ".md") {
				continue
			}
			pages++
			if want := "Source revision: " + first + ". Trust: generated. Freshness: pinned source; run docs flows check for a later revision.\n\n"; !strings.Contains(string(page), want) {
				t.Fatalf("version 6 page %s lost its original line", name)
			}
		}
		if pages != 8 {
			t.Fatalf("version 6 pages = %d", pages)
		}
		record := previous.Files["generation.json"]
		if !bytes.Contains(record, []byte(`"version":"6"`)) {
			t.Fatal("record does not carry version 6")
		}
		if withCorpus && !bytes.Contains(record, []byte(" @ "+first+"; span ")) {
			t.Fatal("version 6 citation text lost its revision")
		}
		opened, err := Open(ctx, root, record)
		if err != nil {
			t.Fatalf("a version 6 record does not read: %v", err)
		}
		if len(changedPages(previous, opened)) != 0 {
			t.Fatal("a version 6 record rederives other pages")
		}
		out := filepath.Join(t.TempDir(), "output")
		if err := Materialize(out, previous); err != nil {
			t.Fatal(err)
		}
		checked, err := CheckRevision(ctx, root, record, git(t, root, "rev-parse", "HEAD"), out)
		if err != nil || !checked.Clean {
			t.Fatalf("a version 6 generation is not clean: %v %+v", err, checked)
		}
		if err := os.WriteFile(filepath.Join(out, "extra.md"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		checked, err = CheckRevision(ctx, root, record, git(t, root, "rev-parse", "HEAD"), out)
		if err != nil || checked.Clean {
			t.Fatalf("a version 6 generation hides drift: %v %+v", err, checked)
		}
		name := "generated.json"
		if withCorpus {
			name = "generated-corpus.json"
		}
		at := commitFiles(t, root, map[string]string{name: string(previous.Files["provider.json"])})
		finalized, err := Finalize(ctx, root, opened, at, name)
		if err != nil {
			t.Fatalf("a version 6 generation does not finalize: %v", err)
		}
		if last := finalized.Providers[len(finalized.Providers)-1]; last.ID != "flowdocs" || last.Version != "6" {
			t.Fatalf("finalized provider %+v", last)
		}
	}
}

// TestAFUV1045PageTextPointsToTheRecord (AFU-V1-045, V1-5599): a page says where its source revision
// is recorded, a README lists the gaps every generation of its kind has and points to
// generation.json for those of its scope, and a citation keeps a revision that is not the source's.
func TestAFUV1045PageTextPointsToTheRecord(t *testing.T) {
	ctx := context.Background()
	root, first := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n"})
	for name, inventory := range map[string][]byte{"declaration flows": nil, "declared inventory": []byte(stableInventory)} {
		r, err := Generate(ctx, root, Options{Revision: first, Scope: "app", Flows: inventory})
		if err != nil {
			t.Fatal(err)
		}
		want := slices.Clone(sourceGaps)
		if inventory != nil {
			want = append(want, inventoryRelationsGap)
		}
		want = append(want, "Gaps found in this scope, opaque gitlinks included, are listed in generation.json gaps.")
		readmes := 0
		for page, text := range r.Files {
			if !strings.HasSuffix(page, ".md") {
				continue
			}
			if !strings.Contains(string(text), "\n\nSource revision: recorded in generation.json. Trust: generated.") {
				t.Errorf("%s: %s does not say where its revision is recorded", name, page)
			}
			if !strings.HasSuffix(page, "/README.md") {
				continue
			}
			readmes++
			for _, gap := range want {
				if !strings.Contains(string(text), quote(gap)) {
					t.Errorf("%s: %s does not list %q", name, page, gap)
				}
			}
			if listed := strings.Contains(string(text), quote(inventoryRelationsGap)); listed != (inventory != nil) {
				t.Errorf("%s: %s lists the inventory gap: %v", name, page, listed)
			}
		}
		if readmes == 0 {
			t.Fatalf("%s: no README", name)
		}
	}

	corpus := journeyCorpus(t, root, first, "first.json")
	r, err := Generate(ctx, root, Options{Revision: first, Scope: "app", Corpus: corpus})
	if err != nil {
		t.Fatal(err)
	}
	m := r.Manifest
	historical := strings.Repeat("7", 40)
	texts := func() string {
		all := ""
		for _, paragraph := range contextParagraphs(m, m.Flows[0]) {
			all += paragraph.text
		}
		return all
	}
	if got := texts(); !strings.Contains(got, " @ source revision; span ") || strings.Contains(got, first) {
		t.Fatalf("a citation of the source revision carries it: %s", got)
	}
	// The journey keeps an anchor at the source revision, and gains a historical witness.
	journey := &m.Corpus.Journeys[0]
	witness := journey.Evidence.Anchors[0]
	witness.Revision = historical
	journey.Evidence.Anchors = append(slices.Clone(journey.Evidence.Anchors), witness)
	if got := texts(); !strings.Contains(got, " @ source revision; span ") || !strings.Contains(got, " @ "+historical+"; span ") {
		t.Fatalf("a historical citation lost its revision: %s", got)
	}
}

// TestAFUV1045CheckReportsGapChanges (AFU-V1-045, V1-5599): a README no longer lists a gap found in
// one file of the scope, so the check compares the manifests' gaps and names what was added and
// what was retired, for a version 6 record too. Equal gaps add no member to the result.
func TestAFUV1045CheckReportsGapChanges(t *testing.T) {
	ctx := context.Background()
	root, first := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n"})
	second := commitFiles(t, root, map[string]string{"app/routes.rb": "get dynamic_path\n"})
	const gap = "dynamic Ruby route unresolved"
	for _, version := range []string{"6", Version} {
		records := map[string][]byte{}
		for _, rev := range []string{first, second} {
			r, err := generateVersion(ctx, root, Options{Revision: rev, Scope: "app"}, version)
			if err != nil {
				t.Fatal(err)
			}
			records[rev] = r.Files["generation.json"]
		}
		for _, c := range []struct {
			name, from, to string
			added, retired bool
		}{
			{"added", first, second, true, false},
			{"retired", second, first, false, true},
			{"unchanged", second, second, false, false},
		} {
			checked, err := CheckRevision(ctx, root, records[c.from], c.to, "")
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(checked.AddedGaps, gap) != c.added || slices.Contains(checked.RetiredGaps, gap) != c.retired {
				t.Errorf("version %s %s: added %q retired %q", version, c.name, checked.AddedGaps, checked.RetiredGaps)
			}
			data, err := doccorpus.Encode(checked)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"added_gaps"`)) != c.added || bytes.Contains(data, []byte(`"retired_gaps"`)) != c.retired {
				t.Errorf("version %s %s: result members %s", version, c.name, data)
			}
		}
	}

	// Nothing but the gap changed, so the comparison of the gaps alone makes the check not clean.
	previous, err := Generate(ctx, root, Options{Revision: first, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "output")
	if err := Materialize(out, previous); err != nil {
		t.Fatal(err)
	}
	checked, err := CheckRevision(ctx, root, previous.Files["generation.json"], second, out)
	if err != nil {
		t.Fatal(err)
	}
	if checked.Clean || len(checked.AddedGaps) == 0 || len(checked.OutputDifferences)+len(checked.Added)+len(checked.Retired)+len(checked.OpaqueChanges) != 0 {
		t.Fatalf("a new gap alone: %+v", checked)
	}
}

// TestAFUV1045GitlinkGapIsAnOpaqueChange (AFU-V1-045): a gitlink bump changes a gap that names its
// commit; opaque_changes reports it, and the gap comparison does not repeat it.
func TestAFUV1045GitlinkGapIsAnOpaqueChange(t *testing.T) {
	ctx := context.Background()
	root, first := fixture(t, map[string]string{"app/view.ts": "export function View() {\n fetch('/api');\n}\n"})
	bump := func(commit string) string {
		git(t, root, "update-index", "--add", "--cacheinfo", "160000,"+commit+",app/opaque")
		git(t, root, "commit", "-qm", "gitlink")
		return git(t, root, "rev-parse", "HEAD")
	}
	before := bump(first)
	r, err := Generate(ctx, root, Options{Revision: before, Scope: "app"})
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckRevision(ctx, root, r.Files["generation.json"], bump(before), "")
	if err != nil || len(checked.OpaqueChanges) != 1 || len(checked.AddedGaps)+len(checked.RetiredGaps) != 0 {
		t.Fatalf("gitlink bump: %v %+v", err, checked)
	}
}
