// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestRemovedGuidanceVerbsKeepTheirBytes pins what `features` and `overview` answer, byte for
// byte: exit 2, nothing on stdout and the usage refusal (RGV-V0-001, decision 0597). It was
// written and run before the guidance-based review was removed, so the removal (RVE-V1-009) is
// shown to change neither verb. The text is a literal on purpose: a value computed from the verb
// list would follow a change instead of catching it.
func TestRemovedGuidanceVerbsKeepTheirBytes(t *testing.T) {
	t.Parallel()
	const choices = "(choose from 'init', 'adopt', 'impact', 'cem', 'context', 'instructions', 'affected', " +
		"'index', 'docs', 'test-evidence', 'review', 'flows', 'test', 'tests', 'watch', 'inventory', " +
		"'line-evidence', 'mcp', 'agent', 'how', 'ci')"
	refusal := func(message string) string {
		return `{"code": "invalid-arguments", "error": "` + message + " " + choices + `", "ok": false}` + "\n"
	}
	for _, row := range []struct {
		args    []string
		message string
	}{
		{[]string{"features"}, "argument command: invalid choice: 'features'"},
		{[]string{"overview"}, "argument command: invalid choice: 'overview'"},
		{[]string{"--root", "../..", "features"}, "argument command: invalid choice: 'features'"},
		{[]string{"--root", "../..", "overview"}, "argument command: invalid choice: 'overview'"},
		{[]string{"features", "--help"}, "argument command: invalid choice: 'features'"},
		{[]string{"overview", "--base", "HEAD"}, "argument command: invalid choice: 'overview'"},
		{[]string{"help", "features"}, "unknown help topic: 'features'"},
		{[]string{"help", "overview"}, "unknown help topic: 'overview'"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(row.args, strings.NewReader(""), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || stderr.String() != refusal(row.message) {
			t.Errorf("%q: exit %d stdout %q stderr %q, want exit 2, no stdout and %q", row.args, code, stdout.String(), stderr.String(), refusal(row.message))
		}
	}
}
