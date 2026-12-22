// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Beamfall/corvint/integrations"
)

// DoctorSchema names the shape of the doctor's JSON.
const DoctorSchema = "corvint-agent-doctor/1"

// PackageSchema and PackageFile name the descriptor every package carries, which is
// how the doctor learns the range and the qualified versions the package declares.
const (
	PackageSchema = "corvint-agents-package/1"
	PackageFile   = "corvint-agents.json"
)

const maxConfigBytes = 1 << 20

// Status is the result of one check. Only StatusFail means the package cannot work.
type Status string

// The check results. StatusUnverified is never a pass.
const (
	StatusOK         Status = "OK"
	StatusWarn       Status = "WARN"
	StatusInactive   Status = "INACTIVE"
	StatusUnverified Status = "NOT_VERIFIED"
	StatusFail       Status = "FAIL"
)

// Package is a package descriptor.
type Package struct {
	Schema  string `json:"schema"`
	Host    string `json:"host"`
	Version string `json:"version"`
	Corvint struct {
		Min string `json:"min"`
		Max string `json:"max"`
	} `json:"corvint"`
	// Qualified are the agent versions the package was qualified with when it
	// was released (AGT-V1-026).
	Qualified []string `json:"qualified"`
}

// Doctor reads the state of the agent packages. It writes nothing, runs no agent host
// and uses no network (AGT-V1-009).
type Doctor struct {
	Version string
	Getenv  func(string) string
	Home    string
	// Root is the working tree, or empty outside one.
	Root string
	// Installed reports whether a command is on PATH.
	Installed func(string) bool
	// PackageDirectory holds the package to check against, when one is given.
	PackageDirectory string
	// Host limits the report to one host, detected or not.
	Host string
	// AgentVersion is the agent's version as the person states it.
	AgentVersion string
}

// DoctorReport is the doctor's answer.
type DoctorReport struct {
	Schema  string       `json:"schema"`
	Version string       `json:"version"`
	OK      bool         `json:"ok"`
	Package *DoctorCheck `json:"package,omitempty"`
	Hosts   []DoctorHost `json:"hosts"`
}

// DoctorHost holds the checks of one host.
type DoctorHost struct {
	Host     string        `json:"host"`
	Detected string        `json:"detected"`
	Checks   []DoctorCheck `json:"checks"`
}

// DoctorCheck is one check.
type DoctorCheck struct {
	Check  string `json:"check"`
	Status Status `json:"status"`
	Detail string `json:"detail"`
}

// ReadPackage reads the descriptor in directory.
func ReadPackage(directory string) (Package, error) {
	data, err := readConfig(filepath.Join(directory, PackageFile))
	if err != nil {
		return Package{}, err
	}
	var descriptor Package
	if err := json.Unmarshal(data, &descriptor); err != nil {
		return Package{}, fmt.Errorf("%s is not valid JSON", PackageFile)
	}
	if descriptor.Schema != PackageSchema {
		return Package{}, fmt.Errorf("%s has schema %q, want %q", PackageFile, descriptor.Schema, PackageSchema)
	}
	if _, known := hostByName(descriptor.Host); !known {
		return Package{}, fmt.Errorf("%s names the unknown host %q", PackageFile, descriptor.Host)
	}
	if _, err := ParseRange(descriptor.Corvint.Min + ".." + descriptor.Corvint.Max); err != nil {
		return Package{}, fmt.Errorf("%s: %w", PackageFile, err)
	}
	return descriptor, nil
}

// readConfig reads one bounded regular file.
func readConfig(name string) ([]byte, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return nil, fmt.Errorf("%s is not a regular file of at most %d bytes", filepath.Base(name), maxConfigBytes)
	}
	file, err := os.Open(name) //nolint:gosec // G304: a host or package file at a path the doctor builds, regular and read within maxConfigBytes
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxConfigBytes))
}

