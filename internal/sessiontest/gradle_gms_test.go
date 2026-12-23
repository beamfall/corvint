// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/gradlemodules"
	"github.com/Beamfall/corvint/internal/testrunner/contract"
	"github.com/Beamfall/corvint/internal/testrunner/killswitch"
)

const gradleCommandsFixture = `{"profile": "corvint-test-commands/0",
  "gradle": {"argv": ["./gradlew", "--console=plain"], "task": "testDebugUnitTest", "languages": ["java", "kotlin"], "always": ["spotlessCheck"]},
  "languages": {"java": ["make", "gate"], "kotlin": ["make", "gate"], "shell": ["make", "scripts"]}}`

// GMS-V0-002: the gradle member is admitted only as a valid selector
// configuration whose every language declares a full command.
func TestGMSV0002GradleDeclaration(t *testing.T) {
	got := ParseCommands([]byte(gradleCommandsFixture))
	if got.Invalid || got.Gradle == nil || got.Gradle.Task != "testDebugUnitTest" || !slices.Equal(got.Gradle.Languages, []string{"java", "kotlin"}) {
		t.Fatalf("valid gradle member: %#v", got)
	}
	without := ParseCommands([]byte(`{"profile": "corvint-test-commands/0", "languages": {"kotlin": ["make", "gate"]}}`))
	if without.Gradle != nil || without.Invalid {
		t.Fatalf("no gradle member: %#v", without)
	}
	if a, _ := Digest(got); func() bool { b, _ := Digest(without); return a == b }() {
		t.Fatal("the gradle member does not change the declared digest")
	}
	known := ParseCommands([]byte(strings.Replace(gradleCommandsFixture, `"task":`, `"knownNames": ["slurp"], "task":`, 1)))
	if known.Invalid || known.Gradle == nil || !slices.Equal(known.Gradle.KnownNames, []string{"slurp"}) {
		t.Fatalf("knownNames member: %#v", known)
	}
	for name, gradle := range map[string]string{
		"no argv":            `{"argv": [], "task": "test", "languages": ["kotlin"]}`,
		"bad task":           `{"argv": ["./gradlew"], "task": ":app:test", "languages": ["kotlin"]}`,
		"undeclared":         `{"argv": ["./gradlew"], "task": "test", "languages": ["scala"]}`,
		"no-suite language":  `{"argv": ["./gradlew"], "task": "test", "languages": ["java"]}`,
		"unknown member":     `{"argv": ["./gradlew"], "task": "test", "languages": ["kotlin"], "modulez": {}}`,
		"bad module":         `{"argv": ["./gradlew"], "task": "test", "languages": ["kotlin"], "modules": {"app": []}}`,
		"escaping ignore":    `{"argv": ["./gradlew"], "task": "test", "languages": ["kotlin"], "ignore": ["../x"]}`,
		"go as a language":   `{"argv": ["./gradlew"], "task": "test", "languages": ["go"]}`,
		"bad known name":     `{"argv": ["./gradlew"], "task": "test", "languages": ["kotlin"], "knownNames": ["a.b"]}`,
		"argv with newlines": `{"argv": ["./gradlew\n"], "task": "test", "languages": ["kotlin"]}`,
	} {
		raw := `{"profile": "corvint-test-commands/0", "gradle": ` + gradle + `, "languages": {"kotlin": ["make", "gate"], "java": {"none": "no java"}}}`
		if got := ParseCommands([]byte(raw)); !got.Invalid || !strings.HasPrefix(got.Unreadable, CommandsPath+": ") {
			t.Errorf("%s: %#v, want Invalid", name, got)
		}
	}
}

func gradleInput(t *testing.T, selection *gradlemodules.Selection, selected ...string) Input {
	t.Helper()
	declared := ParseCommands([]byte(gradleCommandsFixture))
	if declared.Invalid {
		t.Fatal(declared.Unreadable)
	}
	return Input{Declared: declared, ShardCount: 1, GoSelection: "NOTHING", Selected: selected, Gradle: selection}
}

func unitNames(m Manifest) []string {
	names := []string{}
	for _, unit := range m.Units {
		names = append(names, unit.Unit)
	}
	return names
}

