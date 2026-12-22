// SPDX-License-Identifier: Apache-2.0
package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The committed records must stay loadable, unedited since their hash and
// disjoint, whatever the measured values say.
func TestCommittedRecords_PRR_V1_002_PRR_V1_011(t *testing.T) {
	root := filepath.Join("..", "..")
	r, hashed, err := loadRule(filepath.Join(root, ruleFile))
	if err != nil {
		t.Fatal(err)
	}
	named, err := loadNamed(filepath.Join(root, manifestsDir))
	if err != nil {
		t.Fatal(err)
	}
	pools, err := loadPools(boundedRead, filepath.Join(root, poolsDir))
	if err != nil {
		t.Fatal(err)
	}
	var outside []string
	for _, m := range named {
		if r.Named[m.Runner] != m.Repository.Slug {
			t.Errorf("the rule names %s for %s, its manifest %s", r.Named[m.Runner], m.Runner, m.Repository.Slug)
		}
		if err := checkWindow(r, m); err != nil {
			t.Error(err)
		}
		// The recorded window is the one the source query read.
		if g := m.Measured.GreenRate; g.Status == observed && !strings.Contains(g.Source, "created="+g.WindowStart+"T00:00:00Z.."+g.WindowEnd+"T23:59:59Z") {
			t.Errorf("%s: window %s to %s is not the one in %s", m.Runner, g.WindowStart, g.WindowEnd, g.Source)
		}
		if err := checkNotHeldOut(m, pools); err != nil {
			t.Error(err)
		}
		if m.Swap != nil || !isPrimary(m) {
			if err := checkSwap(r, m, pools); err != nil {
				t.Error(err)
			}
		}
		outside = append(append(outside, m.Repository.Slug), m.Alternates...)
	}
	for _, p := range pools {
		if err := p.check(r, outside); err != nil {
			t.Error(err)
		}
	}
	// A hashed rule needs seven passing repositories (PRR-V1-001).
	if hashed {
		if err := checkRuleReady(r, named, pools); err != nil {
			t.Error(err)
		}
	}
}
