// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package v8

// nonblockFlag is zero where opening a file has no blocking FIFO case to avoid.
const nonblockFlag = 0