// GMS-V0-011: a narrowed plan runs the selected module tasks in one Gradle
// invocation in place of the Gradle languages' full commands; other
// languages keep theirs.
func TestGMSV0011NarrowedPlanRunsModuleTasks(t *testing.T) {
	selection := &gradlemodules.Selection{
		Modules: []string{":app", ":core"},
		Tasks:   []string{":app:testDebugUnitTest", ":core:testDebugUnitTest", "spotlessCheck"},
		Why:     map[string]string{":app": "depends on :core", ":core": "core/src/A.kt changed"},
	}
	input := gradleInput(t, selection, "kotlin:core/src/A.kt", "java:core/src/B.java", "shell:script/x.sh")
	m, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"declared:gradle::app:testDebugUnitTest", "declared:gradle::core:testDebugUnitTest", "declared:gradle:spotlessCheck", "declared:shell"}
	if m.Scope != ScopeNarrowed || !slices.Equal(unitNames(m), want) {
		t.Fatalf("scope %s units %v", m.Scope, unitNames(m))
	}
	if m.Units[0].Reason != "gradle :app: depends on :core" || m.Units[2].Reason != "gradle: always runs" {
		t.Fatalf("reasons %q %q", m.Units[0].Reason, m.Units[2].Reason)
	}
	planned := Invocations(m, input.Declared, 0, t.TempDir(), "")
	if len(planned) != 2 {
		t.Fatalf("invocations %#v", planned)
	}
	gradle := []string{"./gradlew", "--console=plain", ":app:testDebugUnitTest", ":core:testDebugUnitTest", "spotlessCheck"}
	if !slices.Equal(planned[0].Argv, gradle) || len(planned[0].Units) != 3 || !slices.Equal(planned[1].Argv, []string{"make", "scripts"}) {
		t.Fatalf("invocations %#v", planned)
	}
}

// GMS-V0-011: an empty Gradle selection runs nothing for the Gradle
// languages, and a shell change places only the module tasks selected.
func TestGMSV0011EmptySelectionAndOtherLanguages(t *testing.T) {
	m, err := Build(gradleInput(t, &gradlemodules.Selection{}, "kotlin:docs/x.kt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Units) != 0 {
		t.Fatalf("empty selection ran %v", unitNames(m))
	}
	selection := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "x"}}
	m, err = Build(gradleInput(t, selection, "shell:script/x.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{GradleUnitPrefix + ":app:testDebugUnitTest", "declared:shell"}; !slices.Equal(unitNames(m), want) {
		t.Fatalf("a shell plan placed %v, want %v", unitNames(m), want)
	}
}

// GMS-V0-012: a Full selection, a FULL plan, the ci profile or no
// selection keeps the Gradle languages' declared full commands.
func TestGMSV0012FullKeepsDeclaredSuite(t *testing.T) {
	full := &gradlemodules.Selection{Full: true, Reason: "gradle/libs.versions.toml changes the build configuration"}
	tooLong := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:" + strings.Repeat("t", contract.MaxArgBytes+1)}, Why: map[string]string{}}
	for name, c := range map[string]struct {
		input Input
		units []string
	}{
		"full selection": {gradleInput(t, full, "kotlin:a.kt"), []string{"declared:java", "declared:kotlin"}},
		"no selection":   {gradleInput(t, nil, "kotlin:a.kt"), []string{"declared:kotlin"}},
		"argv limit":     {gradleInput(t, tooLong, "kotlin:a.kt"), []string{"declared:java", "declared:kotlin"}},
		// A script the build runs is no Gradle language, yet a Full
		// selection still runs the Gradle suite.
		"full selection, no Gradle language": {gradleInput(t, full, "shell:script/fresh.sh"), []string{"declared:java", "declared:kotlin", "declared:shell"}},
	} {
		m, err := Build(c.input)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(unitNames(m), c.units) {
			t.Errorf("%s: units %v, want %v", name, unitNames(m), c.units)
		}
	}
	// The Gradle full commands a Full selection runs carry its reason, so
	// the manifest and the summary say why the suite ran whole.
	m, err := Build(gradleInput(t, full, "shell:script/fresh.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range m.Units {
		want := ""
		if unit.Unit == "declared:java" || unit.Unit == "declared:kotlin" {
			want = "gradle: " + full.Reason
		}
		if unit.Reason != want {
			t.Errorf("full selection: %s reason %q, want %q", unit.Unit, unit.Reason, want)
		}
	}
	narrow := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "x"}}
	input := gradleInput(t, narrow, "kotlin:a.kt")
	input.GoSelection = "FALLBACK forced"
	if m, err = Build(input); err != nil {
		t.Fatal(err)
	}
	if m.Scope != ScopeFull || !slices.Equal(unitNames(m), []string{"declared:java", "declared:kotlin", "declared:shell"}) {
		t.Fatalf("FULL plan: scope %s units %v", m.Scope, unitNames(m))
	}
	input = gradleInput(t, narrow, "kotlin:a.kt")
	input.RunnerProfile = ProfileCI
	m, err = Build(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, unit := range unitNames(m) {
		if strings.HasPrefix(unit, GradleUnitPrefix) {
			t.Fatalf("ci profile placed %s", unit)
		}
	}
	// CI launches only Go, so a Full selection from a shell-only change
	// still names the Gradle command as a required check.
	input = gradleInput(t, full, "shell:script/fresh.sh")
	input.RunnerProfile = ProfileCI
	if m, err = Build(input); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(m.Checks, "make gate") {
		t.Fatalf("ci profile with a Full selection: checks %v lack make gate", m.Checks)
	}
}

