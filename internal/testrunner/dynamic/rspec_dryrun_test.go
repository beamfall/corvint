package dynamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tr "github.com/Beamfall/corvint/internal/testrunner"
)

// TestRSpecDryRunRefused (TRE-V0-007): an RSpec dry run reports every example as passed without
// running it, so a request whose options ask for one is refused before it runs.
func TestRSpecDryRunRefused(t *testing.T) {
	for _, c := range []struct {
		name, file, content, config string
		prefix                      []string
		refused                     bool
	}{
		{name: "project options", file: ".rspec", content: "--color\n--dry-run\n", refused: true},
		{name: "local options", file: ".rspec-local", content: "--dry-run\n", refused: true},
		{name: "config", file: "ci.rspec", content: "--dry-run\n", config: "ci.rspec", refused: true},
		{name: "config replaces project options", file: ".rspec", content: "--dry-run\n", config: "ci.rspec"},
		{name: "exec prefix", prefix: []string{"exec", "rspec", "--dry-run"}, refused: true},
		{name: "exec prefix environment", prefix: []string{"run", "-e", "SPEC_OPTS=--dry-run", "image", "rspec"}, refused: true},
		{name: "exec prefix attached environment", prefix: []string{"run", "--env=SPEC_OPTS=--color --dry-run", "image", "rspec"}, refused: true},
		{name: "exec prefix shell command", prefix: []string{"sh", "-c", "cd app && exec rspec --dry-run \"$@\""}, refused: true},
		{name: "exec prefix shell environment", prefix: []string{"bash", "-lc", "SPEC_OPTS='--color --dry-run' rspec"}, refused: true},
		{name: "exec prefix example text", prefix: []string{"exec", "rspec", "--example", "supports --dry-run"}},
		{name: "exec prefix options file", file: "dry.rspec", content: "--dry-run\n", prefix: []string{"exec", "rspec", "--options", "dry.rspec"}, refused: true},
		{name: "exec prefix attached options file", file: "dry.rspec", content: "--dry-run\n", prefix: []string{"exec", "rspec", "-Odry.rspec"}, refused: true},
		{name: "exec prefix clean options file", file: "ci.rspec", content: "--color\n", prefix: []string{"exec", "rspec", "-Oci.rspec"}},
		{name: "exec prefix options file replaces project options", file: ".rspec", content: "--dry-run\n", prefix: []string{"exec", "rspec", "-Oclean.rspec"}},
		{name: "exec prefix options file outside the host", file: ".rspec", content: "--dry-run\n", prefix: []string{"exec", "rspec", "-Omissing.rspec"}, refused: true},
		{name: "config after an exec prefix options file", file: "ci.rspec", content: "--dry-run\n", config: "ci.rspec", prefix: []string{"exec", "rspec", "-Oclean.rspec"}, refused: true},
		{name: "example text", file: ".rspec", content: "--example 'supports --dry-run'\n"},
		{name: "commented out", file: ".rspec", content: "# --dry-run\n"},
		{name: "no options"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "clean.rspec"), []byte("--color\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.file != "" {
				if err := os.WriteFile(filepath.Join(root, c.file), []byte(c.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Build(tr.Request{Runner: "rspec", Root: root, Executable: "/usr/bin/rspec", ReportDir: t.TempDir(), Config: c.config, ExecPrefix: c.prefix})
			if refused := err != nil && strings.Contains(err.Error(), "dry run"); refused != c.refused || (err != nil && !refused) {
				t.Fatalf("Build error = %v, want refused %v", err, c.refused)
			}
		})
	}
}

// TestRSpecReportedDryRunIsIncomplete (TRE-V0-007): a dry run that spec code configured shows only
// in the Corvint formatter's report, and makes the observation incomplete.
func TestRSpecReportedDryRunIsIncomplete(t *testing.T) {
	const report = `{"version":"3.13.0","corvint_runtime":{"dry_run":DRY},"examples":[{"id":"./a_spec.rb[1:1]","description":"works","status":"passed","file_path":"./a_spec.rb","shared_group_inclusion_backtrace":[]}],"summary":{"example_count":1,"failure_count":0,"pending_count":0,"errors_outside_of_examples_count":0}}`
	for dry, complete := range map[string]bool{"true": false, "false": true} {
		o, err := Parse(tr.Input{Runner: "rspec", Reports: map[string][]byte{rspecCorvintReport: []byte(strings.Replace(report, "DRY", dry, 1))}})
		if err != nil || o.Complete != complete {
			t.Fatalf("dry_run %s: complete %v, problems %v, error %v", dry, o.Complete, o.Problems, err)
		}
	}
}
