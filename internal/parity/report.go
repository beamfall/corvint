// SPDX-License-Identifier: Apache-2.0

package parity

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Cell struct {
	Key
	State        string        `json:"state"`
	Evidence     []Observation `json:"evidence,omitempty"`
	Ticket       string        `json:"ticket,omitempty"`
	TicketStatus string        `json:"ticketStatus,omitempty"`
	Release      string        `json:"release,omitempty"`
	Reason       string        `json:"reason,omitempty"`
}

type Report struct {
	Inventory      *Inventory                `json:"inventory,omitempty"`
	Schema         string                    `json:"schema"`
	Project        string                    `json:"project"`
	Revisions      map[string]string         `json:"revisions"`
	Targets        []Target                  `json:"targets"`
	Features       []Feature                 `json:"features"`
	Cells          []Cell                    `json:"cells"`
	Counts         map[string]int            `json:"counts"`
	ByTarget       map[string]map[string]int `json:"byTarget"`
	Candidates     []Observation             `json:"candidates,omitempty"`
	Blockers       []string                  `json:"blockers"`
	ReadyForReview bool                      `json:"readyForReview"`
	Proposals      []Key                     `json:"proposals,omitempty"`
	Changes        []Change                  `json:"changes,omitempty"`
}

type Change struct {
	Key
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Compare uses the same queue snapshot on both sides. Changes are state
// transitions, including newly declared and removed cells.
func Compare(in Input, base *Input, tickets map[string]string) (Report, error) {
	r, err := build(in, tickets)
	if err != nil || base == nil {
		return r, err
	}
	if base.Project != in.Project {
		return Report{}, errors.New("different base project")
	}
	old, err := build(*base, tickets)
	if err != nil {
		return Report{}, fmt.Errorf("base: %w", err)
	}
	prior := make(map[Key]string, len(old.Cells))
	for _, c := range old.Cells {
		prior[c.Key] = c.State
	}
	for _, c := range r.Cells {
		if prior[c.Key] != c.State {
			r.Changes = append(r.Changes, Change{c.Key, prior[c.Key], c.State})
		}
		delete(prior, c.Key)
	}
	for _, c := range old.Cells {
		if prior[c.Key] != "" {
			r.Changes = append(r.Changes, Change{c.Key, c.State, ""})
		}
	}
	return r, nil
}

func build(in Input, tickets map[string]string) (Report, error) {
	if err := in.validate(); err != nil {
		return Report{}, err
	}
	r := Report{Schema: "feature-parity/1", Project: in.Project, Revisions: in.Revisions, Targets: in.Targets, Features: in.Features, Counts: map[string]int{}, Blockers: append([]string{}, in.Blockers...)}
	r.Inventory = in.Inventory
	if in.Inventory == nil {
		r.Blockers = append(r.Blockers, "inventory source undeclared")
	}
	r.ByTarget = map[string]map[string]int{}
	evidence := map[Key][]Observation{}
	for _, o := range in.Observations {
		if o.Kind == "candidate" {
			r.Candidates = append(r.Candidates, o)
			continue
		}
		evidence[o.Key] = append(evidence[o.Key], o)
	}
	if len(r.Candidates) > 0 {
		r.Blockers = append(r.Blockers, fmt.Sprintf("%d candidate observations need review", len(r.Candidates)))
	}
	if tickets == nil {
		r.Blockers = append(r.Blockers, "ticket snapshot not supplied")
	}
	missing := map[string]bool{}
	for _, t := range in.Targets {
		r.ByTarget[t.ID] = map[string]int{}
		for _, b := range t.Blockers {
			r.Blockers = append(r.Blockers, t.ID+": "+b)
		}
		for _, repo := range t.Repos {
			if in.Revisions[repo] == "" {
				missing[t.ID] = true
				r.Blockers = append(r.Blockers, t.ID+": missing repository "+repo)
			}
		}
	}
	stale := 0
	for _, f := range in.Features {
		for _, t := range in.Targets {
			k := Key{f.ID, t.ID}
			c := Cell{Key: k, Ticket: f.Tickets[t.ID], Release: f.Release[t.ID], Reason: f.Unsupported[t.ID], Evidence: evidence[k]}
			c.State = classify(c, slices.Contains(f.Applies, t.ID), missing[t.ID])
			if c.Ticket != "" {
				c.TicketStatus = tickets[c.Ticket]
				if tickets == nil {
					c.TicketStatus = "UNCHECKED"
				} else if c.TicketStatus == "" {
					c.TicketStatus = "UNRESOLVED"
				}
				if tickets != nil && c.State != "verified" && c.State != "scoped" && c.TicketStatus != "OPEN" {
					stale++
				}
			}
			if c.State == "confirmed-gap" && c.Ticket == "" {
				r.Proposals = append(r.Proposals, k)
			}
			r.Cells = append(r.Cells, c)
			r.Counts[c.State]++
			r.ByTarget[t.ID][c.State]++
		}
	}
	if stale > 0 {
		r.Blockers = append(r.Blockers, fmt.Sprintf("%d evidence gaps with inactive or unresolved ticket links", stale))
	}
	for _, state := range []string{"undecided", "unavailable", "conflict", "unobserved", "implementation", "shared", "scoped"} {
		if n := r.Counts[state]; n > 0 {
			r.Blockers = append(r.Blockers, fmt.Sprintf("%s cells: %d", state, n))
		}
	}
	r.ReadyForReview = len(r.Blockers) == 0
	if !r.ReadyForReview {
		r.Proposals = nil
	}
	return r, nil
}

func classify(c Cell, applies, missing bool) string {
	if missing {
		return "unavailable"
	}
	if !applies {
		if c.Reason == "" {
			return "undecided"
		}
		if len(c.Evidence) > 0 {
			return "conflict"
		}
		return "excluded"
	}
	kinds := map[string]bool{}
	for _, o := range c.Evidence {
		kinds[o.Kind] = true
	}
	if kinds["confirmed-gap"] && (kinds["verified"] || kinds["implementation"]) {
		return "conflict"
	}
	for _, kind := range []string{"verified", "confirmed-gap", "scoped", "implementation", "shared"} {
		if kinds[kind] {
			return kind
		}
	}
	return "unobserved"
}

// TicketList is the projection of ticket list --fields ticketId,status --limit all.
// Never infer that a truncated result, or a lookup in a different queue, is empty.
type TicketList struct {
	Profile string   `json:"profile"`
	Command []string `json:"command"`
	Outcome string   `json:"outcome"`
	Page    struct {
		Total     string `json:"total"`
		Offset    string `json:"offset"`
		Limit     string `json:"limit"`
		Truncated *bool  `json:"truncated"`
	} `json:"page"`
	Items []struct {
		ID     string `json:"ticketId"`
		Status string `json:"status"`
	} `json:"items"`
	Snapshot  map[string]any `json:"snapshot"`
	Codes     []string       `json:"codes"`
	Untrusted []string       `json:"untrusted"`
	Warnings  []string       `json:"warnings"`
	Mutation  any            `json:"mutation"`
}

func (l TicketList) Index() (map[string]string, error) {
	p := l.Page
	if l.Profile != "taskman-command-result/0" || !slices.Equal(l.Command, []string{"ticket", "list"}) || l.Outcome != "OK" || p.Truncated == nil || *p.Truncated || p.Offset != "0" || p.Total != strconv.Itoa(len(l.Items)) || l.Items == nil || len(l.Codes) > 0 || l.Snapshot["pendingRedo"] != false || l.Snapshot["barrier"] != nil {
		return nil, errors.New("require complete, unblocked Tasks ticket list")
	}
	idx := map[string]string{}
	queue := ""
	for _, item := range l.Items {
		parts := strings.Split(item.ID, ":")
		if len(parts) != 4 || parts[0] != "ticket" || !atom(item.ID) || !atom(parts[3]) || !atom(item.Status) || idx[parts[3]] != "" {
			return nil, errors.New("invalid or ambiguous ticket")
		}
		prefix := strings.Join(parts[:3], ":")
		if queue != "" && queue != prefix {
			return nil, errors.New("mixed ticket queues")
		}
		queue = prefix
		idx[parts[3]] = item.Status
		idx[item.ID] = item.Status
	}
	return idx, nil
}
