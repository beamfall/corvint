package kotlin

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// moduleFixture writes four modules whose tests share no code: only the build
// scripts say who depends on whom.
func moduleFixture(t *testing.T, scripts map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"settings.gradle.kts":               "include(\":app\", \":core-api\", \":feature:home\", \":leaf\")\n",
		"build.gradle.kts":                  "// project(path) in a comment names nothing\nsubprojects { tasks.withType<Test>().configureEach { } }\ntasks.register(\"all\") { dependsOn(\":app:test\", \":core-api:test\", \":feature:home:test\", \":leaf:test\") }\n",
		"app/build.gradle.kts":              "",
		"core-api/build.gradle.kts":         "",
		"feature/home/build.gradle.kts":     "",
		"leaf/build.gradle.kts":             "",
		"app/src/test/kotlin/A.kt":          junit("app", "ATest", "x.X"),
		"core-api/src/test/kotlin/C.kt":     junit("core", "CTest", "x.X"),
		"feature/home/src/test/kotlin/H.kt": junit("home", "HTest", "x.X"),
		"leaf/src/test/kotlin/L.kt":         junit("leaf", "LTest", "x.X"),
	}
	for name, body := range scripts {
		files[name] = body
	}
	for name, body := range files {
		write(t, root, name, body)
	}
	return root
}