// Run makes the report.
func (d Doctor) Run() DoctorReport {
	report := DoctorReport{Schema: DoctorSchema, Version: d.Version, OK: true, Hosts: []DoctorHost{}}
	var descriptor *Package
	if d.PackageDirectory != "" {
		check := DoctorCheck{Check: "package", Status: StatusOK}
		if found, err := ReadPackage(d.PackageDirectory); err != nil {
			check.Status, check.Detail = StatusFail, err.Error()
		} else {
			descriptor = &found
			check.Detail = fmt.Sprintf("%s package %s", found.Host, found.Version)
		}
		report.Package = &check
	}
	for _, host := range Hosts() {
		detected := d.detected(host)
		if d.Host != "" && host != d.Host || d.Host == "" && detected == "" {
			continue
		}
		if detected == "" {
			detected = "not detected"
		}
		var own *Package
		if descriptor != nil && descriptor.Host == host {
			own = descriptor
		}
		found := d.survey(host)
		report.Hosts = append(report.Hosts, DoctorHost{Host: host, Detected: detected, Checks: []DoctorCheck{
			d.checkBinary(own),
			d.checkMCP(found),
			d.checkHooks(host, found),
			d.checkSkills(own, found),
			d.checkKillSwitch(),
			d.checkInstructions(host),
			d.checkAgentVersion(own),
		}})
	}
	report.OK = report.Package == nil || report.Package.Status != StatusFail
	for _, host := range report.Hosts {
		report.OK = report.OK && !slices.ContainsFunc(host.Checks, func(check DoctorCheck) bool { return check.Status == StatusFail })
	}
	return report
}

// hostHome is the user's configuration directory of a host.
func (d Doctor) hostHome(host string) string {
	switch host {
	case HostClaudeCode:
		return filepath.Join(d.Home, ".claude")
	case HostCodex:
		if home := d.Getenv("CODEX_HOME"); filepath.IsAbs(home) {
			return home
		}
		return filepath.Join(d.Home, ".codex")
	case HostOpenCode:
		return filepath.Join(d.Home, ".config", "opencode")
	}
	return filepath.Join(d.Home, ".pi", "agent")
}

var hostExecutables = map[string]string{HostClaudeCode: "claude", HostCodex: "codex", HostOpenCode: "opencode", HostPi: "pi"}

func (d Doctor) detected(host string) string {
	if d.Installed(hostExecutables[host]) {
		return "executable " + hostExecutables[host] + " on PATH"
	}
	if info, err := os.Stat(d.hostHome(host)); err == nil && info.IsDir() {
		return "configuration directory"
	}
	return ""
}

// survey is what the configuration files of one host say about Corvint. The strings name
// the file that says it.
type survey struct {
	enabled    string
	disabled   string
	mcp        string
	hook       string
	hooksOff   string
	unreadable []string
}

// configFiles are the documented files of a host, widest scope first.
func (d Doctor) configFiles(host string) []string {
	home := d.hostHome(host)
	project := func(names ...string) []string {
		if d.Root == "" {
			return nil
		}
		for index := range names {
			names[index] = filepath.Join(d.Root, filepath.FromSlash(names[index]))
		}
		return names
	}
	switch host {
	case HostClaudeCode:
		return append([]string{filepath.Join(home, "settings.json")}, project(".claude/settings.json", ".claude/settings.local.json", ".mcp.json")...)
	case HostCodex:
		return append([]string{filepath.Join(home, "config.toml"), filepath.Join(home, "hooks.json")}, project(".codex/config.toml", ".codex/hooks.json")...)
	case HostOpenCode:
		return append([]string{filepath.Join(home, "opencode.json"), filepath.Join(home, "opencode.jsonc")},
			project("opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc")...)
	}
	return append([]string{filepath.Join(home, "settings.json"), filepath.Join(home, "mcp.json")}, project(".pi/settings.json", ".pi/mcp.json")...)
}

