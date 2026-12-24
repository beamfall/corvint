// SPDX-License-Identifier: Apache-2.0

package linecov

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"time"

	"github.com/Beamfall/corvint/internal/groupreap"
)

// RunIsolated runs cmd as the collector runs a test binary: in a process
// group of its own, which a cancelled context kills whole, with a bounded
// wait for output pipes a descendant still holds, and with the group's
// remaining members killed once cmd has exited and before it is reaped. Where Unix process groups do not
// exist only cmd itself is killed, as exec.CommandContext does.
func RunIsolated(cmd *exec.Cmd) error {
	return RunIsolatedRSS(cmd, 0)
}

// RSSLimitError is a run the RSS watchdog killed: the resident memory of its
// process group, Observed bytes, passed Limit (GLS-V0-058). A non-nil
// Unmeasured is a sample that failed mid-run: the group was killed because
// the limit could no longer be enforced, and Observed is -1.
type RSSLimitError struct {
	Limit, Observed int64
	Unmeasured      error
}

func (e *RSSLimitError) Unwrap() error { return e.Unmeasured }

func (e *RSSLimitError) Error() string {
	if e.Unmeasured != nil {
		return fmt.Sprintf("rss-unmeasurable: the %d MiB limit could not be enforced (%v); the group was killed", e.Limit>>20, e.Unmeasured)
	}
	return fmt.Sprintf("rss-limit-exceeded: process group resident memory %d MiB passed the %d MiB limit; the group was killed", e.Observed>>20, e.Limit>>20)
}

// RSSWatchdogEnforced reports whether this host can measure a process
// group's resident memory: a supported platform with procfs readable. Where
// it cannot, RunIsolatedRSS runs without the watchdog and only the command's
// context deadline bounds the run.
func RSSWatchdogEnforced() bool { return groupRSSSupported && groupRSSAvailable() }

// rssPollInterval is how often the watchdog samples the group.
const rssPollInterval = 50 * time.Millisecond

// sampleGroup and signalGroup are what the watchdog does to the group; tests
// observe when it does them.
var sampleGroup, signalGroup = groupRSS, killGroup

// RunIsolatedRSS runs cmd as RunIsolated does, under a watchdog that samples
// the resident memory of cmd's whole process group and, once it exceeds
// maxRSS bytes, kills the group and returns *RSSLimitError rather than the
// command's own exit error (GLS-V0-058). A sample that fails mid-run also
// kills the group and returns *RSSLimitError with Unmeasured set, so an
// unmeasured run never passes as bounded. maxRSS <= 0, or a host where
// RSSWatchdogEnforced is false, runs without the watchdog.
//
// The group id is cmd's pid, which the kernel may give to another process
// once cmd is reaped, so the order is: cmd's exit is observed without reaping
// it, its output is drained for at most cmd.WaitDelay, the watchdog is stopped
// and joined, the group's remaining members are killed, and only then is cmd
// reaped. Nothing samples or signals the group after that (LPCV-V0-7640).
func RunIsolatedRSS(cmd *exec.Cmd, maxRSS int64) error {
	_, err := runIsolated(cmd, maxRSS)
	return err
}

// runIsolated is RunIsolatedRSS that also reports whether cmd left another
// live process in its group: such a run cannot publish a complete coverage
// record. A group whose state cannot be proved is reported as unfinished.
func runIsolated(cmd *exec.Cmd, maxRSS int64) (unfinished bool, err error) {
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	if !groupreap.OwnerAvailable() {
		// No exit can be observed here without reaping, and no watchdog runs.
		isolate(cmd)
		err := cmd.Run()
		return cleanup(cmd), err
	}
	// Cancellation kills cmd alone, through a handle that refuses a reaped
	// process; cmd's exit then ends the group below.
	groupreap.Contain(cmd)
	cancelled := make(chan struct{})
	if stop := cmd.Cancel; stop != nil {
		cmd.Cancel = func() error {
			defer close(cancelled)
			return stop()
		}
	}
	out, err := pipeOutput(cmd)
	if err != nil {
		return false, err
	}
	err = cmd.Start()
	out.started(cmd)
	if err != nil {
		<-out.drained
		return false, err
	}
	stopWatchdog := watchRSS(cmd.Process.Pid, maxRSS)
	exitErr := groupreap.HostPrimitives().WaitExit(cmd.Process.Pid)
	var drained, late bool
	var copyErr error
	if exitErr == nil {
		select {
		case copyErr = <-out.drained:
			drained = true
		case <-time.After(cmd.WaitDelay):
			late = true
		case <-cancelled:
		}
	}
	over := stopWatchdog()
	unfinished, err = groupreap.WaitResidue(cmd)
	if !drained && !late {
		select {
		case copyErr = <-out.drained:
			drained = true
		case <-time.After(cmd.WaitDelay):
			late = true
		}
	}
	if !drained {
		out.abandon()
	}
	switch {
	case over != nil:
		return unfinished, over
	case err != nil:
		return unfinished, err
	case exitErr != nil:
		return unfinished, fmt.Errorf("process group left unsignalled: its leader's exit was not observed: %w", exitErr)
	case late:
		return unfinished, exec.ErrWaitDelay
	}
	return unfinished, copyErr
}

