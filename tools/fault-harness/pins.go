// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const manifestProfile = "proof-repositories-manifest/1"

// pinManifest is the part of a PRR-V1 manifest that FIH-V1-009 binds a run to.
// tools/proof-repositories owns and validates the full record; the committed
// hash file is what makes this copy the validated one.
type pinManifest struct {
	Profile    string `json:"profile"`
	Runner     string `json:"runner"`
	Repository struct {
		Slug string `json:"slug"`
		SHA  string `json:"sha"`
	} `json:"repository"`
	Lockfiles []struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"lockfiles"`
	Toolchains []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"toolchains"`
	BrowserBuild *pinObservation `json:"browserBuild"`
	ImageDigest  pinObservation  `json:"imageDigest"`
}

type pinObservation struct {
	Status string `json:"status"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

// pinReport is the evidence `run` stores beside its results: the manifest it
// checked and what the host reported for each pin.
type pinReport struct {
	ManifestSHA256 string      `json:"manifestSha256"`
	Observed       []hostValue `json:"observed"`
	// LockfileDrift names the case heads whose lockfiles differ from the
	// pin's. Those cases ran on dependencies installed for the pin.
	LockfileDrift []string `json:"lockfileDrift"`
}

type hostValue struct {
	Pin   string `json:"pin"`
	Value string `json:"value"`
	// Command is the argv that printed Value.
	Command []string `json:"command,omitempty"`
}

// Names --observe uses for the two pins that are not toolchains.
const (
	browserBuildPin = "browserBuild"
	imageDigestPin  = "imageDigest"
)

// versionCommands observe the toolchain that runs the suite, through the same
// argv prefix the adapter uses, so a wrapper or another interpreter cannot
// report the version of one that runs nothing. Every other pin needs --observe:
// asking a package manager in a repository can fetch the version it names.
func versionCommands(runner string, opt adapterOptions) map[string][]string {
	ask := func(name string, argv, suite, version []string) map[string][]string {
		at := len(argv) - len(suite)
		if at < 1 || !slices.Equal(argv[at:], suite) {
			return nil
		}
		return map[string][]string{name: slices.Concat(argv[:at], version)}
	}
	// program is argv up to the runner's own program, or nil when argv does
	// not name it directly: a package manager can fetch what it is asked for.
	program := func(argv []string) []string {
		switch {
		case len(argv) > 0 && path.Base(argv[0]) == runner:
			return argv[:1]
		case len(argv) > 2 && slices.Equal(argv[:3], []string{"npx", "--no-install", runner}):
			return argv[:3]
		}
		return nil
	}
	switch runner {
	case "vitest", "jest":
		argv := opt.Vitest
		if runner == "jest" {
			argv = opt.Jest
		}
		if at := program(argv); at != nil {
			return map[string][]string{runner: slices.Concat(at, []string{"--version"})}
		}
	case "minitest":
		if len(opt.Minitest) > 0 && path.Base(opt.Minitest[0]) == "ruby" {
			return map[string][]string{
				"ruby":     {opt.Minitest[0], "--version"},
				"minitest": slices.Concat(opt.Minitest, []string{"-e", "require 'minitest'; puts Minitest::VERSION"}),
			}
		}
	case "go":
		return ask("go", opt.GoTest, []string{"test"}, []string{"env", "GOVERSION"})
	case "pytest":
		module := []string{"-m", "pytest"}
		commands := ask("python", opt.Pytest, module, []string{"--version"})
		maps.Copy(commands, ask("pytest", opt.Pytest, module, []string{"-m", "pytest", "--version"}))
		return commands
	}
	return nil
}

// observeReasons say why a pin has no default observer.
var observeReasons = map[string]string{
	"vitest":     "it is asked only of `vitest` itself or `npx --no-install vitest`, because another command may fetch it",
	"jest":       "it is asked only of `jest` itself or `npx --no-install jest`, because another command may fetch it",
	"rspec":      "`rspec --version` prints the versions of its parts, which cannot be told from its own",
	"minitest":   "it is asked only of a --minitest command that starts with ruby, because `bundle exec` may install gems",
	"ruby":       "it is asked only of a --minitest command that starts with ruby, because `bundle exec` may install gems",
	"playwright": "the harness has no playwright adapter, so it knows no command that runs the suite",
}

var exactPin = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){2,}([-+][0-9A-Za-z.+-]+)?$`)