// buildScriptTests returns the tests a build script change selects. The disk
// and the immutable source must agree on every unit.
func buildScriptTests(t *testing.T, root, script string) []string {
	t.Helper()
	disk, err := affected.Build(context.Background(), root, New())
	if err != nil {
		t.Fatal(err)
	}
	fromDisk, err := New().Units(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	fromTree, err := New().UnitsSource(affected.FSSource(os.DirFS(root)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromDisk, fromTree) {
		t.Fatalf("disk units=%+v tree units=%+v", fromDisk, fromTree)
	}
	return affected.Select(disk, []string{script}).SelectedTests()
}

const (
	appTest  = "app/src/test/kotlin/A.kt"
	coreTest = "core-api/src/test/kotlin/C.kt"
	homeTest = "feature/home/src/test/kotlin/H.kt"
	leafTest = "leaf/src/test/kotlin/L.kt"
)

// KAT-V0-006: a module's build script reaches the tests of every module that
// may depend on that module, and no others.
func TestBuildScriptReachesDependentModules_KATV0006(t *testing.T) {
	every := []string{appTest, coreTest, homeTest, leafTest}
	home := func(dependency string) map[string]string {
		return map[string]string{"feature/home/build.gradle.kts": "dependencies { " + dependency + " }\n"}
	}
	for _, test := range []struct {
		name    string
		scripts map[string]string
		changed string
		want    []string
	}{
		{"direct", home(`implementation(project(":core-api"))`), "core-api", []string{coreTest, homeTest}},
		{"dependency is not a dependent", home(`implementation(project(":core-api"))`), "feature/home", []string{homeTest}},
		{"named path", home(`implementation(project(path = ":core-api", configuration = "x"))`), "core-api", []string{coreTest, homeTest}},
		{"accessor", home(`implementation(projects.coreApi)`), "core-api", []string{coreTest, homeTest}},
		{"accessor with a property", home(`implementation(projects.coreApi.dependencyProject)`), "core-api", []string{coreTest, homeTest}},
		{"target project property", home(`targetProjectPath = ":core-api"`), "core-api", []string{coreTest, homeTest}},
		{"groovy", map[string]string{"feature/home/build.gradle": "dependencies { implementation project(path: ':core-api') }\n"}, "core-api", []string{coreTest, homeTest}},
		{"transitive", map[string]string{
			"feature/home/build.gradle.kts": "dependencies { implementation(project(\":core-api\")) }\n",
			"app/build.gradle.kts":          "dependencies { implementation(projects.feature.home) }\n",
		}, "core-api", []string{appTest, coreTest, homeTest}},
		{"leaf", map[string]string{
			"app/build.gradle.kts": "extensions.configure(Android::class) { }\ndependencies { implementation(project(\":core-api\")) }\n",
		}, "app", []string{appTest}},
		{"unnamed module stays narrow beside a shared block", map[string]string{
			"build.gradle.kts": "subprojects { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "leaf", []string{leafTest}},
		{"computed path", home(`implementation(project(":core" + suffix))`), "leaf", every},
		{"templated path", home(`implementation(project(":$name"))`), "leaf", every},
		{"variable path", home(`listOf(":core-api").forEach { implementation(project(it)) }`), "leaf", every},
		{"path with no directory", home(`implementation(project(":elsewhere"))`), "leaf", every},
		{"unknown accessor", home(`implementation(projects.elsewhere)`), "leaf", every},
		{"shared block", map[string]string{
			"build.gradle.kts": "subprojects { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"target project property in a shared block", map[string]string{
			"build.gradle.kts": "subprojects { targetProjectPath = \":core-api\" }\n",
		}, "core-api", every},
		{"target project property in a convention plugin", map[string]string{
			"build-logic/src/main/kotlin/Feature.kt": "fun apply(target: TestExtension) { target.targetProjectPath = \":core-api\" }\n",
		}, "core-api", every},
		{"task path in a shared block", map[string]string{
			"build.gradle.kts": "subprojects { tasks.named(\"check\") { dependsOn(\":core-api:test\") } }\n",
		}, "core-api", []string{coreTest}},
		{"sibling configured from the root", map[string]string{
			"build.gradle.kts": "project(\":app\") { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"sibling configured on the next line", map[string]string{
			"build.gradle.kts": "project(\":app\")\n    .dependencies { add(\"api\", project(\":core-api\")) }\n",
		}, "core-api", every},
		{"sibling block on the next line", map[string]string{
			"build.gradle.kts": "project(\":app\")\n{ dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"optional sibling configured from the root", map[string]string{
			"build.gradle.kts": "findProject(\":app\")?.dependencies?.add(\"api\", project(\":core-api\"))\n",
		}, "core-api", every},
		{"sibling assigned on the next line", map[string]string{
			"build.gradle.kts": "val app =\n    project(\":app\")\napp.dependencies.add(\"api\", project(\":core-api\"))\n",
		}, "core-api", every},
		{"sibling configured through its accessor", map[string]string{
			"build.gradle.kts": "projects\n    .app\n    .dependencyProject\n    .dependencies.add(\"api\", projects.coreApi)\n",
		}, "core-api", every},
		{"sibling accessor as a receiver", map[string]string{
			"build.gradle.kts": "with(projects.app.dependencyProject) { dependencies.add(\"api\", projects.coreApi) }\n",
		}, "core-api", every},
		{"sibling as a receiver", map[string]string{
			"build.gradle.kts": "with(project(\":app\")) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"sibling as a receiver after a space", map[string]string{
			"build.gradle.kts": "with (project(\":app\")) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"sibling of the root as a receiver", map[string]string{
			"build.gradle.kts": "with(rootProject.project(\":app\")) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"parenthesized sibling as a receiver", map[string]string{
			"build.gradle.kts": "with ((project(\":app\"))) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"parenthesized sibling after a condition", map[string]string{
			"build.gradle.kts": "if (file(\"a)\").exists()) (project(\":app\")).apply { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"parenthesized sibling after else", map[string]string{
			"build.gradle.kts": "if (offline) println() else (project(\":app\")).apply { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"typed configuration of a sibling", map[string]string{
			"build.gradle.kts": "configure<Project>(project(\":app\")) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"typed configuration after a space", map[string]string{
			"build.gradle.kts": "configure<Project> (project(\":app\")) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"typed configuration of a project set", map[string]string{
			"build.gradle.kts": "configure<Project>(subprojects) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"dependency block on a quoted configuration stays narrow", home("\"implementation\"(project(\":core-api\")) { isTransitive = false }"), "core-api", []string{coreTest, homeTest}},
		{"dependency block on a backticked configuration stays narrow", home("`implementation`(project(\":core-api\")) { isTransitive = false }"), "core-api", []string{coreTest, homeTest}},
		{"dependency block on an indexed configuration stays narrow", home("configurations[\"api\"](project(\":core-api\")) { isTransitive = false }"), "core-api", []string{coreTest, homeTest}},
		{"dependency block on a looked-up configuration stays narrow", home("configurations.getByName(\"api\")(project(\":core-api\")) { isTransitive = false }"), "core-api", []string{coreTest, homeTest}},
		{"scoped typed extension stays narrow", map[string]string{
			"feature/home/build.gradle.kts": "with(extensions) { configure<Android>(\"android\") { } }\ndependencies { implementation(project(\":core-api\")) }\n",
		}, "core-api", []string{coreTest, homeTest}},
		{"typed extension stays narrow", map[string]string{
			"app/build.gradle.kts": "configure<Android> { }\nextensions.configure<Android>(\"android\") { }\ndependencies { implementation((rootProject.project(\":core-api\"))) }\n",
		}, "app", []string{appTest}},
		{"listed projects configured", map[string]string{
			"build.gradle.kts": "configure(listOf(project(\":app\"))) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"listed projects configured after a space", map[string]string{
			"build.gradle.kts": "configure (listOf(project(\":app\"))) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"project set configured after a space", map[string]string{
			"build.gradle.kts": "configure (subprojects) { dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"shared block on the next line", map[string]string{
			"build.gradle.kts": "subprojects\n{ dependencies { add(\"api\", project(\":core-api\")) } }\n",
		}, "core-api", every},
		{"convention plugin", map[string]string{
			"build-logic/src/main/kotlin/Feature.kt": "fun apply(target: Project) = target.dependencies.add(\"api\", target.project(\":core-api\"))\n",
		}, "core-api", every},
		{"groovy convention script", map[string]string{"gradle/shared.gradle": "dependencies { api project(':core-api') }\n"}, "core-api", every},
		{"depends on every project", home(`rootProject.subprojects.forEach { kover(it) }`), "leaf", []string{homeTest, leafTest}},
		{"remapped project directory", map[string]string{
			"settings.gradle.kts": "include(\":home\")\nproject(\":home\").projectDir = file(\"feature/home\")\n",
		}, "leaf", every},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := moduleFixture(t, test.scripts)
			if got := buildScriptTests(t, root, test.changed+"/build.gradle.kts"); !equal(got, test.want) {
				t.Fatalf("selected=%v want=%v", got, test.want)
			}
		})
	}
}

// KAT-V0-006: a nested build's project paths start at its own settings script.
func TestBuildScriptDependentsResolveInANestedBuild_KATV0006(t *testing.T) {
	root := moduleFixture(t, map[string]string{
		"mobile/settings.gradle.kts":      "include(\":app\", \":kit\")\n",
		"mobile/app/build.gradle.kts":     "dependencies { implementation(project(\":kit\")) }\n",
		"mobile/kit/build.gradle.kts":     "",
		"mobile/app/src/test/kotlin/M.kt": junit("mobile", "MTest", "x.X"),
	})
	if got, want := buildScriptTests(t, root, "mobile/kit/build.gradle.kts"), []string{"mobile/app/src/test/kotlin/M.kt"}; !equal(got, want) {
		t.Fatalf("selected=%v want=%v", got, want)
	}
}
