package affected

import "testing"

// TestDriverWorkflowPlainLineAndClosingBracket_AFP_V0_121: a plain scalar on
// the line below its key and a closing bracket in the key's column are valid
// workflow text; near misses that YAML rejects stay unparsable (AZU-V0-214).
func TestDriverWorkflowPlainLineAndClosingBracket_AFP_V0_121(t *testing.T) {
	const jobs = "jobs:\n  t:\n    runs-on: x\n    steps:\n      - run: go test ./...\n"
	for name, body := range map[string]string{
		"jupyterlab lock.yml":            "permissions:\n  issues:\n    write\n  pull-requests:\n    write\n\n" + jobs,
		"jupyterlab codeql-analysis.yml": "permissions:\n  security-events:\n    write # why\n\n  actions: read\n" + jobs,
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
	} {
		if _, _, err := parseDriverYAML(body); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}
