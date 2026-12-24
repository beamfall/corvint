// SPDX-License-Identifier: Apache-2.0
package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSuiteTimeIsTheMedian_PRR_V1_001(t *testing.T) {
	for name, c := range map[string]struct {
		minutes []float64
		want    float64
	}{
		"one":              {[]float64{12.9}, 12.9},
		"odd":              {[]float64{40, 1.25, 3.5}, 3.5},
		"even":             {[]float64{13.33, 40, 14.22, 1}, 13.775},
		"order is no rank": {[]float64{9, 1, 8, 2, 7}, 7},
	} {
		s := suiteTime{}
		for _, v := range c.minutes {
			s.Runs = append(s.Runs, suiteRun{Minutes: v})
		}
		if got := s.median(); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// The limit applies to the median: one slow run neither fails a repository nor
// does one fast run pass it.
func TestSuiteTimeLimitReadsTheMedian_PRR_V1_001(t *testing.T) {
	m := testManifest("go")
	for i := range 9 {
		m.Measured.SuiteMinutes.Runs[i].Minutes = 36.5
	}
	if err := m.validate(); err != nil {
		t.Fatal(err)
	}
	if err := requirePass(testRule(), m); err != nil {
		t.Fatal(err)
	}
	m.Measured.SuiteMinutes = suite(30.1)
	m.Measured.SuiteMinutes.Runs[0].Minutes = 1
	if err := m.validate(); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, requirePass(testRule(), m), "rule-failed", "suite-minutes", "median of 20 runs")
}

func TestSuiteTimeRefusals_PRR_V1_001_002(t *testing.T) {
	value := func(s *suiteTime, v float64) { s.Value = &v }
	for name, c := range map[string]struct {
		edit func(*suiteTime)
		want string
	}{
		"value is one run":     {func(s *suiteTime) { s.Runs[0].Minutes = 11; value(s, 11) }, "not the median"},
		"value is rounded":     {func(s *suiteTime) { value(s, 12.001) }, "not the median"},
		"no value":             {func(s *suiteTime) { s.Value, s.Text = nil, "12" }, "one number"},
		"one commit for all":   {func(s *suiteTime) { s.Commit = s.Runs[0].Commit }, "a commit for each run"},
		"count too low":        {func(s *suiteTime) { s.Count = 19 }, "not the number of its runs"},
		"count too high":       {func(s *suiteTime) { s.Count = 21 }, "not the number of its runs"},
		"no runs":              {func(s *suiteTime) { s.Runs, s.Count = nil, 0 }, "between 1 run"},
		"21 runs":              {func(s *suiteTime) { r := s.Runs[19]; r.ID++; s.Runs, s.Count = append(s.Runs, r), 21 }, "between 1 run"},
		"19 runs, not said":    {func(s *suiteTime) { s.Runs, s.Count = s.Runs[:19], 19 }, "allThatExist"},
		"20 runs, said all":    {func(s *suiteTime) { s.AllThatExist = true }, "allThatExist"},
		"second attempt":       {func(s *suiteTime) { s.Runs[3].Attempt = 2 }, "attempt is not 1"},
		"no attempt":           {func(s *suiteTime) { s.Runs[3].Attempt = 0 }, "attempt is not 1"},
		"no ID":                {func(s *suiteTime) { s.Runs[3].ID = 0 }, "no ID"},
		"one run twice":        {func(s *suiteTime) { s.Runs[3] = s.Runs[2] }, "twice"},
		"pull request":         {func(s *suiteTime) { s.Runs[3].Event = "pull_request" }, "started by pull_request"},
		"fallback, yet a push": {func(s *suiteTime) { s.Fallback = true }, "started by push"},
		"not newest first":     {func(s *suiteTime) { s.Runs[0], s.Runs[1] = s.Runs[1], s.Runs[0] }, "newest first"},
		"no creation time":     {func(s *suiteTime) { s.Runs[3].CreatedAt = "" }, "creation time"},
		"short commit":         {func(s *suiteTime) { s.Runs[3].Commit = "abc" }, "full SHA"},
		"no minutes":           {func(s *suiteTime) { s.Runs[3].Minutes = 0 }, "minutes"},
		"three decimals":       {func(s *suiteTime) { s.Runs[3].Minutes = 12.001 }, "minutes"},
		"no workflow":          {func(s *suiteTime) { s.Workflow = "" }, "names no workflow"},
		"another workflow":     {func(s *suiteTime) { s.Workflow = "lint.yml" }, "another workflow"},
		"after the window":     {func(s *suiteTime) { s.Runs[0].CreatedAt = "2026-12-23T00:00:00Z" }, "after the green-rate window"},
		"not run, with runs":   {func(s *suiteTime) { s.observation = unread(notRun, "x") }, "no runs"},
	} {
		t.Run(name, func(t *testing.T) {
			m := testManifest("go")
			c.edit(&m.Measured.SuiteMinutes)
			path := filepath.Join(t.TempDir(), "go.json")
			writeHashed(t, path, m)
			_, err := loadManifest(path)
			wantRefusal(t, err, "manifest-invalid", "suiteMinutes", c.want)
		})
	}
}

func TestSuiteTimeAccepts_PRR_V1_001_002(t *testing.T) {
	for name, edit := range map[string]func(*suiteTime){
		"20 runs":        func(*suiteTime) {},
		"scheduled run":  func(s *suiteTime) { s.Runs[3].Event = "schedule" },
		"all three":      func(s *suiteTime) { s.Runs, s.Count, s.AllThatExist = s.Runs[:3], 3, true },
		"nobody read it": func(s *suiteTime) { *s = suiteTime{observation: unread(notObserved, "x")} },
		"fallback": func(s *suiteTime) {
			s.Fallback = true
			for i := range s.Runs {
				s.Runs[i].Event = "pull_request"
			}
		},
	} {
		m := testManifest("go")
		edit(&m.Measured.SuiteMinutes)
		if err := m.validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The rule file states the whole definition, so its hash binds it, and the
// loader refuses a file that leaves a part out or states another one.
func TestRuleBindsSuiteDefinition_PRR_V1_001(t *testing.T) {
	for _, field := range []string{"suiteTime", "suiteTime.statistic", "suiteTime.runs", "suiteTime.whenFewerExist", "suiteTime.workflow", "suiteTime.branch",
		"suiteTime.events", "suiteTime.conclusion", "suiteTime.attempt", "suiteTime.latest", "suiteTime.elapsed", "suiteTime.fallback", "suiteTime.fallback.when",
		"suiteTime.fallback.branch", "suiteTime.fallback.events"} {
		for _, null := range []bool{false, true} {
			path := filepath.Join(t.TempDir(), "rule.json")
			writeWithout(t, path, testRule(), field, null)
			_, _, err := readRule(path)
			wantRefusal(t, err, "evidence-missing", field)
		}
	}
	for name, edit := range map[string]func(*suiteDefinition){
		"statistic": func(d *suiteDefinition) { d.Statistic = "minimum" },
		"runs":      func(d *suiteDefinition) { d.Runs = 5 },
		"events":    func(d *suiteDefinition) { d.Events = []string{"push"} },
		"attempt":   func(d *suiteDefinition) { d.Attempt = 2 },
		"elapsed":   func(d *suiteDefinition) { d.Elapsed = "sum of the jobs" },
		"fallback":  func(d *suiteDefinition) { d.Fallback.Events = []string{"workflow_dispatch"} },
	} {
		r := testRule()
		edit(&r.SuiteTime)
		for _, write := range []func(*testing.T, string, any){writeJSON, writeHashed} {
			path := filepath.Join(t.TempDir(), "rule.json")
			write(t, path, r)
			if _, _, err := readRule(path); err == nil || !strings.Contains(err.Error(), "suiteTime") {
				t.Errorf("%s: %v", name, err)
			} else {
				wantRefusal(t, err, "rule-invalid")
			}
		}
	}
}
