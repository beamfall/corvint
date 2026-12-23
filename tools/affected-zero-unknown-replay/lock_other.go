// SPDX-License-Identifier: Apache-2.0

//go:build !darwin && !linux

package main

import "errors"

func lockObserve(string) (func(), error) {
	return nil, errors.New("--observe needs a file lock this platform does not provide")
}
