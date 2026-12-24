// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/companioncli"
	"github.com/Beamfall/corvint/internal/execfile"
)

// fakeDocsApp puts a corvint-docs stand-in on PATH that records its argument vector in the file
// CORVINT_TEST_CAPTURE names, echoes stdin to stdout after a marker, writes one stderr line and
// exits 3. It answers --version as this build does and does not record that probe. PATH holds nothing else, so an unforwarded invocation cannot reach any real binary.
func fakeDocsApp(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	// Builtins only: PATH holds nothing but this directory.
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then printf '%s\\n' 'corvint-docs " + selfVersionLine().Version + "'; exit 0; fi\nprintf '%s\\n' \"$@\" > \"$CORVINT_TEST_CAPTURE\"\nprintf 'forwarded:'\nwhile IFS= read -r line || [ -n \"$line\" ]; do printf '%s' \"$line\"; done\nprintf 'app stderr\\n' >&2\nexit 3\n"
	if err := execfile.WriteFile(filepath.Join(dir, "corvint-docs"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	capture := filepath.Join(dir, "capture")
	t.Setenv("CORVINT_TEST_CAPTURE", capture)
	t.Setenv("PATH", dir)
	return capture
}

// CMS-V0-003: `corvint docs ...` and `--corpus=FILE` reads are exec-only shims onto corvint-docs
// with the argument vector, stdin, stdout, stderr and exit status passed through unchanged.
func TestDocsShimForwardsToCorvintDocs(t *testing.T) {
	capture := fakeDocsApp(t)
	for _, args := range [][]string{
		{"docs", "corpus", "info", "--artifact", "a.json"},
		{"--root", "/some/where", "docs", "draft", "--source", "o.md", "--package", "p"},
		{"--root=/some/where", "docs"},
		{"--root", "r", "impact", "--corpus=corpus.json", "cache/demux.go"},
		{"affected", "--corpus=corpus.json", "--corpus-depth=2"},
		{"impact", "--corpus-depth", "2"},
	} {
		_ = os.Remove(capture)
		var stdout, stderr bytes.Buffer
		code := run(args, strings.NewReader("stdin bytes"), &stdout, &stderr)
		recorded, err := os.ReadFile(capture)
		if err != nil {
			t.Fatalf("%q was not forwarded: exit %d stderr %q", args, code, &stderr)
		}
		if got, want := string(recorded), strings.Join(args, "\n")+"\n"; got != want {
			t.Errorf("%q forwarded as %q", args, got)
		}
		if code != 3 || stdout.String() != "forwarded:stdin bytes" || stderr.String() != "app stderr\n" {
			t.Errorf("%q: exit %d stdout %q stderr %q; want the app's own", args, code, &stdout, &stderr)
		}
	}
}

// Help for the docs group is the shim's own page and never starts the app; an unvalued --corpus
// stays a native flag; mcp owns every argument after its verb (AHI-373).
func TestDocsShimDoesNotForwardHelpOrNativeFlags(t *testing.T) {
	capture := fakeDocsApp(t)
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"docs", "--help"}, docsHelp},
		{[]string{"docs", "corpus", "search", "--help"}, docsHelp},
		{[]string{"help", "docs"}, docsHelp},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(test.args, &forbiddenHelpReader{}, &stdout, &stderr); code != 0 || stdout.String() != helpText("docs") || !strings.HasPrefix(stdout.String(), test.want) {
			t.Errorf("%q: exit %d stdout matches=%v stderr %q", test.args, code, stdout.String() == helpText("docs"), &stderr)
		}
		if !strings.Contains(stdout.String(), "option before impact or affected") || strings.Contains(stdout.String(), "test-validity") {
			t.Errorf("%q: incorrect corpus join help: %s", test.args, &stdout)
		}
	}
	for _, args := range [][]string{{"impact", "--corpus", "x.json"}, {"mcp", "--corpus=x.json"}} {
		var stdout, stderr bytes.Buffer
		run(args, strings.NewReader(""), &stdout, &stderr)
		if _, err := os.Stat(capture); err == nil {
			t.Errorf("%q reached corvint-docs", args)
		}
	}
}

