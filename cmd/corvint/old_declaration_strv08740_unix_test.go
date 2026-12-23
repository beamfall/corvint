//go:build unix

package main

import (
	"strings"
	"testing"
)

// migrateLine returns the migration a run printed, and its leading command.
func migrateLine(t *testing.T, stderr string) (line, command string) {
	t.Helper()
	const prefix = "corvint-test: MIGRATE "
	for _, printed := range strings.Split(stderr, "\n") {
		if text, found := strings.CutPrefix(printed, prefix); found {
			if line != "" {
				t.Fatalf("two MIGRATE lines: %s", stderr)
			}
			line = text
		}
	}
	command, _, found := strings.Cut(line, ";")
	if !found {
		t.Fatalf("no MIGRATE line: %s", stderr)
	}
	return line, command
}

// STR-V0-8740: an old file the new path would refuse says why, so the move
// alone is never advised for a file that then exits 2.
func TestSTRV08740MigrationNamesWhyTheMovedFileWouldBeRefused(t *testing.T) {
	root := inventoryRepository(t, map[string]string{
		"script/a.sh":                         "echo a\n",
		".github/cishards/test-commands.json": `{"profile": "other/0", "languages": {"shell": ["make", "sh-test"]}}`,
	})
	_, _, stderr := runCLI(t, "--root", root, "test", "--base", gitOutput(t, root, "rev-parse", "HEAD"), "--dry-run")
	if line, _ := migrateLine(t, stderr); !strings.Contains(line, `would be refused there: .corvint/test-commands.json`) || !strings.Contains(line, `"other/0"`) {
		t.Fatalf("migration %q", line)
	}
	checks := runSetup(t, root)
	if evidence := strings.Join(setupEvidence(checks["test-commands"]), "\n"); !strings.Contains(evidence, "migration: mkdir -p .corvint && git mv ") || !strings.Contains(evidence, `"other/0"`) {
		t.Fatalf("setup evidence %s", evidence)
	}
}

func setupEvidence(check map[string]any) []string {
	var lines []string
	entries, _ := check["evidence"].([]any)
	for _, entry := range entries {
		if line, ok := entry.(string); ok {
			lines = append(lines, line)
		}
	}
	return lines
}
