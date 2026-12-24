// SPDX-License-Identifier: Apache-2.0

package docsenvelope

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/companioncli"
	"github.com/Beamfall/corvint/internal/groupreap"
	"github.com/Beamfall/corvint/internal/versionline"
)

const (
	// VersionMismatchCode is the coded refusal an executable emits when the
	// sibling it would run is installed beside it at another version
	// (CMS-V0-002: every executable refuses to run beside a mismatched
	// version, with a named error).
	VersionMismatchCode = "version-mismatch"
	// versionProbeTimeout bounds the sibling's --version answer.
	versionProbeTimeout = 10 * time.Second
	// versionProbeLimit bounds the bytes read from it: one line.
	versionProbeLimit = 4096
)

// Beside reports whether executable lives in the running executable's own
// directory, the place Locate looks first. Only a sibling installed there is
// part of this install's set; CheckBeside does not check one found on PATH.
func Beside(executable string) bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	return filepath.Dir(self) == filepath.Dir(executable)
}

// ProbeVersion runs `executable --version` with no inherited arguments, reads
// one bounded line and parses it: the `NAME VERSION (build N, commit SHA)`
// form (PUB-V0-053) or the plain `NAME VERSION` an unstamped companion prints.
func ProbeVersion(ctx context.Context, executable string) (versionline.Line, error) {
	text, err := probe(ctx, executable, nil, "--version")
	if err != nil {
		return versionline.Line{}, err
	}
	return ParseVersionLine(text)
}

// probe runs executable with arguments, no stdin and environ (nil inherits),
// and returns at most versionProbeLimit bytes of its stdout. It leaves no process
// of executable's group running, and a descendant that outlives an answered
// executable does not lose the answer.
func probe(ctx context.Context, executable string, environ []string, arguments ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionProbeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, executable, arguments...) //nolint:gosec // G204: a Corvint companion the caller resolved, started without a shell for its --version answer
	command.Stdin = nil
	command.Env = environ
	var stdout bytes.Buffer
	command.Stdout = &limitedWriter{w: &stdout, remaining: versionProbeLimit}
	command.Stderr = io.Discard
	command.WaitDelay = time.Second
	groupreap.Contain(command)
	wait, err := groupreap.Drain(ctx, command, command.WaitDelay)
	if err == nil {
		err = wait()
	}
	// ErrWaitDelay: executable itself succeeded and a descendant held its stdout.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", fmt.Errorf("%s %s: %w", filepath.Base(executable), strings.Join(arguments, " "), err)
	}
	return stdout.String(), nil
}

// ParseVersionLine reads a plain --version line of either form.
func ParseVersionLine(text string) (versionline.Line, error) {
	text = strings.TrimSpace(text)
	if line, ok := versionline.Parse(text); ok {
		return line, nil
	}
	fields := strings.Fields(text)
	if len(fields) == 2 && !strings.ContainsAny(text, "\n\r") {
		return versionline.Line{Name: fields[0], Version: fields[1]}, nil
	}
	return versionline.Line{}, fmt.Errorf("--version printed %q, not a version line", text)
}

// Mismatch names why other is not the same release as self, or returns "" when
// the two agree: the versions must be equal, and when both lines carry a
// stamped commit those must be equal too. Two unstamped development builds
// agree on their version alone; a release build never agrees with a
// development build, because the release prints the compiled version and the
// development build prints its `.dev` form (PUB-V0-052).
func Mismatch(self, other versionline.Line) string {
	if self.Version != other.Version {
		return fmt.Sprintf("%s is version %s, %s is version %s", other.Name, other.Version, self.Name, self.Version)
	}
	if self.Commit != "" && other.Commit != "" && self.Commit != "unknown" && other.Commit != "unknown" && self.Commit != other.Commit {
		return fmt.Sprintf("%s was built from commit %s, %s from commit %s", other.Name, other.Commit, self.Name, self.Commit)
	}
	return ""
}