// A missing corvint-docs is the named NOT_INSTALLED gap, exit 2, on both forwarded shapes, and
// names the form the user ran and the command that installs the core set (CMS-V0-930).
func TestDocsShimReportsNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, test := range []struct {
		args  []string
		names string
	}{
		{[]string{"docs", "corpus", "info"}, "corvint docs is served"},
		{[]string{"impact", "--corpus=corpus.json", "a.go"}, "corvint --corpus is served"},
		{[]string{"affected", "--corpus-depth", "2"}, "corvint --corpus-depth is served"},
		{[]string{"flows", "map"}, "corvint flows is served"},
		{[]string{"how", "x"}, "corvint how is served"},
	} {
		args := test.args
		var stdout, stderr bytes.Buffer
		code := run(args, strings.NewReader(""), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"code": "not-installed"`) || !strings.Contains(stderr.String(), "NOT_INSTALLED") || !strings.Contains(stderr.String(), "corvint-docs") || !strings.Contains(stderr.String(), test.names) || !strings.Contains(stderr.String(), "docs/INSTALL.md describes (the updater replaces an installed corvint, and none is beside this executable)") {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, &stdout, &stderr)
		}
	}
	// With a numbered corvint beside the running executable the refusal names the updater
	// command for that directory.
	dir := besideFile(t, "corvint", "#!/bin/sh\nprintf '%s\\n' 'corvint 1.0.0 (build 5, commit "+strings.Repeat("a", 40)+")'\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"flows", "map"}, strings.NewReader(""), &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "install the core set with: corvint-update apply --allow-network --component core --bin-dir ") || !strings.Contains(stderr.String(), filepath.Base(dir)) {
		t.Errorf("numbered corvint beside: exit %d stderr %q", code, &stderr)
	}
}

// besideFile writes an executable named name beside the running test executable and removes it
// when the test ends; it returns that directory.
func besideFile(t *testing.T, name, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	path := filepath.Join(filepath.Dir(self), name)
	if _, err := os.Lstat(path); err == nil {
		t.Fatalf("%s already exists", path)
	}
	if err := execfile.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Skipf("cannot write beside the test executable: %v", err)
	}
	t.Cleanup(func() { os.Remove(path) })
	return filepath.Dir(self)
}

// DIRTY-CACHE-016: the docs group refuses --require-clean in the shim, before it looks for
// corvint-docs, and names the flag; an option value after `--` is not the flag.
func TestDocsShimRefusesRequireClean(t *testing.T) {
	capture := fakeDocsApp(t)
	for _, args := range [][]string{{"docs", "nav", "--require-clean"}, {"--root", "r", "docs", "corpus", "info", "--require-clean=true"}} {
		var stdout, stderr bytes.Buffer
		code := run(args, strings.NewReader(""), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "--require-clean") {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, &stdout, &stderr)
		}
		if _, err := os.Stat(capture); err == nil {
			t.Errorf("%q reached corvint-docs", args)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"docs", "nav", "--", "--require-clean"}, strings.NewReader(""), &stdout, &stderr); code != 3 {
		t.Errorf("an operand after -- was refused: exit %d stderr %q", code, &stderr)
	}
}

// A corvint-docs killed by a signal exits 128+N with a diagnostic, not 255.
func TestDocsShimMapsSignalExit(t *testing.T) {
	capture := fakeDocsApp(t)
	script := filepath.Join(filepath.Dir(capture), "corvint-docs")
	if err := execfile.WriteFile(script, []byte("#!/bin/sh\nkill -TERM $$\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr); code != 128+15 || !strings.Contains(stderr.String(), "killed by signal") {
		t.Errorf("exit %d stderr %q; want 143 and a signal diagnostic", code, &stderr)
	}
}

// PRB-V0-005: a profile knob without {pid} names the file this corvint process owns, so the
// forwarded corvint-docs does not inherit it; a knob with the token, and every other variable,
// pass through unchanged.
func TestPRBV0005ForwardedDocsChildKeepsOnlyPIDKnobs(t *testing.T) {
	capture := fakeDocsApp(t)
	script := filepath.Join(filepath.Dir(capture), "corvint-docs")
	body := "#!/bin/sh\nprintf '%s|%s|%s\\n' \"${CORVINT_CPUPROFILE-unset}\" \"${CORVINT_MEMPROFILE-unset}\" \"$CORVINT_TEST_KEEP\" > \"$CORVINT_TEST_CAPTURE\"\n"
	if err := execfile.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CORVINT_TEST_KEEP", "kept")
	for _, test := range []struct{ cpu, mem, want string }{
		{"/profiles/cpu.prof", "/profiles/mem-{pid}.prof", "unset|/profiles/mem-{pid}.prof|kept\n"},
		{"/profiles/cpu-{pid}.prof", "/profiles/mem.prof", "/profiles/cpu-{pid}.prof|unset|kept\n"},
	} {
		t.Setenv("CORVINT_CPUPROFILE", test.cpu)
		t.Setenv("CORVINT_MEMPROFILE", test.mem)
		var stdout, stderr bytes.Buffer
		if code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d stderr %q", code, &stderr)
		}
		if recorded, err := os.ReadFile(capture); err != nil || string(recorded) != test.want {
			t.Errorf("child environment %q (%v); want %q", recorded, err, test.want)
		}
	}
}

// CMS-V0-002, PRB-V0-005: the version check runs corvint-docs without any profile knob, so it writes
// no profile file of its own; the forwarded run keeps a knob with {pid}.
func TestCMSV0002VersionCheckWritesNoProfile(t *testing.T) {
	capture := fakeDocsApp(t)
	body := "#!/bin/sh\nprintf '%s|%s|%s\\n' \"$1\" \"${CORVINT_CPUPROFILE-unset}\" \"${CORVINT_MEMPROFILE-unset}\" >> \"$CORVINT_TEST_CAPTURE\"\nif [ \"$1\" = --version ]; then echo 'corvint-docs " + selfVersionLine().Version + "'; fi\n"
	if err := execfile.WriteFile(filepath.Join(filepath.Dir(capture), "corvint-docs"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CORVINT_CPUPROFILE", "/profiles/cpu-{pid}.prof")
	t.Setenv("CORVINT_MEMPROFILE", "/profiles/mem-{pid}.prof")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d stderr %q", code, &stderr)
	}
	const want = "--version|unset|unset\ndocs|/profiles/cpu-{pid}.prof|/profiles/mem-{pid}.prof\n"
	if recorded, err := os.ReadFile(capture); err != nil || string(recorded) != want {
		t.Errorf("child environments %q (%v); want %q", recorded, err, want)
	}
}

// besideDocsApp puts a corvint-docs stand-in beside the running test executable, where Locate
// looks first, printing versionLine for --version and recording any other argument vector; PATH
// holds nothing. It is removed when the test ends so the PATH-based tests see no sibling.
func besideDocsApp(t *testing.T, versionLine string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	sibling := filepath.Join(filepath.Dir(self), "corvint-docs")
	if _, err := os.Lstat(sibling); err == nil {
		t.Fatalf("%s already exists", sibling)
	}
	capture := filepath.Join(t.TempDir(), "capture")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then printf '%s\\n' '" + versionLine + "'; exit 0; fi\nprintf '%s\\n' \"$@\" > \"$CORVINT_TEST_CAPTURE\"\nexit 0\n"
	if err := execfile.WriteFile(sibling, []byte(script), 0o755); err != nil {
		t.Skipf("cannot write beside the test executable: %v", err)
	}
	t.Cleanup(func() { os.Remove(sibling) })
	t.Setenv("CORVINT_TEST_CAPTURE", capture)
	t.Setenv("PATH", t.TempDir())
	return capture
}

// CMS-V0-002: a corvint-docs installed beside corvint at another version is refused with the
// named version-mismatch code before anything is forwarded; one that states this build's version
// is forwarded as before.
func TestDocsShimRefusesSiblingAtAnotherVersion(t *testing.T) {
	capture := besideDocsApp(t, "corvint-docs 9.9.9 (build 1, commit "+strings.Repeat("9", 40)+")")
	var stdout, stderr bytes.Buffer
	code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"code": "version-mismatch"`) || !strings.Contains(stderr.String(), "corvint-docs is version 9.9.9") || !strings.Contains(stderr.String(), "one release: install the core set from its release archives as docs/INSTALL.md describes") {
		t.Fatalf("exit %d stdout %q stderr %q", code, &stdout, &stderr)
	}
	if _, err := os.Stat(capture); err == nil {
		t.Fatal("a mismatched corvint-docs was still run")
	}
}

