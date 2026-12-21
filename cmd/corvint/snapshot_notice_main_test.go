package main

import (
	"os"
	"testing"
	"time"
)

// TestMain lifts the IDX-SNAP-V0-102 notice floor out of reach for this
// package's tests. The notice is advisory and is written only when the
// in-memory build of a snapshot miss takes at least snapshotMissNoticeAfter,
// so with the product's one-second floor every test that compares an impact
// call's stderr passed on a quiet host and failed on a loaded one, where a
// fixture repository's build crosses a second (#192). A test of the notice
// itself sets the floor it needs, as TestSnapshotMissNoticeNeverPrecedesARefusal does.
func TestMain(m *testing.M) {
	snapshotMissNoticeAfter = 24 * time.Hour
	os.Exit(m.Run())
}