// reportsVersion reports whether output names exactly this version, so 1.27.1
// matches neither 1.27.10, 11.27.1 nor 1.27.1-rc1.
func reportsVersion(output, version string) bool {
	v := regexp.QuoteMeta(strings.TrimPrefix(version, "v"))
	return regexp.MustCompile(`(^|[^0-9.])` + v + `($|[^0-9A-Za-z.+-])`).MatchString(output)
}

// parseObserve reads repeated NAME=ARGV values into commands by pin name.
func parseObserve(values []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, v := range values {
		name, line, ok := strings.Cut(v, "=")
		argv := strings.Fields(line)
		if !ok || name == "" || len(argv) == 0 || out[name] != nil {
			return nil, fmt.Errorf("--observe needs one NAME=COMMAND per pin, got %q", v)
		}
		out[name] = argv
	}
	return out, nil
}

func loadPinManifest(path, hashPath string) (pinManifest, string, error) {
	var m pinManifest
	body, err := boundedRead(path, 1<<20)
	if err != nil {
		return m, "", err
	}
	want, err := readHashFile(hashPath)
	if err != nil {
		return m, "", refuse("pin-mismatch", "manifest hash: %v", err)
	}
	got := sha(body)
	if got != want {
		return m, got, refuse("pin-mismatch", "%s has SHA-256 %s, the committed hash is %s", path, got, want)
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return m, got, refuse("pin-mismatch", "manifest: %v", err)
	}
	if m.Profile != manifestProfile || len(m.Lockfiles) == 0 || len(m.Toolchains) == 0 {
		return m, got, refuse("pin-mismatch", "%s is not a %s with lockfiles and toolchains", path, manifestProfile)
	}
	return m, got, nil
}

