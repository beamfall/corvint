// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/clitree"
)

// TestCAPV0047RepositoryCommandTreesMatchDispatch is the command-tree drift gate on this revision:
// every snapshot is well formed and names everything its binary dispatches, and every other
// binary is on the ratchet.
func TestCAPV0047RepositoryCommandTreesMatchDispatch(t *testing.T) {
	inv, _, _ := load(t)
	for _, f := range CheckTrees("../..", inv.Binaries) {
		t.Errorf("%s (add the subcommand or flag to the binary's help, or a reasoned internal entry; see CAP-V0-043)", f)
	}
	trees, err := readTrees("../../" + treesDir)
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string][]clitree.Node{}
	for _, tree := range trees {
		nodes[tree.Binary] = tree.Nodes
	}
	if err := checkB2CoreRoutes(nodes["corvint"]); err != nil {
		t.Fatal(err)
	}
	if count := len(nodes["corvint-docs"]); count < 90 {
		t.Errorf("corvint-docs tree has %d nodes, want at least 90", count)
	}

	// A same-size substitution for refresh must fail even though the topic still exists.
	changed := slices.Clone(nodes["corvint"])
	for i, node := range changed {
		if slices.Equal(node.Path, []string{"line-evidence", "refresh"}) {
			changed[i].Path = []string{"line-evidence", "future"}
			break
		}
	}
	if err := checkB2CoreRoutes(changed); err == nil {
		t.Error("accepted an unknown line-evidence route in place of refresh")
	}
}

func checkB2CoreRoutes(nodes []clitree.Node) error {
	// LEV-V1-001 adds a topic and its only writing verb to the 50 B2 routes.
	// AGT-V1-003, AGT-V1-004 and AGT-V1-009 add the agent topic and its three verbs.
	// The GitHub Action specification adds the ci topic and its four verbs.
	var lineEvidence, agent, ci []string
	for _, node := range nodes {
		if len(node.Path) > 0 && node.Path[0] == "agent" {
			agent = append(agent, strings.Join(node.Path, " "))
		}
		if len(node.Path) > 0 && node.Path[0] == "ci" {
			ci = append(ci, strings.Join(node.Path, " "))
		}
		if len(node.Path) > 0 && node.Path[0] == "line-evidence" {
			lineEvidence = append(lineEvidence, strings.Join(node.Path, " "))
		}
	}
	slices.Sort(lineEvidence)
	if !slices.Equal(lineEvidence, []string{"line-evidence", "line-evidence refresh"}) {
		return fmt.Errorf("unexpected line-evidence routes: %q", lineEvidence)
	}
	slices.Sort(agent)
	if !slices.Equal(agent, []string{"agent", "agent doctor", "agent hook", "agent manifest"}) {
		return fmt.Errorf("unexpected agent routes: %q", agent)
	}
	slices.Sort(ci)
	if !slices.Equal(ci, []string{"ci", "ci manifest", "ci plan", "ci shadow-report", "ci summary"}) {
		return fmt.Errorf("unexpected ci routes: %q", ci)
	}
	if count := len(nodes) - len(lineEvidence) - len(agent) - len(ci); count != 50 {
		return fmt.Errorf("corvint tree has %d nodes outside line-evidence, agent and ci, want exactly 50 retained by B2", count)
	}
	return nil
}

