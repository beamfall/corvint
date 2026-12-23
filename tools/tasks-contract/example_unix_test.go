//go:build unix

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/execfile"
)

const gateExample = "../../examples/tasks-gate/"

// stubCorvint records its arguments, writes the receipt unless told not to, and exits as told.
const stubCorvint = `#!/bin/sh
echo "corvint $*" >> "$CALLS"
[ "$1" = test ] || exit "${AFFECTED_EXIT:-0}"
[ -n "${NO_RECEIPT:-}" ] || printf '%s' "$RECEIPT_BYTES" > "$5"
exit "${TEST_EXIT:-0}"
`

// stubTasks keeps the bytes it is given, as receipt put does.
const stubTasks = `#!/bin/sh
echo "corvint-tasks $1 $2" >> "$CALLS"
cp "$3" "$STORED"
exit "${PUT_EXIT:-0}"
`

// gatePolicy is the gate object the example tells a project to add to its queue policy.
func gatePolicy(t *testing.T) (argv []string) {
	t.Helper()
	raw, err := os.ReadFile(gateExample + "README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, block, _ := strings.Cut(string(raw), "```json\n")
	block, _, ok := strings.Cut(block, "```")
	var gate struct {
		Argv     []string `json:"argv"`
		Cwd      string   `json:"cwd"`
		Env      []string `json:"env"`
		Evidence []string `json:"evidence"`
		Expected struct {
			ExitCode string  `json:"exitCode"`
			Reducer  *string `json:"reducer"`
		} `json:"expected"`
		GateID         string   `json:"gateId"`
		Inputs         []string `json:"inputs"`
		Kind           string   `json:"kind"`
		Required       bool     `json:"required"`
		Reusable       bool     `json:"reusable"`
		SharedResource *string  `json:"sharedResource"`
		TimeoutSeconds string   `json:"timeoutSeconds"`
	}
	decoder := json.NewDecoder(strings.NewReader(block))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&gate); !ok || err != nil {
		t.Fatalf("the example has no policy gate: %v", err)
	}
	if len(gate.Argv) != 3 || gate.Argv[1] != "script/corvint-test-gate.sh" || gate.Argv[2] != "{attempt.baseCommit}" {
		t.Fatalf("the gate runs %q, not the example script against the attempt's base", gate.Argv)
	}
	if !gate.Required || gate.Expected.ExitCode != "0" || gate.Kind != "COMMAND" || gate.Cwd != "WORKTREE" {
		t.Fatalf("the example gate does not block on its exit status: %+v", gate)
	}
	return gate.Argv
}

// runGate runs the example gate with only the named stubs beside the system tools on PATH.
func runGate(t *testing.T, stubs map[string]string, environment ...string) (exit int, stderr, calls, stored string) {
	t.Helper()
	directory := t.TempDir()
	for name, body := range stubs {
		if err := execfile.WriteFile(filepath.Join(directory, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	callsFile, storedFile, temporary := filepath.Join(directory, "calls"), filepath.Join(directory, "stored"), filepath.Join(directory, "tmp")
	if err := os.Mkdir(temporary, 0o700); err != nil {
		t.Fatal(err)
	}
	argv := gatePolicy(t)
	cmd := exec.Command(argv[0], gateExample+"corvint-test-gate.sh", "BASE")
	cmd.Env = append([]string{"PATH=" + directory + ":/usr/bin:/bin", "TMPDIR=" + temporary, "CALLS=" + callsFile, "STORED=" + storedFile, "RECEIPT_BYTES={\"n\": 1}\n "}, environment...)
	var errorText bytes.Buffer
	cmd.Stderr = &errorText
	err := cmd.Run()
	var status *exec.ExitError
	if err != nil && !errors.As(err, &status) {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(temporary); err != nil || len(left) > 0 {
		t.Errorf("the gate left %v in the temporary directory: %v", left, err)
	}
	recorded, _ := os.ReadFile(callsFile)
	kept, _ := os.ReadFile(storedFile)
	return cmd.ProcessState.ExitCode(), errorText.String(), string(recorded), string(kept)
}

func TestTINV1012GateStoresTheReceiptAsWritten(t *testing.T) {
	both := map[string]string{"corvint": stubCorvint, "corvint-tasks": stubTasks}
	for name, test := range map[string]struct {
		environment []string
		exit        int
		reason      string
		stored      bool
	}{
		"pass":               {nil, 0, "", true},
		"failing tests":      {[]string{"TEST_EXIT=1"}, 1, "", true},
		"incomplete tests":   {[]string{"TEST_EXIT=3"}, 3, "", true},
		"no receipt":         {[]string{"NO_RECEIPT=1"}, 2, "corvint-receipt-missing", false},
		"no receipt, failed": {[]string{"NO_RECEIPT=1", "TEST_EXIT=1"}, 2, "corvint-receipt-missing", false},
		"empty receipt":      {[]string{"RECEIPT_BYTES="}, 2, "corvint-receipt-missing", false},
		"not stored":         {[]string{"PUT_EXIT=1"}, 2, "corvint-receipt-not-stored", true},
		"no plan":            {[]string{"AFFECTED_EXIT=2"}, 2, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			exit, stderr, calls, stored := runGate(t, both, test.environment...)
			if exit != test.exit || !strings.Contains(stderr, test.reason) || (test.reason == "") != (stderr == "") {
				t.Errorf("exit %d, stderr %q", exit, stderr)
			}
			if (stored == "{\"n\": 1}\n ") != test.stored {
				t.Errorf("the store got %q", stored)
			}
			if !strings.HasPrefix(calls, "corvint affected --base BASE\n") {
				t.Errorf("calls %q", calls)
			}
			if test.stored && !strings.Contains(calls, "corvint test --base BASE --receipt /") {
				t.Errorf("calls %q", calls)
			}
		})
	}
}

// TestTINV1006GateFailsWithoutCorvint: a gate that declares the Corvint step never passes when
// corvint is absent, and nothing is stored.
func TestTINV1006GateFailsWithoutCorvint(t *testing.T) {
	exit, stderr, calls, _ := runGate(t, map[string]string{"corvint-tasks": stubTasks})
	if exit != 2 || !strings.Contains(stderr, "corvint-not-installed") || calls != "" {
		t.Errorf("exit %d, stderr %q, calls %q", exit, stderr, calls)
	}
}