// checkPins refuses with pin-mismatch unless the source repository and this
// host offer what the manifest pins: runner, repository SHA, lockfiles,
// toolchains, browser build and image digest (FIH-V1-009). A pin the manifest
// leaves open, or the host cannot report, is refused too: nobody could say the
// run was reproducible. The versions are asked in a clone of the pin under
// cfg.Clones, because a runner resolved from there can be another one than in
// the source checkout; what the manifest alone decides is refused before that.
func checkPins(ctx context.Context, p loadedPreregistration, m pinManifest, cfg runConfig, cases []harnessCase, observe, defaults map[string][]string) (rep pinReport, err error) {
	source := cfg.Source
	rep = pinReport{Observed: []hostValue{}, LockfileDrift: []string{}}
	bad := func(format string, args ...any) (pinReport, error) {
		return rep, refuse("pin-mismatch", format, args...)
	}
	if m.Runner != p.Runner {
		return bad("the manifest is for runner %q, the pre-registration for %q", m.Runner, p.Runner)
	}
	if m.Repository.SHA != p.Repository.SHA {
		return bad("the manifest pins %s at %s, the pre-registration %s", m.Repository.Slug, m.Repository.SHA, p.Repository.SHA)
	}
	if p.Runner == "playwright" && m.BrowserBuild == nil {
		return bad("a playwright manifest needs a browser build")
	}
	lockfile := func(commit, path string) (string, error) {
		body, err := gitRaw(ctx, source, "show", commit+":"+path)
		return sha(body), err
	}
	for _, l := range m.Lockfiles {
		got, err := lockfile(m.Repository.SHA, l.Path)
		if stopped(ctx, err) {
			return rep, err
		}
		if err != nil {
			return bad("%s at the pin: %v", l.Path, err)
		}
		if got != l.SHA256 {
			return bad("%s is %s at the pin, the manifest holds %s", l.Path, got, l.SHA256)
		}
	}
	for _, c := range cases {
		if slices.Contains(rep.LockfileDrift, c.HeadSHA) {
			continue
		}
		for _, l := range m.Lockfiles {
			got, err := lockfile(c.HeadSHA, l.Path)
			if stopped(ctx, err) {
				return rep, err
			}
			if err != nil || got != l.SHA256 {
				rep.LockfileDrift = append(rep.LockfileDrift, c.HeadSHA)
				break
			}
		}
	}
	observer := func(pin string) ([]string, error) {
		if argv := observe[pin]; argv != nil {
			return argv, nil
		}
		if argv := defaults[pin]; argv != nil {
			return argv, nil
		}
		why := ""
		if reason := observeReasons[pin]; reason != "" {
			why = ": " + reason
		}
		return nil, refuse("pin-mismatch", "nothing observes %s; pass --observe %s=COMMAND%s", pin, pin, why)
	}
	var known []string
	for _, t := range m.Toolchains {
		known = append(known, t.Name)
		if !exactPin.MatchString(t.Version) {
			return bad("the manifest gives %s as %q, not an exact version", t.Name, t.Version)
		}
	}
	runnerPinned := slices.Contains(known, p.Runner)
	exact := map[string]pinObservation{imageDigestPin: m.ImageDigest}
	if m.BrowserBuild != nil {
		exact[browserBuildPin] = *m.BrowserBuild
		known = append(known, browserBuildPin)
	}
	known = append(known, imageDigestPin)
	for _, pin := range known {
		if want, ok := exact[pin]; ok && (want.Status != "OBSERVED" || want.Text == "") {
			return bad("the manifest leaves %s open: %s %s", pin, want.Status, want.Reason)
		}
		if _, err := observer(pin); err != nil {
			return rep, err
		}
	}
	for name := range observe {
		if !slices.Contains(known, name) {
			return rep, fmt.Errorf("--observe %s names no pin of the manifest", name)
		}
	}
	if !runnerPinned {
		return bad("the manifest pins no %s, the runner itself, only %s", p.Runner, strings.Join(known, ", "))
	}
	h := newHarness(cfg)
	root, remove, err := h.clone(ctx, "pins-"+m.Repository.SHA, m.Repository.SHA)
	if err != nil {
		return rep, fmt.Errorf("clone of the pin for the version checks: %w", err)
	}
	defer func() { err = errors.Join(err, remove()) }()
	ask := func(pin string) (string, error) {
		argv, err := observer(pin)
		if err != nil {
			return "", err
		}
		out, diagnostics, err := commandStdout(ctx, root, 2*time.Minute, argv...)
		if stopped(ctx, err) {
			return "", err
		}
		value := strings.TrimSpace(string(out))
		if err != nil {
			return "", refuse("pin-mismatch", "%s: %s: %v: %.200s %.200s", pin, strings.Join(argv, " "), err, value, diagnostics)
		}
		rep.Observed = append(rep.Observed, hostValue{Pin: pin, Value: value, Command: argv})
		return value, nil
	}
	for _, t := range m.Toolchains {
		got, err := ask(t.Name)
		if err != nil {
			return rep, err
		}
		if !reportsVersion(got, t.Version) {
			return bad("%s is %.200q on this host, the manifest pins %s", t.Name, got, t.Version)
		}
	}
	for _, pin := range []string{browserBuildPin, imageDigestPin} {
		want, ok := exact[pin]
		if !ok {
			continue
		}
		got, err := ask(pin)
		if err != nil {
			return rep, err
		}
		if got != want.Text {
			return bad("%s is %.200q on this host, the manifest pins %q", pin, got, want.Text)
		}
	}
	return rep, nil
}

// pinsForRun runs the pin check when a manifest is given. A held-out set must
// give one; any other run without one says that its pins were not checked.
func pinsForRun(ctx context.Context, w io.Writer, p loadedPreregistration, cfg runConfig, cases []harnessCase, opt adapterOptions, manifest, hash string, observe []string) (*pinReport, error) {
	if manifest == "" {
		if hash != "" || len(observe) > 0 {
			return nil, errors.New("--manifest-hash and --observe need --manifest")
		}
		if p.HeldOut {
			return nil, refuse("pin-mismatch", "a held-out run needs the --manifest that pins it (FIH-V1-009)")
		}
		return nil, nil
	}
	if hash == "" {
		return nil, errors.New("--manifest needs --manifest-hash")
	}
	commands, err := parseObserve(observe)
	if err != nil {
		return nil, err
	}
	m, manifestSHA, err := loadPinManifest(manifest, hash)
	if err != nil {
		return nil, err
	}
	rep, err := checkPins(ctx, p, m, cfg, cases, commands, versionCommands(p.Runner, opt))
	if err != nil {
		return nil, err
	}
	rep.ManifestSHA256 = manifestSHA
	fmt.Fprintf(w, "pins: %d host values match manifest %s; %d case heads have other lockfiles than the pin\n", len(rep.Observed), manifestSHA, len(rep.LockfileDrift))
	return &rep, nil
}
