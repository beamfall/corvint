// SPDX-License-Identifier: Apache-2.0
package capcatalog

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// MTT-V1-001, MTT-V1-006: the authored table passes every table rule: unique
// names across the servers, every column set, distinct descriptions, a
// description on every input property, the shared error codes on every
// tool, and the Tasks "no MCP tool" row with server none.
func TestMTTV1001TableRules(t *testing.T) {
	rows := MCPTools()
	if problems := CheckMCPTools(rows); len(problems) != 0 {
		t.Fatalf("table problems:\n%s", strings.Join(problems, "\n"))
	}
	if !slices.IsSortedFunc(rows, func(left, right MCPTool) int { return strings.Compare(left.Name, right.Name) }) {
		t.Fatal("table is not sorted by name")
	}
	var tasks []MCPTool
	for _, row := range rows {
		if strings.Contains(row.Name, "tasks") {
			tasks = append(tasks, row)
		}
	}
	if len(tasks) != 1 || tasks[0].Server != ServerNone {
		t.Fatalf("tasks rows %+v, want one with server none", tasks)
	}
	docs := 0
	for _, row := range MCPToolsFor(ServerDocs) {
		if strings.HasPrefix(row.Name, "corvint.docs_") {
			docs++
		}
	}
	// 19 corpus tools, docs-mcp-hardening having removed docs_recommend_tests
	// (DMF-V1-009), plus docs_draft and docs_consume; docs_how is planned.
	if docs != 21 {
		t.Fatalf("%d registered docs rows on %s, want 21", docs, ServerDocs)
	}
	if how := rowNamed(rows, "corvint.docs_how"); how.Server != ServerDocs || how.Availability != AvailabilityPlanned || how.Registered() {
		t.Fatalf("docs_how row %+v", how)
	}
}

// MTT-V1-001 scenarios: a duplicate name, a shared description, an input
// property without a description and a row without the shared error codes
// each fail and name the row.
func TestMTTV1001TableRulesNameTheBrokenRow(t *testing.T) {
	base := MCPTools()
	cases := map[string]struct {
		edit func([]MCPTool) []MCPTool
		want string
	}{
		"duplicate name across servers": {func(rows []MCPTool) []MCPTool {
			status := rowNamed(rows, "corvint.status")
			status.Server = ServerDocs
			status.Summary = "a second status"
			return append(rows, status)
		}, "corvint.status: duplicate tool name"},
		"shared description": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.docs_get" })
			rows[index].Summary = rowNamed(rows, "corvint.docs_info").Summary
			return rows
		}, "shares its description with"},
		"input without description": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.impact" })
			rows[index].Inputs[0].Description = ""
			return rows
		}, "corvint.impact: input property budgetBytes has no description"},
		"missing server-busy": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.help" })
			rows[index].Errors = []string{ErrorCancelled}
			return rows
		}, "corvint.help: typed errors lack server-busy"},
		"missing cancelled": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.docs_search" })
			rows[index].Errors = []string{ErrorServerBusy}
			return rows
		}, "corvint.docs_search: typed errors lack cancelled"},
		"no tasks row": {func(rows []MCPTool) []MCPTool {
			return slices.DeleteFunc(rows, func(row MCPTool) bool { return row.Server == ServerNone })
		}, "no no-MCP-tool row for Tasks"},
		"two dots": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.status" })
			rows[index].Name = "corvint.repo.status"
			return rows
		}, "corvint.repo.status: name is not corvint.<area>_<verb> with one dot"},
		"cli equivalent without parity test": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.impact" })
			rows[index].ParityTest = ""
			return rows
		}, "corvint.impact: has a CLI equivalent but no parity test (MTT-V1-009)"},
		"tasks tool on a server": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.status" })
			rows[index].Name = "corvint.tasks_status"
			return rows
		}, "corvint.tasks_status: a Tasks tool on an MCP server (MTT-V1-006)"},
		"no output profile": {func(rows []MCPTool) []MCPTool {
			index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == "corvint.status" })
			rows[index].OutputProfile = ""
			return rows
		}, "corvint.status: missing output profile"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rows := tc.edit(cloneRows(base))
			problems := strings.Join(CheckMCPTools(rows), "\n")
			if !strings.Contains(problems, tc.want) {
				t.Fatalf("problems %q lack %q", problems, tc.want)
			}
		})
	}
}

