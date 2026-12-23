// SPDX-License-Identifier: Apache-2.0

package sessiontest

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// RunSettings is what of the caller's environment could change which tests a command runs
// (STR-V0-010). A declaration can only show what it sets itself; a shell GOFLAGS or a GOENV file
// reaches the command without appearing in Invocation.Env.
type RunSettings struct {
	// Changed is sorted and never nil. "NAME=value" is a go setting whose effective value under the
	// launch's environment, directory and GOENV file differs from Go's default, by whoever set it,
	// GOWORK included when it names a file outside the repository;
	// a bare "NAME" is one of runnerArgumentVariables that the caller set.
	Changed []string `json:"changed"`
}

// neutralGoSettings are the go settings Changed leaves out: where files are kept, how modules are
// fetched and checked, and telemetry. None selects a test, a file or a build option, and some hold
// credentials. Every setting not named here is recorded, so one a later Go adds is too.
var neutralGoSettings = map[string]bool{
	"GOAUTH": true, "GOBIN": true, "GOCACHE": true, "GOCACHEPROG": true, "GOENV": true,
	"GOINSECURE": true, "GOMODCACHE": true, "GONOPROXY": true, "GONOSUMDB": true, "GOPATH": true,
	"GOPRIVATE": true, "GOPROXY": true, "GOROOT": true, "GOSUMDB": true, "GOTELEMETRY": true,
	"GOTELEMETRYDIR": true, "GOTMPDIR": true, "GOTOOLCHAIN": true, "GOTOOLDIR": true, "GOVCS": true,
}

// runnerArgumentVariables are the variables through which a test runner, or the program that starts
// it, takes arguments, plugins or files that can change which tests run or whether a failure is
// reported. Their values are not recorded. STR-V0-010 names the same list, in byte order. Rake reads
// RAKEOPT as its own arguments and the three TEST spellings beside TESTOPTS as other names of it. An
// npm_config_ name is npm's setting of that name; npm hands its scripts only the settings somebody
// changed, so none of these is set in an ordinary npm session.
var runnerArgumentVariables = []string{
	"GNUMAKEFLAGS", "GRADLE_OPTS", "JAVA_OPTS", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "MAKEFILES",
	"MAKEFLAGS", "MAVEN_ARGS", "MAVEN_OPTS", "NODE_OPTIONS", "PYTEST_ADDOPTS", "PYTEST_PLUGINS",
	"RAKEOPT", "RUBYOPT", "SPEC_OPTS", "TESTOPT", "TESTOPTS", "TEST_OPT", "TEST_OPTS", "_JAVA_OPTIONS",
	"npm_config_if_present", "npm_config_ignore_scripts", "npm_config_include_workspace_root",
	"npm_config_node_options", "npm_config_package", "npm_config_script_shell", "npm_config_usage",
	"npm_config_workspace", "npm_config_workspaces",
}

// runnerVariable is the listed name of an environment variable, "" when it is not listed. npm reads
// its variables in any case and with "-" for "_".
func runnerVariable(name string) string {
	const npm = "npm_config_"
	if len(name) > len(npm) && strings.EqualFold(name[:len(npm)], npm) {
		name = strings.ReplaceAll(strings.ToLower(name), "-", "_")
	}
	if slices.Contains(runnerArgumentVariables, name) {
		return name
	}
	return ""
}

// callerRunnerVariables lists, sorted, the runnerArgumentVariables the caller set and the command
// does not set itself.
func callerRunnerVariables(environ, own []string) []string {
	names := []string{}
	for _, entry := range environ {
		spelling, _, _ := strings.Cut(entry, "=")
		name := runnerVariable(spelling)
		if name == "" || slices.Contains(names, name) {
			continue
		}
		if value, _ := lastEnv(environ, spelling); value == "" {
			continue
		}
		if _, set := lastEnv(own, spelling); !set {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// runSettings reads the settings one launch runs under, or nil when they cannot be read: a reader
// must not take an unread setting for a default one. The go command itself says which settings
// differ, for a go command and for any command of a repository with a go.mod, which may start go.
func (r *Runner) runSettings(ctx context.Context, deadline time.Time, argv []string, dir, runner string, plannedEnv []string) *RunSettings {
	changed := []string{}
	command, assignments, prefixed := envPrefixed(argv)
	if !prefixed {
		command = argv[0]
	}
	isGo := command == "go"
	if !isGo {
		changed = callerRunnerVariables(r.Environ, append(slices.Clone(plannedEnv), assignments...))
		if !r.hasGoModule(dir) {
			return &RunSettings{Changed: changed}
		}
		found, err := exec.LookPath("go")
		if err != nil {
			return nil
		}
		runner, assignments, prefixed = found, nil, false
	}
	read := func(arguments ...string) (settings map[string]string) {
		arguments = append([]string{"env", "-json"}, arguments...)
		if prefixed {
			arguments = append(append(slices.Clone(assignments), "go"), arguments...)
		}
		output, err := r.probe(ctx, deadline, runner, dir, plannedEnv, arguments...)
		if err != nil || json.Unmarshal(output, &settings) != nil {
			return nil
		}
		return settings
	}
	settings, workspace := read("-changed"), read("GOWORK")
	if settings == nil || workspace == nil {
		return nil
	}
	for name, value := range settings {
		if !neutralGoSettings[name] {
			changed = append(changed, name+"="+value)
		}
	}
	// go does not list a workspace file as changed. One outside the repository gives the tests other
	// source than the tree's; one inside it is a file of the tree or a dirty path of the source.
	if file := workspace["GOWORK"]; file != "" && file != "off" && !r.holds(file) {
		changed = append(changed, "GOWORK="+file)
	}
	sort.Strings(changed)
	return &RunSettings{Changed: changed}
}

// hasGoModule reports a go.mod at the root or in the directory the command runs from.
func (r *Runner) hasGoModule(dir string) bool {
	for _, at := range []string{r.Root, r.workDir(dir)} {
		if _, err := os.Lstat(filepath.Join(at, "go.mod")); err == nil {
			return true
		}
	}
	return false
}

// holds reports a file below the repository root.
func (r *Runner) holds(file string) bool {
	root, err := filepath.EvalSymlinks(r.Root)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(file); err == nil {
		file = resolved
	}
	relative, err := filepath.Rel(root, file)
	return err == nil && filepath.IsLocal(relative)
}

// lastEnv is the value a process sees for name: the last entry wins.
func lastEnv(environ []string, name string) (value string, set bool) {
	for _, entry := range environ {
		if key, held, ok := strings.Cut(entry, "="); ok && key == name {
			value, set = held, true
		}
	}
	return value, set
}