// GMS-V0-011: Gradle tasks with no other selected unit make the plan
// NARROWED, not NOTHING, since they run.
func TestGMSV0011GradleTasksAloneAreNarrowed(t *testing.T) {
	selection := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "owns app/src/main/res/x.png"}}
	m, err := Build(gradleInput(t, selection))
	if err != nil {
		t.Fatal(err)
	}
	if m.Scope != ScopeNarrowed || !slices.Equal(unitNames(m), []string{GradleUnitPrefix + ":app:testDebugUnitTest"}) {
		t.Fatalf("scope %s units %v", m.Scope, unitNames(m))
	}
}

// GMS-V0-012: a Gradle language whose full command a kill switch forces
// keeps that command; the module selection never shrinks it.
func TestGMSV0012ForcedFullCommandIsKept(t *testing.T) {
	declared := ParseCommands([]byte(`{"profile": "corvint-test-commands/0",
  "gradle": {"argv": ["./gradlew"], "task": "testDebugUnitTest", "languages": ["kotlin", "typescript"]},
  "languages": {"kotlin": ["make", "gate"], "typescript": ["make", "web"]}}`))
	if declared.Invalid {
		t.Fatal(declared.Unreadable)
	}
	selection := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "owns app/src/A.kt"}}
	input := Input{Declared: declared, ShardCount: 1, GoSelection: "NOTHING", Selected: []string{"kotlin:app/src/A.kt"}, Gradle: selection,
		Instances: []contract.Instance{{Runner: "jest", Root: ".", Config: "jest.config.js"}}}
	m, err := Build(input)
	if err != nil || !slices.Equal(unitNames(m), []string{GradleUnitPrefix + ":app:testDebugUnitTest"}) {
		t.Fatalf("unswitched: %v %v", err, unitNames(m))
	}
	input.KillSwitch, err = killswitch.Parse("full:jest")
	if err != nil {
		t.Fatal(err)
	}
	if m, err = Build(input); err != nil {
		t.Fatal(err)
	}
	got := unitNames(m)
	slices.Sort(got)
	if !slices.Equal(got, []string{"declared:kotlin", "declared:typescript"}) {
		t.Fatalf("switched: units %v", got)
	}
	// The verdict reports every Gradle language at the tier that runs.
	for _, runner := range input.SelectionVerdict().Runners {
		if runner.Tier != contract.TierFull {
			t.Fatalf("switched: verdict %+v", input.SelectionVerdict().Runners)
		}
	}
	if len(input.SelectionVerdict().Runners) != 2 {
		t.Fatalf("switched: verdict %+v", input.SelectionVerdict().Runners)
	}
}