func rowNamed(rows []MCPTool, name string) MCPTool {
	index := slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == name })
	if index < 0 {
		return MCPTool{}
	}
	return rows[index]
}

func cloneRows(rows []MCPTool) []MCPTool {
	out := slices.Clone(rows)
	for index := range out {
		out[index].Inputs = slices.Clone(out[index].Inputs)
		out[index].Errors = slices.Clone(out[index].Errors)
	}
	return out
}

// MTT-V1-007 scenario: every served name has one dot and the flow gaps tool
// is corvint.flows_gaps, replacing corvint.flows.gaps.
func TestMTTV1007OneNamingConvention(t *testing.T) {
	rows := MCPTools()
	gaps := rowNamed(rows, "corvint.flows_gaps")
	if gaps.Server != ServerCore || !slices.Equal(gaps.Replaces, []string{"corvint.flows.gaps"}) {
		t.Fatalf("flows gaps row %+v", gaps)
	}
	for _, row := range rows {
		if row.Server != ServerNone && strings.Count(row.Name, ".") != 1 {
			t.Fatalf("%s has more than one dot", row.Name)
		}
		if strings.HasPrefix(row.Name, "corvint.flows_") && len(row.Replaces) != 1 {
			t.Fatalf("renamed flow tool %s does not list its old name", row.Name)
		}
	}
}

// The published tables that list a docs tool's label, and the spec that owns its outcome.
const (
	docsOutcomeSpec   = "docs/specs/docs-tools-promotion-v1.md"
	docsCapabilities  = "docs/CAPABILITIES.md"
	docsCompatibility = "docs/COMPATIBILITY.md"
	docsMCPServer     = "docs/MCP-SERVER.md"
)

// docsOutcomeLabel is the catalog label each outcome of the owning spec stands for. The tools of
// DTP-V1-002 stay experimental until the promotion commit (task 5.1 of docs-tools-promotion), which
// changes that one value to AvailabilityStable.
var docsOutcomeLabel = map[string]string{
	"stable under RCF-V1-006":  AvailabilityStable,
	"stable under this change": AvailabilityExperimental,
	"experimental":             AvailabilityExperimental,
	"planned":                  AvailabilityPlanned,
}

func docsTableText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// docsRows returns the cells of every table row of text whose first cell is one docs tool name.
func docsRows(text string) map[string][][]string {
	rows := map[string][][]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "| `corvint.docs_") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		for index := range cells {
			cells[index] = strings.TrimSpace(cells[index])
		}
		name := strings.Trim(cells[0], "`")
		rows[name] = append(rows[name], cells)
	}
	return rows
}

// docsOutcomeProblems compares the outcome table with the tool table: one known outcome for every
// corvint.docs_* row, no outcome without a row, and the label the outcome stands for (DTP-V1-001).
func docsOutcomeProblems(spec string, catalog []MCPTool) []string {
	var problems []string
	outcomes := docsRows(spec)
	names := map[string]bool{}
	for _, row := range catalog {
		if !strings.HasPrefix(row.Name, "corvint.docs_") {
			continue
		}
		names[row.Name] = true
		listed := outcomes[row.Name]
		if len(listed) != 1 || len(listed[0]) != 3 {
			problems = append(problems, fmt.Sprintf("%s: %d outcome rows in %s, want one with a tool, an outcome and a reason", row.Name, len(listed), docsOutcomeSpec))
			continue
		}
		outcome, reason := listed[0][1], listed[0][2]
		label, known := docsOutcomeLabel[outcome]
		switch {
		case !known:
			problems = append(problems, fmt.Sprintf("%s: unknown outcome %q in %s", row.Name, outcome, docsOutcomeSpec))
		case reason == "":
			problems = append(problems, fmt.Sprintf("%s: outcome %q has no reason in %s", row.Name, outcome, docsOutcomeSpec))
		case row.Availability != label:
			problems = append(problems, fmt.Sprintf("%s: the catalog says %s, its outcome %q stands for %s", row.Name, row.Availability, outcome, label))
		}
	}
	for name := range outcomes {
		if !names[name] {
			problems = append(problems, fmt.Sprintf("%s: has an outcome in %s and no row in the tool table", name, docsOutcomeSpec))
		}
	}
	slices.Sort(problems)
	return problems
}

