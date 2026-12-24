// SPDX-License-Identifier: Apache-2.0

//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// lockObserve takes the lock of one --out directory without waiting. The
// kernel drops it with the process, so an ended run leaves no stale lock.
func lockObserve(name string) (release func(), err error) {
	file, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0600) //nolint:gosec // G304: a fixed name below the caller's --out directory
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("another --observe run is using this --out directory (%s)", name)
		}
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}
