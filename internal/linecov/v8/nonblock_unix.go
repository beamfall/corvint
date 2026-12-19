// SPDX-License-Identifier: Apache-2.0

//go:build unix

package v8

import "syscall"

// nonblockFlag keeps opening a FIFO from blocking until a writer arrives.
const nonblockFlag = syscall.O_NONBLOCK