func TestDocsShimForwardsToSiblingAtThisVersion(t *testing.T) {
	self := selfVersionLine()
	if self.Version == "" {
		t.Fatal("this executable has no version line")
	}
	capture := besideDocsApp(t, "corvint-docs "+self.Version)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d stderr %q", code, &stderr)
	}
	if raw, err := os.ReadFile(capture); err != nil || string(raw) != "docs\nnav\n" {
		t.Fatalf("forwarded argv %q, %v", raw, err)
	}
}

// AFU-V1-111: `corvint docs SUBCOMMAND... --help` is still answered natively with the one docs
// group help (CMS-V0-913, CAP-V0-055), and that help names the corvint-docs command that prints a
// subcommand's real usage and flags.
func TestAFUV1111DocsSubcommandHelpPointsAtRealFlags(t *testing.T) {
	for _, args := range [][]string{
		{"docs", "flows", "generate", "--help"},
		{"docs", "pages", "generate", "--help"},
		{"--root", ".", "docs", "flows", "check", "-h"},
		{"docs", "--help"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &forbiddenHelpReader{}, &stdout, &stderr); code != 0 || stdout.String() != helpText("docs") {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, stdout.String(), &stderr)
		}
		if !strings.Contains(stdout.String(), "corvint-docs docs SUBCOMMAND... --help\nprints one subcommand's usage and flags, for example corvint-docs docs pages generate --help") {
			t.Errorf("%q: docs help does not point at the subcommand flags:\n%s", args, stdout.String())
		}
	}
}

