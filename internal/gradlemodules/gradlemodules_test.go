// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func fixture() fstest.MapFS {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	return fstest.MapFS{
		"settings.gradle.kts": file(`rootProject.name = "fixture"
// include(":commented")
include(":core")
include(":app", ":feature-x")
include(":bench")
`),
		"build.gradle.kts":               file(`plugins { }`),
		"gradle/libs.versions.toml":      file(`[versions]`),
		"core/build.gradle.kts":          file(`plugins { id("com.android.library") }`),
		"core/src/main/kotlin/Core.kt":   file(`class Core`),
		"app/build.gradle.kts":           file("dependencies {\n implementation(project(\":core\"))\n}\nkotlin.directories.add(rootProject.file(\"shared/src/main/kotlin\").path)\n"),
		"feature-x/build.gradle.kts":     file(`dependencies { implementation(libs.x) }`),
		"bench/build.gradle.kts":         file(`dependencies { implementation(projects.app) }`),
		"shared/src/main/kotlin/S.kt":    file(`class S`),
		"docs/README.md":                 file(`docs`),
		"feature-x/src/main/kotlin/X.kt": file(`class X`),
	}
}

func config() Config {
	return Config{
		Argv:      []string{"./gradlew", "--console=plain"},
		Task:      "testDebugUnitTest",
		Languages: []string{"kotlin", "java"},
		Modules:   map[string][]string{":bench": {}},
		Ignore:    []string{"docs/**", "**/*.md"},
		// Names the fixtures use and do not declare, so that a test meets
		// the check it is about and not the one for unknown names.
		KnownNames: []string{"FixtureInput", "bad", "doc", "f", "fixtureHome", "keystorePath", "names", "others", "p", "reason", "settingsObject", "shipped", "uiCheckout"},
	}
}

// GMS-V0-006, GMS-V0-007: a :core change runs :core and every module that
// depends on it, never the unrelated :feature-x.
func TestGMSV0007CoreChangeSelectsDependents(t *testing.T) {
	got := Select(fixture(), config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
	if got.Full {
		t.Fatalf("Full = true (%s)", got.Reason)
	}
	if want := []string{":app", ":bench", ":core"}; !slices.Equal(got.Modules, want) {
		t.Fatalf("Modules = %v, want %v", got.Modules, want)
	}
	if want := []string{":app:testDebugUnitTest", ":core:testDebugUnitTest"}; !slices.Equal(got.Tasks, want) {
		t.Fatalf("Tasks = %v, want %v", got.Tasks, want)
	}
	if got.Why[":app"] != "depends on :core" || got.Why[":bench"] != "depends on :app" {
		t.Fatalf("Why = %v", got.Why)
	}
}

// GMS-V0-006: a leaf change runs only its own module.
func TestGMSV0006LeafChangeSelectsOnlyItself(t *testing.T) {
	got := Select(fixture(), config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil)
	if got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Fatalf("got %+v", got)
	}
}

// GMS-V0-005: root configuration, version catalogs and build logic run
// everything.
func TestGMSV0005BuildConfigurationIsFull(t *testing.T) {
	for _, name := range []string{
		"gradle/libs.versions.toml", "settings.gradle.kts", "build.gradle.kts", "gradle.properties",
		"build-logic/src/main/kotlin/Conv.kt", "buildSrc/build.gradle.kts", "gradle/wrapper/gradle-wrapper.properties",
	} {
		if got := Select(fixture(), config(), []string{"core/src/main/kotlin/Core.kt", name}, nil); !got.Full {
			t.Errorf("%s: Full = false, want true", name)
		}
	}
}

// GMS-V0-008: a directory a module's build file reads through
// rootProject.file belongs to that module.
func TestGMSV0008SharedSourceDirectory(t *testing.T) {
	got := Select(fixture(), config(), []string{"shared/src/main/kotlin/S.kt"}, nil)
	if got.Full || !slices.Equal(got.Modules, []string{":app", ":bench"}) {
		t.Fatalf("got %+v", got)
	}
}

// GMS-V0-009: an ignored path selects nothing; any other unowned path is
// Full.
func TestGMSV0009UnownedPathsFailClosed(t *testing.T) {
	if got := Select(fixture(), config(), []string{"docs/README.md", "core/NOTES.md"}, nil); got.Full || len(got.Tasks) != 0 {
		t.Fatalf("ignored paths: got %+v", got)
	}
	got := Select(fixture(), config(), []string{"script/run.sh"}, nil)
	if !got.Full || !strings.Contains(got.Reason, "owned by no Gradle module") {
		t.Fatalf("unowned path: got %+v", got)
	}
}

// GMS-V0-010: a module declared with no tasks is selected but runs nothing;
// Always tasks run once with any non-empty selection.
func TestGMSV0010TestlessModulesAndAlways(t *testing.T) {
	cfg := config()
	cfg.Always = []string{":app:lintDebug"}
	got := Select(fixture(), cfg, []string{"bench/src/B.kt"}, nil)
	if got.Full || !slices.Equal(got.Modules, []string{":bench"}) || !slices.Equal(got.Tasks, []string{":app:lintDebug"}) {
		t.Fatalf("got %+v", got)
	}
	if got := Select(fixture(), cfg, []string{"docs/README.md"}, nil); len(got.Tasks) != 0 {
		t.Fatalf("empty selection ran Always: %+v", got)
	}
}

// GMS-V0-003, GMS-V0-004: anything the text model cannot read exactly is
// Full.
func TestGMSV0004UnmodelledSettingsFailClosed(t *testing.T) {
	cases := map[string]func(fstest.MapFS){
		"dynamic include": func(f fstest.MapFS) {
			f["settings.gradle.kts"] = &fstest.MapFile{Data: []byte(`listOf("a").forEach { include(":$it") }`)}
		},
		"projectDir remap": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "project(\":core\").projectDir = file(\"x\")\n"...)
		},
		"no settings": func(f fstest.MapFS) { delete(f, "settings.gradle.kts") },
		"absolute settings read": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "dependencyResolutionManagement { versionCatalogs { create(\"x\") { from(files(\"/work/repo/core/catalog.toml\")) } } }\n"...)
		},
		"absolute included build": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "includeBuild(\"/work/repo/core\")\n"...)
		},
		"unknown project": func(f fstest.MapFS) {
			f["core/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`dependencies { api(project(":gone")) }`)}
		},
		"computed project": func(f fstest.MapFS) {
			f["core/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`dependencies { api(project(name)) }`)}
		},
		"unknown accessor": func(f fstest.MapFS) {
			f["core/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`dependencies { api(projects.gone) }`)}
		},
		"subprojects": func(f fstest.MapFS) { f["core/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`subprojects { }`)} },
		"oversized":   func(f fstest.MapFS) { f["core/build.gradle.kts"] = &fstest.MapFile{Data: make([]byte, MaxFileBytes+1)} },
		"setProjectDir": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "project(\":core\").setProjectDir(file(\"x\"))\n"...)
		},
		"settings hook": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "gradle.beforeProject { }\n"...)
		},
		"root project wiring": func(f fstest.MapFS) {
			f["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`subprojects { dependencies { add("testImplementation", project(":core")) } }`)}
		},
		"module without build file": func(f fstest.MapFS) { delete(f, "core/build.gradle.kts") },
		"applied script": func(f fstest.MapFS) {
			f["app/build.gradle.kts"].Data = append(f["app/build.gradle.kts"].Data, "apply(from = \"../shared/deps.gradle\")\n"...)
		},
		"implicit parent build file": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "include(\":libs:y\")\n"...)
			f["libs/y/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`plugins { }`)}
			f["libs/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`plugins { }`)}
		},
		"computed project suffix": func(f fstest.MapFS) {
			f["app/build.gradle.kts"].Data = append(f["app/build.gradle.kts"].Data, "dependencies { api(project(\":core\" + \"-extra\")) }\n"...)
		},
		"computed root path": func(f fstest.MapFS) {
			f["app/build.gradle.kts"].Data = append(f["app/build.gradle.kts"].Data, "val s = rootProject.file(sharedPath)\n"...)
		},
		"escaping root path": func(f fstest.MapFS) {
			f["app/build.gradle.kts"].Data = append(f["app/build.gradle.kts"].Data, "val s = rootProject.file(\"../outside\")\n"...)
		},
		"included build": func(f fstest.MapFS) {
			f["settings.gradle.kts"].Data = append(f["settings.gradle.kts"].Data, "includeBuild(\"tools/plugin\")\n"...)
		},
	}
	for name, mutate := range cases {
		files := fixture()
		mutate(files)
		changed := "core/src/main/kotlin/Core.kt"
		if name == "included build" {
			changed = "tools/plugin/src/P.kt"
		}
		if got := Select(files, config(), []string{changed}, nil); !got.Full {
			t.Errorf("%s: Full = false, want true (%+v)", name, got)
		}
	}
}

// GMS-V0-002: an invalid declaration is Full, never a guess.
func TestGMSV0002InvalidConfigIsFull(t *testing.T) {
	for name, mutate := range map[string]func(*Config){
		"empty argv":     func(c *Config) { c.Argv = nil },
		"bad task":       func(c *Config) { c.Task = "test; rm" },
		"no languages":   func(c *Config) { c.Languages = nil },
		"go language":    func(c *Config) { c.Languages = []string{"go"} },
		"bad module":     func(c *Config) { c.Modules = map[string][]string{"core": nil} },
		"bad always":     func(c *Config) { c.Always = []string{"--init-script=x"} },
		"escaping glob":  func(c *Config) { c.Ignore = []string{"../x"} },
		"unknown module": func(c *Config) { c.Modules = map[string][]string{":gone": {}} },
		"unknown reader": func(c *Config) { c.Reads = map[string][]string{":gone": {"shared"}} },
		"escaping read":  func(c *Config) { c.Reads = map[string][]string{":core": {"../x"}} },
	} {
		cfg := config()
		mutate(&cfg)
		if got := Select(fixture(), cfg, []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full {
			t.Errorf("%s: Full = false, want true", name)
		}
	}
}

// One change set must plan to one reason: the reason is part of the plan
// shards compare, so map order must not choose it.
func TestGMSV0004FallbackReasonIsStable(t *testing.T) {
	missing, invalid := map[string][]string{}, map[string][]string{}
	for _, name := range []string{"z1", "z2", "z3", "z4", "z5", "a1"} {
		missing[":"+name], invalid[name] = nil, nil
	}
	for name, tc := range map[string]struct {
		mutate func(*Config)
		want   string
	}{
		"missing module": {func(c *Config) { c.Modules = missing }, "gradle.modules names :a1, which the settings do not include"},
		"invalid module": {func(c *Config) { c.Modules = invalid }, `gradle.modules has an invalid project path "a1"`},
		"invalid read":   {func(c *Config) { c.Reads = invalid }, `gradle.reads has an invalid project path "a1"`},
		"invalid vouch":  {func(c *Config) { c.ComputedReads = invalid }, `gradle.computedReads has an invalid project path "a1"`},
	} {
		cfg := config()
		tc.mutate(&cfg)
		for range 20 {
			if got := Select(fixture(), cfg, []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || got.Reason != tc.want {
				t.Errorf("%s: Select = %+v, want Full with %q", name, got, tc.want)
				break
			}
		}
	}
	files := fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val z = file(\"core/z\")\nval m = file(\"core/m\")\nval a = file(\"core/a\")\nval q = listOf(z.parentFile, m.parentFile, a.parentFile)\n"...)
	for range 20 {
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "the path a holds") {
			t.Fatalf("saved settings paths: Select = %+v, want Full naming a", got)
		}
	}
}

// GMS-V0-008: a declared run-time read selects the reading module and its
// dependents when the read path changes.
func TestGMSV0008DeclaredReads(t *testing.T) {
	cfg := config()
	cfg.Reads = map[string][]string{":feature-x": {"core/src/test/"}}
	files := fixture()
	files["core/src/test/fixture.json"] = &fstest.MapFile{Data: []byte(`{}`)}
	got := Select(files, cfg, []string{"core/src/test/fixture.json"}, nil)
	if got.Full || !slices.Contains(got.Modules, ":feature-x") || !slices.Contains(got.Modules, ":core") {
		t.Fatalf("Select = %+v, want :core and the declared reader :feature-x", got)
	}
}

// GMS-V0-013: a test file another selector chose keeps its module; an
// unowned one is Full.
func TestGMSV0013ObservedTestsKeepTheirModule(t *testing.T) {
	got := Select(fixture(), config(), []string{"docs/README.md"}, []string{"feature-x/src/test/kotlin/XTest.kt"})
	if got.Full || !slices.Equal(got.Modules, []string{":feature-x"}) {
		t.Fatalf("Select = %+v, want :feature-x from the observed test", got)
	}
	if got := Select(fixture(), config(), nil, []string{"elsewhere/T.kt"}); !got.Full {
		t.Fatalf("unowned observed test: Full = false (%+v)", got)
	}
}

func TestAccessorName(t *testing.T) {
	for in, want := range map[string]string{":decoder-ffmpeg": "decoderFfmpeg", ":a:b_c": "a.bC", ":app": "app"} {
		if got := accessorName(in); got != want {
			t.Errorf("accessorName(%q) = %q, want %q", in, got, want)
		}
	}
}

// GMS-V0-004: every include call counts, not only one that starts a line;
// a dropped include would lose that module's dependencies.
func TestGMSV0004InlineIncludes(t *testing.T) {
	files := fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\"); include(\":app\")\ninclude(\":feature-x\", \":bench\")\n")}
	got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
	if want := []string{":app:testDebugUnitTest", ":core:testDebugUnitTest"}; got.Full || !slices.Equal(got.Tasks, want) {
		t.Fatalf("got %+v, want tasks %v", got, want)
	}
}