// TestCAPV0048RatchetMatchesCeiling pins the committed ratchet to its ceiling, so removing a row
// must lower the ceiling and the allowlist can only shrink.
func TestCAPV0048RatchetMatchesCeiling(t *testing.T) {
	rows, err := readRatchet("../../" + ratchetPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != ratchetCeiling {
		t.Fatalf("ratchet has %d rows, ceiling is %d: lower ratchetCeiling to the row count; it may never rise", len(rows), ratchetCeiling)
	}
}

const syntheticDispatch = `package main

import (
	"flag"
	"os"
)

func main() {
	args := os.Args[1:]
	switch args[0] {
	case "alpha":
	case "help":
	}
	flag.String("out", "", "output file")
}
`

func syntheticTreeRepository(t *testing.T, dispatch string) map[string]string {
	t.Helper()
	builder := clitree.NewBuilder("corvint-x")
	builder.AddText("corvint-x alpha [--out FILE]\ncorvint-x help [--json]\n", "")
	builder.Declare([]string{"alpha"}, "first command")
	builder.Declare([]string{"help"}, "help")
	encoded, err := clitree.Encode(builder.Tree("corvint-x help --json", "synthetic", []string{"cmd/corvint-x"}, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"cmd/corvint-x/main.go":            dispatch,
		treesDir + "/corvint-x.json":       string(encoded),
		ratchetPath:                        "binary\treason\n",
		"cmd/corvint-x/testdata/README.md": "not source",
	}
}

func treeFindings(t *testing.T, files map[string]string, binaries []string) map[string][]string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, files)
	return kinds(CheckTrees(root, binaries))
}

// TestCAPV0979EventValuesAreNotDrift is the drift-gate fixture for V1-3679: a dispatcher that
// compares an argument with a hook event name and indexes an event table by it raises no
// subcommand-unlisted finding, while a new subcommand beside it still does (CAP-V0-979).
func TestCAPV0979EventValuesAreNotDrift(t *testing.T) {
	binaries := []string{"corvint-x"}
	events := strings.Replace(syntheticDispatch, `func main() {`, `var claudeContextEvents = map[string]string{"session-start": "SessionStart", "post-tool": "PostToolUse"}

func main() {`, 1)
	events = strings.Replace(events, `	flag.String(`, `	if len(args) > 1 && args[1] == "session-start" {
	}
	_ = claudeContextEvents[args[1]]
	flag.String(`, 1)
	if found := treeFindings(t, syntheticTreeRepository(t, events), binaries); len(found) != 0 {
		t.Fatalf("event values raised drift: %v", found)
	}
	withVerb := strings.Replace(events, `case "help":`, `case "help":
	case "beta":`, 1)
	if found := treeFindings(t, syntheticTreeRepository(t, withVerb), binaries); !slices.Contains(found["subcommand-unlisted"], "corvint-x beta") {
		t.Fatalf("a new subcommand beside the event table raised no drift: %v", found)
	}
}

// TestCAPV0047SyntheticDriftFails proves the gate fails on a new subcommand, a new flag and a new
// binary that lack help or a tree, and on a growing or stale ratchet (CAP-V0-047, CAP-V0-048).
func TestCAPV0047SyntheticDriftFails(t *testing.T) {
	binaries := []string{"corvint-x"}
	if found := treeFindings(t, syntheticTreeRepository(t, syntheticDispatch), binaries); len(found) != 0 {
		t.Fatalf("baseline synthetic tree: %v", found)
	}
	cases := []struct {
		name, kind, want string
		edit             func(files map[string]string) []string
	}{
		{"new subcommand", "subcommand-unlisted", "corvint-x beta", func(files map[string]string) []string {
			files["cmd/corvint-x/main.go"] = strings.Replace(syntheticDispatch, `case "help":`, `case "help":
	case "beta":`, 1)
			return binaries
		}},
		{"new flag", "flag-unlisted", "corvint-x --dry-run", func(files map[string]string) []string {
			files["cmd/corvint-x/main.go"] = strings.Replace(syntheticDispatch, `flag.String("out", "", "output file")`,
				`flag.String("out", "", "output file")
	flag.Bool("dry-run", false, "plan only")`, 1)
			return binaries
		}},
		{"new binary", "tree-missing", "corvint-y", func(files map[string]string) []string {
			files["cmd/corvint-y/main.go"] = "package main\n\nfunc main() {}\n"
			return append(binaries, "corvint-y")
		}},
		{"ratchet grew", "ratchet-grew", ratchetPath, func(files map[string]string) []string {
			var rows strings.Builder
			rows.WriteString("binary\treason\n")
			grown := append([]string{}, binaries...)
			for i := 0; i <= ratchetCeiling; i++ {
				name := "corvint-r" + strings.Repeat("x", i+1)
				rows.WriteString(name + "\tsynthetic\n")
				grown = append(grown, name)
			}
			files[ratchetPath] = rows.String()
			return grown
		}},
		{"ratchet trades a migrated binary for a new one", "ratchet-grew", "corvint-new", func(files map[string]string) []string {
			files["cmd/corvint-new/main.go"] = "package main\n\nfunc main() {}\n"
			files[ratchetPath] = "binary\treason\ncorvint-new\tsynthetic\n"
			return append(binaries, "corvint-new")
		}},
		{"ratchet names a tree binary", "ratchet-stale", "corvint-x", func(files map[string]string) []string {
			files[ratchetPath] = "binary\treason\ncorvint-x\tsynthetic\n"
			return binaries
		}},
		{"ratchet names a removed binary", "ratchet-stale", "corvint-gone", func(files map[string]string) []string {
			files[ratchetPath] = "binary\treason\ncorvint-gone\tsynthetic\n"
			return binaries
		}},
		{"node without example", "tree-problem", "corvint-x", func(files map[string]string) []string {
			files[treesDir+"/corvint-x.json"] = strings.Replace(files[treesDir+"/corvint-x.json"], `"example": "corvint-x alpha"`, `"example": ""`, 1)
			return binaries
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := syntheticTreeRepository(t, syntheticDispatch)
			found := treeFindings(t, files, tc.edit(files))
			if !contains(found[tc.kind], tc.want) {
				t.Fatalf("want %s %q, got %v", tc.kind, tc.want, found)
			}
		})
	}
}

