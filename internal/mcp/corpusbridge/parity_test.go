package corpusbridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/capcatalog"
	"github.com/Beamfall/corvint/internal/doccorpus"
	"github.com/Beamfall/corvint/internal/mcp/bridge"
)

func TestCorpusCompleteReadAndTypedToolSchema(t *testing.T) {
	t.Run("DCP-V1-038 all CLI reads and typed capabilities", func(t *testing.T) {
		caps := []doccorpus.Capability{}
		for _, name := range []string{"info", "subjects", "claims", "relations", "journeys", "coverage", "gaps", "stability"} {
			caps = append(caps, doccorpus.Capability{Name: name, State: "present"})
		}
		r := &Registry{header: header{Schema: doccorpus.SchemaV2, Capabilities: caps}}
		seen := map[string]bool{}
		for _, tool := range r.Tools() {
			seen[tool.Name] = true
			op := tools[tool.Name]
			props := tool.InputSchema["properties"].(map[string]any)
			if props["retirement"] == nil {
				t.Fatal("trust policy schema missing")
			}
			if kind := doccorpus.OperationInput(op); kind != "" && props[kind] == nil {
				t.Fatal("typed required input missing", op)
			}
		}
		for name, op := range tools {
			if !seen[name] {
				t.Fatal("CLI operation absent MCP", op)
			}
		}
		r.header.Capabilities = []doccorpus.Capability{{Name: "subjects", State: "absent"}}
		if len(r.Tools()) != 0 {
			t.Fatal("absent capability exposed")
		}
	})
}

// RCF-V1-011, RCF-D2: pin the three promoted tools' advertised schemas, beyond
// the MTT-V1 table's property-name checks. Descriptions are prose, not wire types.
func TestRCFV1011DocsToolSchemas(t *testing.T) {
	for _, tool := range bridge.WithOutputSchemas(AllTools()) {
		if !rcfPromotedTool(tool.Name) {
			continue
		}
		t.Run(tool.Name, func(t *testing.T) {
			fields := map[string]string{}
			rcfSchemaFields("input", tool.InputSchema, fields)
			rcfSchemaFields("output", tool.OutputSchema, fields)
			rcfContract(t, tool.Name+"-schemas", fields)
			if err := rcfSchemaContract(tool.Name+"-schemas", map[string]any{
				"input": tool.InputSchema, "output": tool.OutputSchema,
			}, rcfReadContract(t, tool.Name+"-schemas")); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, name := range []string{"corvint.docs_search", "corvint.docs_get", "corvint.docs_info"} {
		found := false
		for _, tool := range AllTools() {
			found = found || tool.Name == name
		}
		if !found {
			t.Errorf("stable tool %s is missing", name)
		}
	}
}

func rcfPromotedTool(name string) bool {
	return name == "corvint.docs_search" || name == "corvint.docs_get" || name == "corvint.docs_info"
}

func rcfSchemaFields(path string, value any, fields map[string]string) {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if key != "description" {
				rcfSchemaFields(path+"."+key, child, fields)
			}
		}
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		fields[path] = string(raw)
	}
}

// RCF-V1-011: optional fields cannot disappear unnoticed merely because a small
// runtime fixture omits them. Walk every serialized field reachable from the
// manifest, artifact and receipt types, including nested records and JSON tags.
// Runtime output tests below cover dynamically assembled maps and compact views.
func TestRCFV1011CorpusFormat(t *testing.T) {
	fields := map[string]string{
		"artifact.schema": doccorpus.SchemaV2,
		"manifest.schema": doccorpus.ManifestSchemaV2,
		"receipt.schema":  doccorpus.ReceiptSchema,
	}
	seen := map[reflect.Type]bool{}
	for _, value := range []any{doccorpus.Manifest{}, doccorpus.Artifact{}, doccorpus.Receipt{}, doccorpus.InputFreshness{}, doccorpus.RepositoryListing{}} {
		rcfTypeFields(reflect.TypeOf(value), fields, seen)
	}
	rcfContract(t, "corpus-format", fields)
	if err := rcfCorpusScalarContract(seen, rcfCorpusScalarKinds()); err != nil {
		t.Fatal(err)
	}
}

func rcfTypeFields(typ reflect.Type, fields map[string]string, seen map[reflect.Type]bool) {
	if seen[typ] {
		return
	}
	seen[typ] = true
	switch typ.Kind() {
	case reflect.Map:
		rcfTypeFields(typ.Key(), fields, seen)
		rcfTypeFields(typ.Elem(), fields, seen)
	case reflect.Pointer, reflect.Slice, reflect.Array:
		rcfTypeFields(typ.Elem(), fields, seen)
	case reflect.Struct:
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			tag := field.Tag.Get("json")
			if !field.IsExported() || tag == "-" {
				continue
			}
			name := strings.Split(tag, ",")[0]
			if name == "" {
				name = field.Name
			}
			fields[typ.String()+"."+name] = field.Type.String() + " json:" + tag
			rcfTypeFields(field.Type, fields, seen)
		}
	}
}

