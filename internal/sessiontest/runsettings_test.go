// SPDX-License-Identifier: Apache-2.0

package sessiontest

import (
	"bytes"
	"context"
	"maps"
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
		{"make", []string{"make", "test"}, "make", []string{"GNUMAKEFLAGS=-n", "MAKEFILES=a.mk", "MAKEFLAGS=", "MAKELEVEL=1"}, nil, []string{"GNUMAKEFLAGS", "MAKEFILES"}},
		{"java", []string{"mvn", "test"}, "mvn", []string{"JAVA_HOME=/x", "JAVA_OPTS=-Da", "JAVA_TOOL_OPTIONS=-Da", "JDK_JAVA_OPTIONS=-Da", "MAVEN_OPTS=-Da", "_JAVA_OPTIONS=-Da"}, nil,
			[]string{"JAVA_OPTS", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "MAVEN_OPTS", "_JAVA_OPTIONS"}},
		{"pytest", []string{"pytest"}, "pytest", []string{"PYTEST_PLUGINS=own"}, nil, []string{"PYTEST_PLUGINS"}},
		{"rake", []string{"bundle", "exec", "rake", "test"}, "bundle", []string{"RAKEOPT=--dry-run", "TESTOPT=-n/a/", "TESTOPTS=-n/a/", "TEST_OPT=-n/a/", "TEST_OPTS=-n/a/"}, nil,
			[]string{"RAKEOPT", "TESTOPT", "TESTOPTS", "TEST_OPT", "TEST_OPTS"}},
		{"rake, declared or empty", []string{"env", "RAKEOPT=--trace", "rake", "test"}, "env", []string{"RAKEOPT=--dry-run", "TEST_OPTS="}, nil, []string{}},
		{"a go command", goTest, goTool, []string{"MAKEFLAGS=-n", "RAKEOPT=--dry-run"}, nil, []string{}},
		{"npm settings", npm, "npm", []string{"npm_config_if_present=true", "npm_config_ignore_scripts=true", "npm_config_include_workspace_root=true", "npm_config_node_options=-a", "npm_config_package=a",
			"npm_config_script_shell=a", "npm_config_usage=true", "npm_config_workspace=a", "npm_config_workspaces=true"}, nil,
			[]string{"npm_config_if_present", "npm_config_ignore_scripts", "npm_config_include_workspace_root", "npm_config_node_options", "npm_config_package",
				"npm_config_script_shell", "npm_config_usage", "npm_config_workspace", "npm_config_workspaces"}},
		{"npm settings in other spellings", npm, "npm", []string{"NPM_CONFIG_SCRIPT_SHELL=a", "npm_config_script-shell=a", "NPM_CONFIG_If-Present=true"}, nil, []string{"npm_config_if_present", "npm_config_script_shell"}},
		{"npm settings, one spelling declared", npm, "npm", []string{"NPM_CONFIG_SCRIPT_SHELL=a", "npm_config_script_shell=a"}, []string{"npm_config_script_shell=b"}, []string{"npm_config_script_shell"}},
		{"inside npm run", npm, "npm", []string{"INIT_CWD=/x", "npm_command=run-script", "npm_config_cache=/x", "npm_config_global_prefix=/x", "npm_config_globalconfig=/x", "npm_config_ignore_scripts=",
			"npm_config_init_module=/x", "npm_config_local_prefix=/x", "npm_config_loglevel=silent", "npm_config_node_gyp=/x", "npm_config_noproxy=", "npm_config_npm_version=10.9.9", "npm_config_prefix=/x",
			"npm_config_user_agent=npm", "npm_config_userconfig=/x", "npm_config_yes=true", "npm_lifecycle_event=test"}, nil, []string{}},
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
	apart := &Runner{Root: outside, Environ: append(slices.Clone(base), "TESTOPTS=-n", "npm_config_usage=true", "MAKEFLAGS=-n")}
	got := apart.runSettings(context.Background(), time.Now().Add(time.Minute), npm, "", "npm", nil)
	if want := []string{"MAKEFLAGS", "TESTOPTS", "npm_config_usage"}; got == nil || !slices.Equal(got.Changed, want) {
		t.Errorf("settings %+v without a Go module, want %q", got, want)
	}
	unread := &Runner{Root: root, Environ: base}
	if got := unread.runSettings(context.Background(), time.Now().Add(time.Minute), goTest, "", filepath.Join(outside, "absent"), nil); got != nil {
		t.Errorf("settings %+v of a go command that fails, want none", got)
	}
}

// STR-V0-010: the requirement names exactly the variables the runner reads and the go settings it
// leaves out, so a review can rely on its lists.
func TestSTRV0010NamesEveryRunnerVariable(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "specs", "session-test-runner-v0.md"))
	if err != nil {
		t.Fatal(err)
	}
	list := func(introduction string) []string {
		_, text, _ := strings.Cut(strings.Join(strings.Fields(string(raw)), " "), introduction)
		text, _, found := strings.Cut(text, ". ")
		if !found {
			t.Fatalf("STR-V0-010 has no list after %q", introduction)
		}
		named := []string{}
		for i, part := range strings.Split(text, "`") {
			if i%2 == 1 {
				named = append(named, part)
			}
		}
		return named
	}
	if named := list("each variable of this list whose value is not empty:"); !slices.Equal(named, runnerArgumentVariables) || !slices.IsSorted(named) {
		t.Errorf("STR-V0-010 names %q, the runner reads %q", named, runnerArgumentVariables)
	}
	if named, neutral := list("pick the toolchain or control telemetry:"), slices.Sorted(maps.Keys(neutralGoSettings)); !slices.Equal(named, neutral) {
		t.Errorf("STR-V0-010 leaves out %q, the runner %q", named, neutral)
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