// docsVersionJSON is the --version --json document of a corvint-docs stand-in.
func docsVersionJSON(profile, version string) string {
	return `{"binary":"corvint-docs","commit":"unknown","commitState":"unknown","profile":"` + profile + `","release":false,"version":"` + version + `"}`
}

// CMS-V0-002, V1-5239: the shim checks the corvint-docs it is about to run wherever it was found.
// A known version or profile mismatch is refused, names both and runs nothing.
func TestCMSV0002DocsShimRefusesKnownMismatch(t *testing.T) {
	self := selfVersionLine()
	matched := docsVersionJSON(companioncli.VersionProfile, self.Version)
	for _, test := range []struct {
		name, answer string
		want         []string
	}{
		{"version", docsVersionJSON(companioncli.VersionProfile, "9.9.9"), []string{"corvint-docs is version 9.9.9", "Corvint is version " + self.Version}},
		{"plain version line", "corvint-docs 9.9.9", []string{"corvint-docs is version 9.9.9", "Corvint is version " + self.Version}},
		{"profile", docsVersionJSON("corvint-companion-version/9", self.Version), []string{"corvint-companion-version/9", companioncli.VersionProfile, "corvint-docs is version " + self.Version, "Corvint is version " + self.Version}},
	} {
		for place, install := range map[string]func(*testing.T, string) string{"beside": besideDocsApp, "PATH": pathDocsApp} {
			t.Run(test.name+" "+place, func(t *testing.T) {
				capture := install(t, test.answer)
				for _, args := range [][]string{{"docs", "nav"}, {"flows", "map"}, {"how", "x"}, {"impact", "--corpus=c.json", "a.go"}} {
					var stdout, stderr bytes.Buffer
					code := run(args, strings.NewReader(""), &stdout, &stderr)
					if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"code": "version-mismatch"`) {
						t.Fatalf("%q: exit %d stdout %q stderr %q", args, code, &stdout, &stderr)
					}
					for _, want := range test.want {
						if !strings.Contains(stderr.String(), want) {
							t.Errorf("%q: stderr %q does not name %q", args, &stderr, want)
						}
					}
				}
				if _, err := os.Stat(capture); err == nil {
					t.Fatal("a mismatched corvint-docs was still run")
				}
			})
		}
	}
	for place, install := range map[string]func(*testing.T, string) string{"beside": besideDocsApp, "PATH": pathDocsApp} {
		t.Run("matched "+place, func(t *testing.T) {
			capture := install(t, matched)
			var stdout, stderr bytes.Buffer
			if code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr); code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
				t.Fatalf("exit %d stdout %q stderr %q", code, &stdout, &stderr)
			}
			if raw, err := os.ReadFile(capture); err != nil || string(raw) != "docs\nnav\n" {
				t.Fatalf("forwarded argv %q, %v", raw, err)
			}
		})
	}
}

// CMS-V0-002, V1-5239: a corvint-docs whose version cannot be read is run with one warning line.
func TestCMSV0002DocsShimWarnsOnUnreadableVersion(t *testing.T) {
	for place, install := range map[string]func(*testing.T, string) string{"beside": besideDocsApp, "PATH": pathDocsApp} {
		for _, answer := range []string{"", "no version here at all", `{"profile":"` + companioncli.VersionProfile + `"}`, `{"version":`} {
			t.Run(place+" "+answer, func(t *testing.T) {
				capture := install(t, answer)
				var stdout, stderr bytes.Buffer
				code := run([]string{"docs", "nav"}, strings.NewReader(""), &stdout, &stderr)
				if code != 0 || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 1 || !strings.HasPrefix(stderr.String(), "corvint: warning: ") || !strings.Contains(stderr.String(), "corvint-docs") || !strings.Contains(stderr.String(), selfVersionLine().Version) {
					t.Fatalf("exit %d stdout %q stderr %q", code, &stdout, &stderr)
				}
				if raw, err := os.ReadFile(capture); err != nil || string(raw) != "docs\nnav\n" {
					t.Fatalf("forwarded argv %q, %v", raw, err)
				}
			})
		}
	}
}

// pathDocsApp is besideDocsApp with the stand-in in the only PATH directory instead.
func pathDocsApp(t *testing.T, versionLine string) string {
	t.Helper()
	capture := fakeDocsApp(t)
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then printf '%s\\n' '" + versionLine + "'; exit 0; fi\nprintf '%s\\n' \"$@\" > \"$CORVINT_TEST_CAPTURE\"\n"
	if err := execfile.WriteFile(filepath.Join(filepath.Dir(capture), "corvint-docs"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return capture
}
