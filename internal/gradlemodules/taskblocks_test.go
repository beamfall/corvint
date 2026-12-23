// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// GMS-V0-004: Kotlin reads a name in a task's block as a member of the task's
// type before a val of the script, so a val used in the block of a type this
// reader does not list selects Full (V1-5825).
func TestGMSV0004TaskTypeMemberHidesValue(t *testing.T) {
	run := func(app string, known ...string) Selection {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(app + "\n")}
		cfg := config()
		cfg.KnownNames = known
		return Select(files, cfg, []string{"core/src/main/kotlin/Core.kt"}, nil)
	}
	const gen, dir = `val gen = "clean"` + "\n", `val fixtures = file("src/test/data")` + "\n"
	const depends, reads = ` { dependsOn(gen) }`, ` { inputs.dir(fixtures) }`
	unlisted := []string{
		gen + `tasks.register<Report>("x")` + depends,
		gen + `tasks.register("x", Report::class)` + depends,
		gen + `tasks.register("x", Report::class.java)` + depends,
		gen + `tasks.withType<Report>().configureEach` + depends,
		gen + `tasks.withType(Report::class).configureEach` + depends,
		gen + `tasks.withType<com.example.Test>().configureEach` + depends,
		gen + `tasks.withType<Test>().withType<Report>().configureEach` + depends,
		gen + `val x by tasks.registering(Report::class)` + depends,
		gen + `tasks.register<Report>("x") { doLast { logger.lifecycle("$gen") } }`,
		"import com.example.Test\n" + gen + `tasks.withType<Test>().configureEach` + depends,
		"import com.example.*\n" + gen + `tasks.withType<Test>().configureEach` + depends,
		"import com.example.Probe as Test\n" + gen + `tasks.withType<Test>().configureEach` + depends,
		"abstract class Copy : DefaultTask()\n" + gen + `tasks.withType<Copy>().configureEach` + depends,
		dir + `tasks.register<Report>("x")` + reads,
		dir + `tasks.register<Report>("x").configure` + reads,
		dir + `val x = tasks.register<Report>("x")` + "\n" + `x.configure` + reads,
		dir + `val x = tasks.register<Report>("x")` + "\n" + `val y = x` + "\n" + `y.configure` + reads,
		dir + `val x by tasks.registering(Report::class)` + "\n" + `x` + reads,
		dir + `tasks.compileKotlin` + reads,
		dir + `tasks { register<Report>("x")` + reads + ` }`,
		dir + `(tasks.getByName("x") as Report).apply` + reads,
		dir + `(tasks["x"] as Report).apply` + reads,
		dir + `with(tasks.getByName<Report>("x"))` + reads,
		dir + `task<Report>("x")` + reads,
		// A listed type whose own member has the val's name.
		`val workingDir = file("src/test/data")` + "\n" + `tasks.register<Exec>("x") { inputs.dir(workingDir) }`,
		`val publication = "clean"` + "\n" + `tasks.withType<AbstractPublishToMaven>().configureEach { dependsOn(publication) }`,
	}
	for _, app := range unlisted {
		if got := run(app); !got.Full {
			t.Errorf("%s narrowed: %+v", app, got)
		}
	}
	for _, app := range []string{
		gen + `tasks.register("x")` + depends,
		gen + `tasks.named("x")` + depends,
		gen + `tasks.register<Exec>("x")` + depends,
		gen + `tasks.withType<Test>().configureEach` + depends,
		gen + `tasks.withType(Test::class).configureEach` + depends,
		gen + `tasks.withType<org.gradle.api.tasks.testing.Test>().configureEach` + depends,
		"import org.gradle.api.tasks.testing.Test\n" + gen + `tasks.withType<Test>().configureEach` + depends,
		// A cast to the type is no import of another one.
		gen + `tasks.withType<Test>().configureEach { doFirst { val t = this as Test` + "\n" + `} ; dependsOn(gen) }`,
		gen + `tasks.withType<PublishToMavenRepository>().configureEach` + depends,
		dir + `tasks.withType<Test>().configureEach` + reads,
		dir + `val x = tasks.register<Copy>("x")` + "\n" + `x.configure` + reads,
		gen + `tasks.register<Report>("x") { description = "clean" }`,
		`tasks.register<Report>("x") { val gen = "clean"; dependsOn("clean") }`,
	} {
		if got := run(app); got.Full || slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("%s: %+v", app, got)
		}
	}
	vouched := gen + `tasks.register<Report>("x")` + depends
	if got := run(vouched, "Report"); got.Full {
		t.Errorf("a vouched type selected Full: %s", got.Reason)
	}
	if got := run(vouched, "gen"); !got.Full || !strings.Contains(got.Reason, `(Report)`) {
		t.Errorf("a vouched val stood for its type: %+v", got)
	}
}
