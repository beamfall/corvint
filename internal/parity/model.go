// SPDX-License-Identifier: Apache-2.0

// Package parity compares project-declared scope and attributed evidence.
// It has no repository, subprocess or ticket-writing privileges.
package parity

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type Inventory struct {
	Source    string            `json:"source"`
	MapDigest string            `json:"mapDigest,omitempty"`
	Screens   map[string]string `json:"screens,omitempty"`
}

type Input struct {
	Inventory    *Inventory        `json:"inventory,omitempty"`
	Schema       string            `json:"schema"`
	Project      string            `json:"project"`
	Revisions    map[string]string `json:"revisions"`
	Targets      []Target          `json:"targets"`
	Features     []Feature         `json:"features"`
	Observations []Observation     `json:"observations,omitempty"`
	Blockers     []string          `json:"blockers,omitempty"`
}

type Target struct {
	ID       string   `json:"id"`
	Repos    []string `json:"repos"`
	Blockers []string `json:"blockers,omitempty"`
}

type Feature struct {
	ID           string            `json:"id"`
	Summary      string            `json:"summary"`
	Area         string            `json:"area,omitempty"`
	Applies      []string          `json:"applies"`
	Unsupported  map[string]string `json:"unsupported,omitempty"`
	Tickets      map[string]string `json:"tickets,omitempty"`
	Release      map[string]string `json:"release,omitempty"`
	Dependencies []string          `json:"dependencies,omitempty"`
}

type Key struct {
	Feature string `json:"feature"`
	Target  string `json:"target"`
}

type Observation struct {
	Key
	Kind string `json:"kind"`
	Repo string `json:"repo"`
	Path string `json:"path"`
	Line int    `json:"line"`
}

var sha = regexp.MustCompile("^[0-9a-f]{40}([0-9a-f]{24})?$")

func atom(s string) bool {
	return s != "" && len(s) <= 256 && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

func distinct(ids []string) bool {
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !atom(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (in *Input) validate() error {
	if in.Schema != "feature-parity-input/1" || !atom(in.Project) || len(in.Features) == 0 || len(in.Targets) == 0 || len(in.Targets) > 128 || len(in.Features) > 100000/len(in.Targets) {
		return errors.New("expected feature-parity-input/1 with 1..128 targets and 1..100000 cells")
	}
	for repo, rev := range in.Revisions {
		if !atom(repo) || !sha.MatchString(rev) || strings.Trim(rev, "0") == "" {
			return errors.New("invalid repository revision")
		}
	}
	targets := map[string]Target{}
	for _, t := range in.Targets {
		if !atom(t.ID) || targets[t.ID].ID != "" || len(t.Repos) == 0 || !distinct(t.Repos) {
			return errors.New("invalid or duplicate target or repository")
		}
		targets[t.ID] = t
	}
	features := map[string]bool{}
	for _, f := range in.Features {
		if !atom(f.ID) || features[f.ID] || strings.TrimSpace(f.Summary) == "" || !distinct(f.Applies) || !distinct(f.Dependencies) {
			return errors.New("invalid or duplicate feature, dependency or applicability")
		}
		features[f.ID] = true
		for _, t := range f.Applies {
			if targets[t].ID == "" {
				return fmt.Errorf("unknown applicable target on %s", f.ID)
			}
		}
		for t, reason := range f.Unsupported {
			if targets[t].ID == "" || strings.TrimSpace(reason) == "" || slices.Contains(f.Applies, t) {
				return fmt.Errorf("invalid exclusion on %s", f.ID)
			}
		}
		for _, fields := range []map[string]string{f.Tickets, f.Release} {
			for t, v := range fields {
				if !slices.Contains(f.Applies, t) || !atom(v) {
					return fmt.Errorf("invalid ticket or release on %s", f.ID)
				}
			}
		}
	}
	if inv := in.Inventory; inv != nil {
		switch inv.Source {
		case "adapter":
			if inv.MapDigest != "" || len(inv.Screens) > 0 {
				return errors.New("unexpected map bindings in adapter inventory")
			}
		case "appmap":
			if inv.MapDigest == "" {
				return errors.New("missing inventory map digest")
			}
			for screen, feature := range inv.Screens {
				if !atom(screen) || !features[feature] {
					return errors.New("invalid screen binding")
				}
			}
		default:
			return errors.New("unknown inventory source")
		}
	}
	for _, f := range in.Features {
		for _, dep := range f.Dependencies {
			if dep == f.ID || !features[dep] {
				return fmt.Errorf("invalid dependency on %s", f.ID)
			}
		}
	}
	for i, o := range in.Observations {
		if !atom(o.Feature) || in.Revisions[o.Repo] == "" || o.Line < 1 || o.Path == "" || path.Clean(o.Path) != o.Path || path.IsAbs(o.Path) || o.Path == "." || o.Path == ".." || strings.HasPrefix(o.Path, "../") || strings.ContainsAny(o.Path, "\\:") || strings.ContainsFunc(o.Path, unicode.IsControl) {
			return fmt.Errorf("invalid citation at observation %d", i)
		}
		if o.Target != "" && !slices.Contains(targets[o.Target].Repos, o.Repo) {
			return fmt.Errorf("wrong target or repository at observation %d", i)
		}
		switch o.Kind {
		case "candidate":
		case "shared", "scoped", "implementation", "verified", "confirmed-gap":
			if !features[o.Feature] || o.Target == "" {
				return fmt.Errorf("unknown feature or missing target at observation %d", i)
			}
		default:
			return fmt.Errorf("unknown kind at observation %d", i)
		}
	}
	return nil
}
