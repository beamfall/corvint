// SPDX-License-Identifier: Apache-2.0

package docsenvelope

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/companioncli"
	"github.com/Beamfall/corvint/internal/execfile"
	"github.com/Beamfall/corvint/internal/versionline"
)

// CMS-V0-002: two executables agree when their versions are equal and, when
// both carry a stamped commit, the commits are equal; a release never agrees
// with a development build, and a different commit of one version is a mismatch.
func TestCMSV0002MismatchComparesVersionThenStampedCommit(t *testing.T) {
	commitA, commitB := strings.Repeat("a", 40), strings.Repeat("b", 40)
	core := versionline.Line{Name: "Corvint", Version: "1.0.0-rc.3", Build: "183", Commit: commitA}
	cases := []struct {
		name  string
		other versionline.Line
		want  string
	}{
		{"same release", versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3", Build: "183", Commit: commitA}, ""},
		{"other version", versionline.Line{Name: "corvint-docs", Version: "1.0.1"}, "corvint-docs is version 1.0.1, Corvint is version 1.0.0-rc.3"},
		{"development build", versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3.dev"}, "corvint-docs is version 1.0.0-rc.3.dev, Corvint is version 1.0.0-rc.3"},
		{"other commit", versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3", Build: "184", Commit: commitB}, "corvint-docs was built from commit " + commitB + ", Corvint from commit " + commitA},
		{"unstamped sibling of one version", versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3"}, ""},
	}
	for _, test := range cases {
		if got := Mismatch(core, test.other); got != test.want {
			t.Errorf("%s: Mismatch = %q, want %q", test.name, got, test.want)
		}
	}
	dev := versionline.Line{Name: "Corvint", Version: "1.0.0-rc.3.dev", Commit: commitA}
	if got := Mismatch(dev, versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3.dev"}); got != "" {
		t.Errorf("two development builds of one version disagree: %q", got)
	}
}

// ParseVersionLine reads both the PUB-V0-053 form and the plain unstamped companion form.
func TestCMSV0002ParseVersionLineReadsBothForms(t *testing.T) {
	line, err := ParseVersionLine("corvint-docs 1.0.0-rc.3 (build 183, commit " + strings.Repeat("c", 40) + ")\n")
	if err != nil || line != (versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3", Build: "183", Commit: strings.Repeat("c", 40)}) {
		t.Fatalf("stamped line: %#v %v", line, err)
	}
	line, err = ParseVersionLine("corvint-docs 1.0.0-rc.3.dev\n")
	if err != nil || line != (versionline.Line{Name: "corvint-docs", Version: "1.0.0-rc.3.dev"}) {
		t.Fatalf("plain line: %#v %v", line, err)
	}
	for _, bad := range []string{"", "corvint-docs", "one two three", "corvint-docs 1.0.0 (build x)", "a b\nc d"} {
		if _, err := ParseVersionLine(bad); err == nil {
			t.Errorf("%q parsed as a version line", bad)
		}
	}
}

// ProbeVersion runs the sibling's --version alone and bounds what it reads;
// CheckBeside ignores a sibling that is not beside the running executable.
func TestCMSV0002ProbeVersionAndCheckBeside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	dir := t.TempDir()
	sibling := filepath.Join(dir, "corvint-docs")
	if err := execfile.WriteFile(sibling, []byte("#!/bin/sh\n[ \"$1\" = --version ] || exit 9\nprintf 'corvint-docs 9.9.9\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	line, err := ProbeVersion(context.Background(), sibling)
	if err != nil || line.Version != "9.9.9" {
		t.Fatalf("probe: %#v %v", line, err)
	}
	self := versionline.Line{Name: "Corvint", Version: "1.0.0"}
	if Beside(sibling) {
		t.Fatal("a temporary directory counts as beside the test executable")
	}
	if reason := CheckBeside(context.Background(), sibling, self); reason != "" {
		t.Fatalf("a sibling on PATH, not beside, was checked: %q", reason)
	}
	if err := execfile.WriteFile(sibling, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ProbeVersion(context.Background(), sibling); err == nil {
		t.Fatal("a failing --version probed as a version")
	}
	if err := execfile.WriteFile(sibling, []byte("#!/bin/sh\nhead -c 100000 /dev/zero | tr '\\0' x\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ProbeVersion(context.Background(), sibling); err == nil {
		t.Fatal("an unbounded --version probed as a version")
	}
}

// CMS-V0-002, V1-5239: CheckSibling compares the version, the stamped commit of a release and the
// version profile of a corvint-docs wherever it is, refuses a known mismatch naming both sides, and
// only warns when no version can be read.
func TestCMSV0002CheckSiblingComparesVersionAndProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	commitA, commitB := strings.Repeat("a", 40), strings.Repeat("b", 40)
	self := versionline.Line{Name: "Corvint", Version: "1.0.0", Build: "7", Commit: commitA}
	document := func(profile, version, commit, release string) string {
		return `printf '%s\n' '{"profile":"` + profile + `","version":"` + version + `","commit":"` + commit + `","release":` + release + `,"later":1}'`
	}
	const profile = companioncli.VersionProfile
	for _, test := range []struct {
		name, body       string
		self             versionline.Line
		refusal, warning []string
	}{
		{"same release", document(profile, "1.0.0", commitA, "true"), self, nil, nil},
		{"unstamped commit is not compared", document(profile, "1.0.0", commitB, "false"), self, nil, nil},
		{"plain line of the same version", "echo corvint-docs 1.0.0", self, nil, nil},
		{"other version", document(profile, "2.0.0", commitA, "true"), self, []string{"corvint-docs is version 2.0.0", "Corvint is version 1.0.0", "docs/INSTALL.md"}, nil},
		{"other stamped commit", document(profile, "1.0.0", commitB, "true"), self, []string{commitA, commitB}, nil},
		{"other profile", document("p/9", "1.0.0", commitA, "true"), self, []string{"p/9", profile, "corvint-docs is version 1.0.0", "Corvint is version 1.0.0"}, nil},
		{"other profile without a version", document("p/9", "", "", "true"), self, []string{"p/9", profile, "corvint-docs is version unknown"}, nil},
		{"other profile with another version type", `echo '{"profile":"p/9","version":{"major":2},"release":"yes"}'`, self, []string{"p/9", profile, "corvint-docs is version unknown"}, nil},
		{"no version", document(profile, "", "", "true"), self, nil, []string{"corvint-docs", "Corvint 1.0.0"}},
		{"failing", "exit 3", self, nil, []string{"exit status 3", "Corvint 1.0.0"}},
		{"unbounded", "head -c 100000 /dev/zero | tr '\\0' x", self, nil, []string{"printed no version"}},
		{"self without a version", document(profile, "1.0.0", commitA, "true"), versionline.Line{}, nil, []string{"this executable states no version"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			sibling := filepath.Join(t.TempDir(), "corvint-docs")
			script := "#!/bin/sh\n[ \"$*\" = '--version --json' ] || exit 9\n" + test.body + "\n"
			if err := execfile.WriteFile(sibling, []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			got := CheckSibling(context.Background(), sibling, nil, test.self)
			for _, part := range []struct {
				kind, text string
				want       []string
			}{{"refusal", got.Refusal, test.refusal}, {"warning", got.Warning, test.warning}} {
				if (part.text == "") != (part.want == nil) || len(part.text) > 1000 || strings.Contains(part.text, "\n") {
					t.Errorf("%s = %q, want %q", part.kind, part.text, part.want)
				}
				for _, want := range part.want {
					if !strings.Contains(part.text, want) {
						t.Errorf("%s %q does not name %q", part.kind, part.text, want)
					}
				}
			}
		})
	}
}

// CMS-V0-002: the probe reads at most 4096 bytes of the answer and waits at most 10 seconds for it.
func TestCMSV0002ProbeBounds(t *testing.T) {
	if versionProbeTimeout != 10*time.Second {
		t.Errorf("the probe waits %s, want 10s", versionProbeTimeout)
	}
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	for _, test := range []struct {
		bytes int
		read  bool
	}{{4096, true}, {4097, false}} {
		open, end := `{"version":"1.0.0","pad":"`, `"}`
		answer := open + strings.Repeat("x", test.bytes-len(open)-len(end)) + end
		sibling := filepath.Join(t.TempDir(), "corvint-docs")
		if err := execfile.WriteFile(sibling, []byte("#!/bin/sh\nprintf '%s' '"+answer+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		line, _, err := probeIdentity(context.Background(), sibling, nil)
		if (err == nil && line.Version == "1.0.0") != test.read {
			t.Errorf("an answer of %d bytes: version %q, %v", test.bytes, line.Version, err)
		}
	}
}
