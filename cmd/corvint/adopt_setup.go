package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/contextindex"
	"github.com/Beamfall/corvint/internal/langplugin"
	"github.com/Beamfall/corvint/internal/sessiontest"
)

// adopt --setup (ADS-V0): one read-only, machine-readable report of a
// repository's Corvint setup gaps. It reads the snapshot store, the root agent
// instruction files, repository-scoped hook wiring and `.gitignore` rules, and
// writes nothing (invariant 4).

const (
	setupReportProfile = "corvint-setup-report/0"
	setupReadLimit     = 1 << 20
	setupGitTimeout    = 10 * time.Second
)

// setupInstructionFiles are the root agent-instruction files the report reads.
var setupInstructionFiles = []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"}

// setupHookFiles are the repository-scoped host files that can wire Corvint's
// hooks: a project-scope Claude Code plugin enablement or hook entry, or a
// Codex project hooks file. User-scope installs are outside the repository and
// are not read.
var setupHookFiles = []string{".claude/settings.json", ".codex/hooks.json"}

// setupIgnoredPaths are Corvint's private local state paths, each of which
// must be ignored by Git so derived or ledger state is never committed. The
// index store is added only when it falls back to the worktree (ADS-V0-801).
var setupIgnoredPaths = []string{
	".context-corvint/",
	".corvint/self-observations.jsonl",
	".corvint/unplanned-reads.jsonl",
	".corvint/unplanned-reads.enabled",
}

type setupCheck struct {
	Class    string   `json:"class"`
	Status   string   `json:"status"`
	Evidence []string `json:"evidence"`
	Fix      string   `json:"fix,omitempty"`
}

func runSetupReport(ctx context.Context, root string, stdout, stderr io.Writer) int {
	checks := []setupCheck{
		setupIndexCheck(ctx, root),
		setupInstructionCheck(root),
		setupHookCheck(root),
		setupIgnoreCheck(ctx, root),
		setupTestCommandsCheck(root),
	}
	gaps := 0
	rows := make([]any, 0, len(checks))
	for _, check := range checks {
		if check.Status != "ok" {
			gaps++
		}
		row := map[string]any{"class": check.Class, "status": check.Status, "evidence": append([]string{}, check.Evidence...)}
		if check.Fix != "" {
			row["fix"] = check.Fix
		}
		rows = append(rows, row)
	}
	state := "READY"
	if gaps != 0 {
		state = "GAPS"
	}
	report := map[string]any{"profile": setupReportProfile, "state": state, "gap_count": gaps, "checks": rows}
	payload := map[string]any{"ok": true, "mutates": false, "tool": "adopt", "setup": report}
	encoded, err := contextindex.CanonicalJSON(payload)
	if err == nil {
		_, err = stdout.Write(append(encoded, '\n'))
	}
	if err != nil {
		emitError(stderr, argumentError("cannot write adopt --setup output"))
		return 2
	}
	return 0
}

// setupIndexCheck reports whether a current snapshot of the committed tree
// exists for this binary, using the read-only snapshot probe.
func setupIndexCheck(ctx context.Context, root string) setupCheck {
	check := setupCheck{Class: "index-snapshot", Status: "ok"}
	_, reason, err := contextindex.SnapshotFreshness(ctx, root)
	check.Evidence = []string{"snapshot: " + reason}
	if err != nil {
		check.Status, check.Evidence = "unobserved", append(check.Evidence, "error: "+err.Error())
		check.Fix = "resolve the snapshot error, then run corvint --root " + root + " index --if-stale"
		return check
	}
	if reason != "matching" {
		check.Status, check.Fix = "gap", "corvint --root "+root+" index --if-stale"
	}
	return check
}

