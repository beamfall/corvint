// SPDX-License-Identifier: Apache-2.0

package corerelease

import "testing"

// TestAdmittedGoVersionsAreTheStageBPair pins the release toolchain admission to exactly go1.27.4
// and go1.27.5 while the pin moves (decision 0602); stage C narrows it to go1.27.5.
func TestAdmittedGoVersionsAreTheStageBPair(t *testing.T) {
	for version, want := range map[string]bool{
		"go1.27.4": true, "go1.27.5": true,
		"": false, "go1.27.3": false, "go1.27.6": false, "go1.27.5 ": false, "devel go1.28": false,
	} {
		if got := admittedGoVersion(version); got != want {
			t.Errorf("admittedGoVersion(%q) = %v, want %v", version, got, want)
		}
	}
}