// CheckBeside runs the CMS-V0-002 check for a sibling Locate found: when it is
// installed beside the running executable, its --version must agree with self.
// The returned message is empty when the sibling is on PATH or agrees; a
// sibling that cannot state its version is a mismatch, never a pass.
func CheckBeside(ctx context.Context, executable string, self versionline.Line) string {
	if !Beside(executable) {
		return ""
	}
	other, err := ProbeVersion(ctx, executable)
	if err != nil {
		return filepath.Base(executable) + " beside " + self.Name + " did not state its version (" + err.Error() + "); " + InstallHint()
	}
	reason := Mismatch(self, other)
	if reason == "" {
		return ""
	}
	return reason + "; the executables beside each other must be one release: " + InstallHint()
}

// Handshake is what CheckSibling found. At most one member is set; with
// neither, the sibling is the same release.
type Handshake struct {
	// Refusal names a known version, commit or profile mismatch.
	Refusal string
	// Warning says why the sibling's version could not be compared.
	Warning string
}

// CheckSibling runs the CMS-V0-002 check of the corvint-docs that corvint is
// about to run, beside it or on PATH: one bounded `--version --json` with
// environ, compared with self and with companioncli.VersionProfile. A known
// mismatch is a Refusal that names both sides; an answer that states no
// version, or a self without one, is a Warning.
func CheckSibling(ctx context.Context, executable string, environ []string, self versionline.Line) Handshake {
	if self.Version == "" {
		return Handshake{Warning: "this executable states no version, so " + filepath.Base(executable) + " was not checked against it"}
	}
	other, profile, err := probeIdentity(ctx, executable, environ)
	if profile != "" && profile != companioncli.VersionProfile {
		version := other.Version
		if version == "" {
			version = "unknown"
		}
		return refuseSibling(executable, fmt.Sprintf("%s is version %s with version profile %s, %s is version %s with version profile %s",
			other.Name, version, profile, self.Name, self.Version, companioncli.VersionProfile))
	}
	if err != nil {
		return Handshake{Warning: fmt.Sprintf("cannot read the version of %s (%v), so it was not checked against %s %s", filepath.Base(executable), err, self.Name, self.Version)}
	}
	if reason := Mismatch(self, other); reason != "" {
		return refuseSibling(executable, reason)
	}
	return Handshake{}
}

func refuseSibling(executable, reason string) Handshake {
	if Beside(executable) {
		return Handshake{Refusal: reason + "; the executables beside each other must be one release: " + InstallHint()}
	}
	return Handshake{Refusal: reason + "; " + executable + " on PATH must be the same release: " + InstallHint()}
}

// probeIdentity reads the sibling's version line and version profile. An
// answer in the plain line form states no profile. The JSON commit counts only
// for a release build: an unstamped build reports its VCS revision there, which
// is not a stamped commit (PUB-V0-052).
func probeIdentity(ctx context.Context, executable string, environ []string) (versionline.Line, string, error) {
	line := versionline.Line{Name: filepath.Base(executable)}
	text, err := probe(ctx, executable, environ, "--version", "--json")
	if err != nil {
		return line, "", err
	}
	// The profile decides whether the other members mean what this build reads,
	// so it is read before them.
	var header struct {
		Profile string `json:"profile"`
	}
	if json.Unmarshal([]byte(text), &header) == nil && header.Profile != "" && header.Profile != companioncli.VersionProfile {
		var stated struct {
			Version string `json:"version"`
		}
		if json.Unmarshal([]byte(text), &stated) == nil {
			line.Version = stated.Version
		}
		return line, header.Profile, nil
	}
	var document struct {
		Version string `json:"version"`
		Commit  string `json:"commit"`
		Release bool   `json:"release"`
	}
	if json.Unmarshal([]byte(text), &document) != nil {
		if plain, err := ParseVersionLine(text); err == nil {
			return plain, "", nil
		}
		return line, "", errors.New("--version --json printed no version")
	}
	line.Version = document.Version
	if document.Release {
		line.Commit = document.Commit
	}
	if line.Version == "" {
		return line, header.Profile, errors.New("--version --json printed no version")
	}
	return line, header.Profile, nil
}

// limitedWriter discards bytes past its bound so a hostile --version cannot
// grow memory; the probe reads one line.
type limitedWriter struct {
	w         io.Writer
	remaining int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > l.remaining {
		p = p[:l.remaining]
	}
	l.remaining -= len(p)
	if len(p) > 0 {
		if _, err := l.w.Write(p); err != nil {
			return 0, err
		}
	}
	return n, nil
}
