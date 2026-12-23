// SPDX-License-Identifier: Apache-2.0

package affected

import (
	"slices"
	"testing"
)

// V1-5814: case patterns in shell text are data patterns, not executed
// commands, while arm bodies, command substitutions, non-statement `case`
// arguments and unbalanced or unfollowed forms still record their paths.
func TestDriverShellCasePatterns_V1_5814(t *testing.T) {
	for _, tc := range []struct {
		name       string
		script     string
		wantPaths  []string
		caseBounds bool
	}{
		{
			name: "patterns-own-line",
			script: "case \"$path\" in\n" +
				"  go.mod|tools/gate/*|script/race-test.sh)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  nil,
			caseBounds: true,
		},
		{
			name: "single-path-pattern",
			script: "case \"$path\" in\n" +
				"  tools/gate/run.sh)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  nil,
			caseBounds: true,
		},
		{
			name:       "arm-body-followed",
			script:     "case \"$path\" in\n  a) bash tools/gate/run.sh ;;\nesac\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: true,
		},
		{
			name:       "one-line-multiple-arms",
			script:     "case x in a) bash tools/a.sh ;; b|c) bash tools/b.sh ;; esac\n",
			wantPaths:  []string{"tools/a.sh", "tools/b.sh"},
			caseBounds: true,
		},
		{
			name:       "one-line-path-patterns",
			script:     "case \"$path\" in tools/a.sh) echo a ;; tools/b.sh|tools/c/*) bash tools/run.sh ;; esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "optional-leading-open-paren",
			script: "case \"$path\" in\n" +
				"  (go.mod|tools/gate/*)\n" +
				"    bash tools/run.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "fallthrough-terminators",
			script: "case \"$path\" in\n" +
				"  tools/a/*)\n" +
				"    bash tools/one.sh\n" +
				"    ;&\n" +
				"  tools/b.sh)\n" +
				"    bash tools/two.sh\n" +
				"    ;;&\n" +
				"  tools/c.sh)\n" +
				"    bash tools/three.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/one.sh", "tools/three.sh", "tools/two.sh"},
			caseBounds: true,
		},
		{
			name: "nested-case",
			script: "case \"$outer\" in\n" +
				"  tools/outer/*)\n" +
				"    case \"$inner\" in\n" +
				"      tools/inner.sh|script/inner/*)\n" +
				"        bash tools/run.sh\n" +
				"        ;;\n" +
				"    esac\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/run.sh"},
			caseBounds: true,
		},
		{
			name: "quoted-patterns",
			script: "case \"$path\" in\n" +
				"  \"tools/gate/run.sh\"|'script/race-test.sh'|\"a)b\")\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name: "comment-between-arms",
			script: "case \"$path\" in\n" +
				"  # first arm\n" +
				"  tools/gate/*)\n" +
				"    echo one\n" +
				"    ;;\n" +
				"  # comment between arms\n" +
				"  script/race-test.sh)\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"  # trailing comment\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name: "last-arm-without-double-semi",
			script: "case \"$path\" in\n" +
				"  tools/gate/*)\n" +
				"    bash tools/a.sh\n" +
				"    ;;\n" +
				"  script/race-test.sh)\n" +
				"    bash tools/b.sh\n" +
				"esac\n",
			wantPaths:  []string{"tools/a.sh", "tools/b.sh"},
			caseBounds: true,
		},
		{
			name: "newline-before-in",
			script: "case \"$path\"\n" +
				"in\n" +
				"  tools/gate/*)\n" +
				"    bash tools/real.sh\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name:       "after-then-inline",
			script:     "if true; then case \"$path\" in tools/gate/*) bash tools/real.sh ;; esac; fi\n",
			wantPaths:  []string{"tools/real.sh"},
			caseBounds: true,
		},
		{
			name:       "case-as-argument-next-line",
			script:     "echo case x in\ntools/gate/run.sh\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: false,
		},
		{
			name:       "case-as-argument-inline",
			script:     "echo case x in tools/gate/run.sh\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: false,
		},
		{
			name: "command-subst-in-pattern",
			script: "case \"$path\" in\n" +
				"  $(tools/pat.sh))\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/pat.sh"},
			caseBounds: true,
		},
		{
			name: "command-subst-in-case-word",
			script: "case \"$(tools/subject.sh)\" in\n" +
				"  tools/gate/*)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/subject.sh"},
			caseBounds: true,
		},
		{
			name: "backtick-in-pattern",
			script: "case \"$path\" in\n" +
				"  `tools/bt.sh`)\n" +
				"    echo hit\n" +
				"    ;;\n" +
				"esac\n",
			wantPaths:  []string{"tools/bt.sh"},
			caseBounds: true,
		},
		{
			name: "unbalanced-missing-esac",
			script: "case \"$path\" in\n" +
				"  go.mod|tools/gate/*|script/race-test.sh)\n" +
				"    echo hit\n" +
				"    ;;\n",
			wantPaths:  []string{"go.mod", "script/race-test.sh", "tools/gate"},
			caseBounds: true,
		},
		{
			name: "unbalanced-nested-missing-outer-esac",
			script: "case \"$outer\" in\n" +
				"  tools/outer.sh)\n" +
				"    case \"$inner\" in\n" +
				"      tools/inner.sh)\n" +
				"        echo hit\n" +
				"        ;;\n" +
				"    esac\n" +
				"    ;;\n",
			wantPaths:  []string{"tools/inner.sh", "tools/outer.sh"},
			caseBounds: true,
		},
		{
			name: "malformed-pattern-missing-paren",
			script: "case \"$path\" in\n" +
				"  tools/gate/run.sh\n" +
				"  echo hit\n" +
				"esac\n",
			wantPaths:  []string{"tools/gate/run.sh"},
			caseBounds: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scan := narrowableScan(tc.script)
			got := driverSorted(scan.paths)
			if !slices.Equal(got, tc.wantPaths) {
				t.Fatalf("paths = %v; want %v", got, tc.wantPaths)
			}
			if tc.caseBounds {
				if scan.revoked == "" {
					t.Errorf("revoked = empty; want case statement to remain revoked")
				}
				if !scan.uncertified {
					t.Errorf("uncertified = false; want case statement to remain uncertified")
				}
				if !scan.runOpen {
					t.Errorf("runOpen = false; want case statement to remain unfollowed")
				}
			}
		})
	}
}