// TestCAPV0047NewMCPServerToolNeedsRow proves a binary that answers tools/list is scanned for tool
// names whatever its name, so its new tool fails the gate until the catalog has its row.
func TestCAPV0047NewMCPServerToolNeedsRow(t *testing.T) {
	for _, method := range []string{`"tools/list"`, "`tools/list`"} {
		root := t.TempDir()
		files := syntheticRepository()
		files["cmd/corvint-serve/main.go"] = "package main\n\nconst method = " + method + "\nconst tool = \"corvint.brand_new\"\n"
		writeFiles(t, root, files)
		var stdout, stderr bytes.Buffer
		if code := run(root, &stdout, &stderr); code != 1 {
			t.Fatalf("%s: exit %d, stderr %q", method, code, stderr.String())
		}
		if !strings.Contains(stderr.String(), `missing mcp-tools "corvint.brand_new"`) {
			t.Fatalf("%s: stderr %q", method, stderr.String())
		}
	}
}

// TestCAPV0049LLMsEntryPointLinksEveryView proves the root llms.txt names the catalog page, the
// command catalog, the guide and every command tree, and that the check fails when it is missing
// or a new tree is not linked (CAP-V0-049).
func TestCAPV0049LLMsEntryPointLinksEveryView(t *testing.T) {
	if found := CheckEntryPoint("../.."); len(found) != 0 {
		t.Fatalf("llms.txt: %v", found)
	}
	files := syntheticTreeRepository(t, syntheticDispatch)
	files[llmsPath] = "docs/CAPABILITIES.md corvint help --json corvint help guide\n"
	root := t.TempDir()
	writeFiles(t, root, files)
	found := kinds(CheckEntryPoint(root))
	if !contains(found["entry-unlinked"], "corvint-x help --json") || !contains(found["entry-unlinked"], treesDir+"/corvint-x.json") {
		t.Fatalf("unlinked tree not reported: %v", found)
	}
	if found := kinds(CheckEntryPoint(t.TempDir())); len(found["entry-missing"]) != 1 {
		t.Fatalf("missing llms.txt not reported: %v", found)
	}
}

// TestCAPV0050AgentsRuleNamesHelpCatalogAndGate pins the AGENTS.md rule that new functionality
// ships with its help and catalog entry and that the capabilities check enforces it (CAP-V0-050).
func TestCAPV0050AgentsRuleNamesHelpCatalogAndGate(t *testing.T) {
	data, err := os.ReadFile("../../AGENTS.md")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, want := range []string{"New functionality ships with its help and its catalog entry", "tools/capabilities-check` enforces it", "llms.txt"} {
		if !strings.Contains(text, want) {
			t.Fatalf("AGENTS.md lacks %q", want)
		}
	}
}

