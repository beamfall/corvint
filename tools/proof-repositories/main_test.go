// SPDX-License-Identifier: Apache-2.0
package main

import (
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	code, out := cli("--help")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, c := range commands() {
		if !strings.Contains(out, "\n  "+c.name+" ") {
			t.Errorf("usage does not list %s", c.name)
		}
		if code, out := cli(c.name, "--help"); code != 0 || !strings.Contains(out, "Example: proof-repositories "+c.name) {
			t.Errorf("%s --help: exit %d: %s", c.name, code, out)
		}
		if code, _ := cli(c.name, "--no-such-flag"); code != 2 {
			t.Errorf("%s with an unknown flag: exit %d", c.name, code)
		}
	}
	for _, args := range [][]string{nil, {"unknown"}, {"fetch"}} {
		if code, _ := cli(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
