package mutate

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/groupreap"
)

// sandbox confines one go test run to the paths the runner owns and cuts it
// off from the network: sandbox-exec on macOS, bwrap on Linux. A host without
// a sandbox runs no cited test at all.
type sandbox struct {
	name    string
	confine func(readable, writable []string) ([]string, error)
}

// findSandbox is the seam tests use to simulate a host without a sandbox.
var findSandbox = hostSandbox

// HostSandbox names the sandbox the runner would use on this host, or says
// why the host cannot run cited tests.
func HostSandbox() (string, error) {
	box, err := findSandbox()
	return box.name, err
}

// sandboxes is the closed table of host sandboxes: one executable per
// operating system, and no run at all where the table has no row. macOS names
// the system binary by absolute path so PATH cannot substitute it.
var sandboxes = map[string]struct {
	executable string
	confine    func(string) func(readable, writable []string) ([]string, error)
}{
	"darwin": {"/usr/bin/sandbox-exec", seatbelt},
	"linux":  {"bwrap", bubblewrap},
}

func hostSandbox() (sandbox, error) {
	entry, known := sandboxes[runtime.GOOS]
	if !known {
		return sandbox{}, fmt.Errorf("no sandbox is implemented for %s", runtime.GOOS)
	}
	executable, err := exec.LookPath(entry.executable)
	if err != nil {
		return sandbox{}, fmt.Errorf("%s is not available", filepath.Base(entry.executable))
	}
	return sandbox{name: filepath.Base(entry.executable), confine: entry.confine(executable)}, nil
}

// seatbelt renders the argv prefix that runs a command under a macOS
// sandbox-exec profile allowing writes only under the writable directories.
// Every host path stays readable there, so readable adds nothing.
func seatbelt(executable string) func(readable, writable []string) ([]string, error) {
	return func(_, writable []string) ([]string, error) {
		profile, err := seatbeltProfile(writable)
		if err != nil {
			return nil, err
		}
		return []string{executable, "-p", profile}, nil
	}
}

// seatbeltProfile denies every network operation, every signal to a process
// outside the sandbox, and every write outside the writable directories and
// /dev/null. Directories are resolved through symlinks because the kernel
// matches real paths.
func seatbeltProfile(writable []string) (string, error) {
	rules := []string{`(literal "/dev/null")`}
	for _, directory := range writable {
		resolved, err := filepath.EvalSymlinks(directory)
		if err != nil {
			return "", fmt.Errorf("mutate: resolve sandbox path: %w", err)
		}
		if strings.ContainsAny(resolved, "\"\\") {
			return "", fmt.Errorf("mutate: sandbox path %q cannot be quoted in a profile", resolved)
		}
		rules = append(rules, `(subpath "`+resolved+`")`)
	}
	return "(version 1)(allow default)(deny network*)(deny signal)(allow signal (target same-sandbox))" +
		"(deny file-write*)(allow file-write* " + strings.Join(rules, " ") + ")", nil
}

// bubblewrap renders the argv prefix that runs a command under bwrap: the
// whole filesystem read-only except the writable directories, a fresh /dev
// and /proc, no network, and a private pid namespace whose death takes every
// descendant with it. The fresh /dev hides whatever the host keeps under it,
// so a readable path there, as every workspace path is when TMPDIR is in
// /dev/shm, is bound back read-only: bwrap otherwise starts the command from
// $HOME, without a word, when its working directory is hidden.
func bubblewrap(executable string) func(readable, writable []string) ([]string, error) {
	return func(readable, writable []string) ([]string, error) {
		argv := []string{executable, "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc"}
		for _, directory := range readable {
			resolved, err := filepath.EvalSymlinks(directory)
			if err != nil || !strings.HasPrefix(resolved, "/dev/") {
				continue
			}
			argv = append(argv, "--ro-bind", resolved, resolved)
		}
		for _, directory := range writable {
			resolved, err := filepath.EvalSymlinks(directory)
			if err != nil {
				return nil, fmt.Errorf("mutate: resolve sandbox path: %w", err)
			}
			argv = append(argv, "--bind", resolved, resolved)
		}
		return append(argv, "--unshare-net", "--unshare-pid", "--die-with-parent", "--"), nil
	}
}

// NestingRefusal is the fixed supported-limit reason an export reports when
// its sandbox launcher refuses to apply the profile at all (FPK-V0-142).
const NestingRefusal = "the host refused to apply the sandbox profile (an enclosing sandbox forbids nesting)"

// preflightDeadline bounds each attempt of an export's nesting preflight.
const preflightDeadline = 30 * time.Second

// preflightRetryDelay separates the preflight's two attempts. A launcher
// refusal line can be transient: on a loaded Linux host bwrap writes
// `bwrap: Creating new namespace failed: Resource temporarily unavailable`
// when clone(2) fails with EAGAIN, which reads exactly like the permanent
// refusal of an enclosing sandbox (V1-2940). Only tests change it.
var preflightRetryDelay = time.Second

// nestingRefused runs go version through the workspace's sandbox launcher,
// once more after preflightRetryDelay if the first attempt was refused. Only
// an output that is nothing but the launcher's own refusal line
// (launcherRefused, TCQ-V0-059, TCQ-V0-064) reports a refusal, so an
// enclosing sandbox that forbids nesting is found once per export instead
// of as one broken run per claim, and one transient refusal costs one retry
// instead of the export. A refusal returns the launcher's line, without its
// trailing newline, for the report. Any other result leaves the per-run
// classification in charge; the preflight never runs anything outside the
// sandbox.
func nestingRefused(ctx context.Context, space workspace) (string, bool) {
	if _, refused := preflightRefused(ctx, space); !refused {
		return "", false
	}
	pause := time.NewTimer(preflightRetryDelay)
	defer pause.Stop()
	select {
	case <-ctx.Done():
		// One refusal is not a confirmed one: the per-run classification
		// reports the cancellation or exhausted budget (FPK-V0-142(3)).
		return "", false
	case <-pause.C:
	}
	return preflightRefused(ctx, space)
}

// preflightRefused is one attempt of the nesting preflight.
func preflightRefused(ctx context.Context, space workspace) (string, bool) {
	preflightCtx, cancel := context.WithTimeout(ctx, preflightDeadline)
	defer cancel()
	argv := append(append([]string{}, space.prefix...), "go", "version")
	command := exec.CommandContext(preflightCtx, argv[0], argv[1:]...)
	command.Dir = space.export
	command.Env = goEnvironment(space)
	output := &boundedBuffer{limit: outputLimit}
	command.Stdout, command.Stderr = output, output
	configureProcess(command)
	_ = groupreap.Run(command)
	if launcherRefused(output.String()) == nil {
		return "", false
	}
	return strings.TrimSuffix(output.String(), "\n"), true
}
