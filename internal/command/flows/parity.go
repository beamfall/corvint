// SPDX-License-Identifier: Apache-2.0

package flows

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/Beamfall/corvint/internal/appflows"
	"github.com/Beamfall/corvint/internal/appmap"
	"github.com/Beamfall/corvint/internal/parity"
)

func readParity(kind, name string, dst any) error {
	raw, err := appflows.ReadFile(name)
	if err == nil {
		err = appflows.Decode(raw, dst)
	}
	if err != nil {
		return fmt.Errorf("flows parity %s: %w", kind, err)
	}
	return nil
}

func runParity(_ context.Context, _ string, args []string, out, diag io.Writer) error {
	flags := flag.NewFlagSet("flows parity", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	manifest := flags.String("manifest", "", "feature-parity-input/1")
	source := flags.String("map", "", "pinned application-map/0")
	prior := flags.String("base", "", "previous feature-parity-input/1")
	queue := flags.String("tickets", "", "complete Tasks ticket list")
	verify := flags.Bool("verify", false, "exit 1 on unresolved coverage")
	if flags.Parse(args) != nil || *manifest == "" || flags.NArg() != 0 {
		return errors.New("flows parity requires --manifest FILE [--map FILE] [--base FILE] [--tickets FILE] [--verify]")
	}
	var in parity.Input
	if err := readParity("manifest", *manifest, &in); err != nil {
		return err
	}
	if *source == "" && in.Inventory != nil && in.Inventory.Source == "appmap" {
		return errors.New("declared application map requires --map")
	}
	if *source != "" {
		m, err := appmap.LoadMap(*source)
		if err != nil {
			return err
		}
		if err = discoverScreens(&in, m); err != nil {
			return err
		}
	}
	var base *parity.Input
	if *prior != "" {
		base = new(parity.Input)
		if err := readParity("base", *prior, base); err != nil {
			return err
		}
	}
	var tickets map[string]string
	if *queue != "" {
		var list parity.TicketList
		if err := readParity("tickets", *queue, &list); err != nil {
			return err
		}
		var err error
		if tickets, err = list.Index(); err != nil {
			return err
		}
	}
	r, err := parity.Compare(in, base, tickets)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(out).Encode(r); err != nil {
		return err
	}
	if *verify && !r.ReadyForReview {
		return &gateFailure{"flows parity: unresolved coverage, see blockers"}
	}
	return nil
}

// A source match identifies a repository, never a supported target. The
// adapter must review and bind discovered screens to product decisions.
func discoverScreens(in *parity.Input, m *appmap.Map) error {
	if m.WorkingTree != nil || len(m.Roots) != 0 || m.Revision == "" {
		return errors.New("parity discovery requires a pinned single-root application map")
	}
	repo := ""
	for alias, sha := range in.Revisions {
		if sha == m.Revision {
			if repo != "" {
				return errors.New("ambiguous application map revision")
			}
			repo = alias
		}
	}
	if repo == "" {
		return errors.New("application map revision absent from capture")
	}
	if len(m.Unknowns) > 0 || len(m.Screens) == 0 {
		in.Blockers = append(in.Blockers, fmt.Sprintf("application map has %d screens and %d unknowns", len(m.Screens), len(m.Unknowns)))
	}
	bindings := map[string]string{}
	if inv := in.Inventory; inv != nil {
		if inv.Source != "appmap" || inv.MapDigest != m.Digest {
			return errors.New("unreviewed application map digest or source")
		}
		for screen, feature := range inv.Screens {
			bindings[screen] = feature
		}
	}
	for _, s := range m.Screens {
		if s.Anchor.Repo != "" {
			return errors.New("aliased application map screen")
		}
		if bindings[s.ID] != "" {
			delete(bindings, s.ID)
			continue
		}
		in.Observations = append(in.Observations, parity.Observation{Key: parity.Key{Feature: s.ID}, Kind: "candidate", Repo: repo, Path: s.Anchor.Path, Line: s.Anchor.Start})
	}
	if len(bindings) != 0 {
		return errors.New("screen binding absent from application map")
	}
	return nil
}