// docsStableSchemas returns the docs tools whose schemas text lists in a stable MCP row.
func docsStableSchemas(text string) map[string]bool {
	stable := map[string]bool{}
	for line := range strings.Lines(text) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), " | ")
		if len(cells) < 3 || strings.TrimSpace(cells[1]) != "MCP" || strings.TrimSpace(cells[2]) != AvailabilityStable || !strings.Contains(cells[0], "schemas") {
			continue
		}
		for index, part := range strings.Split(cells[0], "`") {
			if index%2 == 1 && strings.HasPrefix(part, "corvint.docs_") {
				stable[part] = true
			}
		}
	}
	return stable
}

// docsLabelProblems compares each docs tool's catalog label with the published tables, keyed by
// path (DTP-V1-007). Every registered tool must be in both tool lists; a planned one need not be.
func docsLabelProblems(catalog []MCPTool, tables map[string]string) []string {
	var problems []string
	disagree := func(name, path, label, want string) {
		problems = append(problems, fmt.Sprintf("%s: %s says %s, the catalog says %s", name, path, label, want))
	}
	lists := []struct {
		path  string
		label int
	}{{docsMCPServer, 1}, {docsCapabilities, 3}}
	schemas := docsStableSchemas(tables[docsCompatibility])
	names := map[string]bool{}
	for _, row := range catalog {
		if !strings.HasPrefix(row.Name, "corvint.docs_") {
			continue
		}
		names[row.Name] = true
		for _, list := range lists {
			listed := docsRows(tables[list.path])[row.Name]
			if len(listed) == 0 && row.Registered() {
				problems = append(problems, fmt.Sprintf("%s: not listed in %s, the catalog says %s", row.Name, list.path, row.Availability))
			}
			for _, cells := range listed {
				label := "no label"
				if len(cells) > list.label {
					// CAPABILITIES.md may add the scope in parentheses after the label.
					label, _, _ = strings.Cut(cells[list.label], " (")
				}
				if label != row.Availability {
					disagree(row.Name, list.path, label, row.Availability)
				}
			}
		}
		if stable := row.Availability == AvailabilityStable; stable != schemas[row.Name] {
			label := "schemas not stable"
			if schemas[row.Name] {
				label = "schemas stable"
			}
			disagree(row.Name, docsCompatibility, label, row.Availability)
		}
	}
	for _, list := range lists {
		for name := range docsRows(tables[list.path]) {
			if !names[name] {
				problems = append(problems, fmt.Sprintf("%s: listed in %s and not in the catalog", name, list.path))
			}
		}
	}
	for name := range schemas {
		if !names[name] {
			problems = append(problems, fmt.Sprintf("%s: listed in %s and not in the catalog", name, docsCompatibility))
		}
	}
	slices.Sort(problems)
	return problems
}

func withLabel(rows []MCPTool, name, label string) []MCPTool {
	rows = cloneRows(rows)
	rows[slices.IndexFunc(rows, func(row MCPTool) bool { return row.Name == name })].Availability = label
	return rows
}