// RCF-V1-011: exercise the shared group used by both docs servers. Keep only
// field types plus each member's closed record variant; result order is not pinned.
// Reuse the /2 corpus fixture and the compact-view fixture's optional branches.
func TestRCFV1011DocsToolOutputs(t *testing.T) {
	root := boundFixture(t, 3, true)
	r, err := New(root, "corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	group := Group{Registry: r}
	search, rpcErr := group.Call(t.Context(), SearchTool, map[string]any{"query": "Checkout", "receipt": "full"})
	if rpcErr != nil || search["isError"] != false {
		t.Fatalf("search fixture: %v %v", search, rpcErr)
	}
	id := search["structuredContent"].(map[string]any)["results"].([]any)[0].(map[string]any)["id"]
	cases := []struct {
		name, tool string
		args       map[string]any
	}{
		{"search-full", SearchTool, map[string]any{"query": "Checkout", "receipt": "full", "limit": 1}},
		{"search-compact", SearchTool, map[string]any{"query": "Checkout", "limit": 1}},
		{"search-compact-capabilities", SearchTool, map[string]any{"query": "Checkout", "include": []any{"capabilities"}, "offset": 1, "limit": 1}},
		{"search-claims", SearchTool, map[string]any{"query": "Checkout", "receipt": "full", "include": []any{"claims"}, "limit": 256}},
		{"search-miss", SearchTool, map[string]any{"query": "no-such-document"}},
		{"get", "corvint.docs_get", map[string]any{"id": id}},
		{"get-miss", "corvint.docs_get", map[string]any{"id": "no-such-id"}},
		{"info", "corvint.docs_info", map[string]any{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, rpcErr := group.Call(t.Context(), tc.tool, tc.args)
			if rpcErr != nil || result["isError"] != false {
				t.Fatalf("call: %v %v", result, rpcErr)
			}
			rcfOutputContract(t, tc.name, result)
		})
	}
	// Exercise info's optional, dynamically named result fields through Query.
	// Work on a value copy; the registry's verified artifact stays unchanged.
	artifact := *r.artifact
	artifact.Manifest.Inputs = append([]doccorpus.Input{}, artifact.Manifest.Inputs...)
	artifact.Manifest.Inputs = append(artifact.Manifest.Inputs, doccorpus.Input{
		Path: "compiled.json", Purpose: "provider",
		AsOf: &doccorpus.InputAsOf{Source: "fixture", Kind: "timestamp", Value: "2026-11-18T00:00:00Z"},
	})
	artifact.Manifest.RepositoryInventory = &doccorpus.RepositoryInventory{}
	artifact.ImportParity = []doccorpus.ImportParity{{Provider: "fixture", SourceKind: "fixture"}}
	info, infoErr := doccorpus.Query(&artifact, doccorpus.Request{Operation: "info"}, "fresh", nil)
	if infoErr != nil {
		t.Fatal(infoErr)
	}
	encoded, encodeErr := doccorpus.Encode(info)
	if encodeErr != nil {
		t.Fatal(encodeErr)
	}
	var infoWire any
	if err := json.Unmarshal(encoded, &infoWire); err != nil {
		t.Fatal(err)
	}
	rcfOutputContract(t, "info-optional", infoWire)
	var full map[string]any
	if err := json.Unmarshal([]byte(compactFixture), &full); err != nil {
		t.Fatal(err)
	}
	compact, compactErr := CompactReceipt(full, true)
	if compactErr != nil {
		t.Fatal(compactErr)
	}
	rcfOutputContract(t, "compact-optional", compact)
	for _, name := range []string{SearchTool, "corvint.docs_get", "corvint.docs_info"} {
		failure, rpcErr := Failure(name, "corpus-refused", "fixture refusal")
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		rcfOutputContract(t, "tool-failure", failure)
	}
}

func rcfOutputContract(t *testing.T, name string, value any) {
	t.Helper()
	var wire any
	if err := json.Unmarshal([]byte(mustJSON(t, value)), &wire); err != nil {
		t.Fatal(err)
	}
	fields := rcfWireFields(wire)
	rcfContract(t, name+"-output", fields)
	if err := rcfOutputShape(name, rcfReadContract(t, name+"-output")).check("$", wire); err != nil {
		t.Fatal(err)
	}
}

// rcfWireFields lists every member of a decoded answer as "path (type)".
func rcfWireFields(wire any) map[string]string {
	fields := map[string]string{}
	var walk func(string, any)
	walk = func(path string, v any) {
		kind := fmt.Sprintf("%T", v)
		fields[path+" ("+kind+")"] = kind
		switch v := v.(type) {
		case map[string]any:
			for key, child := range v {
				switch key {
				case "details", "claim_audits", "claim_mentions", "result_repositories", "text_origins", "result_kinds", "result_ranks", "claim_kinds", "result_locations":
					if dict, ok := child.(map[string]any); ok {
						for _, entry := range dict {
							walk(path+"."+key+".*", entry)
						}
						continue
					}
				}
				walk(path+"."+key, child)
			}
		case []any:
			for _, child := range v {
				walk(path+"[]", child)
			}
		}
	}
	walk("$", wire)
	return fields
}

// An explicit field list allows additive fields, but every existing field and
// type must remain. Goldens are reviewed inputs, never rewritten by a test run.
func rcfContract(t *testing.T, name string, got map[string]string) {
	t.Helper()
	want := rcfReadContract(t, name)
	keys := make([]string, 0, len(want))
	for key := range want {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value, ok := got[key]; !ok || value != want[key] {
			t.Errorf("%s: field %s: got %q (present=%t), want %q", name, key, value, ok, want[key])
		}
	}
}

func rcfReadContract(t *testing.T, name string) map[string]string {
	t.Helper()
	return readContract(t, "testdata/rcf-contract/"+name+".json")
}

func readContract(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(raw, &want); err != nil || len(want) == 0 {
		t.Fatalf("invalid contract %s: %v", path, err)
	}
	return want
}

// The three tools of DTP-V1-002. dtpPreviewInputs are the inputs that stay preview, so no fixture
// holds them and a change to them fails no contract test (DTP-V1-006).
var dtpPreviewInputs = map[string][]string{
	"corvint.docs_locate":       {"query", "kind", "paths"},
	"corvint.docs_claims":       {"paths", "kind", "exclude_kind", "state", "qualifier", "run"},
	"corvint.docs_find_related": {},
}

const dtpContractDir = "testdata/dtp-contract/"

// dtpStableSchema is a tool's served schemas in wire form, without its preview inputs.
func dtpStableSchema(t *testing.T, tool bridge.ToolDescriptor) map[string]any {
	t.Helper()
	var wire map[string]any
	if err := json.Unmarshal([]byte(mustJSON(t, map[string]any{"input": tool.InputSchema, "output": tool.OutputSchema})), &wire); err != nil {
		t.Fatal(err)
	}
	for _, name := range dtpPreviewInputs[tool.Name] {
		delete(wire["input"].(map[string]any)["properties"].(map[string]any), name)
	}
	return wire
}

// dtpSchemaError compares a schema with its fixture and names every member that is gone or retyped.
// A new input is an addition a reviewer accepts by adding it to the fixture.
func dtpSchemaError(name string, schema map[string]any, want map[string]string) error {
	got := map[string]string{}
	for part, value := range schema {
		rcfSchemaFields(part, value, got)
	}
	if err := dtpMemberError(name, got, want); err != nil {
		return err
	}
	return rcfSchemaContract(name, schema, want)
}

func dtpMemberError(name string, got, want map[string]string) error {
	var problems []string
	for member, kind := range want {
		if value, ok := got[member]; !ok {
			problems = append(problems, fmt.Sprintf("%s: member %s is gone, want %s", name, member, kind))
		} else if value != kind {
			problems = append(problems, fmt.Sprintf("%s: member %s is %s, want %s", name, member, value, kind))
		}
	}
	sort.Strings(problems)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// dtpOutputError compares one whole answer with its fixture: no member gone or retyped anywhere, and
// every record carrying every member the fixture lists for it.
func dtpOutputError(name string, wire any, want map[string]string) error {
	if err := dtpMemberError(name, rcfWireFields(wire), want); err != nil {
		return err
	}
	if err := rcfOutputShape(name, want).check("$", wire); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// dtpAnswer is one real answer of a docs tool, pinned by testdata/dtp-contract/<name>-output.json.
type dtpAnswer struct {
	name, tool string
	args       map[string]any
	records    bool
	relation   string // the type of a relation record the answer must hold
	result     map[string]any
}

// wire is a fresh copy of the answer in wire form.
func (a dtpAnswer) wire(t *testing.T) map[string]any {
	t.Helper()
	var wire map[string]any
	if err := json.Unmarshal([]byte(mustJSON(t, a.result)), &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}

func (a dtpAnswer) contract(t *testing.T) map[string]string {
	t.Helper()
	return readContract(t, dtpContractDir+a.name+"-output.json")
}

// dtpAnswers calls the three tools over a source corpus and over one where a supplied subject
// documents the source file.
func dtpAnswers(t *testing.T) []dtpAnswer {
	t.Helper()
	files := map[string]string{
		"docs/cart.md": "# Cart\n\nThe cart totals the order.\n",
		"src/cart.go":  "package src\n\nimport \"fmt\"\n\n// Total prints the order.\nfunc Total() { fmt.Println(1) }\n",
	}
	source := []dtpAnswer{
		{name: "locate", tool: "corvint.docs_locate", args: map[string]any{"path": "src/cart.go"}, records: true},
		{name: "locate-miss", tool: "corvint.docs_locate", args: map[string]any{"path": "src/none.go"}},
		{name: "claims-path", tool: "corvint.docs_claims", args: map[string]any{"path": "docs/cart.md"}, records: true},
		{name: "claims-query", tool: "corvint.docs_claims", args: map[string]any{"query": "cart totals order"}, records: true},
		{name: "claims-miss", tool: "corvint.docs_claims", args: map[string]any{"path": "docs/none.md"}},
		{name: "related", tool: "corvint.docs_find_related", args: map[string]any{"id": "native:file:src/cart.go"}, records: true},
		{name: "related-miss", tool: "corvint.docs_find_related", args: map[string]any{"id": "native:file:docs/cart.md"}},
	}
	owned := []dtpAnswer{
		{name: "locate-owner", tool: "corvint.docs_locate", args: map[string]any{"path": "src/cart.go"}, records: true, relation: "documents"},
	}
	call := func(root string, answers []dtpAnswer) {
		t.Helper()
		registry, err := New(root, "corpus.json")
		if err != nil {
			t.Fatal(err)
		}
		group := Group{Registry: registry}
		for i, a := range answers {
			result, rpcErr := group.Call(t.Context(), a.tool, a.args)
			if rpcErr != nil || result["isError"] != false {
				t.Fatalf("%s: call: %v %v", a.name, result, rpcErr)
			}
			answers[i].result = result
		}
	}
	call(sourceFixtureOf(t, files), source)
	ownedRoot := sourceFixtureOf(t, files)
	addDocumentingProvider(t, ownedRoot, "native:file:docs/cart.md", "native:file:src/cart.go")
	call(ownedRoot, owned)
	return append(source, owned...)
}

// addDocumentingProvider rebuilds root's corpus.json with a committed provider record whose one
// subject documents target and cites the anchors of the native subject source.
func addDocumentingProvider(t *testing.T, root, source, target string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "corpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	var native doccorpus.Artifact
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(native.Subjects, func(s doccorpus.Subject) bool { return s.ID == source })
	if at < 0 {
		t.Fatalf("no subject %s", source)
	}
	evidence := doccorpus.Evidence{Derivation: "declared", Trust: "generated", State: "supported", Freshness: "fresh", Limitations: []string{"fixture declaration; does not prove behavior"}}
	for _, anchor := range native.Subjects[at].Evidence.Anchors {
		anchor.Authority, anchor.Kind, anchor.Reason = "external-provider", "declared", "fixture provider assertion"
		evidence.Anchors = append(evidence.Anchors, anchor)
	}
	m := native.Manifest
	record, err := doccorpus.Encode(doccorpus.ProviderRecord{
		Schema: doccorpus.ProviderSchema, ID: "adapter", Version: "1", Source: m.Repository,
		Subjects:     []doccorpus.Subject{{ID: "adapter:cart", Kind: "capability", Name: "cart", Provider: "adapter", Evidence: evidence}},
		Relations:    []doccorpus.Relation{{ID: "adapter:documents-cart", From: "adapter:cart", To: target, Type: "documents", Provider: "adapter", Evidence: evidence}},
		Claims:       []doccorpus.Claim{},
		Journeys:     []doccorpus.Journey{},
		Observations: []doccorpus.ObservationLink{},
		Capabilities: []doccorpus.CapabilityDeclaration{{Name: "subjects", State: "present", Reason: "fixture subjects"}, {Name: "relations", State: "present", Reason: "fixture relations"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const path = "evidence/provider.json"
	if err := os.MkdirAll(filepath.Join(root, "evidence"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), record, 0o600); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", root, "-c", "user.name=test", "-c", "user.email=test@invalid"}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("add", path)
	git("commit", "-qm", "provider")
	revision := git("rev-parse", "HEAD")
	m.Providers = append(m.Providers, doccorpus.Provider{ID: "adapter", Kind: "records", Version: "1", Revision: revision, Record: path})
	m.Scopes = append(m.Scopes, doccorpus.Scope{Path: path, Revision: revision})
	m.Inputs = append(m.Inputs, doccorpus.Input{Path: path, Revision: revision, Blob: blobID(record), SHA256: doccorpus.Digest(record), Provider: "adapter", Purpose: "provider"})
	a, err := doccorpus.Build(t.Context(), root, m)
	if err != nil {
		t.Fatal(err)
	}
	data, err := doccorpus.Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "corpus.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// DTP-V1-006: the stable schema members of the three tools are pinned, the preview inputs are not.
// A served output schema leaves the receipt's members open, so each tool's real answers are held to
// their output fixtures here too: a member renamed in code fails and is named.
func TestDTPV1006DocsToolSchemas(t *testing.T) {
	answers := dtpAnswers(t)
	served := map[string]bridge.ToolDescriptor{}
	for _, tool := range bridge.WithOutputSchemas(AllTools()) {
		served[tool.Name] = tool
	}
	for name, preview := range dtpPreviewInputs {
		t.Run(name, func(t *testing.T) {
			tool, ok := served[name]
			if !ok {
				t.Fatalf("%s is not served", name)
			}
			want := readContract(t, dtpContractDir+name+"-schemas.json")
			if err := dtpSchemaError(name, dtpStableSchema(t, tool), want); err != nil {
				t.Fatal(err)
			}
			answered := false
			for _, a := range answers {
				if a.tool != name {
					continue
				}
				answered = true
				if err := dtpOutputError(a.name, a.wire(t), a.contract(t)); err != nil {
					t.Error(err)
				}
			}
			if !answered {
				t.Errorf("no answer of %s is checked", name)
			}
			for member := range want {
				for _, input := range preview {
					if strings.HasPrefix(member, "input.properties."+input+".") {
						t.Errorf("the fixture holds the preview input %s: %s", input, member)
					}
				}
			}
			properties := func(schema map[string]any, part string) map[string]any {
				return schema[part].(map[string]any)["properties"].(map[string]any)
			}
			for _, tc := range []struct {
				name, member string
				edit         func(map[string]any)
			}{
				{"removed input", "input.properties.limit.type", func(s map[string]any) { delete(properties(s, "input"), "limit") }},
				{"renamed output", "output.properties.tool.type", func(s map[string]any) {
					out := properties(s, "output")
					out["name"] = out["tool"]
					delete(out, "tool")
				}},
				{"retyped input", "input.properties.caller_revision.type", func(s map[string]any) {
					properties(s, "input")["caller_revision"].(map[string]any)["type"] = "integer"
				}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					schema := dtpStableSchema(t, tool)
					tc.edit(schema)
					if err := dtpSchemaError(name, schema, want); err == nil || !strings.Contains(err.Error(), tc.member) {
						t.Fatalf("error %v does not name %s", err, tc.member)
					}
				})
			}
			t.Run("changed preview inputs", func(t *testing.T) {
				changed := tool
				changed.InputSchema = maps.Clone(tool.InputSchema)
				inputs := maps.Clone(tool.InputSchema["properties"].(map[string]any))
				for i, input := range preview {
					if inputs[input] == nil {
						t.Fatalf("%s has no preview input %s", name, input)
					}
					inputs[input] = map[string]any{"type": "boolean"}
					if i == 0 {
						delete(inputs, input)
					}
				}
				changed.InputSchema["properties"] = inputs
				if err := dtpSchemaError(name, dtpStableSchema(t, changed), want); err != nil {
					t.Fatalf("a preview input change failed the stable contract: %v", err)
				}
			})
		})
	}
}

// DTP-V1-006: the members of each tool's answer are pinned with records and without. The
// corvint-corpus-batch/1 answer of a paths batch is preview and has no fixture.
func TestDTPV1006DocsToolOutputs(t *testing.T) {
	for _, tc := range dtpAnswers(t) {
		t.Run(tc.name, func(t *testing.T) {
			records := func(wire map[string]any) []any {
				return wire["structuredContent"].(map[string]any)["results"].([]any)
			}
			if got := len(records(tc.wire(t))); (got > 0) != tc.records {
				t.Fatalf("%d records, want records: %t", got, tc.records)
			}
			if tc.relation != "" && !slices.ContainsFunc(records(tc.wire(t)), func(record any) bool {
				return record.(map[string]any)["type"] == tc.relation
			}) {
				t.Fatalf("no %s relation in %v", tc.relation, records(tc.wire(t)))
			}
			want := tc.contract(t)
			if err := dtpOutputError(tc.name, tc.wire(t), want); err != nil {
				t.Fatal(err)
			}

			reject := func(kind, member string, edit func(map[string]any)) {
				t.Helper()
				wire := tc.wire(t)
				edit(wire)
				if err := dtpOutputError(tc.name, wire, want); err == nil || !strings.Contains(err.Error(), member) {
					t.Errorf("%s member: error %v does not name %s", kind, err, member)
				}
			}
			content := func(wire map[string]any) map[string]any { return wire["structuredContent"].(map[string]any) }
			reject("removed", "$.structuredContent.miss", func(wire map[string]any) { delete(content(wire), "miss") })
			reject("retyped", "$.structuredContent.omitted", func(wire map[string]any) { content(wire)["omitted"] = "0" })
			if !tc.records {
				return
			}
			reject("renamed", "provider", func(wire map[string]any) {
				last := records(wire)[len(records(wire))-1].(map[string]any)
				last["source"] = last["provider"]
				delete(last, "provider")
			})
			reject("retyped record", "evidence", func(wire map[string]any) {
				records(wire)[0].(map[string]any)["evidence"] = "none"
			})
		})
	}
}

// dtpPreviewMarkProblems checks that every preview input of the three DTP-V1-002 tools begins with
// "Preview:" and that no stable input of those three tools carries a preview mark.
func dtpPreviewMarkProblems(source string, inputs map[string]map[string]string) []string {
	var problems []string
	for tool, preview := range dtpPreviewInputs {
		descriptions, ok := inputs[tool]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: %s is missing", tool, source))
			continue
		}
		for _, name := range preview {
			if _, ok := descriptions[name]; !ok {
				problems = append(problems, fmt.Sprintf("%s: %s lacks preview input %s", tool, source, name))
			}
		}
		for name, description := range descriptions {
			isPreview := slices.Contains(preview, name)
			switch {
			case isPreview && !strings.HasPrefix(description, "Preview:"):
				problems = append(problems, fmt.Sprintf("%s: %s preview input %s does not start with Preview: (%q)", tool, source, name, description))
			case !isPreview && strings.Contains(strings.ToLower(description), "preview"):
				problems = append(problems, fmt.Sprintf("%s: %s stable input %s carries a preview mark (%q)", tool, source, name, description))
			}
		}
	}
	slices.Sort(problems)
	return problems
}

// DTP-V1-002: every preview input of docs_locate, docs_claims and docs_find_related begins with
// "Preview:" in both the served descriptions and the capability catalog, and no stable input of
// those three tools carries a preview mark.
func TestDTPV1002PreviewInputsMarked(t *testing.T) {
	served := map[string]map[string]string{}
	for _, tool := range AllTools() {
		if _, ok := dtpPreviewInputs[tool.Name]; !ok {
			continue
		}
		properties, _ := tool.InputSchema["properties"].(map[string]any)
		descriptions := map[string]string{}
		for name, raw := range properties {
			schema, _ := raw.(map[string]any)
			text, _ := schema["description"].(string)
			descriptions[name] = text
		}
		served[tool.Name] = descriptions
	}
	catalog := map[string]map[string]string{}
	for _, row := range capcatalog.MCPToolsFor(capcatalog.ServerDocs) {
		if _, ok := dtpPreviewInputs[row.Name]; !ok {
			continue
		}
		descriptions := map[string]string{}
		for _, input := range row.Inputs {
			descriptions[input.Name] = input.Description
		}
		catalog[row.Name] = descriptions
	}
	for source, inputs := range map[string]map[string]map[string]string{"served": served, "catalog": catalog} {
		if problems := dtpPreviewMarkProblems(source, inputs); len(problems) != 0 {
			t.Errorf("%s preview marks:\n%s", source, strings.Join(problems, "\n"))
		}
	}
	cloneInputs := func(inputs map[string]map[string]string) map[string]map[string]string {
		out := make(map[string]map[string]string, len(inputs))
		for tool, descriptions := range inputs {
			out[tool] = maps.Clone(descriptions)
		}
		return out
	}
	for _, tc := range []struct {
		name, tool, input, description, want string
	}{
		{"missing mark on locate query", "corvint.docs_locate", "query", "Free-text query.", "does not start with Preview:"},
		{"missing mark on claims state", "corvint.docs_claims", "state", "Supplied status state.", "does not start with Preview:"},
		{"mark on stable locate path", "corvint.docs_locate", "path", "Preview: one repository path.", "carries a preview mark"},
		{"mark on stable claims path", "corvint.docs_claims", "path", "Preview: one repository path.", "carries a preview mark"},
		{"mark on stable claims query", "corvint.docs_claims", "query", "Preview: claim text.", "carries a preview mark"},
		{"mark on stable related id", "corvint.docs_find_related", "id", "Preview: subject ID.", "carries a preview mark"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := cloneInputs(served)
			changed[tc.tool][tc.input] = tc.description
			problems := strings.Join(dtpPreviewMarkProblems("served", changed), "\n")
			if !strings.Contains(problems, tc.tool) || !strings.Contains(problems, tc.input) || !strings.Contains(problems, tc.want) {
				t.Fatalf("problems %q do not name %s, %s and %q", problems, tc.tool, tc.input, tc.want)
			}
		})
	}
}
