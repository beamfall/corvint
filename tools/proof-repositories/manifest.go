// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	manifestProfile = "proof-repositories-manifest/1"

	observed    = "OBSERVED"
	notObserved = "NOT_OBSERVED"
	notRun      = "NOT_RUN"

	minFlows         = 10
	minAcceptedLinks = 40
)

// runners are the seven blocking runners.
var runners = []string{"go", "vitest", "jest", "playwright", "pytest", "rspec", "minitest"}

// A slug is stored in lower case, so its byte order is the draw's order.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9._-]+$`)

// exactVersion is a full version number. A range, a major version or a moving
// name such as lts/* leaves the toolchain open.
var exactVersion = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){2,}([-+][0-9A-Za-z.+-]+)?$`)

// observation is one measured value with where, how and when it was read, or
// the reason nobody measured it. It is never an estimate.
type observation struct {
	Status string   `json:"status"`
	Value  *float64 `json:"value,omitempty"`
	Text   string   `json:"text,omitempty"`
	Method string   `json:"method,omitempty"`
	Source string   `json:"source,omitempty"`
	Commit string   `json:"commit,omitempty"`
	Date   string   `json:"date,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

func validDate(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }

func (o observation) problem() string {
	hasValue := o.Value != nil || o.Text != ""
	switch o.Status {
	case observed:
		switch {
		case !hasValue:
			return "is OBSERVED with no value"
		case o.Method == "" || o.Source == "":
			return "is OBSERVED with no method or source"
		case !validDate(o.Date):
			return "is OBSERVED with no date"
		case o.Commit != "" && !hexSHA1.MatchString(o.Commit):
			return "names a commit that is not a full SHA"
		}
	case notObserved, notRun:
		if hasValue || o.Reason == "" {
			return "is " + o.Status + " and needs a reason and no value"
		}
	default:
		return "has unknown status " + o.Status
	}
	return ""
}

// greenRate is the share of completed runs of one named workflow that
// succeeded, on default-branch pushes in the window before the seal.
type greenRate struct {
	Status      string  `json:"status"`
	Workflow    string  `json:"workflow,omitempty"`
	Successful  int     `json:"successful,omitempty"`
	Completed   int     `json:"completed,omitempty"`
	Percent     float64 `json:"percent,omitempty"`
	WindowStart string  `json:"windowStart,omitempty"`
	WindowEnd   string  `json:"windowEnd,omitempty"`
	Source      string  `json:"source,omitempty"`
	Date        string  `json:"date,omitempty"`
	Reason      string  `json:"reason,omitempty"`
}

func (g greenRate) problem() string {
	switch g.Status {
	case observed:
		switch {
		case g.Workflow == "":
			return "names no workflow"
		case g.Completed <= 0 || g.Successful < 0 || g.Successful > g.Completed:
			return "has impossible run counts"
		case g.Percent != math.Round(1000*float64(g.Successful)/float64(g.Completed))/10:
			return "records a percent that its run counts do not give"
		case !validDate(g.WindowStart) || !validDate(g.WindowEnd) || !validDate(g.Date) || g.Source == "":
			return "has no window, source or date"
		}
	case notObserved, notRun:
		if g.Completed != 0 || g.Successful != 0 || g.Percent != 0 || g.Reason == "" {
			return "is " + g.Status + " and needs a reason and no counts"
		}
	default:
		return "has unknown status " + g.Status
	}
	return ""
}

type pin struct {
	Slug string `json:"slug"`
	URL  string `json:"url"`
	SHA  string `json:"sha"`
	// CommitDate is the pinned commit's committer date.
	CommitDate string `json:"commitDate"`
	// Subdirectory limits the pin to one component, as Rails activesupport/.
	Subdirectory string `json:"subdirectory,omitempty"`
}

// lockfile is one hashed dependency file. Kind is "lockfile", or
// "dependency-manifest" where the repository commits no lockfile.
type lockfile struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	SHA256 string `json:"sha256"`
}

type toolchain struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
}