// GMS-V0-004: read through os.Root, as corvint test does, a build file that
// links outside the checkout is refused rather than followed.
func TestGMSV0004SymlinkOutsideCheckout(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{
		"settings.gradle.kts":      `include(":app")`,
		"app/src/main/kotlin/A.kt": `class A`,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(outside, "build.gradle.kts")
	if err := os.WriteFile(target, []byte(`plugins { }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "app", "build.gradle.kts")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	checkout, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer checkout.Close()
	if got := Select(checkout.FS(), config(), []string{"app/src/main/kotlin/A.kt"}, nil); !got.Full {
		t.Fatalf("Full = false through an escaping link: %+v", got)
	}
}

// GMS-V0-004: a computed root read selects Full unless the project vouches
// for that exact argument in gradle.computedReads for that module.
func TestGMSV0004VouchedComputedRead(t *testing.T) {
	files := fixture()
	files["app/build.gradle.kts"].Data = append(files["app/build.gradle.kts"].Data, "storeFile = rootProject.file(keystorePath!!)\n"...)
	changed := []string{"feature-x/src/main/kotlin/X.kt"}
	if got := Select(files, config(), changed, nil); !got.Full {
		t.Fatalf("unvouched computed read: %+v", got)
	}
	vouched := config()
	vouched.ComputedReads = map[string][]string{":app": {"keystorePath!!"}}
	if got := Select(files, vouched, changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Fatalf("vouched computed read: %+v", got)
	}
	vouched.ComputedReads = map[string][]string{":core": {"keystorePath!!"}}
	if got := Select(files, vouched, changed, nil); !got.Full {
		t.Fatalf("another module's vouch applied to :app: %+v", got)
	}
	vouched.ComputedReads = map[string][]string{":gone": {"keystorePath!!"}}
	if got := Select(files, vouched, changed, nil); !got.Full {
		t.Fatalf("vouch for an unincluded module: %+v", got)
	}
	vouched.ComputedReads = map[string][]string{":app": {"f(x)"}}
	if got := Select(files, vouched, changed, nil); !got.Full {
		t.Fatalf("invalid vouched argument: %+v", got)
	}
	// The root project ":" vouches for a lookup key the root build reads a
	// path from, such as a sibling checkout outside the repository.
	files = fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte("val explicit = providers.environmentVariable(\"CORE_REPO\").filter { it.isNotBlank() }\nval forTests = explicit.map { layout.projectDirectory.asFile.resolve(it).absolutePath }\n")}
	if got := Select(files, config(), changed, nil); !got.Full {
		t.Fatalf("unvouched root lookup: %+v", got)
	}
	vouched.ComputedReads = map[string][]string{":app": {`"CORE_REPO"`}}
	if got := Select(files, vouched, changed, nil); !got.Full {
		t.Fatalf("a module's vouch applied to the root build: %+v", got)
	}
	vouched.ComputedReads = map[string][]string{":": {`"CORE_REPO"`}}
	if got := Select(files, vouched, changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Fatalf("vouched root lookup: %+v", got)
	}
}

// GMS-V0-004: a comment marker inside a string is text, so the code after it
// still counts; an unterminated string or block comment selects Full.
func TestGMSV0004CommentsInStrings(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	changed := []string{"core/src/main/kotlin/Core.kt"}
	files := fixture()
	files["feature-x/build.gradle.kts"] = file(`val url = "https://repo"; val glob = "**/*.kt"; dependencies { implementation(project(":core")) }` + "\n/* outer /* nested */ still a comment: project(\":gone\") */\n")
	got := Select(files, config(), changed, nil)
	if got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a URL in a string erased a dependency: %+v", got)
	}
	// An escaped quote does not end a string, so the call after it counts.
	files = fixture()
	files["feature-x/build.gradle.kts"] = file("val label = \"it\\\"s\"\ndependencies { implementation(project(\":core\")) }\n")
	if got := Select(files, config(), changed, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("an escaped quote erased a dependency: %+v", got)
	}
	// A plain raw string is one string, comment marker and all.
	files = fixture()
	files["feature-x/build.gradle.kts"] = file("val glob = \"\"\"src/*\"\"\"\ndependencies { implementation(project(\":core\")) }\n/* tail */\n")
	if got := Select(files, config(), changed, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a raw string erased a dependency: %+v", got)
	}
	for name, text := range map[string]string{
		"unterminated block":  "dependencies { }\n/* project(\":core\")\n",
		"unterminated string": "val x = \"open\ndependencies { }\n",
	} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = file(text)
		if got := Select(files, config(), changed, nil); !got.Full {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	// A raw string holding a quote or a backslash does not end or escape as
	// a plain one does, so it selects Full.
	for name, text := range map[string]string{
		"raw quote":     "val x = \"\"\"a \"b\" c\"\"\"\ndependencies { implementation(project(\":core\")) }\n",
		"raw backslash": "val x = \"\"\"a\\\"\"\"\ndependencies { implementation(project(\":core\")) }\n",
		"raw end quote": "val x = \"\"\"a\"\"\"\"\ndependencies { implementation(project(\":core\")) }\n",
	} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = file(text)
		if got := Select(files, config(), changed, nil); !got.Full || !strings.Contains(got.Reason, "string or comment") {
			t.Fatalf("%s: %+v", name, got)
		}
	}
}

// GMS-V0-008: every quoted argument of file, files, srcDir and srcDirs is a
// read, not only the first.
func TestGMSV0008LaterSharedArguments(t *testing.T) {
	files := fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`sourceSets { test { resources.srcDirs("src/test/resources", "../shared/fixtures") } }`)}
	files["shared/fixtures/a.json"] = &fstest.MapFile{Data: []byte(`{}`)}
	got := Select(files, config(), []string{"shared/fixtures/a.json"}, nil)
	if got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a later srcDirs argument was not a read: %+v", got)
	}
}

// GMS-V0-008: the root build file can hand a path inside one module to
// every module; a change there selects every module, not only the owner.
func TestGMSV0008RootBuildSharedPath(t *testing.T) {
	files := fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`subprojects { sourceSets { test { resources.srcDir(rootProject.file("core/fixtures")) } } }`)}
	files["core/fixtures/a.json"] = &fstest.MapFile{Data: []byte(`{}`)}
	got := Select(files, config(), []string{"core/fixtures/a.json"}, nil)
	for _, task := range []string{":app:testDebugUnitTest", ":core:testDebugUnitTest", ":feature-x:testDebugUnitTest"} {
		if got.Full || !slices.Contains(got.Tasks, task) {
			t.Fatalf("a root-shared path did not select %s: %+v", task, got)
		}
	}
	// A root read of a directory that holds modules is read by every module.
	nested := fstest.MapFS{
		"settings.gradle.kts":        {Data: []byte(`include(":libs:core", ":libs:app", ":bench")`)},
		"build.gradle.kts":           {Data: []byte(`subprojects { sourceSets { test { resources.srcDir(rootProject.file("libs")) } } }`)},
		"libs/core/build.gradle.kts": {Data: []byte(`plugins { }`)},
		"libs/app/build.gradle.kts":  {Data: []byte(`plugins { }`)},
		"bench/build.gradle.kts":     {Data: []byte(`plugins { }`)},
		"libs/core/fixtures/a.json":  {Data: []byte(`{}`)},
	}
	got = Select(nested, config(), []string{"libs/core/fixtures/a.json"}, nil)
	if got.Full || !slices.Contains(got.Tasks, ":libs:app:testDebugUnitTest") {
		t.Fatalf("a root read of a module ancestor did not select :libs:app: %+v", got)
	}
	// A root read of the whole checkout is not modelled.
	whole := fixture()
	whole["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`subprojects { sourceSets { test { resources.srcDir(rootProject.file(".")) } } }`)}
	if got := Select(whole, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "whole checkout") {
		t.Fatalf("a root read of the whole checkout was modelled: %+v", got)
	}
	// Another :core path still selects only :core and its dependents.
	got = Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
	if got.Full || slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("an unshared :core path selected :feature-x: %+v", got)
	}
	// A relative read in a block that configures other projects resolves
	// against each of them, so app/fixtures/data, under :app:fixtures, is
	// read by :app: not modelled.
	for name, build := range map[string]string{
		"anchored":      `subprojects { sourceSets { test { resources.srcDir(rootProject.file("app/fixtures/data")) } } }`,
		"subprojects":   `subprojects { sourceSets { test { resources.srcDir("fixtures/data") } } }`,
		"allprojects":   `allprojects { sourceSets { test { resources.srcDir(file("fixtures/data")) } } }`,
		"project block": `project(":app") { sourceSets { test { resources.srcDir("fixtures/data") } } }`,
		"configure":     `configure(subprojects) { sourceSets { test { resources.srcDir("fixtures/data") } } }`,
	} {
		nested := fstest.MapFS{
			"settings.gradle.kts":           {Data: []byte(`include(":app", ":app:fixtures", ":bench")`)},
			"bench/build.gradle.kts":        {Data: []byte(`plugins { }`)},
			"build.gradle.kts":              {Data: []byte(build)},
			"app/build.gradle.kts":          {Data: []byte(`plugins { }`)},
			"app/fixtures/build.gradle.kts": {Data: []byte(`plugins { }`)},
			"app/fixtures/data/a.json":      {Data: []byte(`{}`)},
		}
		got := Select(nested, config(), []string{"app/fixtures/data/a.json"}, nil)
		if name == "anchored" {
			if got.Full || !slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
				t.Fatalf("an anchored root read did not select :app: %+v", got)
			}
			continue
		}
		if !got.Full || !strings.Contains(got.Reason, "relative to each project") && name != "project block" {
			t.Fatalf("%s: a project-relative root read narrowed: %+v", name, got)
		}
	}
	// A root read outside every module that links into one names that
	// module's files.
	for name, linked := range map[string]bool{"plain": false, "linked": true} {
		files := fixture()
		files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`subprojects { sourceSets { test { resources.srcDir(rootProject.file("data")) } } }`)}
		if linked {
			files["data"] = &fstest.MapFile{Data: []byte("core/src"), Mode: fs.ModeSymlink}
		}
		got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
		if got.Full != linked || linked && !strings.Contains(got.Reason, "through the link data") {
			t.Fatalf("%s: a root read outside every module: %+v", name, got)
		}
	}
	// A project named in message text is not a reference; one in a
	// template is.
	for name, text := range map[string]string{
		"description": `description = "Uses projects.core and project(:core)"`,
		"template":    `description = "${projects.core.path}"`,
	} {
		messages := fixture()
		messages["build.gradle.kts"] = &fstest.MapFile{Data: []byte(text)}
		messages["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(`logger.info("see projects.core or project(\":core\")")`)}
		got := Select(messages, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
		if got.Full != (name == "template") {
			t.Fatalf("%s: project text in a string: %+v", name, got)
		}
	}
}

// GMS-V0-008: a relative read is found whatever carries it, a list
// assignment included.
func TestGMSV0008RelativeReadCarriers(t *testing.T) {
	for name, build := range map[string]string{
		"call":            `sourceSets { test { resources.srcDir("../shared/fixtures") } }`,
		"files":           `dependencies { testImplementation(files("../shared/fixtures/lib.jar")) }`,
		"list assignment": `sourceSets { test { resources.srcDirs = listOf("src/test/resources", "../shared/fixtures") } }`,
		"kotlin plus":     `sourceSets { test { resources.srcDirs += listOf("../shared/fixtures") } }`,
	} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		files["shared/fixtures/lib.jar"] = &fstest.MapFile{Data: []byte(`x`)}
		got := Select(files, config(), []string{"shared/fixtures/lib.jar"}, nil)
		if got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
			t.Errorf("%s: the read was not modelled: %+v", name, got)
		}
	}
}

// GMS-V0-004: a relative literal joined to more text names another path
// than the literal, so the selection is Full.
func TestGMSV0004JoinedRelativePath(t *testing.T) {
	for name, build := range map[string]string{
		"plus after":  `sourceSets { test { resources.srcDir("../core" + "-fixtures") } }`,
		"plus before": `sourceSets { test { resources.srcDir(base + "../core") } }`,
		"method":      `sourceSets { test { resources.srcDir("../core".plus(suffix)) } }`,
	} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); !got.Full {
			t.Errorf("%s: a joined path was modelled: %+v", name, got)
		}
	}
}

// GMS-V0-004: a computed path in the root build file could name any
// module's files, so the selection is Full.
func TestGMSV0004ComputedRootBuildPath(t *testing.T) {
	for name, build := range map[string]string{
		"joined literal":   `subprojects { sourceSets { test { resources.srcDir(rootProject.file("core" + "/fixtures")) } } }`,
		"template":         `subprojects { sourceSets { test { resources.srcDir(rootProject.file("core/${name}")) } } }`,
		"variable":         `val shared = "core/fixtures"` + "\n" + `subprojects { sourceSets { test { resources.srcDir(rootProject.file(shared)) } } }`,
		"rootDir.resolve":  `subprojects { sourceSets { test { resources.srcDir(rootDir.resolve(name)) } } }`,
		"assigned list":    `subprojects { sourceSets { test { resources.srcDirs = listOf("$rootDir/core/fixtures") } } }`,
		"unknown variable": `subprojects { sourceSets { test { resources.srcDirs(fixtureDirs) } } }`,
		"chained resolve":  `subprojects { sourceSets { test { resources.srcDir(rootProject.file("core").resolve("../fixtures")) } } }`,
	} {
		files := fixture()
		files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); !got.Full {
			t.Errorf("%s: a computed root path was modelled: %+v", name, got)
		}
	}
	// A computed string that names no module, such as a log message, is not a read.
	files := fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`tasks.register("x") { doLast { logger.warn("No copy: ${reason}") } }`)}
	if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); got.Full {
		t.Fatalf("a log message made the selection Full: %+v", got)
	}
}

// GMS-V0-004: a settings path the reader cannot follow
// selects Full; a literal included build is still read.
func TestGMSV0004ComputedSettingsPath(t *testing.T) {
	for name, line := range map[string]string{
		"computed includeBuild": "includeBuild(pluginsDir)",
		"template":              `includeBuild("$rootDir/core/plugins")`,
		"joined literal":        `includeBuild("core" + "/plugins")`,
		"list computed":         `val inputs = files("core/a.properties", pluginsDir)`,
	} {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: append(append([]byte{}, files["settings.gradle.kts"].Data...), []byte("\n"+line+"\n")...)}
		if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); !got.Full {
			t.Errorf("%s: a computed settings path was modelled: %+v", name, got)
		}
	}
	// A vouched argument and a sole nested path call are read.
	files := fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: append(append([]byte{}, files["settings.gradle.kts"].Data...), []byte("\nincludeBuild(uiCheckout!!)\nval repo = uri(uiCheckout!!.resolve(\"kit/repo\"))\nval local = uri(file(\"vendor/repo\"))\n")...)}
	vouching := config()
	vouching.ComputedSettings = []string{"uiCheckout!!", `uiCheckout!!.resolve("kit/repo")`}
	if got := Select(files, vouching, []string{"feature-x/src/main/kotlin/X.kt"}, nil); got.Full {
		t.Fatalf("vouched settings paths made the selection Full: %+v", got)
	}
	if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); !got.Full {
		t.Fatalf("unvouched settings paths were modelled: %+v", got)
	}
	if err := func() Config { c := config(); c.ComputedSettings = []string{" x"}; return c }().Validate(); err == nil {
		t.Fatal("an untrimmed computedSettings argument was accepted")
	}
	files = fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: append(append([]byte{}, files["settings.gradle.kts"].Data...), []byte("\nincludeBuild(\"core/plugins\")\n")...)}
	if got := Select(files, config(), []string{"core/plugins/src/main/kotlin/P.kt"}, nil); !got.Full {
		t.Fatalf("a change in a literal included build was not Full: %+v", got)
	}
	// Every argument of a call is a settings read, on one line or the next.
	for name, line := range map[string]string{
		"list":       "val inputs = files(\"core/a.properties\", \"feature-x/b.properties\")",
		"list lines": "val inputs = files(\"core/a.properties\",\n    \"feature-x/b.properties\")",
	} {
		files = fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: append(append([]byte{}, files["settings.gradle.kts"].Data...), []byte("\n"+line+"\n")...)}
		if got := Select(files, config(), []string{"feature-x/b.properties"}, nil); !got.Full {
			t.Errorf("%s: a change to a later settings argument was not Full: %+v", name, got)
		}
	}
}

// GMS-V0-004: a Groovy settings, root or module build file selects Full and
// is named, whatever it holds; so does a script the root build applies.
func TestGMSV0004GroovyScriptFailsClosed(t *testing.T) {
	changed := []string{"core/src/main/kotlin/Core.kt"}
	for _, path := range []string{"settings.gradle", "build.gradle", "feature-x/build.gradle"} {
		for _, text := range []string{
			"",
			"sourceSets { test { resources.srcDir(/test/) } }\n",
			"def url = ('core/repo-url.txt' as File).text\n",
		} {
			files := fixture()
			delete(files, path+".kts")
			files[path] = &fstest.MapFile{Data: []byte(text)}
			if got := Select(files, config(), changed, nil); !got.Full || !strings.HasPrefix(got.Reason, path+" is a Groovy script") {
				t.Errorf("%s holding %q: got %+v, want Full naming it", path, text, got)
			}
		}
	}
	files := fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(`apply(from = "gradle/deps.gradle.kts")`)}
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full {
		t.Fatalf("a script applied from the root build was not refused: %+v", got)
	}
}

// GMS-V0-004: comparing or casting a project is not a call.
func TestGMSV0004ProjectComparisonIsNotACall(t *testing.T) {
	files := fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("tasks.configureEach {\n if (it.project == project && it.name in names) { }\n if (project in others || project as Any != null || project is Project) { }\n}\n")}
	if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); got.Full {
		t.Fatalf("a project comparison was read as a call: %+v", got)
	}
}

// GMS-V0-004: an include call that spans lines is read whole, or refused when
// it cannot be: include(":core"\n, ":app") includes :app too.
func TestGMSV0004MultilineInclude(t *testing.T) {
	files := fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\n    \":core\",\n    \":app\",\n)\ninclude(\":feature-x\", \":bench\")\n")}
	got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
	if want := []string{":app:testDebugUnitTest", ":core:testDebugUnitTest"}; got.Full || !slices.Equal(got.Tasks, want) {
		t.Fatalf("got %+v, want tasks %v", got, want)
	}
	for name, settings := range map[string]string{
		"unclosed": "include(\":core\"\n",
	} {
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte(settings)}
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "include call") {
			t.Errorf("%s: got %+v, want Full", name, got)
		}
	}
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\")\nlistOf(\":app\").forEach(::include)\n")}
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "names include without calling it") {
		t.Errorf("an include reference: got %+v, want Full", got)
	}
}

// GMS-V0-004: a module that takes the root directory as a value reads a
// computed root path, and a read through a link names another path.
func TestGMSV0004RootValueAndLinkedRead(t *testing.T) {
	for name, build := range map[string]string{
		"template": "android.sourceSets[\"test\"].resources.srcDir(\"$rootDir/core/fixtures\")\n",
		"braces":   "val f = \"${rootProject.projectDir}/core/fixtures\"\n",
		"file":     "val f = File(rootDir, \"core/fixtures\")\n",
		"layout":   "val f = rootProject.layout.projectDirectory.asFile\n",
		"chained":  "val f = rootDir.resolve(\"core\").resolveSibling(\"app/fixtures\")\n",
		"divided":  "val f = rootProject.file(\"core\").toPath() / \"x\"\n",
	} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "not modelled") {
			t.Errorf("%s: got %+v, want Full", name, got)
		}
	}
	files := fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("val a = rootDir.resolve(\"shared\")\nval b = rootProject.layout.projectDirectory.file(\"docs/README.md\")\nval v = rootProject.extra[\"v\"]\nlogger.lifecycle(\"into ${f.relativeTo(rootDir)}\")\nval c = rootProject.layout.projectDirectory\n    .file(\"core/claim.json\")\n    .asFile\n")}
	if got := Select(files, config(), []string{"feature-x/src/main/kotlin/X.kt"}, nil); got.Full {
		t.Fatalf("modelled root reads made the selection Full: %+v", got)
	}
	// An accessor split across lines is the same dependency.
	split := fixture()
	split["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("dependencies { implementation(projects\n    .core) }\n")}
	if got := Select(split, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("an accessor split across lines was not followed: %+v", got)
	}
	// The chained read across lines is a read of core/claim.json.
	if got := Select(files, config(), []string{"core/claim.json"}, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a chained root read across lines was not selected: %+v", got)
	}
	files = fixture()
	files["shared"] = &fstest.MapFile{Data: []byte("core/src"), Mode: fs.ModeSymlink}
	delete(files, "shared/src/main/kotlin/S.kt")
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "through the link shared") {
		t.Fatalf("a read through a link was modelled: %+v", got)
	}
	files = fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\", \":alias\", \":app\", \":feature-x\", \":bench\")\n")}
	files["alias"] = &fstest.MapFile{Data: []byte("core"), Mode: fs.ModeSymlink}
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "through the link alias") {
		t.Fatalf("a linked module directory was modelled: %+v", got)
	}
	files = fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(file(\"../core\").resolveSibling(\"feature-x/fixtures\")) } }\n")}
	if got := Select(files, config(), []string{"feature-x/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "chains a call") {
		t.Fatalf("a chained relative read was modelled: %+v", got)
	}
	files = fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(rootProject.layout.projectDirectory.dir(\"core\").asFile.resolveSibling(\"feature-x/fixtures\")) } }\n")}
	if got := Select(files, config(), []string{"feature-x/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "chains a call") {
		t.Fatalf("a root read chained through asFile was modelled: %+v", got)
	}
	files = fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.setSrcDirs(rootProject.files(\"core/fixtures\")) } }\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "rootProject.files") {
		t.Fatalf("a rootProject.files read was modelled: %+v", got)
	}
	files = fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte("subprojects { dependencies { add(\"testImplementation\", findProject(\":core\")!!) } }\n")}
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "references a project") {
		t.Fatalf("a root findProject dependency was modelled: %+v", got)
	}
	for _, lookup := range []string{
		"dependencies { implementation(findProject(\":core\")!!) }\n",
		"dependencies { implementation(rootProject.project(\":core\")) }\n",
	} {
		files = fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(lookup)}
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "looks up a project") {
			t.Fatalf("project lookup %q was modelled: %+v", lookup, got)
		}
	}
	files = fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\", \":app\", \":feature-x\", \":bench\")\nincludeBuild(rootDir.resolve(\"core/plugins\"))\n")}
	if got := Select(files, config(), []string{"core/plugins/build.gradle.kts"}, nil); !got.Full {
		t.Fatalf("an included build through resolve was not Full: %+v", got)
	}
	for _, wiring := range []string{
		"project(\":app\") { dependencies { implementation(project(\":core\")) } }\n",
		"project(\":app\").dependencies.add(\"implementation\", project(\":core\"))\n",
		"configure(listOf(project(\":app\"))) { }\n",
		"project(\":app\", { dependencies { implementation(project(\":core\")) } })\n",
	} {
		files = fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte(wiring)}
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "configures other projects") {
			t.Fatalf("cross-project configuration %q was modelled: %+v", wiring, got)
		}
	}
	files = fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("../feature-x/build.gradle.kts"), Mode: fs.ModeSymlink}
	if got := Select(files, config(), []string{"feature-x/build.gradle.kts"}, nil); !got.Full || !strings.Contains(got.Reason, "through the link app/build.gradle.kts") {
		t.Fatalf("a linked build file was modelled: %+v", got)
	}
	files = fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("val r = rootProject.file(\"core/\\u0066ixtures\")\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "an escaped path") {
		t.Fatalf("an escaped path was modelled: %+v", got)
	}
	files = fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("val r = rootProject.projectDir.resolve(\"core/fixtures\")\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a rootProject.projectDir read was not selected: %+v", got)
	}
	files = fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("val r = rootDir\n    .resolve(\"core/fixtures\")\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); got.Full || !slices.Contains(got.Tasks, ":feature-x:testDebugUnitTest") {
		t.Fatalf("a root read split across lines was not selected: %+v", got)
	}
}

// GMS-V0-008: a module that reads a path under a nested module's directory
// records the read, so a change there selects the reader as well as the
// nested module that owns it.
func TestGMSV0008ReadUnderNestedModule(t *testing.T) {
	for _, read := range []string{
		"sourceSets { test { resources.srcDir(rootProject.file(\"app/fixtures/data\")) } }\n",
		"sourceSets { test { resources.srcDir(file(\"../app/fixtures/data\")) } }\n",
		"sourceSets { test { resources.srcDir(\"fixtures/data\") } }\n",
	} {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\", \":app\", \":app:fixtures\", \":feature-x\", \":bench\")\n")}
		files["app/fixtures/build.gradle.kts"] = &fstest.MapFile{Data: []byte("plugins { }\n")}
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(read)}
		got := Select(files, config(), []string{"app/fixtures/data/a.json"}, nil)
		if got.Full || !slices.Contains(got.Modules, ":app") || !slices.Contains(got.Modules, ":app:fixtures") {
			t.Fatalf("read %q selected %+v, want :app and :app:fixtures", read, got)
		}
	}
}

// GMS-V0-004: a root build path call whose result a chained call changes,
// as .parentFile does, is not modelled.
func TestGMSV0004RootBuildChainedPath(t *testing.T) {
	files := fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte("subprojects { sourceSets { test { resources.srcDirs = listOf(rootProject.file(\"core/fixtures\").parentFile) } } }\n")}
	if got := Select(files, config(), []string{"core/other.json"}, nil); !got.Full || !strings.Contains(got.Reason, "chains a call") {
		t.Fatalf("a chained root build read was modelled: %+v", got)
	}
}

// GMS-V0-008: an escaped ".." still reads outside the module, so it is not
// modelled rather than ignored.
func TestGMSV0008EscapedRelativeRead(t *testing.T) {
	files := fixture()
	files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(file(\"\\u002e\\u002e/core/fixtures\")) } }\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "escaped relative path") {
		t.Fatalf("an escaped relative read was ignored: %+v", got)
	}
}

// GMS-V0-004: a read inside the module's own directory that a link takes
// elsewhere is not modelled.
func TestGMSV0004OwnReadThroughLink(t *testing.T) {
	for _, read := range []string{`rootProject.file("feature-x/fixtures")`, `file("../feature-x/fixtures")`, `"fixtures/$variant"`} {
		files := fixture()
		files["feature-x/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(" + read + ") } }\n")}
		files["feature-x/fixtures"] = &fstest.MapFile{Data: []byte("../core/fixtures"), Mode: fs.ModeSymlink}
		// A vouched computed read is still link-checked.
		vouched := config()
		vouched.ComputedReads = map[string][]string{":feature-x": {`"fixtures/$variant"`}}
		if got := Select(files, vouched, []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "link") {
			t.Fatalf("read %s through a link was modelled: %+v", read, got)
		}
	}
}

// GMS-V0-004: a settings file that applies another script can include
// modules the reader never sees, so it is not modelled.
func TestGMSV0004SettingsAppliesScript(t *testing.T) {
	for _, line := range []string{`apply(from = "modules.gradle.kts")`, "apply {\n    from(\"modules.gradle.kts\")\n}", `apply(mapOf("from" to "m.gradle"))`} {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\")\n" + line + "\n")}
		if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "applies another script") {
			t.Fatalf("settings with %s was modelled: %+v", line, got)
		}
	}
}

// GMS-V0-004: a root build source directory set from a root directory value
// reads the whole checkout, and a settings path reached through a link reads
// its target; neither is modelled.
func TestGMSV0004RootValueSourceAndLinkedSettingsPath(t *testing.T) {
	files := fixture()
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte("subprojects { sourceSets { test { resources.srcDirs = listOf(rootDir) } } }\n")}
	if got := Select(files, config(), []string{"core/fixtures.json"}, nil); !got.Full || !strings.Contains(got.Reason, "root directory value") {
		t.Fatalf("a root directory source value was modelled: %+v", got)
	}
	files = fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("pluginManagement { includeBuild(\"core/plugins-alias\") }\ninclude(\":core\", \":app\", \":feature-x\", \":bench\")\n")}
	files["core/plugins-alias"] = &fstest.MapFile{Data: []byte("../feature-x/plugins"), Mode: fs.ModeSymlink}
	if got := Select(files, config(), []string{"feature-x/plugins/P.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "link") {
		t.Fatalf("a linked settings path was modelled: %+v", got)
	}
}

// GMS-V0-004: a plain module-relative read is link-checked and its chained
// path-changing calls are refused.
func TestGMSV0004PlainLocalReadLinkAndChain(t *testing.T) {
	files := fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(\"fixtures\") } }\n")}
	files["app/fixtures"] = &fstest.MapFile{Data: []byte("../core/fixtures"), Mode: fs.ModeSymlink}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "link") {
		t.Fatalf("a linked plain read was modelled: %+v", got)
	}
	files = fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(file(\"src\").parentFile.parentFile.resolve(\"core/fixtures\")) } }\n")}
	if got := Select(files, config(), []string{"core/fixtures/a.json"}, nil); !got.Full || !strings.Contains(got.Reason, "chains a call") {
		t.Fatalf("a chained plain read was modelled: %+v", got)
	}
}

// GMS-V0-004: a settings read through files(...), every argument of it, makes
// a change under that path select Full.
func TestGMSV0004SettingsFilesRead(t *testing.T) {
	files := fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("dependencyResolutionManagement { versionCatalogs { create(\"libs\") { from(files(\"gradle/other.toml\", \"core/catalog.toml\")) } } }\ninclude(\":core\", \":app\", \":feature-x\", \":bench\")\n")}
	if got := Select(files, config(), []string{"core/catalog.toml"}, nil); !got.Full {
		t.Fatalf("a settings files(...) read was not Full: %+v", got)
	}
}

// GMS-V0-004: a settings read through a Java file API under the root
// directory is a settings read; a relative or computed one resolves against
// the JVM's working directory and fails closed.
func TestGMSV0004SettingsJavaRead(t *testing.T) {
	read := func(line string) Selection {
		files := fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), line...)
		return Select(files, config(), []string{"core/versions.properties"}, nil)
	}
	for name, line := range map[string]string{
		"relative stream":   "val v = java.io.FileInputStream(\"core/versions.properties\").use { it.read() }\n",
		"relative file":     "val v = File(\"core/versions.properties\").readText()\n",
		"computed path":     "val v = java.nio.file.Paths.get(name).toFile().readText()\n",
		"kotlin path":       "val v = Path(\"core/versions.properties\").readText()\n",
		"qualified path":    "val v = kotlin.io.path.Path(\"core/versions.properties\").readLines()\n",
		"files read":        "val v = java.nio.file.Files.readString(p)\n",
		"files bytes":       "val v = Files.readAllBytes(p)\n",
		"under a root read": "val v = File(rootDir, \"core/versions.properties\").readText()\n",
	} {
		if got := read(line); !got.Full {
			t.Errorf("%s: a settings Java read of the changed file was not Full: %+v", name, got)
		}
	}
	files := fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val v = File(rootDir, \"gradle/versions.properties\").readText()\nval m = \"no File(x) here\"\n"...)
	if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
		t.Fatalf("a root settings read of another file made a core change Full: %+v", got)
	}
}

// GMS-V0-004: a quoted project accessor and a settings path changed by a
// chained call are not modelled.
func TestGMSV0004QuotedAccessorAndSettingsChain(t *testing.T) {
	files := fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("dependencies { implementation(projects.`core`) }\n")}
	if got := Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil); !got.Full || !strings.Contains(got.Reason, "quoted project accessor") {
		t.Fatalf("a quoted accessor was modelled: %+v", got)
	}
	files = fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("dependencyResolutionManagement { versionCatalogs { create(\"libs\") { from(files(\"core/placeholder.toml\").singleFile.resolveSibling(\"catalog.toml\")) } } }\ninclude(\":core\", \":app\", \":feature-x\", \":bench\")\n")}
	if got := Select(files, config(), []string{"core/catalog.toml"}, nil); !got.Full || !strings.Contains(got.Reason, "chains a call") {
		t.Fatalf("a chained settings path was modelled: %+v", got)
	}
	// A path saved in a name and changed by a later call reads a file no
	// literal records, directly or through a copy of the name.
	for name, lines := range map[string]string{
		"saved sibling":         "val f = file(\"core/placeholder.properties\")\nval props = f.resolveSibling(\"versions.properties\").readText()\n",
		"saved parent":          "val f = file(\"core/placeholder.properties\")\nval d = f.parentFile\n",
		"copied name":           "val f = file(\"core/placeholder.properties\")\nval g = f\nval props = g.resolveSibling(\"versions.properties\").readText()\n",
		"helper parameter":      "fun readVersion(f: java.io.File) = f.parentFile.resolve(\"versions.properties\").readText()\nval v = readVersion(file(\"core/placeholder.properties\"))\n",
		"assigned name":         "lateinit var g: java.io.File\nval f = file(\"core/placeholder.properties\")\ng = f\nval v = g.parentFile.resolve(\"versions.properties\").readText()\n",
		"assigned name climb":   "lateinit var g: java.io.File\nval f = file(\"core/fixtures\")\ng = f\nval v = g.resolve(\"../versions.properties\").readText()\n",
		"lambda parameter":      "val v = file(\"core/placeholder.properties\").let { g -> g.parentFile.resolve(\"versions.properties\").readText() }\n",
		"scoped receiver":       "val v = file(\"core/placeholder.properties\").run { resolveSibling(\"versions.properties\").readText() }\n",
		"safe call":             "val f = file(\"core/placeholder.properties\")\nval v = f?.parentFile?.resolve(\"versions.properties\")\n",
		"path operator":         "val v = (rootDir.toPath() / \"core/versions.properties\").readText()\n",
		"saved helper argument": "fun readVersion(f: File) = f.parentFile.resolve(\"versions.properties\").readText()\nval p = file(\"core/placeholder.properties\")\nval v = readVersion(p)\n",
	} {
		files = fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		if got := Select(files, config(), []string{"core/versions.properties"}, nil); !got.Full || !strings.Contains(got.Reason, "later call") {
			t.Errorf("%s: a saved settings path changed later was modelled: %+v", name, got)
		}
	}
	// A literal is placed only under the root directory: one read from
	// another directory, however that directory is reached, is Full.
	for name, lines := range map[string]string{
		"directory receiver":  "val v = layout.settingsDirectory.dir(\"core\").file(\"versions.properties\").asFile.readText()\n",
		"saved directory":     "val d = layout.settingsDirectory.dir(\"core\")\nval v = d.file(\"versions.properties\").asFile.readText()\n",
		"lambda directory":    "val v = layout.settingsDirectory.dir(\"core\").let { it.file(\"versions.properties\") }.asFile.readText()\n",
		"scoped directory":    "val v = with(layout.settingsDirectory.dir(\"core\")) { file(\"versions.properties\") }.asFile.readText()\n",
		"scoped run":          "val v = kitDir.run { resolve(\"versions.properties\") }.readText()\n",
		"unknown receiver":    "val v = kitDir.resolve(\"versions.properties\").readText()\n",
		"other project's dir": "val v = other.rootDir.resolve(\"versions.properties\").readText()\n",
	} {
		files = fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		if got := Select(files, config(), []string{"core/versions.properties"}, nil); !got.Full {
			t.Errorf("%s: a settings path under another directory was placed at the root: %+v", name, got)
		}
	}
	// One read from the root directory is recorded: a change to it is
	// Full and any other change still narrows.
	for name, lines := range map[string]string{
		"settings directory": "val v = layout.settingsDirectory.file(\"core/versions.properties\").asFile.readText()\n",
		"root as file":       "val v = layout.rootDirectory.asFile.resolve(\"core/versions.properties\").readText()\n",
		"directory argument": "val v = uri(layout.settingsDirectory.dir(\"core/versions.properties\"))\n",
		"settings receiver":  "val v = settings.rootDir\n    .resolve(\"core/versions.properties\").readText()\n",
		"flat directory":     "flatDir { dirs(\"core/versions.properties\") }\n",
	} {
		files = fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		if got := Select(files, config(), []string{"core/versions.properties"}, nil); !got.Full {
			t.Errorf("%s: a settings read was not recorded: %+v", name, got)
		}
		if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
			t.Errorf("%s: a settings read from the root made a core change Full: %+v", name, got)
		}
	}
	// rootDir.resolve(name) reads a path no literal records, so it needs a
	// computedSettings vouch as file(name) does.
	for name, lines := range map[string]string{
		"resolved name": "val configPath = \"core/versions.properties\"\nval props = rootDir.resolve(configPath).readText()\n",
	} {
		files = fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		if got := Select(files, config(), []string{"core/versions.properties"}, nil); !got.Full {
			t.Errorf("%s: a computed settings resolve was modelled: %+v", name, got)
		}
	}
	files = fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val props = rootDir.resolve(\"gradle/versions.properties\").readText()\n"...)
	if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
		t.Fatalf("a literal settings resolve of another file made a core change Full: %+v", got)
	}
	// A directory walk or listing finds the files it reads at run time.
	for name, lines := range map[string]string{
		"walk":        "val v = rootDir.walkTopDown().first { it.name == \"versions.properties\" }.readText()\n",
		"listing":     "val v = settingsDir.resolve(\"core\").listFiles()!!.first().readText()\n",
		"lambda walk": "val v = rootDir.walk { maxDepth(3) }\n",
		"file tree":   "val v = fileTree(rootDir).files\n",
	} {
		files = fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		if got := Select(files, config(), []string{"core/versions.properties"}, nil); !got.Full || !strings.Contains(got.Reason, "walks or lists") {
			t.Errorf("%s: a settings directory walk was modelled: %+v", name, got)
		}
	}
	files = fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val m = \"no rootDir.walk() here\"\n"...)
	if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
		t.Fatalf("a walk named in a string made a core change Full: %+v", got)
	}
	// A sibling checkout under the root directory, and message text that
	// names a move, change no recorded path.
	files = fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val kit = rootDir.resolve(\"../kit\")\nval m = \"uses f.parentFile\"\n"...)
	if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
		t.Fatalf("a settings read outside the checkout made a core change Full: %+v", got)
	}
	// A saved path read as it is stays a recorded settings read.
	files = fixture()
	files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), "val f = file(\"gradle/versions.properties\")\nval props = f.readText()\n"...)
	if got := Select(files, config(), []string{"core/src/main/A.kt"}, nil); got.Full {
		t.Fatalf("a saved settings path read unchanged made a core change Full: %+v", got)
	}
}

// GMS-V0-008: an escaped plain read is decoded, so a change under the path
// it names selects the reading module.
func TestGMSV0008EscapedPlainRead(t *testing.T) {
	files := fixture()
	files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\", \":app\", \":app:fixtures\", \":feature-x\", \":bench\")\n")}
	files["app/fixtures/build.gradle.kts"] = &fstest.MapFile{Data: []byte("plugins { id(\"java\") }\n")}
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(\"fixtures/\\u0064ata\") } }\n")}
	got := Select(files, config(), []string{"app/fixtures/data/x.json"}, nil)
	if got.Full || !slices.Contains(got.Modules, ":app") || !slices.Contains(got.Owned, "app/fixtures/data/x.json") {
		t.Fatalf("an escaped plain read did not select its reader: %+v", got)
	}
}

// GMS-V0-008: a vouched computed or joined read into a nested module selects
// the reading module through its static prefix.
func TestGMSV0008ComputedReadUnderNestedModule(t *testing.T) {
	vouched := config()
	vouched.ComputedReads = map[string][]string{":app": {`"fixtures/$variant"`, `"fixtures/"`, `"${variant}/data"`, `"data/$variant"`}}
	for name, build := range map[string]string{
		"template": "val variant = \"data\"\nsourceSets { test { resources.srcDir(\"fixtures/$variant\") } }\n",
		"joined":   "val variant = \"data\"\nsourceSets { test { resources.srcDir(\"fixtures/\" + variant) } }\n",
		"bare":     "val variant = \"fixtures\"\nsourceSets { test { resources.srcDir(\"${variant}/data\") } }\n",
		"spaced":   "sourceSets { test { resources.srcDir(\"fixtures/data set\") } }\n",
		"chained":  "val variant = \"debug\"\nsourceSets { test { resources.srcDir(file(\"data/$variant\").parentFile.parentFile.resolveSibling(\"fixtures\")) } }\n",
	} {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":core\", \":app\", \":app:fixtures\", \":feature-x\", \":bench\")\n")}
		files["app/fixtures/build.gradle.kts"] = &fstest.MapFile{Data: []byte("plugins { id(\"java\") }\n")}
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		changed := "app/fixtures/data/x.json"
		if name == "spaced" {
			changed = "app/fixtures/data set/x.json"
		}
		got := Select(files, vouched, []string{changed}, nil)
		if !got.Full && !slices.Contains(got.Modules, ":app") {
			t.Errorf("%s: a computed read did not select its reader: %+v", name, got)
		}
	}
}

// GMS-V0-004, GMS-V0-008: a vouched literal vouches for itself, not for
// the other values of its call: fixtureHome can name ../core/fixtures.
func TestGMSV0004VouchedLiteralLeavesOtherArgumentsChecked(t *testing.T) {
	vouched := config()
	vouched.ComputedReads = map[string][]string{":app": {`"data/$variant"`}}
	for name, want := range map[string]bool{
		"val variant = \"debug\"\nsourceSets { test { resources.srcDirs(\"data/$variant\", fixtureHome) } }\n":        true,
		"val variant = \"debug\"\nsourceSets { test { resources.srcDirs(\"data/$variant\") } }\n":                     false,
		"sourceSets { test { resources.srcDirs(providers.gradleProperty(\"data/$variant\").get(), fixtureHome) } }\n": true,
		"sourceSets { test { resources.srcDirs(providers.gradleProperty(\"data/$variant\").map { it }.get()) } }\n":   false,
	} {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(name)}
		if got := Select(files, vouched, []string{"core/fixtures/x.json"}, nil); got.Full != want {
			t.Errorf("%q: Full = %v, want %v: %+v", name, got.Full, want, got)
		}
	}
}

// GMS-V0-004, GMS-V0-008: the variable part of a computed path-call argument
// can leave its static prefix ("$fixtures/data" with fixtures=../core/fixtures),
// so it selects Full unless gradle.computedReads vouches for the literal; a
// computed message string no path call takes still narrows (V1-5813).
func TestGMSV0004ComputedModuleReadFailsClosed(t *testing.T) {
	changed := []string{"feature-x/src/main/kotlin/X.kt"}
	for name, build := range map[string]string{
		"prefix variable":  "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nsourceSets { test { resources.srcDir(\"$fixtures/data\") } }\n",
		"suffix variable":  "sourceSets { test { resources.srcDir(\"data/$v\") } }\n",
		"joined":           "sourceSets { test { resources.srcDir(\"data/\" + v) } }\n",
		"file":             "val x = file(\"data/${v}/x.json\").readText()\n",
		"nested in list":   "sourceSets { test { resources.srcDirs(listOf(\"a\", \"data/$v\")) } }\n",
		"assigned list":    "sourceSets { test { resources.srcDirs = listOf(\"a\", \"data/$v\") } }\n",
		"multiline call":   "sourceSets { test { resources.srcDir(\n    \"data/$v\"\n) } }\n",
		"after a paren":    "sourceSets { test { resources.srcDir(\")\".let { file(\"data/$v\") }) } }\n",
		"via a variable":   "val fixturePath = \"$fixtures/data\"\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"via two names":    "val base = \"$fixtures/data\"\nval p: String = base\nsourceSets { test { resources.srcDirs(listOf(p)) } }\n",
		"ext property":     "ext.fixturePath = \"$fixtures/data\"\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"after a brace":    "sourceSets { test { val p = \"$fixtures/data\"; resources.srcDir(p) } }\n",
		"after a lambda":   "listOf(1).forEach { n -> val p = \"data/$n\"\n file(p) }\n",
		"typed list":       "sourceSets { test { resources.setSrcDirs(listOf<String>(\"$fixtures/data\")) } }\n",
		"mapped in call":   "sourceSets { test { resources.srcDirs(names.map { \"data/$it\" }) } }\n",
		"wrapped in call":  "sourceSets { test { resources.srcDir(provider { \"data/$v\" }) } }\n",
		"plus-assigned":    "sourceSets { test { resources.srcDirs += listOf(\"$fixtures/data\") } }\n",
		"assigned set":     "sourceSets { test { resources.srcDirs = setOf(\"$fixtures/data\") } }\n",
		"added":            "sourceSets { test { resources.srcDirs.add(\"$fixtures/data\") } }\n",
		"directories":      "kotlin.directories.addAll(listOf(\"$fixtures/data\"))\n",
		"provider":         "val fixturePath = providers.provider { \"$fixtures/data\" }\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"wrapped name":     "val base = \"$fixtures/data\"\nval p = provider { base }\nsourceSets { test { resources.srcDir(p) } }\n",
		"gradle property":  "val fixturePath = providers.gradleProperty(\"fixturesDir\").get()\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"env in call":      "sourceSets { test { resources.srcDir(System.getenv(\"FIXTURES\")) } }\n",
		"named key":        "val key = \"fixturesDir\"\nval fixtures = providers.gradleProperty(key).get()\nsourceSets { test { resources.srcDir(fixtures) } }\n",
		"helper":           "fun fixturePath(): String {\n    return providers.gradleProperty(\"fixturesDir\").get()\n}\nsourceSets { test { resources.srcDir(fixturePath()) } }\n",
		"typed map":        "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nval paths: Map<String, String> = mapOf(\"test\" to \"$fixtures/data\")\nsourceSets { test { resources.srcDir(paths.getValue(\"test\")) } }\n",
		"nested type":      "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nval paths: Map<String, List<String>> = mapOf(\"test\" to listOf(\"$fixtures/data\"))\nsourceSets { test { resources.srcDirs(paths.getValue(\"test\")) } }\n",
		"forEach":          "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nval paths = listOf(\"$fixtures/data\")\npaths.forEach { resources.srcDir(it) }\n",
		"named lambda":     "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nval paths = listOf(\"$fixtures/data\")\npaths.map { it.trim() }.forEachIndexed { i, p -> sourceSets[i].resources.srcDir(p) }\n",
		"for loop":         "val fixtures = providers.gradleProperty(\"fixturesDir\").get()\nval paths = listOf(\"$fixtures/data\")\nfor (p in paths) { sourceSets { test { resources.srcDir(p) } } }\n",
		"comment joins":    "val/* fixture path */p = providers.gradleProperty(\"fixturesDir\").get()\nsourceSets { test { resources.srcDir(p) } }\n",
		"helper argument":  "fun addFixtures(p: String) { sourceSets[\"test\"].resources.srcDir(p) }\naddFixtures(providers.gradleProperty(\"fixturesDir\").get())\n",
		"lookup lambda":    "val fixtureText = providers.gradleProperty(\"fixturesFile\").map { file(it).readText() }.get()\ntasks.withType<Test>().configureEach { systemProperty(\"fixtureText\", fixtureText) }\n",
		"nested helpers":   "fun passFixtures(q: String) { sourceSets[\"test\"].resources.srcDir(q) }\nfun addFixtures(p: String) { passFixtures(p) }\naddFixtures(providers.gradleProperty(\"fixturesDir\").get())\n",
		"recursive helper": "fun addFixtures(p: String, n: Int) { if (n > 0) { addFixtures(p, n - 1) } else { sourceSets[\"test\"].resources.srcDir(p) } }\naddFixtures(providers.gradleProperty(\"fixturesDir\").get(), 2)\n",
		"helper by name":   "fun addFixtures(name: String, dir: String) = sourceSets[name].resources.srcDir(dir)\nval fixtures = providers.gradleProperty(\"fixturesDir\").get()\naddFixtures(\"test\", fixtures)\n",
		"block helper":     "fun fixturePath(): String { return providers.gradleProperty(\"fixturesDir\").get() }\nsourceSets { test { resources.srcDir(fixturePath()) } }\n",
		"helper expr":      "fun fixturePath() = providers.gradleProperty(\"fixturesDir\").get()\nsourceSets { test { resources.srcDir(fixturePath()) } }\n",
		"delegated":        "val fixturePath by providers.gradleProperty(\"fixturesDir\")\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"by project":       "val fixturesDir: String by project\nsourceSets { test { resources.srcDir(fixturesDir) } }\n",
		"extra":            "sourceSets { test { resources.srcDir(extra[\"fixturesDir\"]) } }\n",
		"multiline value":  "val fixturePath =\n    \"$fixtures/data\"\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
		"joined lines":     "val fixturePath = base +\n    \"/$fixtures/data\"\nsourceSets { test { resources.srcDir(fixturePath) } }\n",
	} {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		if got := Select(files, config(), changed, nil); !got.Full {
			t.Errorf("%s: an unvouched computed path read narrowed: %+v", name, got)
		}
	}
	for name, build := range map[string]string{
		"exception": "if (bad) throw GradleException(\"engine-set: $moduleLabel (composite kit) disagrees with ${doc.name}\")\n",
		"logger":    "tasks.register(\"x\") { doLast { logger.lifecycle(\"blessed $n baseline(s) into ${dir.name}\") } }\n",
		"lambda":    "val names = listOf(\"a\").map { \"lib/$it.so\" }\nval s = buildString { append(\"$x y\") }\n",
		"property":  "val id = \"android-viewer-$app-$versionName\"\nprintln(id)\nif (id == \"x\") logger.warn(id)\n",
		"flag":      "val on = (findProperty(\"beamfall.libmpv\") as String?)?.toBoolean() == true\ntasks.withType<Test>().configureEach { inputs.property(\"repo\", providers.environmentVariable(\"REPO\").orElse(\"\")) }\n",
	} {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		if got := Select(files, config(), changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
			t.Errorf("%s: a computed message string was read as a path: %+v", name, got)
		}
	}
	files := fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("sourceSets { test { resources.srcDir(\"data/$v\") } }\n")}
	vouched := config()
	vouched.ComputedReads = map[string][]string{":app": {`"data/$v"`}}
	if got := Select(files, vouched, changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Errorf("a vouched computed path read did not narrow: %+v", got)
	}
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("val root = providers.gradleProperty(\"evidenceRoot\")\nval r = file(root.get())\n")}
	vouched.ComputedReads = map[string][]string{":app": {`"evidenceRoot"`}}
	if got := Select(files, vouched, changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Errorf("a vouched property path read did not narrow: %+v", got)
	}
}

// GMS-V0-004: a settings rename moves a project's task path away from its
// directory, and Gradle picks between build.gradle and build.gradle.kts by
// rules this reader does not model; both select Full. rootProject.name and
// apply { plugin(...) } still narrow.
func TestGMSV0004RenameAndTwoBuildFilesFailClosed(t *testing.T) {
	changed := []string{"core/src/main/kotlin/Core.kt"}
	for name, settings := range map[string]string{
		"kotlin rename": "include(\":core\", \":app\")\nproject(\":app\").name = \"application\"\n",
		"setName":       "include(\":core\", \":app\")\nfindProject(\":app\")?.setName(\"application\")\n",
	} {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte(settings)}
		if got := Select(files, config(), changed, nil); !got.Full || !strings.Contains(got.Reason, "renames a project") {
			t.Errorf("%s: a renamed project was modelled: %+v", name, got)
		}
	}
	for _, path := range []string{"app/build.gradle", "settings.gradle", "build.gradle"} {
		files := fixture()
		files[path] = &fstest.MapFile{Data: []byte("plugins { }\n")}
		if got := Select(files, config(), changed, nil); !got.Full || !strings.Contains(got.Reason, "both exist") {
			t.Errorf("%s beside its .kts twin was modelled: %+v", path, got)
		}
	}
	files := fixture()
	files["core/build.gradle.kts"] = &fstest.MapFile{Data: []byte("apply { plugin(\"java\") }\nval n = project.name == \"core\"\n")}
	if got := Select(files, config(), changed, nil); got.Full {
		t.Errorf("rootProject.name, a name comparison or apply { plugin } failed closed: %+v", got)
	}
}

// GMS-V0-004, GMS-V0-008: a path-call literal the reader cannot name exactly
// and a computed root-build path a path call takes, directly or through a
// name, select Full; the same literal in a message still narrows.
func TestGMSV0004UnmodelledPathArgumentsFailClosed(t *testing.T) {
	changed := []string{"feature-x/src/main/kotlin/X.kt"}
	for name, edit := range map[string][2]string{
		"at sign":          {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(\"fixtures/data@v2\") } }\n"},
		"root setSrcDirs":  {"build.gradle.kts", "subprojects { sourceSets { test { resources.setSrcDirs(listOf(\"$fixtures/data\")) } } }\n"},
		"root assignment":  {"build.gradle.kts", "subprojects { sourceSets { test { resources.srcDirs = listOf(\"$fixtures/data\") } } }\n"},
		"absolute":         {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(\"/work/repo/core/fixtures\") } }\n"},
		"root absolute":    {"build.gradle.kts", "subprojects { sourceSets { test { resources.srcDir(\"/work/repo/core/fixtures\") } } }\n"},
		"root property":    {"build.gradle.kts", "val key = \"fixturesDir\"\nsubprojects { sourceSets { test { resources.srcDir(providers.gradleProperty(key).get()) } } }\n"},
		"root via a name":  {"build.gradle.kts", "val p = \"$fixtures/data\"\nsubprojects { sourceSets { test { resources.srcDir(p) } } }\n"},
		"saved parent":     {"app/build.gradle.kts", "val fixtures = file(\"fixtures\")\nsourceSets { test { resources.srcDir(fixtures.parentFile.parentFile.resolve(\"core/fixtures\")) } }\n"},
		"saved sibling":    {"app/build.gradle.kts", "val f = file(\"fixtures\")\nval g = f\nsourceSets { test { resources.srcDir(g.resolveSibling(\"x\")) } }\n"},
		"child of name":    {"app/build.gradle.kts", "val base = file(\"fixtures\")\nsourceSets { test { resources.srcDir(File(base, \"../shared\")) } }\n"},
		"saved child":      {"app/build.gradle.kts", "val base = file(\"fixtures\")\nval shared = File(base, \"../shared\")\nsourceSets { test { resources.srcDir(shared) } }\n"},
		"root saved up":    {"build.gradle.kts", "val fixtures = rootProject.file(\"core/fixtures\")\nsubprojects { sourceSets { test { resources.srcDirs = listOf(fixtures.parentFile) } } }\n"},
		"read child up":    {"app/build.gradle.kts", "val base = rootProject.file(\"core/fixtures\")\nval text = File(base, \"../other.json\").readText()\n"},
		"direct child up":  {"app/build.gradle.kts", "tasks.register(\"x\") { doLast { println(File(projectDir, \"../core/x.json\").readText()) } }\n"},
		"helper child up":  {"app/build.gradle.kts", "fun load(f: File) = f.readText()\nval text = load(File(projectDir, \"../core/x.json\"))\n"},
		"absolute child":   {"app/build.gradle.kts", "val text = File(projectDir, \"/work/repo/core/x.json\").readText()\n"},
		"root child":       {"build.gradle.kts", "subprojects { sourceSets { test { resources.srcDir(File(rootDir, \"core/fixtures\")) } } }\n"},
		"saved inner up":   {"app/build.gradle.kts", "val f = file(\"fixtures\")\nsourceSets { test { resources.srcDir(f.resolve(\"sub/../../other\")) } }\n"},
		"saved absolute":   {"app/build.gradle.kts", "val f = file(\"fixtures\")\nsourceSets { test { resources.srcDir(f.resolve(\"/work/repo/core\")) } }\n"},
		"saved up":         {"app/build.gradle.kts", "val f = file(\"fixtures\")\nsourceSets { test { resources.srcDir(f.resolve(\"../../core/fixtures\")) } }\n"},
		"helper moves":     {"app/build.gradle.kts", "fun relocate(p: File) = p.resolve(\"../other\")\nval base = file(\"fixtures\")\nsourceSets { test { resources.srcDir(relocate(base)) } }\n"},
		"helper moves arg": {"app/build.gradle.kts", "fun relocate(p: File) = p.parentFile\nsourceSets { test { resources.srcDir(relocate(file(\"fixtures\"))) } }\n"},
		"helper named arg": {"app/build.gradle.kts", "fun relocate(n: Int = 0, p: File) = p.resolve(\"../other\")\nval base = file(\"fixtures\")\nsourceSets { test { resources.srcDir(relocate(p = base)) } }\n"},
		"helper position":  {"app/build.gradle.kts", "fun relocate(n: File, p: File) = p.resolve(\"../other\")\nval base = file(\"fixtures\")\nsourceSets { test { resources.srcDir(relocate(file(\"x\"), base)) } }\n"},
	} {
		files := fixture()
		files[edit[0]] = &fstest.MapFile{Data: []byte(edit[1])}
		if got := Select(files, config(), changed, nil); !got.Full {
			t.Errorf("%s: an unmodelled path argument narrowed: %+v", name, got)
		}
	}
	files := fixture()
	files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte("logger.warn(\"user@host\")\nval c = file(\"catalog\")\nval images = c.resolve(\"images\")\ntasks.register(\"selftest\") { doLast { val d = File(temporaryDir, \"w/x\").apply { mkdirs() }\nFile(d, \"a.so\").writeBytes(ByteArray(0)) } }\n")}
	files["build.gradle.kts"] = &fstest.MapFile{Data: []byte("logger.warn(\"built $version\")\n")}
	if got := Select(files, config(), changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
		t.Errorf("a message string was read as a path: %+v", got)
	}
}

// GMS-V0-004: a read whose path the reader cannot place selects Full however
// the value reached it, a helper's parameter, a lambda over an unvouched
// lookup or an undeclared name; a placed path or a vouched argument still
// narrows (V1-5813).
func TestGMSV0004UnplacedReadFailsClosed(t *testing.T) {
	changed := []string{"feature-x/src/main/kotlin/X.kt"}
	for name, edit := range map[string][2]string{
		"helper parameter":                        {"app/build.gradle.kts", "fun load(f: File) = f.readText()\nval t = load(someFile)\n"},
		"lookup lambda":                           {"app/build.gradle.kts", "val p = System.getenv(\"FIXTURES\")\nval t = p?.let { File(it).readText() }\n"},
		"undeclared":                              {"app/build.gradle.kts", "val t = File(settingsObject.path).readText()\n"},
		"stream":                                  {"app/build.gradle.kts", "val s = FileInputStream(fixtureHome)\n"},
		"assigned name":                           {"app/build.gradle.kts", "sourceSets { test { resources.srcDirs = fixtureDirs } }\n"},
		"root lambda":                             {"build.gradle.kts", "val dirs = providers.gradleProperty(\"dirs\").get().split(\",\")\nsubprojects { dirs.forEach { file(it).readText() } }\n"},
		"one unplaced call":                       {"app/build.gradle.kts", "fun load(p: String): String { return file(p).readText() }\nval a = load(\"a.json\")\nval b = load(settingsObject.path)\n"},
		"template":                                {"app/build.gradle.kts", "val t = File(projectDir, \"${settingsObject.name}\").readText()\n"},
		"shadowed built-in":                       {"app/build.gradle.kts", "val path = settingsObject.path\nval t = File(path).readText()\n"},
		"java nio":                                {"app/build.gradle.kts", "val t = java.nio.file.Files.readString(settingsObject.path)\n"},
		"nio path":                                {"app/build.gradle.kts", "val t = Files.readAllBytes(Path(settingsObject.path))\n"},
		"absolute stream":                         {"app/build.gradle.kts", "val s = FileInputStream(\"/work/repo/core/fixture.properties\")\n"},
		"continued value":                         {"app/build.gradle.kts", "val p = if (false) projectDir.path else\n    settingsObject.path\nval t = File(p).readText()\n"},
		"continued elvis":                         {"app/build.gradle.kts", "val p = findProperty(\"x\")?.toString()\n    ?: settingsObject.path\nval t = File(p).readText()\n"},
		"compound assignment":                     {"app/build.gradle.kts", "var p = \"fixtures/\"\np += settingsObject.path\nval t = file(p).readText()\n"},
		"reassignment":                            {"app/build.gradle.kts", "var p = \"fixtures/a.json\"\np = settingsObject.path\nval t = file(p).readText()\n"},
		"joined names":                            {"app/build.gradle.kts", "val left = \"fix\"\nval right = \"tures\"\nandroid.sourceSets[\"test\"].resources.srcDir(left + right)\n"},
		"unbraced if":                             {"app/build.gradle.kts", "var p = \"fixtures/\"\nif (true) p += settingsObject.path\nval t = file(p).readText()\n"},
		"grouped join":                            {"app/build.gradle.kts", "val left = \"fix\"\nval right = \"tures\"\nandroid.sourceSets[\"test\"].resources.srcDir((left) + (right))\n"},
		"module directory":                        {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDir(projectDir)\n"},
		"named child":                             {"app/build.gradle.kts", "val base = file(\"fixtures\")\nval child = \"../core/x.json\"\nval text = File(base, child).readText()\n"},
		"module directory alias":                  {"app/build.gradle.kts", "val d = layout.projectDirectory.asFile\nandroid.sourceSets[\"test\"].resources.srcDir(d)\n"},
		"module directory path":                   {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDir(projectDir.path)\n"},
		"module directory file":                   {"app/build.gradle.kts", "val d = file(\".\")\nandroid.sourceSets[\"test\"].resources.srcDir(d.absolutePath)\n"},
		"working directory read":                  {"app/build.gradle.kts", "val s = java.io.FileInputStream(\"core/fixtures/data.properties\")\n"},
		"working directory name":                  {"app/build.gradle.kts", "val p = \"core/x.json\"\nval t = File(p).readText()\n"},
		"module directory list":                   {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs(listOf(projectDir))\n"},
		"module directory element":                {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs(\"src/x\", projectDir)\n"},
		"grouped working directory read":          {"app/build.gradle.kts", "val s = FileInputStream((\"core/x.properties\"))\n"},
		"grouped module directory":                {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDir((projectDir))\n"},
		"grouped module directory path":           {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDir(((projectDir).path))\n"},
		"collection add":                          {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\ndirs.add(settingsObject.path)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection apply":                        {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\ndirs.apply { add(other) }\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection index":                        {"app/build.gradle.kts", "val dirs = arrayOf(\"fixtures\")\ndirs[0] = other\nandroid.sourceSets[\"test\"].resources.srcDirs(*dirs)\n"},
		"helper module directory":                 {"app/build.gradle.kts", "fun fixtures() = projectDir\nandroid.sourceSets[\"test\"].resources.srcDir(fixtures())\n"},
		"helper working directory read":           {"app/build.gradle.kts", "fun data() = \"core/x.json\"\nval t = File(data()).readText()\n"},
		"assigned module directory list":          {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs = listOf(projectDir)\n"},
		"typed module directory list":             {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs(listOf<File>(projectDir))\n"},
		"quoted module directory":                 {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs = listOf(\".\")\n"},
		"quoted module directory slash":           {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDir(\"./\")\n"},
		"root quoted module directory":            {"build.gradle.kts", "subprojects { sourceSets { test { resources.srcDirs = listOf(\".\") } } }\n"},
		"lambda module directory":                 {"app/build.gradle.kts", "listOf(projectDir).forEach { d -> android.sourceSets[\"test\"].resources.srcDir(d) }\n"},
		"lambda module directory path":            {"app/build.gradle.kts", "listOf(projectDir).forEach { d -> android.sourceSets[\"test\"].resources.srcDir(d.path) }\n"},
		"lambda module directory file":            {"app/build.gradle.kts", "listOf(projectDir).forEach { d -> android.sourceSets[\"test\"].resources.srcDir(file((d).absolutePath)) }\n"},
		"loop module directory path":              {"app/build.gradle.kts", "for (d in listOf(projectDir)) android.sourceSets[\"test\"].resources.srcDir(d.toString())\n"},
		"implicit lambda module directory":        {"app/build.gradle.kts", "listOf(projectDir).forEach { android.sourceSets[\"test\"].resources.srcDir(it) }\n"},
		"loop module directory":                   {"app/build.gradle.kts", "for (d in listOf(projectDir)) {\n    android.sourceSets[\"test\"].resources.srcDir(d)\n}\n"},
		"mapped module directory list":            {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs(listOf(projectDir).map { it })\n"},
		"converted module directory list":         {"app/build.gradle.kts", "val dirs = listOf(projectDir)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs.toList())\n"},
		"helper parameter working directory read": {"app/build.gradle.kts", "fun load(p: String) = File(p).readText()\nval data = load(\"core/fixtures/data.json\")\n"},
		"lambda working directory read":           {"app/build.gradle.kts", "listOf(\"core/x.json\").forEach { File(it).readText() }\n"},
		"converted working directory read":        {"app/build.gradle.kts", "val p = \"core/fixtures/data.json\"\nval t = File(p.toString()).readText()\n"},
		"template working directory read":         {"app/build.gradle.kts", "val p = \"core/fixtures\"\nval t = File(\"$p/data.json\").readText()\n"},
		"collection passed to a helper":           {"app/build.gradle.kts", "fun addDirs(d: MutableList<String>) { d.add(projectDir.path) }\nval dirs = mutableListOf(\"safe\")\naddDirs(dirs)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection extension":                    {"app/build.gradle.kts", "fun MutableList<String>.addDir() { add(projectDir.path) }\nval dirs = mutableListOf(\"safe\")\ndirs.addDir()\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"assigned module directory element":       {"app/build.gradle.kts", "android.sourceSets[\"test\"].resources.srcDirs = listOf(\"src/x\", projectDir.path)\n"},
		"helper argument module directory":        {"app/build.gradle.kts", "fun identity(p: File) = p\nandroid.sourceSets[\"test\"].resources.srcDir(identity(projectDir))\n"},
		"helper argument working directory read":  {"app/build.gradle.kts", "fun identity(p: String) = p\nval t = File(identity(\"core/x.json\")).readText()\n"},
		"plus-assigned collection":                {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\ndirs += settingsObject.path\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection alias":                        {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = dirs\nalias.add(providers.gradleProperty(\"fixturesDir\").get())\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"grouped collection alias":                {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = (dirs)\nalias.add(fixtureHome)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"grouped kotlin collection alias":         {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = ((dirs))\nalias.add(providers.gradleProperty(\"fixturesDir\").get())\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"file collection setFrom":                 {"app/build.gradle.kts", "val dirs = files(\"fixtures\")\ndirs.setFrom(fixtureHome)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"file collection from":                    {"app/build.gradle.kts", "val dirs = files(\"fixtures\")\ndirs.from(providers.gradleProperty(\"fixturesDir\").get())\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"cast collection alias":                   {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = (dirs as MutableList<String>)\nalias.add(providers.gradleProperty(\"fixturesDir\").get())\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"bare cast alias":                         {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = dirs as MutableList<String>\nalias.add(fixtureHome)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"nested generic cast":                     {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nval alias = dirs as? MutableList<Comparable<String>>\nalias!!.add(providers.gradleProperty(\"fixturesDir\").get())\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"alias passed to a helper":                {"app/build.gradle.kts", "fun addDirs(d: MutableList<String>) { d.add(providers.gradleProperty(\"fixturesDir\").get()) }\nval dirs = mutableListOf(\"safe\")\nval alias = dirs\naddDirs(alias)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection passed to an unknown call":    {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nregisterDirs(dirs)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection copied into another":          {"app/build.gradle.kts", "val dirs = listOf(\"fixtures\")\nother += dirs\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"copied collection read":                  {"app/build.gradle.kts", "val dirs = listOf(\"fixtures\")\nval other = extra[\"dirs\"] as MutableList<String>\nother += dirs\nandroid.sourceSets[\"test\"].resources.srcDirs(other)\n"},
		"helper-returned child leaves its base":   {"app/build.gradle.kts", "fun fixtureChild() = \"../fixtures/data.json\"\nfun load(base: File, child: String) = base.resolve(child).readText()\nval t = load(file(\"data\"), fixtureChild())\n"},
		"bound child leaves its base":             {"app/build.gradle.kts", "val up = \"../fixtures/data.json\"\nfun load(base: File, child: String) = base.resolve(child).readText()\nval t = load(file(\"data\"), up)\n"},
		"helper child leaves its base":            {"app/build.gradle.kts", "fun load(base: File, child: String) = base.resolve(child).readText()\nval t = load(file(\"data\"), \"../fixtures/x.json\")\n"},
		"joined string path":                      {"app/build.gradle.kts", "var p = \"fix\"\np += \"tures/data\"\nandroid.sourceSets[\"test\"].resources.srcDir(p)\n"},
		"assignment value on the next line":       {"app/build.gradle.kts", "sourceSets { test { resources.srcDirs =\n        setOf(projectDir) } }\n"},
		"name taken as a path":                    {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(file(\"unused/fixtures\").name) } }\n"},
		"converted name taken as a path":          {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(file(\"unused/fixtures\").name.toString()) } }\n"},
		"wrapped name taken as a path":            {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(file(file(\"unused/fixtures\").name)) } }\n"},
		"helper name taken as a path":             {"app/build.gradle.kts", "fun fixtures() = file(\"unused/fixtures\").name\nsourceSets { test { resources.srcDir(fixtures()) } }\n"},
		"block helper name taken as a path":       {"app/build.gradle.kts", "fun fixtures(): String {\n    return file(\"unused/fixtures\").name\n}\nsourceSets { test { resources.srcDir(fixtures()) } }\n"},
		"project name taken as a path":            {"app/build.gradle.kts", "val fixtures = file(name)\nsourceSets { test { resources.srcDir(fixtures) } }\n"},
		"project path taken as a path":            {"app/build.gradle.kts", "sourceSets { test { resources.srcDir(path) } }\n"},
		"listed name taken as a path":             {"app/build.gradle.kts", "sourceSets { test { resources.srcDirs(listOf(file(\"unused/fixtures\").name)) } }\n"},
		"typed list name taken as a path":         {"app/build.gradle.kts", "sourceSets { test { resources.srcDirs(listOf<String>(file(\"unused/fixtures\").name)) } }\n"},
		"assigned list name taken as a path":      {"app/build.gradle.kts", "sourceSets { test { resources.srcDirs = listOf(file(\"unused/fixtures\").name) } }\n"},
		"reassigned name taken as a path":         {"app/build.gradle.kts", "var p = \"unused\"\np = file(\"unused/fixtures\").name\nsourceSets { test { resources.srcDir(p) } }\n"},
		"name under the module directory":         {"app/build.gradle.kts", "val f = file(\"unused/fixtures\")\nsourceSets { test { resources.srcDir(File(projectDir, f.name)) } }\n"},
		"name under a bound module directory":     {"app/build.gradle.kts", "val f = file(\"unused/fixtures\")\nval d = projectDir\nval t = File(d, f.name).readText()\n"},
		"name under a looped module directory":    {"app/build.gradle.kts", "val f = file(\"unused/fixtures\")\nlistOf(projectDir).forEach { d -> android.sourceSets[\"test\"].resources.srcDir(File(d, f.name)) }\n"},
		"name under a passed module directory":    {"app/build.gradle.kts", "val f = file(\"unused/fixtures\")\nfun add(d: File) { android.sourceSets[\"test\"].resources.srcDir(File(d, f.name)) }\nadd(projectDir)\n"},
		"name under a dotted module directory":    {"app/build.gradle.kts", "val f = file(\"unused/fixtures\")\nsourceSets { test { resources.srcDir(File(File(projectDir, \".\"), f.name)) } }\n"},
		"bound name taken as a path":              {"app/build.gradle.kts", "val n = file(\"unused/fixtures\").name\nsourceSets { test { resources.srcDir(n) } }\n"},
		"directory set add":                       {"app/build.gradle.kts", "val fixtureHome = settingsObject.path\nkotlin.sourceSets.main { kotlin.directories.add(fixtureHome) }\n"},
		"directory set addAll":                    {"app/build.gradle.kts", "kotlin.sourceSets.main { java.directories.addAll(listOf(settingsObject.path)) }\n"},
		"unlisted collection call":                {"app/build.gradle.kts", "val dirs = mutableListOf(\"a\")\ndirs.fill(settingsObject.path)\n"},
		"collection returned":                     {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nfun share() = dirs\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection alias in a block":             {"app/build.gradle.kts", "val dirs = mutableListOf(\"fixtures\")\nrun { val alias = dirs; alias.add(providers.gradleProperty(\"fixturesDir\").get()) }\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"collection add module directory":         {"app/build.gradle.kts", "val dirs = mutableListOf<Any>(\"fixtures\")\ndirs.add(projectDir)\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"plus-assigned module directory":          {"app/build.gradle.kts", "val dirs = mutableListOf<Any>(\"fixtures\")\ndirs += projectDir\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\n"},
		"helper parameter module directory":       {"app/build.gradle.kts", "fun addFixtures(p: File) { android.sourceSets[\"test\"].resources.srcDir(p) }\naddFixtures(projectDir)\n"},
		"zip file":                                {"app/build.gradle.kts", "val z = ZipFile(settingsObject.path)\n"},
		"shadowed parameter":                      {"app/build.gradle.kts", "fun load(name: String) = file(name).readText()\nval t = load(settingsObject.path)\n"},
		"lambda over lookup":                      {"app/build.gradle.kts", "val xs = listOf(\"a\").map { System.getenv(it) }\nval t = xs.map { file(it).readText() }\n"},
	} {
		files := fixture()
		files[edit[0]] = &fstest.MapFile{Data: []byte(edit[1])}
		if got := Select(files, config(), changed, nil); !got.Full {
			t.Errorf("%s: an unplaced read narrowed: %+v", name, got)
		}
	}
	for name, build := range map[string]string{
		"placed":      "val base = file(\"fixtures\")\nval t = File(base, \"a.json\").readText()\nval u = listOf(\"b\").map { file(it).readText() }\n",
		"project dir": "val t = File(projectDir, \"x.json\").readText()\nval d = File(temporaryDir, \"w\").apply { mkdirs() }\nFile(d, \"a\").writeBytes(ByteArray(0))\n",
		"vouched":     "val t = File(fixtureHome).readText()\n",
		"followed collection uses": "val dirs = mutableListOf(\"fixtures\")\nval n = dirs.size\nfor (d in dirs) println(d)\n" +
			"dirs.forEach { println(it) }\nandroid.sourceSets[\"test\"].resources.srcDirs(dirs)\nandroid.sourceSets[\"test\"].java.srcDirs = dirs\n" +
			"android.defaultConfig.ndk { abiFilters += dirs }\nval more = mutableListOf(\"b\")\nmore += dirs\nandroid.sourceSets[\"test\"].assets.srcDirs(more)\n" +
			"kotlin.sourceSets.main { kotlin.directories.add(\"src/extra\") }\nval hasExtra = dirs.contains(\"extra\")\nmore.add(\"c\")\n" +
			"val text = listOf(\"a\").joinToString(\"\")\nval bytes = text.toByteArray(Charsets.UTF_8)\n",
		"helper calls": "fun load(f: File, n: String = \"a\"): String { return f.resolve(n).readText() }\n" +
			"fun fixture(dir: File): File = dir.apply { mkdirs() }\nval a = load(fixture(file(\"x\")))\nval b = load(n = \"b\", f = file(\"y\"))\n",
		"declared built-in":   "val path = \"fixtures/a.json\"\nval t = file(path).readText()\nval u = file(\"b\").path\n",
		"published component": "publishing { publications { create<MavenPublication>(\"release\") { from(components[\"release\"]) } } }\n",
		"chained lambdas": "val abis = listOf(\"arm64\")\nval missing = (listOf(\"a\") + abis.flatMap { listOf(\"lib/$it/x.so\") })\n" +
			"    .filterNot { file(it).isFile }\nfile(\"img\").listFiles { f -> f.extension == \"png\" }?.sortedBy { it.name }\n" +
			"    ?.forEach { src -> src.copyTo(File(file(\"out\"), src.name)) }\n" +
			"file(\"golden\").listFiles()?.forEach { c -> File(file(\"base\"), c.name).readBytes() }\n",
	} {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(build)}
		vouched := config()
		vouched.ComputedReads = map[string][]string{":app": {"fixtureHome"}}
		if got := Select(files, vouched, changed, nil); got.Full || !slices.Equal(got.Tasks, []string{":feature-x:testDebugUnitTest"}) {
			t.Errorf("%s: a placed read did not narrow: %+v", name, got)
		}
	}
}

// GMS-V0-004: a settings read the reader cannot place selects Full, a
// callable reference and a backticked name included, unless
// gradle.computedSettings vouches for it; a placed literal, a message and a
// name that needs its backticks still narrow, and a literal some unknown call
// takes makes that path Full (V1-5813).
func TestGMSV0004UnplacedSettingsReadFailsClosed(t *testing.T) {
	settings := func(lines string) fstest.MapFS {
		files := fixture()
		files["settings.gradle.kts"].Data = append(append([]byte(nil), files["settings.gradle.kts"].Data...), lines...)
		return files
	}
	core := []string{"core/src/main/kotlin/Core.kt"}
	for name, tc := range map[string]struct {
		lines   string
		vouches []string
	}{
		"file reference":        {"val v = System.getenv(\"URL_FILE\")?.let(::file)\n", []string{"::file"}},
		"constructor reference": {"val v = listOf(p).map(::File).first().readText()\n", nil},
		"undeclared":            {"val v = File(settingsObject.path).readText()\n", []string{"settingsObject.path", "File(settingsObject.path)"}},
		"backticked call":       {"val v = `file`(p).readText()\n", nil},
		"stream":                {"val v = java.io.FileInputStream(p).readBytes()\n", nil},
	} {
		if got := Select(settings(tc.lines), config(), core, nil); !got.Full {
			t.Errorf("%s: an unplaced settings read narrowed: %+v", name, got)
		}
		if tc.vouches == nil {
			continue
		}
		vouched := config()
		vouched.ComputedSettings = tc.vouches
		if got := Select(settings(tc.lines), vouched, core, nil); got.Full {
			t.Errorf("%s: a vouched settings read was not accepted: %+v", name, got)
		}
	}
	for name, lines := range map[string]string{
		"message":         "logger.lifecycle(\"composite kit from core and app\")\n",
		"backticked name": "plugins { `java-library` }\n",
		"literal":         "val v = file(\"gradle/repo-url.txt\").readText()\n",
	} {
		if got := Select(settings(lines), config(), core, nil); got.Full {
			t.Errorf("%s: made a core change Full: %+v", name, got)
		}
	}
	for name, lines := range map[string]string{
		"command argument": "val v = providers.exec { commandLine(\"cat\", \"core/repo-url.txt\") }\n",
		"command line":     "val v = run(\"cat core/repo-url.txt\")\n",
	} {
		if got := Select(settings(lines), config(), []string{"core/repo-url.txt"}, nil); !got.Full {
			t.Errorf("%s: a change to the path it names narrowed: %+v", name, got)
		}
		if got := Select(settings(lines), config(), core, nil); got.Full {
			t.Errorf("%s: made another core change Full: %+v", name, got)
		}
	}
}

// GMS-V0-004: code that gives a file read or a project lookup another name
// selects Full, and so does a computed path under a less common path call,
// unless gradle.computedReads vouches for the text the reason names (V1-5813).
func TestGMSV0004RenamedReadFailsClosed(t *testing.T) {
	core := []string{"core/src/main/kotlin/Core.kt"}
	build := func(path, text string) fstest.MapFS {
		files := fixture()
		files[path] = &fstest.MapFile{Data: []byte(text)}
		return files
	}
	for name, tc := range map[string]struct{ text, vouch string }{
		"import alias":       {"import java.io.FileInputStream as FixtureInput\nval s = FixtureInput(System.getenv(\"FIXTURE_FILE\"))\n", "import java.io.FileInputStream as FixtureInput"},
		"member import":      {"import java.nio.file.Paths.get\nval s = get(fixtureHome).toFile()\n", "import java.nio.file.Paths.get"},
		"type alias":         {"typealias FixtureInput = java.io.FileInputStream\nval s = FixtureInput(fixtureHome)\n", "typealias FixtureInput"},
		"project reference":  {"listOf(\":core\").map(::project).forEach { dependencies.add(\"implementation\", it) }\n", "::project"},
		"bound reference":    {"listOf(\":core\").map(project::project).forEach { dependencies.add(\"implementation\", it) }\n", "::project"},
		"quoted reference":   {"listOf(\":core\").map(::`project`)\n", ""},
		"stream constructor": {"val s = listOf(fixtureHome).map(java.io::FileInputStream)\n", ""},
		"own name for file":  {"fun project(p: String) = p\nlistOf(\":core\").map(::project)\n", ""},
		"archive":            {"val s = zipTree(fixtureHome)\n", "fixtureHome"},
		"file system":        {"val s = java.nio.file.FileSystems.getDefault().getPath(fixtureHome)\n", "fixtureHome"},
		"text resource":      {"val s = resources.text.fromFile(fixtureHome)\n", ""},
		"manifest":           {"android.sourceSets[\"test\"].manifest.srcFile(fixtureHome)\n", "fixtureHome"},
	} {
		files := build("app/build.gradle.kts", tc.text)
		if got := Select(files, config(), core, nil); !got.Full {
			t.Errorf("%s: a renamed read narrowed: %+v", name, got)
		}
		if tc.vouch == "" {
			continue
		}
		vouched := config()
		vouched.ComputedReads = map[string][]string{":app": {tc.vouch}}
		if got := Select(files, vouched, core, nil); got.Full {
			t.Errorf("%s: a vouched name was not accepted: %+v", name, got)
		}
	}
	if got := Select(build("build.gradle.kts", "import java.io.File as F\n"), config(), core, nil); !got.Full {
		t.Errorf("a root build import alias narrowed: %+v", got)
	}
	for name, text := range map[string]string{
		"class":        "tasks.withType(Test::class.java)\n",
		"own function": "fun label(p: String) = p.trim()\nval s = listOf(\"a\").map(::label)\n",
		"string check": "val ok = listOf(\"a\").all(text::contains)\n",
		"plain import": "import java.util.Properties\nval p = Properties()\n",
		"message":      "logger.lifecycle(\"import a.B as C, typealias D, ::file\")\n",
	} {
		if got := Select(build("app/build.gradle.kts", text), config(), core, nil); got.Full {
			t.Errorf("%s: harmless code selected Full: %+v", name, got)
		}
	}
}

// GMS-V0-004: a dependency reached through projects other than as
// projects.name, a handle on another project, and a read or project lookup
// inside a string template each select Full; message templates do not (V1-5813).
func TestGMSV0004TemplateAndProjectHandlesFailClosed(t *testing.T) {
	core := []string{"core/src/main/kotlin/Core.kt"}
	run := func(text string, vouch ...string) Selection {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(text + "\n")}
		c := config()
		c.ComputedReads = map[string][]string{":app": vouch}
		return Select(files, c, core, nil)
	}
	for _, text := range []string{
		"dependencies { implementation(projects?.core) }",
		"val refs = projects\ndependencies { implementation(refs.core) }",
		"dependencies { with(projects) { implementation(core) } }",
		`val s = "${FileInputStream(fixtureHome).read()}"`,
		`val s = """${FileInputStream(fixtureHome).read()}"""`,
		`val s = "x ${if (y) "a" else fixtureHome.readText()} z"`,
		`val s = "${label("${file(fixtureHome)}")}"`,
		`val s = "${listOf(p).map(::file)}"`,
		`val s = "${pick("x", projects.core)}"`,
		`val s = "${pick("x", project(":core"))}"`,
		`val s = "${file(fixtureHome)`,
		`val s = parent!!.file("core/src/main")`,
		`val s = project.parent?.file("core/src/main")`,
		`val s = gradle.rootProject.file("core/src/main")`,
		`val s = with(rootProject) { file("core/src/main") }`,
		`val s = rootProject?.file("core/src/main")`,
		`val s = tasks.getByPath(":core:jar").outputs`,
		`evaluationDependsOn(":core")`,
		`val s = java.util.Scanner(fixtureHome)`,
		`val s = URL(fixtureHome).openStream()`,
		`val s = providers.fileContents(fixtureProp).asText`,
	} {
		if got := run(text); !got.Full {
			t.Errorf("%s narrowed: %+v", text, got)
		}
	}
	for _, text := range []string{
		`val s = "${doc.name} says 'no: ${if (shipped) "yes" else "no"}' ${it.joinToString()}"`,
		`val s = "${Foo::class.java} uses file(p)"`,
		`val s = '"'` + "\n" + `val r = "v"`,
		`publishing { pom { parent = "x" } }`,
	} {
		if got := run(text); got.Full {
			t.Errorf("%s selected Full: %+v", text, got)
		}
	}
	// Moved out of the string, the read is vouched for by its argument.
	if got := run("val b = FileInputStream(fixtureHome).read()\nval s = \"${b}\"", "fixtureHome"); got.Full {
		t.Errorf("a vouched read outside the template was not accepted: %+v", got)
	}
}

// GMS-V0-004: a name the reader does not know selects Full, as does a known
// path member with no receiver in sight; known, declared and vouched names do
// not (V1-5813).
func TestGMSV0004UnknownNameFailsClosed(t *testing.T) {
	run := func(file, text string, known ...string) Selection {
		c := config()
		c.KnownNames = known
		files := fixture()
		files[file] = &fstest.MapFile{Data: []byte(text + "\n")}
		return Select(files, c, []string{"core/src/main/kotlin/Core.kt"}, nil)
	}
	for _, text := range []string{
		`val v = with(file("fixtures")) { resolve("../data/value.txt") }`,
		`val v = URL("file:../core/x").openStream()`,
		`val v = slurp("x")`,
		`val v = "x".loadIt()`,
		`val v = "${slurp("x")}"`,
		`val v = this.resolve("x")`,
		`val v = projectDir.run { file("x") }`,
		`val v = projectDir.apply { listFiles() }`,
		`fun Project.helper() = 1`,
		`val v = projectDir.parentFile.listFiles()`,
		`val v = projectDir.parent`,
		`val v = layout.projectDirectory.asFile.parentFile.walkTopDown()`,
		`repositories { maven { url = "../core/repo" } }`,
		`android.sourceSets["test"].manifest.srcFile("/work/repo/core/AndroidManifest.xml")`,
		`val v = zipTree("/work/repo/core/x.zip")`,
		`val v = tarTree("C:/repo/core/x.tar")`,
		`val v = "/" + "work"`,
		`val v = exec { commandLine("sh", "-c", "cat ../core/x") }`,
		`val v = exec { commandLine("sh", "-c", "cd ../core && cat x") }`,
		`tasks.withType<Test> { args("--dir=../core/x") }`,
		`tasks.withType<Test> { args("-I/work/repo/core") }`,
	} {
		if got := run("app/build.gradle.kts", text); !got.Full {
			t.Errorf("%s narrowed: %+v", text, got)
		}
	}
	if got := run("build.gradle.kts", `val v = slurp("x")`); !got.Full {
		t.Errorf("an unknown name in the root build narrowed: %+v", got)
	}
	if got := run("build.gradle.kts", `subprojects { tasks.named("test") { dependsOn(":core:jar") } }`); !got.Full {
		t.Errorf("a task path in a root project block narrowed: %+v", got)
	}
	for _, text := range []string{
		`val label = "slurp(x) reads nothing"`,
		"fun helper(n: Int) = n + 1\nval v = helper(2)",
		"import com.example.Thing\nval v = listOf(1, 2).map { it + 1 }",
		`tasks.register("gen") { doLast { println("done") } }`,
		`repositories { maven { url = uri("https://example.com/m2") } }`,
	} {
		if got := run("app/build.gradle.kts", text); got.Full {
			t.Errorf("%s selected Full: %+v", text, got)
		}
	}
	if got := run("app/build.gradle.kts", `val v = slurp("x")`, "slurp"); got.Full {
		t.Errorf("a vouched name selected Full: %+v", got)
	}
}

// GMS-V0-004: a parser or a repository takes its path as text, so one that is
// not plainly a file or a web address fails closed. The same words in a message
// read nothing; code in the message's template does.
func TestGMSV0004PathGivenAsText(t *testing.T) {
	const parser = "groovy.json.JsonSlurper()"
	const p = "val p = providers.gradleProperty(\"x\").get()\n"
	run := func(file, text string, vouched ...string) Selection {
		c := config()
		c.ComputedReads = map[string][]string{":app": vouched}
		files := fixture()
		files[file] = &fstest.MapFile{Data: []byte(p + text + "\n")}
		return Select(files, c, []string{"core/src/main/kotlin/Core.kt"}, nil)
	}
	for _, text := range []string{
		parser + ".parse(p)",
		parser + ".parse(\"fixtures/x.xml\")",
		parser + ".parse(\n p\n)",
		parser + ".parse(file(\"a.xml\").path)",
		parser + ".parse(if (true) p else file(\"a.xml\"))",
		"listOf(p).forEach { " + parser + ".parse(it) }",
		"val f = file(\"a.xml\")\nlistOf(p).forEach { f -> " + parser + ".parse(f) }",
		"val f = file(\"a.xml\")\nmapOf(p to p).forEach { (k, f) -> " + parser + ".parse(f) }",
		"val f = file(\"a.xml\")\nfor (f in listOf(p)) " + parser + ".parse(f)",
		"val f = file(\"a.xml\")\nfun read(f: String) = " + parser + ".parse(f)",
		"val it = file(\"a.xml\")\nlistOf(p).forEach { " + parser + ".parse(it) }",
		"val it = file(\"a.xml\")\n" + parser + ".parse(it)",
		"if (true) { val f = file(\"a.xml\") }\n" + parser + ".parse(f)",
		parser + ".parse(f)\nval f = file(\"a.xml\")",
		"val f = file(\"a.xml\")\nwith(p) { " + parser + ".parse(f) }",
		"val f = file(\"a.xml\")\np.apply { " + parser + ".parse(f) }",
		"val f = file(\"a.xml\")\np.run { " + parser + ".parse(f) }",
		"val f = file(\"a.xml\")\nwith(p) { " + parser + ".parse(this) }",
		"val f = file(\"a.xml\")\nwith(p) { " + parser + ".parse(this.f) }",
		"println(\"${" + parser + ".parse(p)}\")",
		"repositories { maven { url(p) } }",
		"repositories { maven { url = p } }",
		"repositories { maven(p) }",
		"repositories { maven() { url = p } }",
		"repositories { maven( ) { url(p) } }",
		"repositories { maven { url = if (true) uri(\"https://a.b\") else p } }",
		"println(\"${repositories { maven { url(p) } }}\")",
	} {
		if got := run("app/build.gradle.kts", text); !got.Full || !strings.Contains(got.Reason, "reads a path from") {
			t.Errorf("%s was not refused as a path: %+v", text, got)
		}
		if got := run("build.gradle.kts", text); !got.Full || !strings.Contains(got.Reason, "reads a path from") {
			t.Errorf("%s was not refused as a path in the root build: %+v", text, got)
		}
	}
	for _, text := range []string{
		"logger.lifecycle(\"url = 'local'\")",
		"logger.lifecycle(\"parse('x')\")",
		"logger.lifecycle(\"\"\"url(p) parse(p)\"\"\")",
		parser + ".parse(file(\"a.xml\"))",
		"val f = file(\"a.xml\")\n" + parser + ".parse(f)",
		"tasks.register(\"x\") { val f = file(\"a.xml\")\n" + parser + ".parse(f) }",
		"repositories { maven { url = uri(\"https://a.b\") } }",
		"repositories { maven(\"https://a.b\") }",
		"repositories { maven() { url = uri(\"https://a.b\") } }",
		"repositories { maven { url = if (true) { uri(\"https://a.b\") } else { uri(\"https://c.d\") } } }",
	} {
		if got := run("app/build.gradle.kts", text); got.Full {
			t.Errorf("%s selected Full: %+v", text, got)
		}
	}
	if got := run("app/build.gradle.kts", parser+".parse(p)", "parse(p)"); got.Full {
		t.Errorf("a vouched use selected Full: %+v", got)
	}
	if got := run("app/build.gradle.kts", parser+".parse(p)", "p"); !got.Full {
		t.Errorf("a vouch for another use of the value covered the parser: %+v", got)
	}
}

// GMS-V0-002: a knownNames entry is one plain name.
func TestGMSV0002KnownNames(t *testing.T) {
	for _, name := range []string{"", "a.b", "a b", "a(", "1a"} {
		c := config()
		c.KnownNames = []string{name}
		if c.Validate() == nil {
			t.Errorf("knownNames accepted %q", name)
		}
	}
	c := config()
	c.KnownNames = []string{"slurp"}
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
}

// GMS-V0-004: a task path into another module is a dependency on it, and a
// computed one fails closed. A systemProperty value is a path, not a key.
// A build that walks or copies its whole directory reads the modules nested in it.
func TestGMSV0004OwnDirectoryReachesNestedModules(t *testing.T) {
	for text, affected := range map[string]bool{
		`projectDir.copyRecursively(file("../snapshot"), overwrite = true)`: true,
		`val d = projectDir` + "\n" + `d.walk().toList()`:                   true,
		`layout.projectDirectory.asFileTree.files`:                          true,
		`tasks.withType<Test> { workingDir = projectDir }`:                  true,
		`projectDir.resolve("src").walk().toList()`:                         false,
		`val v = "$projectDir/src/x.txt"`:                                   false,
	} {
		files := fstest.MapFS{
			"settings.gradle.kts":           {Data: []byte("include(\":app\", \":app:fixtures\")\n")},
			"build.gradle.kts":              {Data: []byte("")},
			"app/build.gradle.kts":          {Data: []byte(text + "\n")},
			"app/fixtures/build.gradle.kts": {Data: []byte("")},
		}
		cfg := config()
		cfg.Modules = nil
		got := Select(files, cfg, []string{"app/fixtures/data.txt"}, nil)
		if got.Full || slices.Contains(got.Tasks, ":app:testDebugUnitTest") != affected {
			t.Errorf("%s: want :app affected %t, got %+v", text, affected, got)
		}
	}
}

// A task path held in a name still reaches the call that takes the name.
func TestGMSV0004NamedTaskPathIsADependency(t *testing.T) {
	run := func(root, app, changed string) Selection {
		files := fstest.MapFS{
			"settings.gradle.kts":           {Data: []byte("include(\":app\", \":app:fixtures\", \":core\")\n")},
			"build.gradle.kts":              {Data: []byte(root + "\n")},
			"app/build.gradle.kts":          {Data: []byte(app + "\n")},
			"app/fixtures/build.gradle.kts": {Data: []byte("")},
			"core/build.gradle.kts":         {Data: []byte("")},
		}
		cfg := config()
		cfg.Modules = nil
		cfg.KnownNames = []string{"wiring"}
		return Select(files, cfg, []string{changed}, nil)
	}
	call := "\n" + `tasks.named("test") { dependsOn(gen) }`
	for _, app := range []string{
		`val gen = "fixtures:gen"` + call,
		`val gen = listOf("fixtures:gen")` + call,
		`val gen = "fixtures:$x"` + call,
		`val gen: String by project` + call,
		`val gen = findProperty("gen") as String` + call,
		`var gen = "clean"` + "\n" + `gen = providers.gradleProperty("gen").get()` + call,
		`val gen = mutableListOf("clean")` + "\n" + `gen.add(providers.gradleProperty("gen").get())` + call,
		`val gen = "clean"` + "\n" + `listOf(findProperty("gen")).forEach { gen -> dependsOn(gen) }`,
		`val gen = "clean"` + "\n" + `fun wire(gen: String) { tasks.named("test") { dependsOn(gen) } }`,
		`val it = "clean"` + "\n" + `listOf(findProperty("gen")).forEach { tasks.named("test") { dependsOn(it) } }`,
		`val gen = "clean"` + "\n" + `mapOf("a" to findProperty("gen")).forEach { (a, gen) -> tasks.named("test") { dependsOn(gen) } }`,
		`val gen = "clean"` + "\n" + `with(wiring) { tasks.named("test") { dependsOn(gen) } }`,
		`val gen = "clean"` + "\n" + `wiring.apply { tasks.named("test") { dependsOn(gen) } }`,
		`val gen = "clean"` + "\n" + `wiring.run { tasks.named("test") { dependsOn(gen) } }`,
		`val gen = "clean"` + "\n" + `with(wiring) { tasks.named("test") { dependsOn(this.gen) } }`,
		`val description = "clean"` + "\n" + `tasks.named("test") { dependsOn(description) }`,
		`if (true) { val gen = "clean" }` + call,
		`tasks.named("test") { dependsOn(gen) }` + "\n" + `val gen = "clean"`,
		`tasks.named("test") { dependsOn("clean", findProperty("gen")) }`,
		`tasks.named("test") { dependsOn += findProperty("gen") }`,
		`val gen = ":gate"` + call,
		`tasks.named("test") { dependsOn(":gate") }`,
	} {
		if got := run("", app, "app/fixtures/data.txt"); !got.Full && !slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("%s missed :app: %+v", app, got)
		}
	}
	block := "\n" + `subprojects { tasks.named("test") { dependsOn(gen) } }`
	for _, root := range []string{
		`val gen = ":core:jar"` + block,
		`val gen = "core:$x"` + block,
		`val path = ":core:jar"` + "\n" + `val gen = path` + block,
		`val gen = mutableListOf<String>()` + "\n" + `gen.add(":core:jar")` + block,
		`val (gen, other) = listOf(":core:jar", "x")` + block,
		`val gen = tasks.register("gate") { dependsOn(":core:jar") }` + block,
		`val gen = providers.gradleProperty("gen").get()` + block,
		`tasks.register("gate") { dependsOn(":core:jar") }` + "\n" + `val gen = tasks.named("gate")` + block,
		`tasks.register("gate") { dependsOn(":core:jar") }` + "\n" + `val gen = tasks.register("top") { dependsOn("gate") }` + block,
		`val gen = tasks.register("top")` + "\n" + `tasks.configureEach { dependsOn(":core:jar") }` + block,
		`tasks.register("gate") { dependsOn(":core:jar") }` + "\n" + `val gen = tasks.named("gate")` + "\n" + `val sub = subprojects` + "\n" + `sub.forEach { it.tasks.named("test") { dependsOn(gen) } }`,
		`tasks.register("gate") { dependsOn(":core:jar") }` + "\n" + `afterEvaluate {` + "\n" + `val gen = tasks.named("gate")` + block + "\n}",
		`run {` + "\n" + `val gen = ":core:jar"` + block + "\n}",
		`val gen = mutableListOf<Any>()` + "\n" + `subprojects { gen.add(tasks.named("jar")) }` + "\n" + `subprojects { tasks.named("test") { inputs.files(gen) } }`,
		`var gen = "clean"` + "\n" + `gen = providers.gradleProperty("gen").get()` + block,
		`val gen = tasks.register("gate") { dependsOn(findProperty("gen")) }` + block,
		`subprojects { tasks.named("test") { dependsOn(rootProject.tasks.named("gate")) } }`,
		`subprojects.forEach { it.tasks.named("test") { dependsOn(":core:jar") } }`,
		`extra["gen"] = ":core:jar"`,
	} {
		if got := run(root, "", "core/x.txt"); !got.Full {
			t.Errorf("root %s narrowed: %+v", root, got)
		}
	}
	for _, root := range []string{
		`tasks.register("gate") { dependsOn(":core:jar") }`,
		`val gen = "clean"` + "\n" + `tasks.register("gate") { dependsOn(":core:jar") }` + block,
		`val gen: String = "clean"` + block,
		`val gen = tasks.register("gate") { group = "checks" }` + block,
		`val gen = tasks.register("gate") { group = "checks" }` + "\n" + `subprojects { pluginManager.withPlugin("maven-publish") { tasks.withType<Test>().configureEach { dependsOn(gen) } } }`,
		`val label = "x"` + "\n" + `tasks.register("gate") { dependsOn(":core:jar") }` + "\n" + `subprojects { tasks.named("test") { group = label } }`,
		`val gen = tasks.withType<Exec>().matching { it.name == "gate" }` + block,
	} {
		if got := run(root, "", "core/x.txt"); got.Full || slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("root %s: %+v", root, got)
		}
	}
}