// TestCAPV07700EveryBinaryHasTree closes the legacy exception: every shipped
// executable has a catalog, including protocol-only and single-mode tools.
func TestCAPV07700EveryBinaryHasTree(t *testing.T) {
	inv, _, _ := load(t)
	trees, err := readTrees("../../" + treesDir)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, tree := range trees {
		covered[tree.Binary] = true
	}
	for _, binary := range inv.Binaries {
		if !covered[binary] {
			t.Errorf("%s has no help/catalog tree", binary)
		}
	}
}

func TestCAPV07700NodeCatalog(t *testing.T) {
	for _, f := range CheckNodeCatalog("../..") {
		t.Error(f)
	}
	root := t.TempDir()
	trees, err := readTrees("../../" + treesDir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, tree := range trees {
		data, err := clitree.Encode(tree)
		if err != nil {
			t.Fatal(err)
		}
		files[treesDir+"/"+tree.Binary+".json"] = string(data)
	}
	data, err := os.ReadFile("../../docs/CAPABILITIES.md")
	if err != nil {
		t.Fatal(err)
	}
	files["docs/CAPABILITIES.md"] = strings.Replace(string(data), "| `corvint affected cache` |", "| `corvint affected absent` |", 1)
	writeFiles(t, root, files)
	if len(CheckNodeCatalog(root)) == 0 {
		t.Fatal("an omitted verb did not fail the gate")
	}
}

// A route composed entirely of known words must still have its own node.
func TestCAPV07700NestedRouteDrift(t *testing.T) {
	dispatch := strings.Replace(syntheticDispatch, `case "alpha":`, `case "alpha":
  switch args[1] {case "help":}`, 1)
	found := treeFindings(t, syntheticTreeRepository(t, dispatch), []string{"corvint-x"})
	if !slices.Contains(found["subcommand-unlisted"], "corvint-x alpha help") {
		t.Fatalf("missing nested route was hidden by known words: %v", found)
	}
}

// CAP-V0-047: a length guard must not hide a route whose words are already
// cataloged independently. Parentheses/reversed equality preserve the binding;
// an OR condition does not guarantee the alpha prefix in its true branch.
func TestCAPV07700GuardedRouteDrift(t *testing.T) {
	for _, condition := range []string{`len(args)>1 && args[0]=="alpha"`, `(len(args)>1) && ("alpha"==args[0])`} {
		dispatch := syntheticDispatch + "\nfunc guarded(args []string) { if " + condition + ` { switch args[1] { case "help": } } }`
		found := treeFindings(t, syntheticTreeRepository(t, dispatch), []string{"corvint-x"})
		if !slices.Contains(found["subcommand-unlisted"], "corvint-x alpha help") {
			t.Fatalf("%s: guarded route hidden by known words: %v", condition, found)
		}
	}
	dispatch := syntheticDispatch + `
func guarded(args []string) { if len(args)>1 || args[0]=="alpha" { switch args[1] { case "help": } } }`
	found := treeFindings(t, syntheticTreeRepository(t, dispatch), []string{"corvint-x"})
	if slices.Contains(found["subcommand-unlisted"], "corvint-x alpha help") {
		t.Fatalf("disjunction invented a fixed prefix: %v", found)
	}
}

func TestCAPV07700MCPNamespaceDoesNotHideTool(t *testing.T) {
	root := t.TempDir()
	files := syntheticRepository()
	files["cmd/corvint-serve/main.go"] = "package main\nconst method=\"tools/list\"\nvar tool=map[string]any{\"name\":\"auxiliary_ping\",\"inputSchema\":map[string]any{}}\n"
	writeFiles(t, root, files)
	var stdout, stderr bytes.Buffer
	if code := run(root, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), `missing mcp-tools "auxiliary_ping"`) {
		t.Fatalf("unlisted non-corvint tool: %d %s", code, stderr.String())
	}
}
