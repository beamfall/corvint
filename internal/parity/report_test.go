// SPDX-License-Identifier: Apache-2.0

package parity

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func capture(kinds ...string) Input {
	in := Input{Inventory: &Inventory{Source: "adapter"}, Schema: "feature-parity-input/1", Project: "demo", Revisions: map[string]string{"client": strings.Repeat("a", 40)}, Targets: []Target{{ID: "phone", Repos: []string{"client"}}}, Features: []Feature{{ID: "play", Summary: "Play item", Applies: []string{"phone"}}}}
	for i, k := range kinds {
		in.Observations = append(in.Observations, Observation{Key{"play", "phone"}, k, "client", "checks/play", i + 1})
	}
	return in
}

func TestParityStates(t *testing.T) {
	for _, tc := range []struct {
		state string
		kinds []string
	}{
		{"unobserved", nil}, {"scoped", []string{"scoped", "shared"}}, {"shared", []string{"shared"}}, {"implementation", []string{"implementation", "shared"}},
		{"verified", []string{"verified", "scoped"}}, {"confirmed-gap", []string{"confirmed-gap"}}, {"conflict", []string{"verified", "confirmed-gap"}},
	} {
		r, err := Compare(capture(tc.kinds...), nil, map[string]string{})
		if err != nil || r.Counts[tc.state] != 1 || len(r.Cells) != 1 || len(r.Cells[0].Evidence) != len(tc.kinds) {
			t.Fatal(tc, r, err)
		}
		if (len(r.Proposals) == 1) != (tc.state == "confirmed-gap") {
			t.Fatal(tc, r.Proposals)
		}
	}
}

func TestParityNeverProposesOnUnknown(t *testing.T) {
	for _, edit := range []func(*Input){
		func(in *Input) { in.Blockers = []string{"scan failed"} },
		func(in *Input) { in.Targets[0].Blockers = []string{"unknown"} },
		func(in *Input) { in.Targets[0].Repos = append(in.Targets[0].Repos, "uncloned") },
		func(in *Input) { in.Targets = append(in.Targets, Target{ID: "tv", Repos: []string{"client"}}) },
		func(in *Input) {
			in.Observations = append(in.Observations, Observation{Key{"other", "phone"}, "candidate", "client", "src/new", 2})
		},
	} {
		in := capture("confirmed-gap")
		edit(&in)
		r, err := Compare(in, nil, map[string]string{})
		if err != nil || r.ReadyForReview || len(r.Proposals) > 0 || len(r.Blockers) == 0 || len(r.Features) != 1 {
			t.Fatal(r, err)
		}
	}
}

func TestParityRejectsBadAttribution(t *testing.T) {
	for _, edit := range []func(*Input){
		func(in *Input) { in.Features = append(in.Features, in.Features[0]) },
		func(in *Input) { in.Features[0].Unsupported = map[string]string{"phone": "reason"} },
		func(in *Input) { in.Features[0].Dependencies = []string{"unknown"} },
		func(in *Input) { in.Features[0].Release = map[string]string{"other": "2.0"} },
		func(in *Input) { in.Observations[0].Path = "../escape" },
		func(in *Input) { in.Observations[0].Repo = "wrong" },
		func(in *Input) { in.Observations[0].Target = "unknown" },
		func(in *Input) { in.Observations[0].Feature = "unknown" },
		func(in *Input) { in.Revisions["client"] = "HEAD" },
		func(in *Input) { in.Observations[0].Kind = "green" },
	} {
		in := capture("verified")
		edit(&in)
		if _, err := Compare(in, nil, nil); err == nil {
			t.Fatal("accepted invalid capture", in)
		}
	}
}

func TestParityDiffAndTickets(t *testing.T) {
	old := capture("scoped")
	old.Targets = append(old.Targets, Target{ID: "desktop", Repos: []string{"client"}})
	next := capture("confirmed-gap")
	next.Targets = append(next.Targets, Target{ID: "tv", Repos: []string{"client"}})
	next.Features[0].Unsupported = map[string]string{"tv": "no keyboard"}
	next.Features[0].Tickets = map[string]string{"phone": "APP-1"}
	for _, status := range []string{"OPEN", "ARCHIVED", "HELD", ""} {
		r, err := Compare(next, &old, map[string]string{"APP-1": status})
		if err != nil || !slices.Equal(r.Changes, []Change{{Key{"play", "phone"}, "scoped", "confirmed-gap"}, {Key{"play", "tv"}, "", "excluded"}, {Key{"play", "desktop"}, "undecided", ""}}) {
			t.Fatal(r, err)
		}
		if len(r.Proposals) > 0 || r.ReadyForReview != (status == "OPEN") {
			t.Fatal(status, r)
		}
	}
	next.Project = "different"
	if _, err := Compare(next, &old, nil); err == nil {
		t.Fatal("different project")
	}
}

func TestParityTicketList(t *testing.T) {
	const raw = `{"profile":"taskman-command-result/0","outcome":"OK","command":["ticket","list"],"snapshot":{"pendingRedo":false,"barrier":null},"page":{"total":"1","offset":"0","truncated":false},"items":[{"ticketId":"ticket:demo:main:APP-1","status":"OPEN"}]}`
	var list TicketList
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		t.Fatal(err)
	}
	idx, err := list.Index()
	if err != nil || idx["APP-1"] != "OPEN" {
		t.Fatal(idx, err)
	}
	for _, pair := range [][2]string{{"OK", "ERROR"}, {`"truncated":false`, `"truncated":true`}, {`"total":"1"`, `"total":"4"`}, {"false", "true"}, {"ticket:demo", "wrong:demo"}} {
		var bad TicketList
		if err := json.Unmarshal([]byte(strings.Replace(raw, pair[0], pair[1], 1)), &bad); err != nil {
			t.Fatal(err)
		}
		if _, err := bad.Index(); err == nil {
			t.Fatal("accepted malformed queue", pair)
		}
	}
}

func TestParityInventorySource(t *testing.T) {
	in := capture("confirmed-gap")
	in.Inventory = nil
	if r, err := Compare(in, nil, map[string]string{}); err != nil || r.ReadyForReview || len(r.Proposals) > 0 {
		t.Fatal(r, err)
	}
	in.Inventory = &Inventory{Source: "appmap", MapDigest: "test", Screens: map[string]string{"screen": "other"}}
	if _, err := Compare(in, nil, nil); err == nil {
		t.Fatal("unknown binding")
	}
}
