// SPDX-License-Identifier: Apache-2.0

package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/appmap"
	"github.com/Beamfall/corvint/internal/parity"
)

func TestParityCLI(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "input.json")
	const raw = `{"schema":"feature-parity-input/1","project":"demo","revisions":{"app":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"targets":[{"id":"desktop","repos":["app"]}],"features":[{"id":"play","summary":"Play media","applies":["desktop"]}]}`
	for _, tc := range []struct {
		input  string
		verify bool
		code   int
	}{
		{raw, false, 0}, {raw, true, 1}, {raw + raw, false, 2}, {strings.Replace(raw, `"project"`, `"project":"bad","project"`, 1), false, 2},
	} {
		if err := os.WriteFile(manifest, []byte(tc.input), 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"parity", "--manifest", manifest}
		if tc.verify {
			args = append(args, "--verify")
		}
		var out, diag bytes.Buffer
		code := runFlows(context.Background(), dir, args, &out, &diag, testEnv)
		if code != tc.code {
			t.Fatalf("exit %d: %s", code, diag.String())
		}
		if code != 2 {
			var r parity.Report
			if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Counts["unobserved"] != 1 || r.ReadyForReview {
				t.Fatal(err, r)
			}
		} else if out.Len() != 0 {
			t.Fatal("unexpected refusal output")
		}
	}
}

func TestParityDiscoveryRequiresPinnedMap(t *testing.T) {
	revision := strings.Repeat("a", 40)
	in := parity.Input{Revisions: map[string]string{"ui": revision}}
	m := &appmap.Map{Revision: revision, Screens: []appmap.Screen{{ID: "screen:play", Anchor: appmap.Anchor{Path: "app.ts", Start: 2}}}}
	if err := discoverScreens(&in, m); err != nil || len(in.Observations) != 1 || in.Observations[0].Kind != "candidate" || in.Observations[0].Target != "" {
		t.Fatal(in, err)
	}
	m.Revision = strings.Repeat("b", 40)
	if err := discoverScreens(&in, m); err == nil {
		t.Fatal("stale map accepted")
	}
}

func TestParityRequiresReviewedScreenBindings(t *testing.T) {
	revision := strings.Repeat("a", 40)
	in := parity.Input{Revisions: map[string]string{"ui": revision}, Inventory: &parity.Inventory{Source: "appmap", MapDigest: "reviewed", Screens: map[string]string{"screen:play": "play"}}}
	m := &appmap.Map{Revision: revision, Digest: "reviewed", Screens: []appmap.Screen{{ID: "screen:play"}, {ID: "screen:extra", Anchor: appmap.Anchor{Path: "app.ts", Start: 2}}}}
	if err := discoverScreens(&in, m); err != nil || len(in.Observations) != 1 || in.Observations[0].Feature != "screen:extra" {
		t.Fatal(in, err)
	}
	m.Digest = "new"
	if err := discoverScreens(&in, m); err == nil {
		t.Fatal("accepted changed map")
	}
	m.Digest = "reviewed"
	m.Screens = m.Screens[1:]
	if err := discoverScreens(&in, m); err == nil {
		t.Fatal("lost a bound screen")
	}
}
