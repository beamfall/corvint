// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestGMSV0004TaskBlockScanGrowth compares the time for a build file with the
// time for one eight times as long. A scan of all the text before each block
// takes about 64 times as long, and one pass about 8 times.
func TestGMSV0004TaskBlockScanGrowth(t *testing.T) {
	const lines, times, most = 120, 8, 28
	for name, line := range map[string]string{
		"uses of one task":       "x { dependsOn(\"clean\") }\n",
		"registered tasks":       "tasks.register<Exec>(\"t%[1]d\") { commandLine(\"a\") }\n",
		"values and their tasks": "val v%[1]d = \"a\"\ntasks.register<Exec>(\"t%[1]d\") { commandLine(\"a\") }\n",
		"held tasks":             "val t%[1]d = tasks.register<Exec>(\"t%[1]d\")\nt%[1]d { commandLine(\"a\") }\n",
	} {
		t.Run(name, func(t *testing.T) {
			text := func(lines int) string {
				var out strings.Builder
				out.WriteString("val x = tasks.register<Exec>(\"x\")\n")
				for i := range lines {
					if strings.Contains(line, "%") {
						fmt.Fprintf(&out, line, i)
					} else {
						out.WriteString(line)
					}
				}
				return out.String()
			}
			fastest := func(build string) time.Duration {
				best := time.Duration(0)
				for i := range 5 {
					start := time.Now()
					refuseNames(&refusals{}, "build.gradle.kts", build, nil)
					if took := time.Since(start); i == 0 || took < best {
						best = took
					}
					if best > time.Second {
						break
					}
				}
				return best
			}
			// Another program can slow one measurement, so a slow result is
			// measured again.
			var short, long time.Duration
			for range 3 {
				short, long = fastest(text(lines)), fastest(text(lines*times))
				if long <= short*most {
					return
				}
			}
			t.Errorf("a file %d times as long takes %v, and the short one %v", times, long, short)
		})
	}
}