// setupInstructionCheck reports whether a root agent-instruction file names
// Corvint, so an agent reading it is routed to Corvint's commands.
func setupInstructionCheck(root string) setupCheck {
	check := setupCheck{Class: "agent-instructions", Status: "gap"}
	for _, name := range setupInstructionFiles {
		content, ok := setupRead(root, name)
		if !ok {
			continue
		}
		if bytes.Contains(bytes.ToLower(content), []byte("corvint")) {
			check.Status = "ok"
			check.Evidence = append(check.Evidence, name+": names corvint")
		} else {
			check.Evidence = append(check.Evidence, name+": present, does not name corvint")
		}
	}
	if len(check.Evidence) == 0 {
		check.Evidence = []string{"no root " + strings.Join(setupInstructionFiles, ", ") + " file"}
	}
	if check.Status == "gap" {
		check.Fix = "add a Corvint section to AGENTS.md naming `corvint context`, `corvint impact` and `corvint affected`"
	}
	return check
}

// setupHookConfig is the part of a Claude Code settings file or a Codex hooks
// file that can wire Corvint: plugin enablement and command hooks.
type setupHookConfig struct {
	EnabledPlugins map[string]json.RawMessage `json:"enabledPlugins"`
	Hooks          map[string][]struct {
		Hooks []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// setupHookWired reports whether a parsed host file enables a `corvint@`
// plugin (value exactly true). The `corvint adapter` command hooks left with
// the host adapters (decision 0594).
func setupHookWired(config setupHookConfig) bool {
	for plugin, enabled := range config.EnabledPlugins {
		if strings.HasPrefix(plugin, "corvint@") && string(bytes.TrimSpace(enabled)) == "true" {
			return true
		}
	}
	return false
}

// setupHookCheck reports whether a repository-scoped host file wires Corvint's
// plugin: an enabled `corvint@` plugin.
func setupHookCheck(root string) setupCheck {
	check := setupCheck{Class: "hooks", Status: "gap"}
	for _, name := range setupHookFiles {
		content, ok := setupRead(root, name)
		if !ok {
			continue
		}
		var config setupHookConfig
		switch {
		case json.Unmarshal(content, &config) != nil:
			check.Evidence = append(check.Evidence, name+": present, not valid JSON of the expected shape")
		case setupHookWired(config):
			check.Status = "ok"
			check.Evidence = append(check.Evidence, name+": wires corvint")
		default:
			check.Evidence = append(check.Evidence, name+": present, no enabled corvint plugin")
		}
	}
	if len(check.Evidence) == 0 {
		check.Evidence = []string{"no repository-scoped hook file (" + strings.Join(setupHookFiles, ", ") + "); user-scope installs are not read"}
	}
	if check.Status == "gap" {
		check.Fix = "claude plugin install corvint@corvint --scope project (guide: https://github.com/beamfall/corvint/tree/main/integrations/claude-code), or the Codex plugin (guide: https://github.com/beamfall/corvint/tree/main/integrations/codex)"
	}
	return check
}

// setupIgnoreCheck reports each Corvint private state path that Git's ignore
// rules do not cover. `check-ignore --no-index` reads rules only; with
// GIT_OPTIONAL_LOCKS=0 it takes no index lock and writes nothing.
func setupIgnoreCheck(ctx context.Context, root string) setupCheck {
	check := setupCheck{Class: "ignored-paths", Status: "ok"}
	git, err := exec.LookPath("git")
	if err != nil {
		check.Status, check.Evidence = "unobserved", []string{"git: not found"}
		check.Fix = "install git on PATH, then rerun corvint adopt --setup"
		return check
	}
	ctx, cancel := context.WithTimeout(ctx, setupGitTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, git, "-C", root, "check-ignore", "--no-index", "--stdin", "--non-matching", "--verbose")
	command.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	paths, store := setupIgnoreTargets(root)
	command.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")
	var output, warnings bytes.Buffer
	command.Stdout = &output
	command.Stderr = &warnings
	runErr := command.Run()
	var exit *exec.ExitError
	if runErr != nil && !(errors.As(runErr, &exit) && exit.ExitCode() == 1) {
		check.Status, check.Evidence = "unobserved", []string{"git check-ignore: " + runErr.Error()}
		check.Fix = "make git check-ignore succeed in this repository, then rerun corvint adopt --setup"
		return check
	}
	// Git exits 0 while warning about an ignore file it could not read, so any
	// diagnostic means the rules were not fully observed.
	if text := strings.TrimSpace(warnings.String()); text != "" {
		check.Status = "unobserved"
		for _, line := range strings.Split(text, "\n") {
			if len(check.Evidence) == 4 {
				break
			}
			check.Evidence = append(check.Evidence, "git check-ignore: "+strings.TrimSpace(line))
		}
		check.Fix = "make the named ignore files readable, then rerun corvint adopt --setup"
		return check
	}
	for _, line := range strings.Split(strings.TrimRight(output.String(), "\n"), "\n") {
		source, path, found := strings.Cut(line, "\t")
		if !found {
			continue
		}
		// A non-matching path prints `::`; a negated pattern (`!...`) matches but un-ignores.
		fields := strings.SplitN(source, ":", 3)
		if source == "::" || len(fields) == 3 && strings.HasPrefix(fields[2], "!") {
			check.Status = "gap"
			check.Evidence = append(check.Evidence, path+": not ignored")
		}
	}
	if check.Status == "ok" {
		check.Evidence = []string{"all " + strconv.Itoa(len(paths)) + " Corvint local state paths are ignored"}
	} else {
		check.Fix = "add the listed paths to .gitignore"
	}
	if store != "" {
		check.Evidence = append(check.Evidence, "index store: "+store+" is under the Git common directory, which Git never tracks")
	}
	return check
}

// setupIgnoreTargets is the ignore check's path list and, when the index store resolves under the
// Git common directory, that store's location (ADS-V0-801): only the worktree fallback store
// .corvint/index/ needs an ignore rule.
func setupIgnoreTargets(root string) ([]string, string) {
	paths := append([]string{}, setupIgnoredPaths...)
	store := contextindex.SnapshotDirectory(root)
	if filepath.Clean(store) == filepath.Join(filepath.Clean(root), ".corvint", "index") {
		return append(paths, ".corvint/index/"), ""
	}
	return paths, store
}

// setupImpactLanguages are the declared language names corvint impact has a
// rule for: Go's reverse-import rule and every impact dialect a language
// plugin declares (LGP-V0-015).
var setupImpactLanguages = func() map[string]bool {
	out := map[string]bool{"go": true}
	for _, name := range langplugin.Dialects(langplugin.ImpactDialect) {
		out[name] = true
	}
	return out
}()

// setupTestCommandsCheck reports the project-owned test-command declaration (ADS-V0-802, amended
// by RNC-V1-013 to read .corvint/test-commands.json): a gap when it is absent or unreadable,
// otherwise each declared command and each declared language that corvint impact has no rule
// for. It runs no process.
func setupTestCommandsCheck(root string) setupCheck {
	check := setupCheck{Class: "test-commands", Status: "gap"}
	fix := "declare each runner's full test command (\"runners\"), the Go test flags (\"go\") and any other language's full command (or a reason none runs) in " + sessiontest.CommandsPath + " with profile " + sessiontest.DeclarationProfile + "; without it each runner runs its built-in default"
	content, ok := setupRead(root, sessiontest.CommandsPath)
	if !ok {
		check.Evidence, check.Fix = []string{sessiontest.CommandsPath + ": absent, not a regular file, or over 1 MiB"}, fix
		if oldDeclarationIgnored(root) {
			check.Evidence = append(check.Evidence, oldDeclarationNote, "migration: "+oldDeclarationMigration(root))
		}
		return check
	}
	declared := sessiontest.ParseCommands(content)
	if declared.Unreadable != "" {
		check.Evidence, check.Fix = []string{declared.Unreadable}, fix
		return check
	}
	check.Status = "ok"
	check.Evidence = []string{"go: " + strings.Join(append(append(append([]string{}, declared.GoEnv...), "go", "test"), declared.GoFlags...), " ")}
	if declared.GoDefault {
		check.Evidence = []string{"go: built-in default (go test ./...)"}
	}
	for _, entry := range declared.Runners {
		check.Evidence = append(check.Evidence, "runner "+entry.Key+": "+strings.Join(entry.Argv, " "))
	}
	for _, entry := range declared.Instances {
		check.Evidence = append(check.Evidence, "instance "+entry.Key+": "+strings.Join(entry.Argv, " "))
	}
	var abstains []string
	for _, entry := range declared.Languages {
		if entry.None != "" {
			check.Evidence = append(check.Evidence, entry.Language+": none ("+entry.None+")")
		} else {
			check.Evidence = append(check.Evidence, entry.Language+": "+strings.Join(entry.Argv, " "))
		}
		if !setupImpactLanguages[entry.Language] {
			abstains = append(abstains, entry.Language)
		}
	}
	if len(abstains) != 0 {
		check.Evidence = append(check.Evidence, "no corvint impact rule (impact abstains on their files): "+strings.Join(abstains, ", "))
	}
	return check
}

// oldDeclarationNote names the ignored old declaration and its migration.
const oldDeclarationNote = sessiontest.DeclarationPath + ": found but not read in this repository; move it to " + sessiontest.CommandsPath

// oldDeclarationMove is the command that keeps every member of an old declaration in force. It is a
// plain mv because git mv refuses a file Git does not track. It is printed only when nothing is at
// the new path, so it overwrites nothing.
const oldDeclarationMove = "mkdir -p .corvint && mv " + sessiontest.DeclarationPath + " " + sessiontest.CommandsPath

// oldDeclarationMigration states how to migrate root's ignored old declaration (STR-V0-8740): the
// move, what the moved file means at the new path, and why it would be refused there when it would
// be, so the move alone is never advised for a file that then exits 2. It reads the file only to
// parse it; nothing it declares is used.
func oldDeclarationMigration(root string) string {
	content, ok := setupRead(root, sessiontest.DeclarationPath)
	if !ok {
		return oldDeclarationMove + "; the file could not be read (over 1 MiB, or behind a link), so it was not checked"
	}
	if moved := sessiontest.ParseCommands(content); moved.Unreadable != "" {
		return oldDeclarationMove + "; then correct it, because as it stands it would be refused there: " + moved.Unreadable
	}
	return oldDeclarationMove + "; its members keep their meaning there. A \"languages\" entry always runs that one command; to run only the selected files, replace it by an entry for its runner in \"runners\", as in {\"runners\": {\"vitest\": [\"npx\", \"vitest\", \"run\"]}}; a \"languages\" entry left in place overrides the \"runners\" entry"
}

// oldDeclarationIgnored reports whether root has a declaration only at the old path, which
// corvint test reads in Corvint's own repository and nowhere else (RNC-V1-013).
func oldDeclarationIgnored(root string) bool {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(sessiontest.DeclarationPath))) //nolint:gosec // G703: a fixed path under the root the caller chose; only its type is read
	return err == nil && info.Mode().IsRegular() && sessiontest.ReadDeclared(root).Source == ""
}

// setupRead reads one regular repository file of at most setupReadLimit bytes
// through the repository root, never following a link out of it.
func setupRead(root, name string) ([]byte, bool) {
	repository, err := os.OpenRoot(root)
	if err != nil {
		return nil, false
	}
	defer repository.Close()
	// Lstat first: a FIFO or device would block Open, and a link is not followed.
	if info, err := repository.Lstat(filepath.FromSlash(name)); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	file, err := repository.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	content, err := io.ReadAll(io.LimitReader(file, setupReadLimit+1))
	if err != nil || len(content) > setupReadLimit {
		return nil, false
	}
	return content, true
}
