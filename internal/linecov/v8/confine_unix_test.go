// SPDX-License-Identifier: Apache-2.0

//go:build unix && !solaris

package v8

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestSourceMapFIFONotOpened covers V1-5782: a map that is a FIFO is refused
// without opening it, since opening a FIFO for reading blocks until a writer
// arrives.
func TestSourceMapFIFONotOpened(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "a.js.map"), 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		sm, _, err := readSourceMap(root, filepath.Join(root, "a.js"), []byte("//# sourceMappingURL=a.js.map"))
		if err == nil && sm != nil {
			t.Error("FIFO read as a map")
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reading a FIFO source map blocked")
	}
}
