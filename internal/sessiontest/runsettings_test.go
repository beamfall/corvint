// SPDX-License-Identifier: Apache-2.0

package sessiontest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// STR-V0-010: the settings of a launch are what the go command itself reports under the caller's
// environment, whoever set them, and unknown when it reports nothing.
func TestSTRV0010RunSettingsOfTheCaller(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go toolchain")
	}
	root, outside := t.TempDir(), t.TempDir()
	saved := filepath.Join(outside, "env")
	workspace := filepath.Join(outside, "go.work")
	inside := filepath.Join(root, "go.work.own")
	for name, text := range map[string]string{
		filepath.Join(root, "go.mod"): "module example.test/m\n\ngo 1.22\n",
		saved:                         "GOFLAGS=-run=TestOne\n",
		workspace:                     "go 1.22\n",
		inside:                        "go 1.22\n",
	} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{"GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off"}
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); slices.Contains([]string{"HOME", "PATH", "TMPDIR", "USERPROFILE", "LOCALAPPDATA", "SYSTEMROOT"}, strings.ToUpper(name)) {
			base = append(base, entry)
		}
	}
	goTest, npm := []string{"go", "test", "./..."}, []string{"npm", "test"}
	for _, test := range []struct {
		name    string
		argv    []string
		runner  string
		environ []string
		planned []string
		want    []string
	}{
		{"none", goTest, goTool, nil, nil, []string{}},
		{"kept files and downloads", goTest, goTool, []string{"GOCACHE=" + outside, "GOPROXY=off", "GOPRIVATE=example.test"}, nil, []string{}},
		{"shell flags", goTest, goTool, []string{"GOFLAGS=-short"}, nil, []string{"GOFLAGS=-short"}},
		{"saved flags", goTest, goTool, []string{"GOENV=" + saved}, nil, []string{"GOFLAGS=-run=TestOne"}},
		{"declared flags", goTest, goTool, nil, []string{"GOFLAGS=-tags=x"}, []string{"GOFLAGS=-tags=x"}},
		{"prefixed flags", []string{"env", "GOFLAGS=-tags=x", "go", "test"}, "env", nil, nil, []string{"GOFLAGS=-tags=x"}},
		{"a workspace outside", goTest, goTool, []string{"GOWORK=" + workspace}, nil, []string{"GOWORK=" + workspace}},
		{"a workspace inside", goTest, goTool, []string{"GOWORK=" + inside}, nil, []string{}},
		{"another runner", npm, "npm", []string{"NODE_OPTIONS=--secret=1", "GOFLAGS=-short"}, nil, []string{"GOFLAGS=-short", "NODE_OPTIONS"}},
		{"another runner, declared", npm, "npm", []string{"NODE_OPTIONS=--a"}, []string{"NODE_OPTIONS=--b"}, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &Runner{Root: root, Environ: append(slices.Clone(base), test.environ...)}
			got := runner.runSettings(context.Background(), time.Now().Add(time.Minute), test.argv, "", test.runner, test.planned)
			if got == nil || !slices.Equal(got.Changed, test.want) {
				t.Fatalf("settings %+v, want %q", got, test.want)
			}
		})
	}
	unread := &Runner{Root: root, Environ: base}
	if got := unread.runSettings(context.Background(), time.Now().Add(time.Minute), goTest, "", filepath.Join(outside, "absent"), nil); got != nil {
		t.Errorf("settings %+v of a go command that fails, want none", got)
	}
}

// STR-V0-010: settings is an optional member. A receipt of an earlier build reads as one that does
// not say, and keeps its bytes.
func TestSTRV0010SettingsAreOptional(t *testing.T) {
	name := filepath.Join(t.TempDir(), "receipt.json")
	for _, settings := range []*RunSettings{nil, {Changed: []string{}}, {Changed: []string{"GOFLAGS=-short"}}} {
		receipt := Receipt{Profile: ReceiptProfile, Invocations: []Invocation{{Settings: settings}}}
		raw, err := Encode(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"settings"`)) != (settings != nil) {
			t.Fatalf("settings %+v: %s", settings, raw)
		}
		if err := os.WriteFile(name, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		read, err := ReadReceipt(name)
		if err != nil {
			t.Fatal(err)
		}
		got := read.Invocations[0].Settings
		if (got == nil) != (settings == nil) || (got != nil && !slices.Equal(got.Changed, settings.Changed)) {
			t.Errorf("read %+v, want %+v", got, settings)
		}
	}
}