// replaceOnce edits text in one place, so a case that no longer matches the document fails loudly.
func replaceOnce(t *testing.T, text, old, edited string) string {
	t.Helper()
	if strings.Count(text, old) != 1 {
		t.Fatalf("%d matches of %q, want 1", strings.Count(text, old), old)
	}
	return strings.Replace(text, old, edited, 1)
}

func requireProblem(t *testing.T, problems []string, want ...string) {
	t.Helper()
	for _, problem := range problems {
		if !slices.ContainsFunc(want, func(part string) bool { return !strings.Contains(problem, part) }) {
			return
		}
	}
	t.Fatalf("no problem names %q:\n%s", want, strings.Join(problems, "\n"))
}

// DTP-V1-001: every corvint.docs_* row of the tool table has exactly one outcome in the owning spec,
// with a reason, and the catalog carries the label that outcome stands for.
func TestDTPV1001EveryDocsToolHasAnOutcome(t *testing.T) {
	rows, spec := MCPTools(), docsTableText(t, docsOutcomeSpec)
	if problems := docsOutcomeProblems(spec, rows); len(problems) != 0 {
		t.Fatalf("docs tool outcomes:\n%s", strings.Join(problems, "\n"))
	}
	if outcomes := docsRows(spec); len(outcomes) != 22 {
		t.Fatalf("%d docs tools with an outcome, want 22", len(outcomes))
	}

	added := append(cloneRows(rows), MCPTool{Name: "corvint.docs_new", Server: ServerDocs, Availability: AvailabilityExperimental})
	requireProblem(t, docsOutcomeProblems(spec, added), "corvint.docs_new", "0 outcome rows")
	removed := slices.DeleteFunc(cloneRows(rows), func(row MCPTool) bool { return row.Name == "corvint.docs_trace" })
	requireProblem(t, docsOutcomeProblems(spec, removed), "corvint.docs_trace", "no row in the tool table")
	requireProblem(t, docsOutcomeProblems(spec, withLabel(rows, "corvint.docs_locate", AvailabilityStable)),
		"corvint.docs_locate", "catalog says stable", "stands for experimental")
	edited := replaceOnce(t, spec, "| `corvint.docs_gaps` | experimental |", "| `corvint.docs_gaps` | undecided |")
	requireProblem(t, docsOutcomeProblems(edited, rows), "corvint.docs_gaps", `unknown outcome "undecided"`)
	twice := spec + "\n| `corvint.docs_gaps` | planned | A second outcome |\n"
	requireProblem(t, docsOutcomeProblems(twice, rows), "corvint.docs_gaps", "2 outcome rows")
}

