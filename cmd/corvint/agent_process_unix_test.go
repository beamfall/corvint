// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Beamfall/corvint/internal/agenthook"
	"github.com/Beamfall/corvint/internal/execfile"
)

const (
	agentProcessEnvironment = "CORVINT_AGTV1015_PROCESS"
	agentProcessBudget      = "CORVINT_AGTV1015_BUDGET"
)

// TestAGTV1015HookProcess is the corvint process of TestAGTV1015NoProcessSurvives: main itself,
// with a planner that is this binary again.
func TestAGTV1015HookProcess(t *testing.T) {
	if os.Getenv(agentProcessEnvironment) != "1" {
		t.Skip("helper process only")
	}
	budget, err := time.ParseDuration(os.Getenv(agentProcessBudget))
	if err != nil {
		t.Fatal(err)
	}
	agentBudget = func(agenthook.Kind) time.Duration { return budget }
	agentPlanner = func(ctx context.Context, args ...string) (*exec.Cmd, error) {
		return exec.CommandContext(ctx, os.Args[0], agentProcessArguments(args...)...), nil
	}
	os.Args = append(os.Args[:1:1], os.Args[slices.Index(os.Args, "--")+1:]...)
	main()
}

func agentProcessArguments(args ...string) []string {
	return append([]string{"-test.run=^TestAGTV1015HookProcess$", "--"}, args...)
}

// TestAGTV1015NoProcessSurvives hangs each kind of Git child of the hook, then one of the
// planner, and ends the hook by its budget and by a signal. The planted Git ignores SIGTERM and starts a
// child that holds its output open.
func TestAGTV1015NoProcessSurvives(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, hung := range []struct{ owner, command string }{
		{"agent hook", "rev-parse"},
		{"agent hook", "status"},
		{"agent hook", "diff"},
		{"agent hook", "ls-files"},
		{"agent hook", "--absolute-git-dir"},
		{"affected", ""},
	} {
		for _, end := range []string{"budget", "signal"} {
			t.Run(hung.owner+"/"+hung.command+"/"+end, func(t *testing.T) {
				agentMachine(t)
				root := agentGoRepository(t)
				agentHook(t, root, "SessionStart", agentStartup)
				agentAppend(t, root, "a/a.go", "\n// x\n")
				// The hook asks ls-files about an edit that Git does not report.
				agentWrite(t, root, ".git/info/exclude", "local.env\n")
				agentWrite(t, root, "local.env", "x")
				agentHook(t, root, "PostToolUse", `,"tool_name":"Write","tool_input":{"file_path":"local.env"}`)
				bin, pids := t.TempDir(), t.TempDir()
				script := fmt.Sprintf(`#!/bin/sh
case "$(ps -o args= -p $PPID) git $*" in
*' %s '*' git '*'%s'*)
	trap '' TERM INT
	sleep 300 &
	echo "$$ $!" >%s/$$.tmp && mv %s/$$.tmp %s/$$
	wait
	exit 1
esac
exec %s "$@"
`, hung.owner, hung.command, pids, pids, pids, shellQuote(git))
				if err := execfile.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
				budget := "10s"
				if end == "signal" {
					budget = "10m"
				}
				directory, err := json.Marshal(root)
				if err != nil {
					t.Fatal(err)
				}
				hook := exec.Command(os.Args[0], agentProcessArguments("agent", "hook", "Stop", "--host", "claude-code")...)
				hook.Env = testEnvironment(agentProcessEnvironment+"=1", agentProcessBudget+"="+budget, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				hook.Stdin = strings.NewReader(`{"session_id":"s","cwd":` + string(directory) + `,"hook_event_name":"Stop"}`)
				var stdout, stderr strings.Builder
				hook.Stdout, hook.Stderr = &stdout, &stderr
				if err := hook.Start(); err != nil {
					t.Fatal(err)
				}
				// A hang detector, not a budget (decision 0082): the planted children sleep for 300 s.
				deadline := time.Now().Add(2 * time.Minute)
				if end == "signal" {
					for len(plantedAgentPIDs(t, pids)) == 0 {
						if time.Now().After(deadline) {
							_ = hook.Process.Kill()
							_ = hook.Wait()
							t.Fatalf("no Git child hung: %q %q", stdout.String(), stderr.String())
						}
						time.Sleep(5 * time.Millisecond)
					}
					if err := hook.Process.Signal(syscall.SIGTERM); err != nil {
						t.Fatal(err)
					}
				}
				if err := hook.Wait(); err != nil {
					t.Errorf("the hook ended with %v, stderr %q", err, stderr.String())
				}
				if !strings.Contains(stdout.String(), "UNKNOWN, run all (reason: timeout)") {
					t.Errorf("reply %q", stdout.String())
				}
				planted := plantedAgentPIDs(t, pids)
				if len(planted) == 0 {
					t.Fatal("no Git child hung")
				}
				requireAgentPIDsGone(t, planted, deadline)
			})
		}
	}
}

// TestAGTV1015PlannerChildrenEnd plants a planner that ignores SIGTERM and starts children in
// process groups of their own until it is killed, so the last one is a moment old then. Each
// child has a child in its group.
func TestAGTV1015PlannerChildrenEnd(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl gives the planted children a process group")
	}
	agentMachine(t)
	root := agentGoRepository(t)
	agentHook(t, root, "SessionStart", agentStartup)
	agentAppend(t, root, "a/a.go", "\n// x\n")
	pids := t.TempDir()
	setAgentPlanner(t, func(ctx context.Context, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `trap '' TERM
child='sleep 300 & echo "$$ $!" >"$1/c$$"; wait'
while :; do
	perl -e 'setpgrp(0, 0); exec "sh", "-c", $ARGV[0], "sh", $ARGV[1]' "$child" "$1" &
	echo "$$ $!" >"$1/$!"
	sleep 0.05
done`, "sh", pids)
	})
	agentBudget = func(agenthook.Kind) time.Duration { return 3 * time.Second }
	if report := agentHook(t, root, "Stop", ""); !strings.HasPrefix(report, "corvint: UNKNOWN, run all (reason: timeout)") {
		t.Errorf("report %q", report)
	}
	planted := plantedAgentPIDs(t, pids)
	if len(planted) == 0 {
		t.Fatal("the planner started no child")
	}
	requireAgentPIDsGone(t, planted, time.Now().Add(time.Minute))
}

// plantedAgentPIDs reads the process IDs the planted scripts wrote to the files in directory.
func plantedAgentPIDs(t *testing.T, directory string) []int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "*[0-9]"))
	if err != nil {
		t.Fatal(err)
	}
	var pids []int
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range strings.Fields(string(data)) {
			pid, err := strconv.Atoi(field)
			if err != nil {
				t.Fatal(err)
			}
			pids = append(pids, pid)
		}
	}
	return pids
}

func requireAgentPIDsGone(t *testing.T, pids []int, deadline time.Time) {
	t.Helper()
	survivors := 0
	for _, pid := range pids {
		for failOpenAlive(pid) {
			if time.Now().After(deadline) {
				survivors++
				_ = syscall.Kill(pid, syscall.SIGKILL)
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if survivors != 0 {
		t.Errorf("%d of %d planted processes outlived the hook", survivors, len(pids))
	}
}
