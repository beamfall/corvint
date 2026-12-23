// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// selectsJob reports whether a change to a file that script/x.sh sources
// selects the test job, whose text follows its interpreter line.
func selectsJob(t *testing.T, job string) bool {
	t.Helper()
	root := t.TempDir()
	write(t, root, "script/x.sh", "#!/usr/bin/env bash\n. script/lib.sh\n")
	write(t, root, "script/lib.sh", "x=1\n")
	write(t, root, "ci/job_test.sh", "#!/usr/bin/env bash\n"+job)
	selected := affected.Select(build(t, root), []string{"script/lib.sh"}).SelectedTests()
	return slices.Contains(selected, "ci/job_test.sh")
}

// rootForms give the name ROOT the repository root in ci/job_test.sh.
var rootForms = []string{
	`ROOT=$(cd "$(dirname "$0")/.." && pwd)`,
	`ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)`,
	"ROOT=`cd ci/.. && pwd`",
	`ROOT="$(cd -- "$(dirname -- "$0")/.." >/dev/null && pwd -P)"`,
	`ROOT=$(dirname "$0")/..`,
	`ROOT=${0%/*}/..`,
	`ROOT=$PWD`,
	`ROOT=${PWD}`,
	`ROOT=$(pwd)`,
	`ROOT=${ROOT:-$(cd "$(dirname "$0")/.." && pwd)}`,
	`HERE=$(cd "$(dirname "$0")" && pwd); ROOT=$HERE/..`,
	`HERE=$(cd "$(dirname "$0")" && pwd); ROOT=$(cd "$HERE/.." && pwd)`,
	`HERE=$(cd "$(dirname "$0")" && pwd); ROOT=$(dirname "$HERE")`,
	`ROOT=$(git rev-parse --show-toplevel)`,
}

// AFP-V0-787 (V1-5013, review finding F1): a written script's body keeps the
// directory its writer gives a name, whether the writer expands the name or
// the script inherits it, and whatever else the body escapes.
func TestWrittenScriptKeepsItsWritersRoot_AFPV0787(t *testing.T) {
	bodies := map[string]string{
		"escape":           "<<EOF\nexec \"$ROOT/script/x.sh\" \"\\$@\"\nEOF\n",
		"escaped quote":    "<<EOF\necho \\`date\\`\nbash $ROOT/script/x.sh\nEOF\n",
		"plain":            "<<EOF\nbash \"$ROOT/script/x.sh\"\nEOF\n",
		"exported":         "<<'EOF'\nbash \"$ROOT/script/x.sh\"\nEOF\n",
		"own variable":     "<<EOF\nX=$ROOT/script/x.sh\n\"\\$X\" \"\\$@\"\nEOF\n",
		"exported, copied": "<<'EOF'\nR=$ROOT\nexec \"${R}/script/x.sh\" \"$@\"\nEOF\n",
		"here-string":      "<<<\"bash $ROOT/script/x.sh\"\n",
	}
	runs := map[string]string{
		"file":   "f=$(mktemp)\ncat >\"$f\" BODYchmod +x \"$f\"; \"$f\"\n",
		"named":  "cat >run.sh BODYbash -euo pipefail run.sh\n",
		"onPATH": "cat >bin/tool BODYPATH=bin tool\n",
		"input":  "bash BODY",
	}
	for _, form := range rootForms {
		for bodyName, body := range bodies {
			for runName, run := range runs {
				job := form + "\nexport ROOT\n" + strings.Replace(run, "BODY", body, 1)
				if !selectsJob(t, job) {
					t.Errorf("%s, %s: not selected:\n%s", bodyName, runName, job)
				}
			}
		}
	}
}

// AFP-V0-787: the same forms in a value or a default of the file itself.
func TestDirectoryFormInsideAValue_AFPV0787(t *testing.T) {
	for _, form := range rootForms {
		for _, run := range []string{
			"bash \"$ROOT/script/x.sh\"\n",
			"X=$ROOT/script/x.sh\n\"$X\" one\n",
			"for s in script/none.sh \"$ROOT/script/x.sh\"; do bash \"$s\"; done\n",
			"bash \"${X:-$ROOT/script/x.sh}\"\n",
			"bash -c \"$ROOT/script/x.sh\"\n",
		} {
			if job := form + "\n" + run; !selectsJob(t, job) {
				t.Errorf("not selected:\n%s", job)
			}
		}
	}
	if job := "bash \"${ROOT:-$(cd \"$(dirname \"$0\")/..\" && pwd)}/script/x.sh\"\n"; !selectsJob(t, job) {
		t.Errorf("not selected:\n%s", job)
	}
}

// AFP-V0-787: a written script that runs a script beside itself holds the
// file, for the model does not know where the script is written.
func TestWrittenScriptRunsBesideItself_AFPV0787(t *testing.T) {
	for _, body := range []string{
		"bash \"$(dirname \"$0\")/x.sh\"\n",
		"HERE=$(cd \"$(dirname \"$0\")\" && pwd)\nexec \"$HERE/x.sh\" \"$@\"\n",
		"\"${0%/*}/x.sh\"\n",
	} {
		job := "cat >script/run.sh <<'EOF'\n" + body + "EOF\nbash script/run.sh\n"
		if !selectsJob(t, job) {
			t.Errorf("not selected:\n%s", job)
		}
	}
	root := t.TempDir()
	write(t, root, "script/x.sh", "echo x\n")
	write(t, root, "ci/job_test.sh", "#!/usr/bin/env bash\ncat >run.sh <<'EOF'\n\"$(dirname \"$0\")/tool\"\nEOF\nbash run.sh\n")
	if got := unitOf(t, units(t, root), "ci/job_test.sh").UnboundedReads; got != "" {
		t.Errorf("a name no script has is held: %q", got)
	}
}