// DTP-V1-007: the catalog, docs/MCP-SERVER.md, docs/CAPABILITIES.md and docs/COMPATIBILITY.md give
// every docs tool the same label, and a changed label or a missing tool fails naming the tool and
// both labels.
func TestDTPV1007DocsToolStatusAgrees(t *testing.T) {
	rows := MCPTools()
	tables := map[string]string{}
	for _, path := range []string{docsMCPServer, docsCapabilities, docsCompatibility} {
		tables[path] = docsTableText(t, path)
	}
	problems := append(docsOutcomeProblems(docsTableText(t, docsOutcomeSpec), rows), docsLabelProblems(rows, tables)...)
	if len(problems) != 0 {
		t.Fatalf("docs tool labels:\n%s", strings.Join(problems, "\n"))
	}

	lagging := docsLabelProblems(withLabel(rows, "corvint.docs_search", AvailabilityExperimental), tables)
	for path, label := range map[string]string{docsMCPServer: "stable", docsCapabilities: "stable", docsCompatibility: "schemas stable"} {
		requireProblem(t, lagging, "corvint.docs_search", path+" says "+label, "catalog says experimental")
	}
	missing := slices.DeleteFunc(cloneRows(rows), func(row MCPTool) bool { return row.Name == "corvint.docs_search" })
	requireProblem(t, docsLabelProblems(missing, tables), "corvint.docs_search", docsCompatibility, "not in the catalog")

	for name, edit := range map[string]struct{ path, old, edited, label string }{
		"label in the server guide":   {docsMCPServer, "| `corvint.docs_get` | stable |", "| `corvint.docs_get` | experimental |", "says experimental, the catalog says stable"},
		"tool gone from the guide":    {docsMCPServer, "| `corvint.docs_get` | stable |", "| `corvint.get` | stable |", "not listed in " + docsMCPServer + ", the catalog says stable"},
		"tool gone from capabilities": {docsCapabilities, "| `corvint.docs_get` |", "| `corvint.get` |", "not listed in " + docsCapabilities + ", the catalog says stable"},
		"schemas gone from the promise": {docsCompatibility, "| Input and output schemas of `corvint.docs_search`, `corvint.docs_get` and",
			"| Input and output schemas of `corvint.docs_search` and", "says schemas not stable, the catalog says stable"},
	} {
		t.Run(name, func(t *testing.T) {
			changed := map[string]string{}
			for path, text := range tables {
				changed[path] = text
			}
			changed[edit.path] = replaceOnce(t, tables[edit.path], edit.old, edit.edited)
			requireProblem(t, docsLabelProblems(rows, changed), "corvint.docs_get", edit.label)
		})
	}
	promised := map[string]string{docsMCPServer: tables[docsMCPServer], docsCapabilities: tables[docsCapabilities],
		docsCompatibility: replaceOnce(t, tables[docsCompatibility], "| Input and output schemas of `corvint.docs_search`,", "| Input and output schemas of `corvint.docs_claims`, `corvint.docs_search`,")}
	requireProblem(t, docsLabelProblems(rows, promised), "corvint.docs_claims", "says schemas stable", "catalog says experimental")
}

// RVE-V1-010, MTT-V1-005: `review` is offered over MCP only as the one row the owner accepted on
// 2026-12-23, word for word. TestMTTV1003CoreServerRegistersExactlyTheTable and
// TestRVEV1010ReviewToolMatchesItsRow hold the server to it.
func TestRVEV1010ReviewRowIsTheAcceptedOne(t *testing.T) {
	names := []string{}
	for _, row := range MCPTools() {
		if strings.Contains(row.Name, "review") {
			names = append(names, row.Name)
		}
	}
	if !slices.Equal(names, []string{"corvint.review"}) {
		t.Fatalf("review tools %q", names)
	}
	row := rowNamed(MCPTools(), "corvint.review")
	inputs := []string{}
	for _, input := range row.Inputs {
		inputs = append(inputs, input.Name)
	}
	slices.Sort(inputs)
	for column, pair := range map[string][2]string{
		"server":       {row.Server, ServerCore},
		"availability": {row.Availability, "preview"},
		"opt-in":       {row.OptIn, "--tool-profile review"},
		"summary":      {row.Summary, "Whether recorded evidence covers a change: the corvint-review-check/0 body for a base, read-only and advisory"},
		"schema":       {row.InputSchema, "internal/mcp/toolgroup/review.go"},
		"inputs":       {strings.Join(inputs, " "), "base docs_check receipt ticket"},
		"profile":      {row.OutputProfile, "corvint-review-check/0"},
		"errors": {strings.Join(slices.Sorted(slices.Values(row.Errors)), " "), "cancelled corvint-envelope-terminator-collision internal-error " +
			"invalid-arguments invalid-root review-input-invalid self-binary-stale server-busy"},
		"command":     {row.CLIEquivalent, "corvint review --base FULL_SHA [--ticket ID] [--receipt FILE ...] [--docs-check FILE]"},
		"parity test": {row.ParityTest, "corvint TestMTTV1009ReviewToolMatchesCLI"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: %q, want %q", column, pair[0], pair[1])
		}
	}
	if row.Note != "" || len(row.Replaces) != 0 {
		t.Errorf("the row adds %q %q", row.Note, row.Replaces)
	}
}