// "fixtures:gen" in a root block is :app:fixtures:gen for :app, so no single
// module stands for it.
func TestGMSV0004RelativeTaskPathInARootBlock(t *testing.T) {
	run := func(root, app string) Selection {
		files := fixture()
		files["settings.gradle.kts"] = &fstest.MapFile{Data: []byte("include(\":app\", \":app:fixtures\", \":core\", \":bench\")\n")}
		files["build.gradle.kts"] = &fstest.MapFile{Data: []byte(root + "\n")}
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(app + "\n")}
		files["app/fixtures/build.gradle.kts"] = &fstest.MapFile{}
		files["core/build.gradle.kts"] = &fstest.MapFile{}
		files["bench/build.gradle.kts"] = &fstest.MapFile{}
		return Select(files, config(), []string{"app/fixtures/data.txt"}, nil)
	}
	const wire = `tasks.named("test") { dependsOn("fixtures:gen") }`
	for _, root := range []string{
		`subprojects { if (name == "app") { ` + wire + ` } }`,
		`subprojects { afterEvaluate { ` + wire + ` } }`,
		`subprojects.forEach { it.` + wire + ` }`,
		`allprojects { ` + wire + ` }`,
		`configure(subprojects) { ` + wire + ` }`,
		`val gen = "fixtures:gen"` + "\n" + `subprojects { tasks.named("test") { dependsOn(gen) } }`,
		`subprojects { tasks.create(mapOf("name" to "g", "dependsOn" to "fixtures:gen")) }`,
		`subprojects { tasks.named("test") { dependsOn("clean", "elsewhere:gen") } }`,
	} {
		if got := run(root, ""); !got.Full || !strings.Contains(got.Reason, "block that configures other projects") {
			t.Errorf("root %s: %+v", root, got)
		}
	}
	for _, app := range []string{
		`tasks.named("test") { dependsOn("elsewhere:gen") }`,
		`tasks.named("test") { dependsOn(":core:elsewhere:gen") }`,
		`tasks.named("test") { dependsOn(":core") }`,
	} {
		if got := run("", app); !got.Full || !strings.Contains(got.Reason, "computed or unknown path") {
			t.Errorf("unknown module in %s narrowed: %+v", app, got)
		}
	}
	for _, root := range []string{
		`subprojects { tasks.named("test") { dependsOn("clean") } }`,
		`subprojects { dependencies { add("testImplementation", "junit:junit:4.13.2") } }`,
	} {
		if got := run(root, ""); got.Full || slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("root %s: %+v", root, got)
		}
	}
}

