// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAGTV1006Range(t *testing.T) {
	tests := []struct {
		text, version string
		want          bool
	}{
		{"1.0.0..1.0.x", "1.0.0", true},
		{"1.0.0..1.0.x", "1.0.99 (build 3)", true},
		{"1.0.0..1.0.x", "1.1.0", false},
		{"1.0.0..1.0.x", "1.0.0-rc.5", false},
		{"1.0.0-rc.5..1.0.x", "1.0.0-rc.10", true},
		{"1.0.0-rc.5..1.0.x", "1.0.0-rc.4", false},
		{"1.0.0..1.2.0", "1.2.0", true},
		{"1.0.0..1.2.0", "1.2.1", false},
		{"1.0.0..1.0.x", "dev", false},
	}
	for _, test := range tests {
		supported, err := ParseRange(test.text)
		if err != nil {
			t.Fatal(err)
		}
		if supported.Contains(test.version) != test.want {
			t.Errorf("%s contains %s: want %v", test.text, test.version, test.want)
		}
	}
	for _, text := range []string{"", "1.0.0", "1.0..1.1.0", strings.Repeat(".", 2), "1.0.0..x", "1.0.0..1.x"} {
		if _, err := ParseRange(text); err == nil {
			t.Errorf("%q was read", text)
		}
	}
}

func TestAGTV1004Manifest(t *testing.T) {
	manifest := NewManifest("1.0.0")
	if manifest.Schema != "corvint-agent-manifest/1" || manifest.Version != "1.0.0" || manifest.KillSwitch != "CORVINT_HOOKS" {
		t.Errorf("manifest %+v", manifest)
	}
	var names []string
	for _, host := range manifest.Hosts {
		names = append(names, host.Name)
		moments := map[Kind]bool{}
		for _, event := range host.Events {
			moments[event.Moment] = true
		}
		if !moments[KindSessionStart] || !moments[KindAfterEdit] || !moments[KindEndOfTurn] {
			t.Errorf("%s misses a moment: %v", host.Name, moments)
		}
	}
	if !slices.Equal(names, []string{HostClaudeCode, HostCodex, HostOpenCode, HostPi}) {
		t.Errorf("hosts %v", names)
	}
	if len(manifest.Budgets) != 4 || !slices.Equal(manifest.Skills, []string{"tests", "docs", "tasks"}) {
		t.Errorf("budgets %v, skills %v", manifest.Budgets, manifest.Skills)
	}
	listed := map[string]bool{}
	for _, reason := range manifest.Reasons {
		listed[reason.Code] = reason.Meaning != ""
	}
	for _, code := range []string{
		ReasonPayloadTooLarge, ReasonPayloadInvalid, ReasonPayloadUnrecognized, ReasonPayloadNoSession, ReasonTimeout, ReasonInternalError,
		ReasonStateUnavailable, ReasonPathsIncomplete, ReasonPathOutsideDiff, ReasonNoStartCommit, ReasonStartUnavailable, ReasonUnbornHead,
		ReasonRepository, ReasonPlanFailed, ReasonPlanInvalid, ReasonSelectionUnknown, ReasonOutputWithheld,
	} {
		if !listed[code] {
			t.Errorf("no reason %s", code)
		}
	}
}

func TestAGTV1010ManifestServers(t *testing.T) {
	servers := NewManifest("1.0.0").MCPServers
	if len(servers) != 2 || !slices.Equal(servers[0].Command, []string{"corvint", "mcp"}) || servers[0].WhenInstalled || !servers[1].WhenInstalled || servers[1].Command[0] != "corvint-docs" {
		t.Fatalf("servers %+v", servers)
	}
	if !slices.ContainsFunc(servers[0].Tools, func(tool ManifestTool) bool { return tool.Name == "corvint.affected" }) {
		t.Errorf("tools %+v", servers[0].Tools)
	}
}

// machine is a temporary home and working tree for the doctor.
type machine struct {
	t *testing.T
	Doctor
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	return &machine{t, Doctor{
		Version: "1.0.0", Getenv: func(string) string { return "" }, Home: t.TempDir(), Root: t.TempDir(),
		Installed: func(name string) bool { return name == "corvint" },
	}}
}