// GMS-V0-011: the selection verdict reports a narrowed Gradle language at
// the file tier and a Full selection at the full tier, for every language
// the gradle member names.
func TestGMSV0011VerdictTiers(t *testing.T) {
	tiers := func(input Input) map[string]string {
		got := map[string]string{}
		for _, runner := range input.SelectionVerdict().Runners {
			got[runner.Runner] = runner.Tier
		}
		return got
	}
	narrowed := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "x"}}
	if got := tiers(gradleInput(t, narrowed, "kotlin:app/src/A.kt")); got["kotlin"] != contract.TierFile || got["java"] != contract.TierFile {
		t.Fatalf("narrowed tiers %v", got)
	}
	// A Kotlin frontier that adds the Kotlin suite runs the module tasks
	// placeGradle puts in its place, not the suite.
	unowned := gradleInput(t, narrowed)
	unowned.Unknown = []Unknown{{Reason: "LANGUAGE_FRONTIER", Detail: "kotlin:ambiguous-declaration"}}
	m, err := Build(unowned)
	if err != nil {
		t.Fatal(err)
	}
	if got := tiers(unowned); slices.Contains(unitNames(m), "declared:kotlin") || got["kotlin"] == contract.TierFull {
		t.Fatalf("frontier units %v tiers %v", unitNames(m), got)
	}
	full := &gradlemodules.Selection{Full: true, Reason: "x"}
	if got := tiers(gradleInput(t, full, "shell:script/x.sh")); got["kotlin"] != contract.TierFull || got["java"] != contract.TierFull {
		t.Fatalf("full tiers %v", got)
	}
	if got := tiers(gradleInput(t, &gradlemodules.Selection{}, "kotlin:docs/x.kt")); got["kotlin"] != "" {
		t.Fatalf("empty selection tiers %v", got)
	}
}

// GMS-V0-011: a resource no language runner owns, which a narrowed Gradle
// selection owns, runs its module's tasks instead of every test; a path the
// selection does not own still forces FULL.
func TestGMSV0011GradleOwnedUnownedPath(t *testing.T) {
	selection := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "app/src/main/res/x.png changed"}, Owned: []string{"app/src/main/res/x.png"}}
	input := gradleInput(t, selection)
	input.Unknown = []Unknown{{Reason: "UNOWNED_DIRTY_PATH", Detail: "app/src/main/res/x.png"}}
	m, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	if m.Scope != ScopeNarrowed || !slices.Equal(unitNames(m), []string{GradleUnitPrefix + ":app:testDebugUnitTest"}) {
		t.Fatalf("owned: scope %s units %v", m.Scope, unitNames(m))
	}
	input.Unknown = append(input.Unknown, Unknown{Reason: "UNOWNED_DIRTY_PATH", Detail: "docs/x.png"})
	if m, err = Build(input); err != nil || m.Scope != ScopeFull {
		t.Fatalf("unowned: scope %s err %v", m.Scope, err)
	}
	selection.Full = true
	input.Unknown = input.Unknown[:1]
	if m, err = Build(input); err != nil || m.Scope != ScopeFull {
		t.Fatalf("full selection: scope %s err %v", m.Scope, err)
	}
}

// GMS-V0-023: a new source file a narrowed Gradle selection owns by directory
// runs its module's tasks; one of another language, or one outside every
// module, still forces FULL.
func TestGMSV0023GradleOwnedNewSource(t *testing.T) {
	for name, want := range map[string]string{
		"app/src/main/kotlin/New.kt": ScopeNarrowed,
		"app/src/main/java/New.java": ScopeNarrowed,
		"app/tool/new.py":            ScopeFull,
		"other/New.kt":               ScopeFull,
	} {
		selection := &gradlemodules.Selection{Modules: []string{":app"}, Tasks: []string{":app:testDebugUnitTest"}, Why: map[string]string{":app": "changed"}, Owned: []string{"app/src/main/kotlin/New.kt", "app/src/main/java/New.java", "app/tool/new.py"}}
		input := gradleInput(t, selection)
		input.Unknown = []Unknown{{Reason: "UNINDEXED_SOURCE_PATH", Detail: name}}
		if m, err := Build(input); err != nil || m.Scope != want {
			t.Errorf("%s: scope %s err %v, want %s", name, m.Scope, err, want)
		}
		selection.Full = true
		if m, err := Build(input); err != nil || m.Scope != ScopeFull {
			t.Errorf("%s, full selection: scope %s err %v", name, m.Scope, err)
		}
	}
}
