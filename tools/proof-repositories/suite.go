// SPDX-License-Identifier: Apache-2.0
package main

import (
	"math"
	"reflect"
	"slices"
	"time"
)

// suiteDefinition says how the suite time is measured (PRR-V1-001). The rule
// file states it in full, so the rule's hash binds it.
type suiteDefinition struct {
	Statistic      string        `json:"statistic"`
	Runs           int           `json:"runs"`
	WhenFewerExist string        `json:"whenFewerExist"`
	Workflow       string        `json:"workflow"`
	Branch         string        `json:"branch"`
	Events         []string      `json:"events"`
	Conclusion     string        `json:"conclusion"`
	Attempt        int           `json:"attempt"`
	Latest         string        `json:"latest"`
	Elapsed        string        `json:"elapsed"`
	Fallback       suiteFallback `json:"fallback"`
}

// suiteFallback replaces the branch and the events where the workflow has no
// run on the default branch. Everything else in the definition stays.
type suiteFallback struct {
	When   string   `json:"when"`
	Branch string   `json:"branch"`
	Events []string `json:"events"`
}

// suiteRule is the one definition this tool applies. A rule file that states
// another one is refused, because the tool would not measure what it says.
var suiteRule = suiteDefinition{
	Statistic:      "median",
	Runs:           20,
	WhenFewerExist: "all of them, with the count recorded",
	Workflow:       "the workflow the green rate names",
	Branch:         "default",
	Events:         []string{"push", "schedule"},
	Conclusion:     "success",
	Attempt:        1,
	Latest:         "created on or before the last day of the green-rate window, UTC",
	Elapsed:        "earliest job start to latest job end, counting every job that ran and no skipped job",
	Fallback: suiteFallback{
		When:   "the workflow has no such run on the default branch",
		Branch: "any",
		Events: []string{"pull_request"},
	},
}

func (d suiteDefinition) known() bool { return reflect.DeepEqual(d, suiteRule) }

// suiteRun is one workflow run and its elapsed minutes, to two decimals.
type suiteRun struct {
	ID        int64   `json:"id"`
	Attempt   int     `json:"attempt"`
	Event     string  `json:"event"`
	CreatedAt string  `json:"createdAt"`
	Commit    string  `json:"commit"`
	Minutes   float64 `json:"minutes"`
}

// suiteTime is the measured suite time. The value is the exact median of the
// runs, newest first. AllThatExist states that no further run qualifies, and
// Fallback that the runs are those of the definition's fallback.
type suiteTime struct {
	observation
	Workflow     string     `json:"workflow,omitempty"`
	Fallback     bool       `json:"fallback,omitempty"`
	Count        int        `json:"count,omitempty"`
	AllThatExist bool       `json:"allThatExist,omitempty"`
	Runs         []suiteRun `json:"runs,omitempty"`
}

// hundredths returns the minutes as a whole number of hundredths. It reports
// false for a value that is not positive or has more decimals.
func hundredths(minutes float64) (int64, bool) {
	n := math.Round(100 * minutes)
	return int64(n), n > 0 && n < 1e9 && n/100 == minutes
}

// median returns the exact median. The caller has checked the runs.
func (s suiteTime) median() float64 {
	var all []int64
	for _, r := range s.Runs {
		n, _ := hundredths(r.Minutes)
		all = append(all, n)
	}
	slices.Sort(all)
	return float64(all[(len(all)-1)/2]+all[len(all)/2]) / 200
}

func (s suiteTime) problem() string {
	if p := s.observation.problem(); p != "" {
		return p
	}
	if s.Status != observed {
		if s.Workflow != "" || s.Fallback || s.Count != 0 || s.AllThatExist || len(s.Runs) != 0 {
			return "is " + s.Status + " and needs a reason and no runs"
		}
		return ""
	}
	switch {
	case s.Value == nil || s.Text != "" || s.Commit != "":
		return "needs one number, and a commit for each run instead of one for all"
	case s.Workflow == "":
		return "names no workflow"
	case s.Count != len(s.Runs):
		return "states a count that is not the number of its runs"
	case s.Count == 0 || s.Count > suiteRule.Runs:
		return "needs between 1 run and the number the rule reads"
	case s.AllThatExist != (s.Count < suiteRule.Runs):
		return "needs allThatExist when it has fewer runs than the rule reads, and only then"
	}
	events := suiteRule.Events
	if s.Fallback {
		events = suiteRule.Fallback.Events
	}
	seen := map[int64]bool{}
	var newer time.Time
	for _, r := range s.Runs {
		created, err := time.Parse(time.RFC3339, r.CreatedAt)
		_, exact := hundredths(r.Minutes)
		switch {
		case r.ID <= 0 || seen[r.ID]:
			return "has a run with no ID or lists one twice"
		case r.Attempt != suiteRule.Attempt:
			return "has a run whose attempt is not 1"
		case !slices.Contains(events, r.Event):
			return "has a run started by " + r.Event + ", which the rule does not read"
		case err != nil || len(seen) > 0 && created.After(newer):
			return "has a run with no creation time or runs that are not newest first"
		case !hexSHA1.MatchString(r.Commit):
			return "has a run whose commit is not a full SHA"
		case !exact:
			return "has a run whose minutes are not positive with at most two decimals"
		}
		seen[r.ID], newer = true, created
	}
	if *s.Value != s.median() {
		return "states a value that is not the median of its runs"
	}
	return ""
}

// problemWith checks the suite time against the green rate, which names the
// workflow and the last day of the runs.
func (s suiteTime) problemWith(g greenRate) string {
	if p := s.problem(); p != "" || s.Status != observed || g.Status != observed {
		return p
	}
	if s.Workflow != g.Workflow {
		return "reads another workflow than the green rate"
	}
	for _, r := range s.Runs {
		if created, _ := time.Parse(time.RFC3339, r.CreatedAt); created.UTC().Format(time.DateOnly) > g.WindowEnd {
			return "has a run created after the green-rate window"
		}
	}
	return ""
}