func (m *machine) write(base, name, content string) {
	m.t.Helper()
	target := filepath.Join(base, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) checks(host string) map[string]DoctorCheck {
	m.t.Helper()
	m.Host = host
	report := m.Run()
	if len(report.Hosts) != 1 {
		m.t.Fatalf("report %+v", report)
	}
	checks := map[string]DoctorCheck{}
	for _, check := range report.Hosts[0].Checks {
		checks[check.Check] = check
	}
	return checks
}

func statuses(checks map[string]DoctorCheck, names ...string) string {
	var all []string
	for _, name := range names {
		all = append(all, string(checks[name].Status))
	}
	return strings.Join(all, " ")
}

func TestAGTV1009DoctorChecks(t *testing.T) {
	const mcp = `"command":"/opt/corvint","args":["mcp"]`
	tests := []struct {
		name, host  string
		home, root  map[string]string
		environment map[string]string
		want        string // mcp hooks skills
	}{
		{name: "nothing", host: HostClaudeCode, want: "INACTIVE INACTIVE INACTIVE"},
		{name: "claude plugin", host: HostClaudeCode, home: map[string]string{".claude/settings.json": `{"enabledPlugins":{"corvint@beamfall":true}}`}, want: "OK OK OK"},
		{name: "claude plugin disabled in the project", host: HostClaudeCode, home: map[string]string{".claude/settings.json": `{"enabledPlugins":{"corvint@beamfall":true}}`},
			root: map[string]string{".claude/settings.json": `{"enabledPlugins":{"corvint@beamfall":false}}`}, want: "INACTIVE INACTIVE INACTIVE"},
		{name: "claude hooks disabled", host: HostClaudeCode, home: map[string]string{".claude/settings.json": `{"enabledPlugins":{"corvint@beamfall":true},"disableAllHooks":true}`}, want: "OK INACTIVE OK"},
		{name: "claude by hand", host: HostClaudeCode, root: map[string]string{
			".mcp.json":             `{"mcpServers":{"corvint":{` + mcp + `}}}`,
			".claude/settings.json": `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"corvint agent hook --host claude-code --event Stop"}]}]}}`,
		}, want: "OK OK INACTIVE"},
		{name: "claude settings broken", host: HostClaudeCode, home: map[string]string{".claude/settings.json": `{`}, want: "NOT_VERIFIED NOT_VERIFIED NOT_VERIFIED"},
		{name: "kill switch", host: HostClaudeCode, home: map[string]string{".claude/settings.json": `{"enabledPlugins":{"corvint@beamfall":true}}`},
			environment: map[string]string{KillSwitch: "off"}, want: "OK INACTIVE OK"},
		{name: "codex plugin", host: HostCodex, home: map[string]string{".codex/config.toml": "[plugins.\"corvint@beamfall\"]\nenabled = true\n"}, want: "OK INACTIVE OK"},
		{name: "codex by hand", host: HostCodex, home: map[string]string{".codex/config.toml": "[mcp_servers.corvint]\ncommand = \"corvint\"\nargs = [\"mcp\"]\n"}, want: "OK INACTIVE INACTIVE"},
		{name: "opencode", host: HostOpenCode, root: map[string]string{"opencode.json": `{"plugin":["corvint-agents@1.0.0"],"mcp":{"corvint":{"type":"local","command":["corvint","mcp"]}}}`}, want: "OK OK OK"},
		{name: "pi", host: HostPi, home: map[string]string{".pi/agent/settings.json": `{"packages":["npm:@beamfall/corvint-pi"]}`}, want: "OK OK OK"},
		{name: "another package", host: HostPi, home: map[string]string{".pi/agent/settings.json": `{"packages":["npm:corvinternal"]}`}, want: "INACTIVE INACTIVE INACTIVE"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := newMachine(t)
			m.Getenv = func(name string) string { return test.environment[name] }
			for name, content := range test.home {
				m.write(m.Home, name, content)
			}
			for name, content := range test.root {
				m.write(m.Root, name, content)
			}
			checks := m.checks(test.host)
			if got := statuses(checks, "mcp", "hooks", "skills"); got != test.want {
				t.Errorf("%s, want %s: %+v", got, test.want, checks)
			}
			if len(checks) != 7 {
				t.Errorf("%d checks", len(checks))
			}
		})
	}
}

