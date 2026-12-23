package typescript

import (
	json "encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"
)

// spreadConfig is the JupyterLab shape: a required base this checkout does not hold, spread first.
const spreadConfig = "var baseConfig = require('@example/base/lib/config');\n" +
	"module.exports = { ...baseConfig, use: { ...baseConfig.use, video: 'on' }, projects: [\n" +
	"  { name: 'docs', testMatch: 'docs/**/*.test.ts' },\n  { name: 'app', testMatch: ['app/**/*.test.ts'], testIgnore: '**/skip/**' },\n] };\n"

// listedPlaywrightProject is one entry of a listing's config.projects.
func listedPlaywrightProject(name, testDir string, testMatch, testIgnore []string) map[string]any {
	return map[string]any{"name": name, "testDir": testDir, "testMatch": toAny(testMatch), "testIgnore": toAny(testIgnore)}
}

// spreadListing is a fixture of the config and a listing of its two projects, each with one file.
func spreadListing(t *testing.T, config string, projects []any) (string, []byte) {
	t.Helper()
	root := t.TempDir()
	write(t, root, "playwright.config.ts", config)
	write(t, root, "docs/a.test.ts", "test('a', async () => {});\n")
	write(t, root, "app/b.test.ts", "test('b', async () => {});\n")
	write(t, root, "app/skip/c.test.ts", "test('c', async () => {});\n")
	suites := []any{}
	for _, unit := range [][2]string{{"docs", "docs/a.test.ts"}, {"app", "app/b.test.ts"}} {
		suites = append(suites, map[string]any{"file": unit[1], "suites": []any{}, "specs": []any{map[string]any{"file": unit[1], "tests": []any{map[string]any{"projectName": unit[0]}}}}})
	}
	settings := map[string]any{"configFile": filepath.Join(root, "playwright.config.ts"), "rootDir": root, "shard": nil,
		"argv": []any{"node", "playwright", "test", "--list", "--reporter=json"}}
	if projects != nil {
		for _, project := range projects {
			entry := project.(map[string]any)
			entry["testDir"] = filepath.Join(root, entry["testDir"].(string))
		}
		settings["projects"] = projects
	}
	raw, err := json.Marshal(map[string]any{"config": settings, "suites": suites, "errors": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	return root, raw
}

func spreadProjects() []any {
	return []any{
		listedPlaywrightProject("docs", ".", []string{"docs/**/*.test.ts"}, nil),
		listedPlaywrightProject("app", ".", []string{`/app\/.*\.test\.ts$/`}, []string{"**/skip/**"}),
	}
}

// TJAA-V0-1164: the listing's own projects decide membership when only a spread hides it, the
// result says so, and the converter of a caller-supplied listing still refuses (TJAA-V0-019).
func TestPlaywrightOwnListMembership_TJAA_V0_1164(t *testing.T) {
	root, listing := spreadListing(t, spreadConfig, spreadProjects())
	raw, membership, err := PlaywrightDiscoveryFromOwnList(root, "playwright.config.ts", discoveryFixtureRevision, listing)
	if err != nil {
		t.Fatal(err)
	}
	if want := discoveryFixtureBytes(t, root, []PlaywrightDiscoveryUnit{{Project: "app", Test: "app/b.test.ts"}, {Project: "docs", Test: "docs/a.test.ts"}}); string(raw) != string(want) {
		t.Fatalf("receipt\n%s\nwant\n%s", raw, want)
	}
	if !strings.HasPrefix(membership, "top-level spread ...baseConfig ") || !strings.HasSuffix(membership, "; projects, testDir, testMatch and testIgnore were read from the listing") {
		t.Fatalf("membership %q", membership)
	}
	if raw, err := PlaywrightDiscoveryFromList(root, "playwright.config.ts", discoveryFixtureRevision, listing); err == nil || raw != nil || !strings.Contains(err.Error(), "test membership is not static") || !strings.Contains(err.Error(), "...baseConfig") {
		t.Fatalf("caller-supplied listing: raw=%s err=%v", raw, err)
	}
}

// TJAA-V0-1164: a config the static profile reads never takes membership from the listing.
func TestPlaywrightOwnListKeepsStaticMembership_TJAA_V0_1164(t *testing.T) {
	root, listing := multiProjectListFixture(t)
	want, err := PlaywrightDiscoveryFromList(root, "playwright.config.ts", discoveryFixtureRevision, listing)
	if err != nil {
		t.Fatal(err)
	}
	raw, membership, err := PlaywrightDiscoveryFromOwnList(root, "playwright.config.ts", discoveryFixtureRevision, listing)
	if err != nil || membership != "" || string(raw) != string(want) {
		t.Fatalf("membership %q err %v receipt\n%s\nwant\n%s", membership, err, raw, want)
	}
}

// TJAA-V0-1164: the listing replaces only what the spread hides, and what it reports must be
// readable and must agree with the bound sources.
func TestPlaywrightOwnListRefusals_TJAA_V0_1164(t *testing.T) {
	edit := func(index int, key string, value any) []any {
		projects := spreadProjects()
		projects[index].(map[string]any)[key] = value
		return projects
	}
	for name, row := range map[string]struct {
		config   string
		projects []any
		want     string
	}{
		"no projects reported":     {spreadConfig, nil, "it reports no projects"},
		"empty projects":           {spreadConfig, []any{}, "it reports no projects"},
		"duplicate name":           {spreadConfig, edit(1, "name", "docs"), "no name of its own"},
		"testDir outside the root": {spreadConfig, edit(1, "testDir", "../elsewhere"), "is not a directory under the repository root"},
		"no testMatch":             {spreadConfig, edit(1, "testMatch", []any{}), `project "app" reports no testMatch`},
		"unsupported matcher":      {spreadConfig, edit(1, "testMatch", []any{"app//b.test.ts"}), "unsupported matcher"},
		"unlisted selected file":   {spreadConfig, edit(1, "testIgnore", []any{}), "app/skip/c.test.ts"},
		"listed unselected file":   {spreadConfig, edit(1, "testMatch", []any{"other/**"}), "app/b.test.ts"},
		"literal global grep":      {strings.Replace(spreadConfig, "use:", "grep: /x/, use:", 1), spreadProjects(), "not static"},
		"computed project name":    {strings.Replace(spreadConfig, "name: 'docs'", "name: chosen", 1), spreadProjects(), "not static"},
		"no static export":         {"module.exports = make();\n", spreadProjects(), "exported config is not one static object"},
	} {
		root, listing := spreadListing(t, row.config, row.projects)
		raw, membership, err := PlaywrightDiscoveryFromOwnList(root, "playwright.config.ts", discoveryFixtureRevision, listing)
		if err == nil || raw != nil || membership != "" || !strings.Contains(err.Error(), row.want) {
			t.Errorf("%s: raw=%s membership=%q err=%v", name, raw, membership, err)
		}
	}
}
