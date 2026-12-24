package affected

import (
	"slices"
	"testing"
	"testing/fstest"
)

func driverWorkflowFrontier(t *testing.T, body string) []string {
	t.Helper()
	result, err := Driver{}.UnitsSource(FSSource(fstest.MapFS{
		".github/workflows/a.yml": {Data: []byte(body)},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var frontier []string
	for _, unit := range result.Units {
		frontier = append(frontier, unit.Frontier...)
	}
	return frontier
}

// TestDriverWorkflowPlainLineAndClosingBracket_AFP_V0_121: a plain scalar on
// the line below its key and a closing bracket in the key's column are valid
// workflow text; near misses that YAML rejects stay unparsable (AZU-V0-214).
func TestDriverWorkflowPlainLineAndClosingBracket_AFP_V0_121(t *testing.T) {
	const jobs = "jobs:\n  t:\n    runs-on: x\n    steps:\n      - run: go test ./...\n"
	for name, body := range map[string]string{
		"jupyterlab lock.yml":            "permissions:\n  issues:\n    write\n  pull-requests:\n    write\n\n" + jobs,
		"jupyterlab codeql-analysis.yml": "permissions:\n  security-events:\n    write # why\n\n  actions: read\n" + jobs,
		"plain word on its own line":     "permissions:\n  contents:\n    read\n" + jobs,
		"react runtime_build_and_test":   "jobs:\n  t:\n    strategy:\n      matrix:\n        test_params: [\n          # it's [ a note\n          -r=stable --env=development,\n          -r=stable --env=production,\n\n          # - \"-r=www\"\n        ]\n        shard:\n          - 1/10\n    steps:\n      - run: go test ./...\n",
	} {
		workflow := parseDriverWorkflow(".github/workflows/a.yml", []byte(body))
		if workflow.unparsable {
			t.Errorf("%s: unparsable", name)
			continue
		}
		if got := workflow.root.get("jobs").get("t").get("steps").items[0].get("run").text(); got != "go test ./..." {
			t.Errorf("%s: run = %q", name, got)
		}
		if frontier := driverWorkflowFrontier(t, body); slices.Contains(frontier, FrontierDriverUnparsableFile) {
			t.Errorf("%s: frontier = %v, want no %s", name, frontier, FrontierDriverUnparsableFile)
		}
	}
	root, _, err := parseDriverYAML("a:\n  issues:\n    write\n  b: [\n    x y,\n    z\n  ]\n  c: 1\n")
	if err != nil {
		t.Fatal(err)
	}
	node := root.get("a")
	if items := node.get("b"); node.get("issues").text() != "write" || !items.isSeq || len(items.items) != 2 || items.items[0].text() != "x y" || node.get("c").text() != "1" {
		t.Fatalf("parsed %+v", node)
	}
	for name, body := range map[string]string{
		"key after a plain line":        "a:\n  b:\n    write\n    c: d\n",
		"key below a plain line":        "a:\n  b:\n    write\n      c: d\n",
		"plain line in a mapping":       "a:\n  b: 1\n  write\n",
		"bracket left of its key":       "a:\n  b: [\n    x\n]\n",
		"text beside the bracket":       "a:\n  b: [\n    x\n  ] y\n",
		"item in the key's column":      "a:\n  b: [\n  x\n  ]\n",
		"other bracket":                 "a:\n  b: [\n    x\n  }\n",
		"mapping in the key's column":   "jobs:\n  t: {\n    steps: [ { run: go test } ]\n  }\n",
		"step mappings in a list":       "jobs:\n  t:\n    steps: [\n      { run: go test }\n    ]\n",
		"list in a list":                "a:\n  b: [\n    [x]\n  ]\n",
		"unclosed collection":           "a:\n  b: [\n    x\n",
		"unknown alias on its own line": "a:\n  b:\n    *gone\n",
		"tag on its own line":           "a:\n  b:\n    !t x\n",
		"tab mapping on plain line":     "a:\n  b:\n    uses:\t./x.yml\n",
		"tab sequence on plain line":    "a:\n  b:\n    -\tbuild\n",
		"tab inside plain line":         "a:\n  b:\n    read\twrite\n",
		"document marker on plain line": "a:\n  b:\n    ---\n",
		"colon indicator on plain line": "a:\n  b:\n    :write\n",
		"question marker on plain line": "a:\n  b:\n    ?write\n",
	} {
		if _, _, err := parseDriverYAML(body); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	for name, body := range map[string]string{
		"tab mapping value": "permissions:\n  issues:\n    uses:\t./x.yml\n" + jobs,
		"tab sequence item": "permissions:\n  issues:\n    -\tbuild\n" + jobs,
		"tab in plain line": "permissions:\n  issues:\n    read\twrite\n" + jobs,
		"document marker":   "permissions:\n  issues:\n    ---\n" + jobs,
		"leading colon":     "permissions:\n  issues:\n    :write\n" + jobs,
		"leading question":  "permissions:\n  issues:\n    ?write\n" + jobs,
	} {
		if frontier := driverWorkflowFrontier(t, body); !slices.Contains(frontier, FrontierDriverUnparsableFile) {
			t.Errorf("workflow %s: frontier = %v, want %s", name, frontier, FrontierDriverUnparsableFile)
		}
	}
}

// TestDriverWorkflowFlowListScalars_AFP_V0_121: a closing `]` in the key's
// column is accepted only when every entry is a plain or quoted scalar; an
// implicit single-pair mapping, explicit key or indicator stays errDriverYAML.
func TestDriverWorkflowFlowListScalars_AFP_V0_121(t *testing.T) {
	const jobs = "jobs:\n  t:\n    runs-on: x\n    steps:\n      - run: go test ./...\n"
	for name, body := range map[string]string{
		"colon inside plain scalars":  "a:\n  b: [\n    go:test,\n    a:b,\n  ]\n",
		"quoted scalars with colon":   "a:\n  b: [\n    \"a: b\",\n    'c: d'\n  ]\n",
		"quoted paths without commas": "a:\n  b: [\n    \"pkg/alpha/a.go\",\n    'pkg/beta/b.go'\n  ]\n",
		"empty list":                  "a:\n  b: [\n  ]\n",
		"indicators inside plain":     "a:\n  b: [\n    a&b,\n    src/*.go,\n    a!=b\n  ]\n",
	} {
		t.Run("accept/"+name, func(t *testing.T) {
			if _, _, err := parseDriverYAML(body); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
	if frontier := driverWorkflowFrontier(t, "on:\n  push:\n    paths: [\n      \"pkg/alpha/a.go\",\n      'pkg/beta/b.go'\n    ]\n"+jobs); slices.Contains(frontier, FrontierDriverUnparsableFile) {
		t.Fatalf("quoted paths workflow: frontier = %v, want no %s", frontier, FrontierDriverUnparsableFile)
	}
	for name, body := range map[string]string{
		"implicit step mapping":      "jobs:\n  t:\n    steps: [\n      run: go test ./...\n    ]\n",
		"pair split over two lines":  "jobs:\n  t:\n    steps: [\n      run:\n        go test ./...\n    ]\n",
		"entry ending with colon":    "a:\n  b: [\n    run:\n  ]\n",
		"colon before comma":         "a:\n  b: [\n    run:, x\n  ]\n",
		"explicit key indicator":     "a:\n  b: [\n    ? run\n  ]\n",
		"bare explicit key":          "a:\n  b: [\n    ?\n      run\n  ]\n",
		"double-quoted key space":    "a:\n  b: [\n    \"run\": x\n  ]\n",
		"double-quoted key tight":    "a:\n  b: [\n    \"run\":x\n  ]\n",
		"single-quoted key space":    "a:\n  b: [\n    'run': x\n  ]\n",
		"single-quoted key tight":    "a:\n  b: [\n    'run':x\n  ]\n",
		"quoted key split lines":     "a:\n  b: [\n    \"run\":\n      x\n  ]\n",
		"anchor entry":               "a:\n  b: [\n    &a x\n  ]\n",
		"alias entry":                "a:\n  b: [\n    *a\n  ]\n",
		"tag entry":                  "a:\n  b: [\n    !t x\n  ]\n",
		"inline nested list":         "a:\n  b: [\n    x, [y]\n  ]\n",
		"inline nested map":          "a:\n  b: [\n    x, {y: 1}\n  ]\n",
		"second entry is mapping":    "a:\n  b: [\n    ok,\n    run: go test\n  ]\n",
		"empty entry between commas": "a:\n  b: [\n    x, , y\n  ]\n",
		"double-quoted comma":        "a:\n  b: [\n    \"a, b\",\n    x\n  ]\n",
		"single-quoted comma":        "a:\n  b: [\n    'a, b',\n    x\n  ]\n",
		"quoted open paren":          "a:\n  b: [\n    \"a (b\",\n    x\n  ]\n",
		"quoted close paren":         "a:\n  b: [\n    \"a b)\",\n    x\n  ]\n",
		"quoted braces":              "a:\n  b: [\n    \"a {b}\",\n    x\n  ]\n",
		"quoted square brackets":     "a:\n  b: [\n    \"a [b]\",\n    x\n  ]\n",
		"tab between list entries":   "a:\n  b: [\n    \"a\",\t\"b\"\n  ]\n",
		"tab inside quoted scalar":   "a:\n  b: [\n    \"a\tb\",\n    x\n  ]\n",
	} {
		t.Run("refuse/"+name, func(t *testing.T) {
			if _, _, err := parseDriverYAML(body); err != errDriverYAML {
				t.Fatalf("err = %v, want errDriverYAML", err)
			}
		})
	}
	for name, list := range map[string]string{
		"double-quoted comma":    "\"a, b\",\n      \"c\"",
		"single-quoted comma":    "'a, b',\n      'c'",
		"quoted open paren":      "\"a (b\",\n      \"c\"",
		"quoted close paren":     "\"a b)\",\n      \"c\"",
		"quoted braces":          "\"a {b}\",\n      \"c\"",
		"quoted square brackets": "\"a [b]\",\n      \"c\"",
		"tab in list":            "\"a\",\t\"b\"",
	} {
		t.Run("workflow-refuse/"+name, func(t *testing.T) {
			body := "on:\n  push:\n    paths: [\n      " + list + "\n    ]\n" + jobs
			if frontier := driverWorkflowFrontier(t, body); !slices.Contains(frontier, FrontierDriverUnparsableFile) {
				t.Fatalf("frontier = %v, want %s", frontier, FrontierDriverUnparsableFile)
			}
		})
	}
}