func TestAGTV1008DoctorNamesTheCodexTrustStep(t *testing.T) {
	m := newMachine(t)
	m.write(m.Home, ".codex/config.toml", "[plugins.\"corvint@beamfall\"]\n")
	if hooks := m.checks(HostCodex)["hooks"]; hooks.Status != StatusInactive || !strings.Contains(hooks.Detail, "/hooks") {
		t.Errorf("hooks %+v", hooks)
	}
}

func TestAGTV1009DoctorPackage(t *testing.T) {
	m := newMachine(t)
	m.PackageDirectory = t.TempDir()
	m.Host = HostPi
	if report := m.Run(); report.OK || report.Package.Status != StatusFail {
		t.Errorf("a missing descriptor: %+v", report)
	}
	descriptor := func(minimum string) string {
		return `{"schema":"corvint-agents-package/1","host":"pi","version":"1.0.0","corvint":{"min":"` + minimum + `","max":"1.0.x"},"qualified":["0.50.1"]}`
	}
	m.write(m.PackageDirectory, PackageFile, descriptor("1.0.0"))
	m.write(m.Home, ".pi/agent/settings.json", `{"packages":["corvint-pi"]}`)
	for _, skill := range Skills[:2] {
		m.write(m.PackageDirectory, "skills/"+skill+"/SKILL.md", "x")
	}
	if checks := m.checks(HostPi); statuses(checks, "binary", "skills", "agent-version") != "OK WARN NOT_VERIFIED" {
		t.Errorf("checks %+v", checks)
	}
	m.AgentVersion = "0.50.1"
	if checks := m.checks(HostPi); checks["agent-version"].Status != StatusOK {
		t.Errorf("checks %+v", checks)
	}
	m.AgentVersion = "0.51.0"
	if checks := m.checks(HostPi); checks["agent-version"].Status != StatusWarn || !strings.Contains(checks["agent-version"].Detail, "as of the package release") {
		t.Errorf("checks %+v", checks)
	}
	m.write(m.PackageDirectory, PackageFile, descriptor("1.0.1"))
	if report := m.Run(); report.OK {
		t.Errorf("a binary below the range: %+v", report)
	}
}

// TestAGTV1020Instructions applies the retained profile, and nothing beyond it.
func TestAGTV1020Instructions(t *testing.T) {
	m := newMachine(t)
	for _, host := range Hosts() {
		if check := m.checks(host)["instructions"]; check.Status != StatusUnverified {
			t.Errorf("%s without a version: %+v", host, check)
		}
	}
	m.AgentVersion = "0.153.2"
	m.write(m.Root, "AGENTS.md", "short")
	if check := m.checks(HostCodex)["instructions"]; check.Status != StatusOK {
		t.Errorf("a short AGENTS.md: %+v", check)
	}
	m.write(m.Root, "AGENTS.md", strings.Repeat("x", 200<<10))
	if check := m.checks(HostCodex)["instructions"]; check.Status != StatusWarn || !strings.Contains(check.Detail, "bytes") {
		t.Errorf("a long AGENTS.md: %+v", check)
	}
	if check := m.checks(HostClaudeCode)["instructions"]; check.Status != StatusUnverified {
		t.Errorf("a host with other rules: %+v", check)
	}
}

func TestAGTV1009DoctorWritesNothingAndNamesNoHome(t *testing.T) {
	m := newMachine(t)
	m.write(m.Home, ".claude/settings.json", `{"enabledPlugins":{"corvint@beamfall":true},"env":{"TOKEN":"PLANTED"}}`)
	list := func() map[string]string {
		found := map[string]string{}
		for _, base := range []string{m.Home, m.Root} {
			_ = filepath.WalkDir(base, func(name string, entry os.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					data, _ := os.ReadFile(name)
					found[name] = string(data)
				} else {
					found[name] = ""
				}
				return err
			})
		}
		return found
	}
	before := list()
	report := m.Run()
	if !maps.Equal(before, list()) {
		t.Error("the doctor wrote a file")
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{string(encoded), report.Text()} {
		if strings.Contains(text, m.Home) || strings.Contains(text, "PLANTED") {
			t.Errorf("the report shows %s", text)
		}
	}
	if len(report.Hosts) != 1 || report.Hosts[0].Host != HostClaudeCode || report.Hosts[0].Detected != "configuration directory" {
		t.Errorf("hosts %+v", report.Hosts)
	}
}