// flowFile is the frozen flow declaration of the Playwright repository.
type flowFile struct {
	Path          string `json:"path"`
	SHA256        string `json:"sha256"`
	Flows         int    `json:"flows"`
	AcceptedLinks int    `json:"acceptedLinks"`
}

type measurements struct {
	Licence            observation  `json:"licence"`
	Tests              observation  `json:"tests"`
	SuiteMinutes       suiteTime    `json:"suiteMinutes"`
	GreenRate          greenRate    `json:"greenRate"`
	MergedPullRequests observation  `json:"mergedPullRequests"`
	RunningApp         *observation `json:"runningApp,omitempty"`
}

// swap reports why a primary was replaced (PRR-V1-010).
type swap struct {
	Replaces        string      `json:"replaces"`
	FailedCriterion string      `json:"failedCriterion"`
	Evidence        observation `json:"evidence"`
	Untouched       *untouched  `json:"untouched"`
}

type manifest struct {
	Profile      string       `json:"profile"`
	Role         string       `json:"role"`
	Runner       string       `json:"runner"`
	Repository   pin          `json:"repository"`
	Lockfiles    []lockfile   `json:"lockfiles"`
	Toolchains   []toolchain  `json:"toolchains"`
	BrowserBuild *observation `json:"browserBuild,omitempty"`
	ImageDigest  observation  `json:"imageDigest"`
	FlowFile     *flowFile    `json:"flowFile,omitempty"`
	Mirror       string       `json:"mirror"`
	Measured     measurements `json:"measured"`
	Alternates   []string     `json:"alternates"`
	Swap         *swap        `json:"swap,omitempty"`
	Notes        []string     `json:"notes"`
}

func sameURL(url, slug string) bool { return strings.EqualFold(url, "https://github.com/"+slug) }

func localPath(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../") && !strings.ContainsAny(p, "\\:")
}

func (m manifest) validate() error {
	bad := func(format string, args ...any) error {
		return refuse("manifest-invalid", m.Runner+": "+format, args...)
	}
	playwright := m.Runner == "playwright"
	switch {
	case m.Profile != manifestProfile:
		return bad("profile %q, want %s", m.Profile, manifestProfile)
	case m.Role != "named" && m.Role != "held-out":
		return bad("role %q", m.Role)
	case !slices.Contains(runners, m.Runner):
		return bad("unknown runner %q", m.Runner)
	case !slugPattern.MatchString(m.Repository.Slug):
		return bad("slug %q is not a lower-case owner/name", m.Repository.Slug)
	case !sameURL(m.Repository.URL, m.Repository.Slug):
		return bad("url %q is not the repository's", m.Repository.URL)
	case !hexSHA1.MatchString(m.Repository.SHA):
		return bad("sha %q is not a full commit SHA", m.Repository.SHA)
	case !validDate(m.Repository.CommitDate):
		return bad("commitDate %q", m.Repository.CommitDate)
	case m.Repository.Subdirectory != "" && !localPath(m.Repository.Subdirectory):
		return bad("subdirectory %q", m.Repository.Subdirectory)
	case len(m.Lockfiles) == 0:
		return bad("no lockfile or dependency manifest is hashed")
	case len(m.Toolchains) == 0:
		return bad("no toolchain is pinned")
	case m.Mirror != "" && (m.Role != "named" || m.Mirror != "https://github.com/beamfall/corvint-qual-"+m.Runner):
		return bad("mirror %q is not this runner's", m.Mirror)
	case playwright != (m.BrowserBuild != nil) || playwright != (m.Measured.RunningApp != nil):
		return bad("browserBuild and runningApp belong to the Playwright manifest, which needs both")
	case m.FlowFile != nil && !(playwright && m.Role == "named"):
		return bad("flowFile belongs to the named Playwright manifest only")
	}
	for _, l := range m.Lockfiles {
		if !localPath(l.Path) || !hexSHA256.MatchString(l.SHA256) || l.Kind != "lockfile" && l.Kind != "dependency-manifest" {
			return bad("lockfile %q needs a local path, a SHA-256 and a kind", l.Path)
		}
	}
	for _, c := range m.Toolchains {
		if c.Name == "" || c.Version == "" || c.Source == "" {
			return bad("toolchain %q needs a version and a source", c.Name)
		}
	}
	if f := m.FlowFile; f != nil && (!localPath(f.Path) || !hexSHA256.MatchString(f.SHA256)) {
		return bad("flowFile needs a local path and a SHA-256")
	}
	for _, s := range m.Alternates {
		if !slugPattern.MatchString(s) {
			return bad("alternate %q is not a lower-case owner/name", s)
		}
	}
	type field struct {
		name string
		o    observation
	}
	fields := []field{
		{"licence", m.Measured.Licence}, {"tests", m.Measured.Tests},
		{"mergedPullRequests", m.Measured.MergedPullRequests}, {"imageDigest", m.ImageDigest},
	}
	if playwright {
		fields = append(fields, field{"browserBuild", *m.BrowserBuild}, field{"runningApp", *m.Measured.RunningApp})
	}
	for _, f := range fields {
		if p := f.o.problem(); p != "" {
			return bad("%s %s", f.name, p)
		}
	}
	if p := m.Measured.SuiteMinutes.problemWith(m.Measured.GreenRate); p != "" {
		return bad("suiteMinutes %s", p)
	}
	if p := m.Measured.GreenRate.problem(); p != "" {
		return bad("greenRate %s", p)
	}
	return nil
}

