// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package agenthook

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestAGTV1022PipeIsRefused plants a private named pipe as the state file. The test holds it
// open, so a write to it would succeed.
func TestAGTV1022PipeIsRefused(t *testing.T) {
	b := newBench(t)
	name := b.store().file("s")
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(name, 0o600); err != nil {
		t.Skip(err)
	}
	pipe, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	if err := b.store().Begin("s", startCommit, false); err == nil {
		t.Error("the state was written to a pipe")
	}
}