// watchRSS samples pgid's group until it passes maxRSS, a sample fails, or the
// returned function stops it; that function returns once the watchdog has
// ended, with the limit error of the group it killed. Its caller holds the
// group's leader unreaped until then.
func watchRSS(pgid int, maxRSS int64) (stop func() *RSSLimitError) {
	if maxRSS <= 0 || !RSSWatchdogEnforced() {
		return func() *RSSLimitError { return nil }
	}
	done, ended := make(chan struct{}), make(chan *RSSLimitError, 1)
	go func() {
		tick := time.NewTicker(rssPollInterval)
		defer tick.Stop()
		for {
			rss, err := sampleGroup(pgid)
			if err != nil {
				signalGroup(pgid)
				ended <- &RSSLimitError{Limit: maxRSS, Observed: -1, Unmeasured: err}
				return
			}
			if rss > maxRSS {
				signalGroup(pgid)
				ended <- &RSSLimitError{Limit: maxRSS, Observed: rss}
				return
			}
			select {
			case <-done:
				ended <- nil
				return
			case <-tick.C:
			}
		}
	}()
	return func() *RSSLimitError {
		close(done)
		return <-ended
	}
}

// output is the pipes a run's writers read from. runIsolated owns them, where
// exec.Cmd would, because exec.Cmd waits for them only after the reap: a
// descendant that still holds one must be found, and killed, before it.
type output struct {
	stdout, stderr io.Writer // the caller's writers
	reads, writes  []*os.File
	copies         chan error
	drained        chan error // the first copy error, once every copy ended
}

// pipeOutput replaces cmd's writers with pipes copied to them. Like exec.Cmd
// it passes a file, or nothing, straight through, and gives one pipe to one
// writer that takes both streams.
func pipeOutput(cmd *exec.Cmd) (*output, error) {
	o := &output{stdout: cmd.Stdout, stderr: cmd.Stderr, copies: make(chan error, 2), drained: make(chan error, 1)}
	shared := cmd.Stdout != nil && cmd.Stderr != nil && reflect.TypeOf(cmd.Stdout).Comparable() &&
		reflect.TypeOf(cmd.Stderr).Comparable() && cmd.Stdout == cmd.Stderr
	streams := []*io.Writer{&cmd.Stdout, &cmd.Stderr}
	if shared {
		streams = streams[:1]
	}
	for _, stream := range streams {
		if _, file := (*stream).(*os.File); *stream == nil || file {
			continue
		}
		r, w, err := os.Pipe()
		if err != nil {
			o.started(cmd)
			return nil, err
		}
		o.reads, o.writes = append(o.reads, r), append(o.writes, w)
		to := *stream
		*stream = w
		go func() {
			_, err := io.Copy(to, r)
			_ = r.Close()
			o.copies <- err
		}()
	}
	if shared {
		cmd.Stderr = cmd.Stdout
	}
	go func() {
		var first error
		for range o.reads {
			if err := <-o.copies; first == nil {
				first = err
			}
		}
		o.drained <- first
	}()
	return o, nil
}

// started drops this process's write ends, which cmd now holds or never will,
// and gives cmd its caller's writers back.
func (o *output) started(cmd *exec.Cmd) {
	for _, w := range o.writes {
		_ = w.Close()
	}
	cmd.Stdout, cmd.Stderr = o.stdout, o.stderr
}

// abandon closes the read ends a descendant outside the group still writes to
// and waits for the copies to end.
func (o *output) abandon() {
	for _, r := range o.reads {
		_ = r.Close()
	}
	<-o.drained
}