// open lists what the manifest does not pin yet, the unpinned items first.
// The mirror and a missing lockfile are reported and never invented.
func (m manifest) open() (unpinned, reported []string) {
	if m.ImageDigest.Status != observed {
		unpinned = append(unpinned, "imageDigest: "+m.ImageDigest.Status+": "+m.ImageDigest.Reason)
	}
	if m.BrowserBuild != nil && m.BrowserBuild.Status != observed {
		unpinned = append(unpinned, "browserBuild: "+m.BrowserBuild.Status+": "+m.BrowserBuild.Reason)
	}
	for _, t := range m.Toolchains {
		if !exactVersion.MatchString(t.Version) {
			unpinned = append(unpinned, fmt.Sprintf("toolchain %s: %s states %q, not an exact version", t.Name, t.Source, t.Version))
		}
	}
	if m.Runner == "playwright" && m.Role == "named" && m.FlowFile == nil {
		unpinned = append(unpinned, "flowFile.sha256: the flow file is not frozen")
	}
	if !slices.ContainsFunc(m.Lockfiles, func(l lockfile) bool { return l.Kind == "lockfile" }) {
		reported = append(reported, "lockfile: the repository commits none; its dependency manifests are hashed")
	}
	if m.Role == "named" && m.Mirror == "" {
		reported = append(reported, "mirror: not created; no URL is assumed")
	}
	return unpinned, reported
}

// loadManifest reads a manifest that its hash file must match.
func loadManifest(path string) (manifest, error) {
	var m manifest
	if _, err := readHashed(path, "manifest-unhashed", "manifest-hash-mismatch", &m); err != nil {
		return m, err
	}
	return m, m.validate()
}

// checkFlowFile refuses to let the Playwright fault set be sealed before the
// flow file is frozen (PRR-V1-003, FIH-V1-002).
func checkFlowFile(m manifest, path string) error {
	if m.Runner != "playwright" || m.Role != "named" {
		return refuse("flow-file-not-applicable", "%s has no flow declarations", m.Repository.Slug)
	}
	if m.FlowFile == nil {
		return refuse("flow-file-not-frozen", "the %s manifest records no flowFile.sha256", m.Repository.Slug)
	}
	if m.FlowFile.Flows < minFlows || m.FlowFile.AcceptedLinks < minAcceptedLinks {
		return refuse("flow-file-incomplete", "%d flows and %d accepted links, want at least %d and %d",
			m.FlowFile.Flows, m.FlowFile.AcceptedLinks, minFlows, minAcceptedLinks)
	}
	body, err := boundedRead(path)
	if err != nil {
		return err
	}
	if got := sha(body); got != m.FlowFile.SHA256 {
		return refuse("flow-file-changed", "%s is %s, the manifest records %s", path, got, m.FlowFile.SHA256)
	}
	return nil
}