func TestGMSV0004TaskPathIsADependency(t *testing.T) {
	run := func(text string) Selection {
		files := fixture()
		files["app/build.gradle.kts"] = &fstest.MapFile{Data: []byte(text + "\n")}
		return Select(files, config(), []string{"core/src/main/kotlin/Core.kt"}, nil)
	}
	for _, text := range []string{
		`tasks.named("test") { dependsOn(":core:jar") }`,
		`tasks.named("test") { dependsOn("jar", ":core:jar") }`,
		`val r = tasks.named(":core:jar").get().outputs.files`,
		`val dep = ":core"`,
		`android { targetProjectPath = ":core" }`,
		`tasks.withType<Test> { systemProperty("d", "../core/src") }`,
	} {
		if got := run(text); got.Full || !slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("%s missed :app: %+v", text, got)
		}
	}
	for _, text := range []string{
		`val p = "${dep}:jar"`,
		`val p = ":$dep:jar"`,
		`val dep = "core"` + "\n" + `val p = ":" + dep + ":jar"`,
		`tasks.named("test") { dependsOn(dep + ":jar") }`,
		`val p = listOf("", dep, "jar").joinToString(":")`,
		`val p = ":%s:jar".format(dep)`,
		`val p = dep.plus(":jar")`,
		`val p = (":core") + dep`,
		`val p = ":$dep"` + "\n" + `tasks.named("test") { dependsOn(p) }`,
		`listOf(":$dep").forEach { dependsOn(it) }`,
		`val p = "\u003acore\u003ajar"`,
		`tasks.named("test") { dependsOn(":$dep") }`,
	} {
		if got := run(text); !got.Full {
			t.Errorf("%s narrowed: %+v", text, got)
		}
	}
	for _, text := range []string{
		`tasks.named("test") { dependsOn(":app:gen") }`,
		`val p = "${project.path}:testDebugUnitTest"`,
		`val p = "$name: done"`,
		`val v = "1"` + "\n" + `dependencies { implementation("g:a:$v") }`,
		`val n = if (name.startsWith(":")) name else ":$name"` + "\n" + `check(n == "x")`,
	} {
		if got := run(text); got.Full || slices.Contains(got.Tasks, ":app:testDebugUnitTest") {
			t.Errorf("%s: %+v", text, got)
		}
	}
}
