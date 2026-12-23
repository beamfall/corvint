//go:build unix

package main

import (
	"maps"
	"os/exec"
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

// STR-V0-8740 (V1-5548, V1-5598): a repository whose only declaration is the
// old .github/cishards/test-commands.json is told so with the exact
// migration, and running the printed command makes its shell entry the one
// that runs, where the plan was INCOMPLETE before. Git need not track the old
// file.
func TestSTRV08740PrintedMigrationMakesTheOldDeclarationCount(t *testing.T) {
	t.Run("tracked", func(t *testing.T) { migrateOldDeclaration(t, true) })
	t.Run("untracked", func(t *testing.T) { migrateOldDeclaration(t, false) })
}

func migrateOldDeclaration(t *testing.T, tracked bool) {
	t.Helper()
	const oldFile = ".github/cishards/test-commands.json"
	declaration := map[string]string{oldFile: `{"profile": "corvint-test-commands/0", "go": {"env": {}, "flags": []}, "languages": {"shell": ["make", "sh-test"]}}`}
	files := map[string]string{"script/a.sh": "echo a\n", "script/a_test.sh": "sh script/a.sh\n"}
	if tracked {
		maps.Copy(files, declaration)
	}
	root := inventoryRepository(t, files)
	base := gitOutput(t, root, "rev-parse", "HEAD")
	writeInventoryFiles(t, root, map[string]string{"script/a.sh": "echo b\n"})
	commitAll(t, root, "change")
	if !tracked {
		writeInventoryFiles(t, root, declaration)
	}
	if listed := gitOutput(t, root, "ls-files", oldFile) != ""; listed != tracked {
		t.Fatalf("tracked = %v, want %v", listed, tracked)
	}
	plan := func() (string, string) {
		code, stdout, stderr := runCLI(t, "--root", root, "test", "--base", base, "--dry-run", "--full")
		if code != 0 && code != 3 {
			t.Fatalf("exit %d %s %s", code, stdout, stderr)
		}
		return stdout, stderr
	}
	const incomplete = "declares no shell full command"
	stdout, stderr := plan()
	if !strings.Contains(stdout+stderr, incomplete) || strings.Contains(stdout, `"sh-test"`) {
		t.Fatalf("the old file must not be read: %s %s", stdout, stderr)
	}
	line, command := migrateLine(t, stderr)
	if command != "mkdir -p .corvint && mv .github/cishards/test-commands.json .corvint/test-commands.json" ||
		!strings.Contains(line, `"languages"`) || !strings.Contains(line, `"runners"`) || strings.Contains(line, "refused") ||
		!strings.Contains(line, `a "languages" entry left in place overrides the "runners" entry`) {
		t.Fatalf("migration %q", line)
	}
	move := exec.Command("sh", "-c", command)
	move.Dir = root
	if out, err := move.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", command, err, out)
	}
	commitAll(t, root, "migrate")
	stdout, stderr = plan()
	if strings.Contains(stdout+stderr, incomplete) || !strings.Contains(stdout, `"argv":["make","sh-test"]`) ||
		strings.Contains(stderr, "IGNORED") || strings.Contains(stderr, "MIGRATE") {
		t.Fatalf("the moved declaration must count: %s %s", stdout, stderr)
	}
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
	if evidence := strings.Join(setupEvidence(checks["test-commands"]), "\n"); !strings.Contains(evidence, "migration: mkdir -p .corvint && mv ") || !strings.Contains(evidence, `"other/0"`) {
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