func (d Doctor) survey(host string) survey {
	var found survey
	for _, name := range d.configFiles(host) {
		data, err := readConfig(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		label := d.label(name)
		if err != nil {
			found.unreadable = append(found.unreadable, label)
			continue
		}
		if strings.HasSuffix(name, ".toml") {
			surveyTOML(&found, label, data)
			continue
		}
		var config map[string]any
		if json.Unmarshal(data, &config) != nil {
			found.unreadable = append(found.unreadable, label)
			continue
		}
		surveyJSON(&found, label, config)
	}
	return found
}

// label names a file without the person's home directory.
func (d Doctor) label(name string) string {
	if d.Root != "" && within(d.Root, name) {
		relative, _ := filepath.Rel(d.Root, name)
		return filepath.ToSlash(relative)
	}
	if within(d.Home, name) {
		relative, _ := filepath.Rel(d.Home, name)
		return "~/" + filepath.ToSlash(relative)
	}
	return filepath.Base(name)
}

// ourPackage reports whether a host's plugin or package name is Corvint's: "corvint",
// "corvint@marketplace", "npm:corvint-agents@1.0.0", "@beamfall/corvint-pi".
func ourPackage(name string) bool {
	name = strings.TrimPrefix(name, "npm:")
	if scope, rest, found := strings.Cut(name, "/"); found && strings.HasPrefix(scope, "@") {
		name = rest
	}
	name, _, _ = strings.Cut(name, "@")
	return name == "corvint" || name == "corvint-agents" || slices.Contains(Hosts(), strings.TrimPrefix(name, "corvint-"))
}

func (s *survey) plugin(label, name string, enabled bool) {
	if !ourPackage(name) {
		return
	}
	// A narrower scope is read later and overrides.
	if enabled {
		s.enabled, s.disabled = label, ""
	} else {
		s.enabled, s.disabled = "", label
	}
}

// surveyJSON reads the keys the four hosts document. Their names do not clash, so one
// reader serves every JSON file.
func surveyJSON(found *survey, label string, config map[string]any) {
	if plugins, ok := config["enabledPlugins"].(map[string]any); ok {
		for _, name := range slices.Sorted(maps.Keys(plugins)) {
			enabled, isBool := plugins[name].(bool)
			found.plugin(label, name, enabled || !isBool)
		}
	}
	for _, key := range []string{"plugins", "plugin", "packages"} {
		entries, _ := config[key].([]any)
		for _, entry := range entries {
			switch value := entry.(type) {
			case string:
				found.plugin(label, value, true)
			case map[string]any:
				for _, field := range []string{"source", "package", "name"} {
					if name, ok := value[field].(string); ok {
						found.plugin(label, name, true)
						break
					}
				}
			}
		}
	}
	for _, key := range []string{"mcpServers", "mcp"} {
		servers, _ := config[key].(map[string]any)
		if nested, ok := servers["servers"].(map[string]any); ok {
			servers = nested
		}
		for _, value := range servers {
			server, _ := value.(map[string]any)
			disabled, _ := server["disabled"].(bool)
			enabled, stated := server["enabled"].(bool)
			if !disabled && (enabled || !stated) && corvintServer(server) {
				found.mcp = label
			}
		}
	}
	if off, _ := config["disableAllHooks"].(bool); off {
		found.hooksOff = label
	}
	if hookCommand(config["hooks"]) {
		found.hook = label
	}
}

// corvintServer reports whether an MCP entry starts `corvint mcp`.
func corvintServer(server map[string]any) bool {
	var command []string
	for _, key := range []string{"command", "args"} {
		switch value := server[key].(type) {
		case string:
			command = append(command, value)
		case []any:
			for _, word := range value {
				text, _ := word.(string)
				command = append(command, text)
			}
		}
	}
	return len(command) >= 2 && corvintBinary(command[0]) && slices.Contains(command[1:], "mcp")
}

func corvintBinary(command string) bool {
	base := command[strings.LastIndexAny(command, `/\`)+1:]
	return strings.TrimSuffix(base, ".exe") == "corvint"
}

// hookCommand reports whether any string under a hooks value calls the hook.
func hookCommand(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, "agent hook") && strings.Contains(value, "corvint")
	case []any:
		return slices.ContainsFunc(value, hookCommand)
	case map[string]any:
		for _, entry := range value {
			if hookCommand(entry) {
				return true
			}
		}
	}
	return false
}

// surveyTOML reads the few tables of a Codex config.toml that matter here. It knows
// table headers and one-line keys, which is how Codex documents them; anything else
// is skipped, so an unusual file shows as absent, not as active.
func surveyTOML(found *survey, label string, data []byte) {
	tables := map[string]map[string]string{}
	var order []string
	table := ""
	for line := range bytes.Lines(data) {
		text := strings.TrimSpace(string(line))
		if strings.HasPrefix(text, "[") && !strings.Contains(text, "=") {
			header, _, _ := strings.Cut(text, "#")
			table = strings.Trim(strings.TrimSpace(header), "[]")
			if tables[table] == nil {
				tables[table] = map[string]string{}
				order = append(order, table)
			}
			continue
		}
		key, value, assigned := strings.Cut(text, "=")
		if !assigned || strings.HasPrefix(text, "#") || table == "" {
			continue
		}
		tables[table][strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	off := func(table string) bool { return strings.HasPrefix(tables[table]["enabled"], "false") }
	for _, name := range order {
		if plugin, isPlugin := strings.CutPrefix(name, "plugins."); isPlugin {
			plugin = strings.TrimPrefix(plugin, `"`)
			if quoted, rest, closed := strings.Cut(plugin, `"`); closed && rest == "" {
				found.plugin(label, quoted, !off(name))
			}
			continue
		}
		if strings.HasPrefix(name, "mcp_servers.") && !off(name) {
			var command string
			if json.Unmarshal([]byte(tables[name]["command"]), &command) == nil && command != "" && corvintBinary(command) &&
				strings.Contains(tables[name]["args"], `"mcp"`) {
				found.mcp = label
			}
			continue
		}
		if name == "hooks" || strings.HasPrefix(name, "hooks.") {
			for _, value := range tables[name] {
				if hookCommand(value) {
					found.hook = label
				}
			}
		}
	}
}

func (d Doctor) checkBinary(descriptor *Package) DoctorCheck {
	check := DoctorCheck{Check: "binary", Status: StatusUnverified, Detail: fmt.Sprintf("corvint %s; pass --package DIR to check it against the range the package supports", d.Version)}
	if descriptor == nil {
		return check
	}
	supported := Range{Low: descriptor.Corvint.Min, High: descriptor.Corvint.Max}
	check.Status = StatusOK
	if !supported.Contains(d.Version) {
		check.Status = StatusFail
	}
	check.Detail = fmt.Sprintf("corvint %s; the package supports %s", d.Version, supported)
	return check
}

// absent is the result for something no readable file mentions.
func (s survey) absent(what string) (Status, string) {
	if len(s.unreadable) != 0 {
		return StatusUnverified, "could not read " + strings.Join(s.unreadable, ", ")
	}
	if s.disabled != "" {
		return StatusInactive, "the package is disabled in " + s.disabled
	}
	return StatusInactive, what
}

func (d Doctor) checkMCP(found survey) DoctorCheck {
	check := DoctorCheck{Check: "mcp", Status: StatusOK}
	switch {
	case found.mcp != "":
		check.Detail = "corvint mcp is registered in " + found.mcp
	case found.enabled != "":
		check.Detail = "the package enabled in " + found.enabled + " registers corvint mcp"
	default:
		check.Status, check.Detail = found.absent("no configuration file registers corvint mcp")
	}
	if check.Status == StatusOK && !d.Installed("corvint") {
		check.Status = StatusWarn
		check.Detail += "; corvint is not on PATH"
	}
	if !d.Installed("corvint-docs") {
		check.Detail += "; corvint-docs is not installed, so there are no docs tools"
	}
	return check
}

func (d Doctor) checkHooks(host string, found survey) DoctorCheck {
	check := DoctorCheck{Check: "hooks", Status: StatusOK}
	source := found.enabled
	if source == "" {
		source = found.hook
	}
	switch {
	case source == "":
		check.Status, check.Detail = found.absent("no configuration file installs the hooks")
	case d.Getenv(KillSwitch) == "off":
		check.Status, check.Detail = StatusInactive, "installed through "+source+", turned off by "+KillSwitch+"=off"
	case found.hooksOff != "":
		check.Status, check.Detail = StatusInactive, "installed through "+source+", turned off by disableAllHooks in "+found.hooksOff
	case host == HostCodex:
		check.Status = StatusInactive
		check.Detail = "installed through " + source + "; Codex skips them until you review and trust them: open /hooks. " +
			"Codex documents no trust record another program can read, so this stays inactive here after you trust them"
	default:
		check.Detail = "installed through " + source
	}
	return check
}

func (d Doctor) checkSkills(descriptor *Package, found survey) DoctorCheck {
	check := DoctorCheck{Check: "skills", Status: StatusOK}
	if found.enabled == "" {
		check.Status, check.Detail = found.absent("no configuration file enables the package")
		return check
	}
	check.Detail = "the package enabled in " + found.enabled + " ships " + strings.Join(Skills, ", ")
	if descriptor == nil {
		return check
	}
	var missing []string
	for _, skill := range Skills {
		if _, err := readConfig(filepath.Join(d.PackageDirectory, "skills", skill, "SKILL.md")); err != nil {
			missing = append(missing, skill)
		}
	}
	if len(missing) != 0 {
		check.Status, check.Detail = StatusWarn, "the package directory has no skill "+strings.Join(missing, ", ")
	}
	return check
}

func (d Doctor) checkKillSwitch() DoctorCheck {
	if d.Getenv(KillSwitch) == "off" {
		return DoctorCheck{Check: "kill-switch", Status: StatusInactive, Detail: KillSwitch + "=off: hooks print nothing; MCP and skills still work"}
	}
	return DoctorCheck{Check: "kill-switch", Status: StatusOK, Detail: "hooks are not turned off"}
}

// checkInstructions applies the retained loading profile of the host. A profile is a
// prediction from one version's source, so any doubt is NOT_VERIFIED (AGT-V1-020).
func (d Doctor) checkInstructions(host string) DoctorCheck {
	check := DoctorCheck{Check: "instructions", Status: StatusUnverified}
	var manifest struct {
		Profiles []struct {
			Host        string   `json:"host"`
			Version     string   `json:"version"`
			Assumptions []string `json:"assumptions"`
		} `json:"profiles"`
	}
	if json.Unmarshal(integrations.InstructionProfiles, &manifest) != nil {
		check.Detail = "the instruction profiles could not be read"
		return check
	}
	for _, profile := range manifest.Profiles {
		if profile.Host != host {
			continue
		}
		if d.AgentVersion != profile.Version {
			check.Detail = fmt.Sprintf("loading rules are known for %s %s only; pass --agent-version with your version", host, profile.Version)
			return check
		}
		budget := int64(0)
		for _, assumption := range profile.Assumptions {
			if text, found := strings.CutPrefix(assumption, "project-budget-"); found {
				budget, _ = strconv.ParseInt(text, 10, 64)
			}
		}
		return d.checkCodexInstructions(check, budget)
	}
	check.Detail = "the loading rules of this host are not confirmed"
	return check
}

func (d Doctor) checkCodexInstructions(check DoctorCheck, budget int64) DoctorCheck {
	if d.Root == "" {
		check.Detail = "not in a repository"
		return check
	}
	for _, name := range []string{"AGENTS.override.md", "AGENTS.md"} {
		info, err := os.Stat(filepath.Join(d.Root, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if info.Size() > budget {
			check.Status = StatusWarn
			check.Detail = fmt.Sprintf("%s is %d bytes; only the first %d reach the agent", name, info.Size(), budget)
			return check
		}
		check.Status = StatusOK
		check.Detail = name + " should load in a trusted project with default settings (a prediction from the host's source)"
		return check
	}
	check.Status, check.Detail = StatusWarn, "the repository root has no AGENTS.md"
	return check
}

func (d Doctor) checkAgentVersion(descriptor *Package) DoctorCheck {
	check := DoctorCheck{Check: "agent-version", Status: StatusUnverified}
	switch {
	case descriptor == nil:
		check.Detail = "pass --package DIR to compare with the versions the package was qualified with"
	case d.AgentVersion == "":
		check.Detail = "pass --agent-version with the version of your agent; qualified as of the package release: " + qualified(descriptor)
	case slices.Contains(descriptor.Qualified, d.AgentVersion):
		check.Status, check.Detail = StatusOK, d.AgentVersion+" is qualified as of the package release"
	default:
		check.Status, check.Detail = StatusWarn, d.AgentVersion+" is not in the list as of the package release: "+qualified(descriptor)
	}
	return check
}

func qualified(descriptor *Package) string {
	if len(descriptor.Qualified) == 0 {
		return "none"
	}
	return strings.Join(descriptor.Qualified, ", ")
}

// Text is the report for a person.
func (r DoctorReport) Text() string {
	var text strings.Builder
	fmt.Fprintf(&text, "corvint %s\n", r.Version)
	if r.Package != nil {
		fmt.Fprintf(&text, "package: %s: %s\n", r.Package.Status, r.Package.Detail)
	}
	if len(r.Hosts) == 0 {
		text.WriteString("no agent host detected (claude-code, codex, opencode, pi)\n")
	}
	for _, host := range r.Hosts {
		fmt.Fprintf(&text, "\n%s (%s)\n", host.Host, host.Detected)
		for _, check := range host.Checks {
			fmt.Fprintf(&text, "  %-14s %-12s %s\n", check.Check, check.Status, check.Detail)
		}
	}
	return text.String()
}
