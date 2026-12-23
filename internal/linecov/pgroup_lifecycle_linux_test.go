//go:build linux

// SPDX-License-Identifier: Apache-2.0

package linecov

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// leaderState is the procfs state of this process's child pid, or "" once it
// has been reaped.
func leaderState(pid int) string {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	f := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(f) < 2 || f[1] != strconv.Itoa(os.Getpid()) {
		return ""
	}
	return f[0]
}

// leaderProbe is a run's stdout. Its command first writes its leader's pid;
// the probe then holds that write until the leader has exited, records its
// state well after a run that reaped first would have reaped it, and calls
// then.
type leaderProbe struct {
	state string
	then  func()
	once  sync.Once
}

func (p *leaderProbe) Write(b []byte) (int, error) {
	p.once.Do(func() {
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			p.state = err.Error()
			return
		}
		for end := time.Now().Add(10 * time.Second); leaderState(pid) != "Z" && leaderState(pid) != "" && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(200 * time.Millisecond)
		p.state = leaderState(pid)
		if p.then != nil {
			p.then()
		}
	})
	return len(b), nil
}

// LPCV-V0-7640: a watchdog caught mid-sample when the leader exits keeps the
// leader unreaped until it has finished, whether the sample ends the run or
// not, and neither samples nor signals once RunIsolatedRSS has returned.
func TestRunIsolatedRSSNeverTouchesAReapedLeader(t *testing.T) {
	const limit = 256 << 20
	for _, c := range []struct {
		name string
		rss  int64
		err  error
	}{
		{"under the limit", 1, nil},
		{"over the limit", limit + 1, nil},
		{"unmeasurable", 0, errors.New("no procfs")},
	} {
		t.Run(c.name, func(t *testing.T) {
			savedSample, savedSignal := sampleGroup, signalGroup
			t.Cleanup(func() { sampleGroup, signalGroup = savedSample, savedSignal })
			var calls, reaped atomic.Int32
			touch := func(pgid int) {
				calls.Add(1)
				if leaderState(pgid) == "" {
					reaped.Add(1)
				}
			}
			sampleGroup = func(pgid int) (int64, error) {
				touch(pgid)
				// The sample outlasts the leader: a run that reaped first
				// would do so well inside the pause.
				for end := time.Now().Add(10 * time.Second); leaderState(pgid) != "Z" && leaderState(pgid) != "" && time.Now().Before(end); {
					time.Sleep(time.Millisecond)
				}
				time.Sleep(200 * time.Millisecond)
				touch(pgid)
				return c.rss, c.err
			}
			// No signal is sent: on an order that reaps first, pgid may name
			// a group this test did not start.
			signalGroup = touch

			err := RunIsolatedRSS(exec.CommandContext(context.Background(), "sh", "-c", "exit 0"), limit)
			var over *RSSLimitError
			if stopped := errors.As(err, &over); stopped != (c.rss > limit || c.err != nil) || !stopped && err != nil {
				t.Fatalf("the run returned %v", err)
			}
			if n := reaped.Load(); n != 0 {
				t.Errorf("the watchdog touched the group %d times after its leader was reaped", n)
			}
			after := calls.Load()
			time.Sleep(4 * rssPollInterval)
			if n := calls.Load() - after; n != 0 || after == 0 {
				t.Errorf("%d watchdog calls, %d of them after the run returned", after+n, n)
			}
		})
	}
}

// LPCV-V0-7640: the run's own end keeps the order too. A descendant that
// holds the output pipe past the leader's exit is incomplete capture
// (exec.ErrWaitDelay), the run is unfinished, and the descendant is killed;
// one that lets go in time leaves the run its result.
func TestRunIsolatedDrainsBeforeTheReap(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	var out bytes.Buffer
	cmd := exec.CommandContext(context.Background(), "sh", "-c", `sleep 60 & echo $! >"$0"; echo done`, pidFile)
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 200 * time.Millisecond
	unfinished, err := runIsolated(cmd, 0)
	if !errors.Is(err, exec.ErrWaitDelay) || !unfinished {
		t.Errorf("a held pipe returned %v, unfinished %v", err, unfinished)
	}
	if out.String() != "done\n" {
		t.Errorf("output %q", out.String())
	}
	if cmd.Stdout != &out || cmd.Stderr != &out {
		t.Error("the command lost its caller's writers")
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		state, err := os.ReadFile("/proc/" + strconv.Itoa(child) + "/stat")
		if err != nil || bytes.Contains(state, []byte("(sleep) Z ")) {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("descendant %d survived the run", child)
		}
	}

	out.Reset()
	var stderr bytes.Buffer
	cmd = exec.CommandContext(context.Background(), "sh", "-c", "(sleep 0.2; echo late) & echo err >&2; exit 3")
	cmd.Stdout, cmd.Stderr = &out, &stderr
	cmd.WaitDelay = 10 * time.Second
	err = RunIsolated(cmd)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 || out.String() != "late\n" || stderr.String() != "err\n" {
		t.Errorf("a drained run returned %v, stdout %q, stderr %q", err, out.String(), stderr.String())
	}

	probe := &leaderProbe{}
	cmd = exec.CommandContext(context.Background(), "sh", "-c", "echo $$; exit 0")
	cmd.Stdout = probe
	cmd.WaitDelay = 20 * time.Second
	if err := RunIsolated(cmd); err != nil {
		t.Errorf("a run drained by a slow writer returned %v", err)
	}
	if probe.state != "Z" {
		t.Errorf("the leader's state was %q while its output drained, want an unreaped Z", probe.state)
	}
}

// LPCV-V0-7640: cancelling after the leader's exit, while a descendant still
// holds the output, ends the group at once and signals only an unreaped
// leader's group.
func TestRunIsolatedCancelWhileDraining(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	probe := &leaderProbe{then: cancel}
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 60 & echo $$; exit 0")
	cmd.Stdout = probe
	cmd.WaitDelay = 20 * time.Second
	start := time.Now()
	unfinished, err := runIsolated(cmd, 0)
	if err == nil || !unfinished {
		t.Errorf("a run cancelled while it drained returned %v, unfinished %v", err, unfinished)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("the cancelled run took %s", elapsed)
	}
	if probe.state != "Z" {
		t.Errorf("the leader's state was %q when the run was cancelled, want an unreaped Z", probe.state)
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("the leader was not reaped: %v", err)
	}
}
