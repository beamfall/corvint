package rubytestprovider

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Beamfall/corvint/internal/testvalidity"
)

const dryRunReport = `{"version":"3.13.6","examples":[{"id":"./spec/models/user_spec.rb[1:1]","full_description":"User saves","status":"passed","file_path":"./spec/models/user_spec.rb","line_number":2}],"summary":{"example_count":1,"failure_count":0,"pending_count":0,"errors_outside_of_examples_count":0}CORVINT_RUNTIME}`

func requireDryRun(t *testing.T, document Document, want bool) {
	t.Helper()
	if got := document.Infrastructure != nil && document.Infrastructure.Reason == "dry-run"; got != want {
		t.Fatalf("dry-run refused=%t want %t: infrastructure=%+v", got, want, document.Infrastructure)
	}
	if err := Validate(document); err != nil {
		t.Fatal(err)
	}
	if state := ProjectRun(document).Execution.State; (state == testvalidity.ExecutionInfrastructure) != want {
		t.Fatalf("run state=%s", state)
	}
}

// LPCV-V0-090: RSpec's dry run reports every example as passed without running
// it, and the stock JSON report does not say so, so every place RSpec reads
// the option from is checked.
func TestLPCVV0090DryRunIsInfrastructure(t *testing.T) {
	requireHost(t)
	stock := strings.Replace(dryRunReport, "CORVINT_RUNTIME", "", 1)
	for name, test := range map[string]struct {
		file, body string // relative to the project, or to HOME after "~/"
		specOpts   string
		argv       []string
		formatter  string
		report     string
		want       bool
	}{
		"no option":          {report: stock},
		"unrelated options":  {file: ".rspec", body: "--color\n# --dry-run\n--tag dry-run\n--require ./spec/x--dry-run.rb\n", specOpts: "--order rand", report: stock},
		"project file":       {file: ".rspec", body: "--color --dry-run\n", report: stock, want: true},
		"abbreviated option": {file: ".rspec", body: "--dry\n", report: stock, want: true},
		"other spelling":     {file: ".rspec", body: "--Dry_Run\n", report: stock, want: true},
		"local file":         {file: ".rspec-local", body: "--dry-run\n", report: stock, want: true},
		"home file":          {file: "~/.rspec", body: "--dry-run\n", report: stock, want: true},
		"xdg file":           {file: "~/.config/rspec/options", body: "--dry-run\n", report: stock, want: true},
		"custom file":        {file: "ci.rspec", body: "--dry-run\n", argv: []string{"--options", "ci.rspec"}, report: stock, want: true},
		"replaced file":      {file: ".rspec", body: "--dry-run\n", argv: []string{"--options", "clean.rspec"}, report: stock},
		"file in a filter":   {file: ".rspec", body: "--dry-run\n", argv: []string{"--example", "--options=clean.rspec"}, report: stock, want: true},
		"uppercase option":   {file: ".rspec", body: "--dry-run\n", argv: []string{"--OPTIONS", "clean.rspec"}, report: stock},
		"uppercase custom":   {file: "ci.rspec", body: "--dry-run\n", argv: []string{"--Options=ci.rspec"}, report: stock, want: true},
		"text in a file":     {file: ".rspec", body: "--example 'supports --dry-run'\n--tag \"a --dry-run\"\n", report: stock},
		"text in an option":  {argv: []string{"--example", "supports --dry-run", "-esupports --dry-run", "--pattern=a --dry-run b"}, report: stock},
		"text in SPEC_OPTS":  {specOpts: "-e 'supports --dry-run'", report: stock},
		"text is the option": {argv: []string{"--example", "--dry-run", "--tag", "--dry-run"}, report: stock},
		"option after text":  {argv: []string{"-e", "-e", "--dry-run"}, report: stock, want: true},
		"option after empty": {argv: []string{"--example=", "--dry-run"}, report: stock, want: true},
		"template block":     {file: ".rspec", body: "<% if ENV['CI'] %>--dry-run<% end %>\n", report: stock, want: true},
		"template value":     {file: ".rspec", body: "--color <%='--dry-run'%>\n", report: stock, want: true},
		"template list":      {file: ".rspec", body: "<%= %w[--color --dry-run].join(' ') %>\n", report: stock, want: true},
		"template choice":    {file: ".rspec", body: "--tag <%= ENV['X'] ? 'a' : '--dry-run' %>\n", report: stock, want: true},
		"template without":   {file: ".rspec", body: "# --dry-run\n--tag <%= 'x' %> --require ./x--dry-run.rb\n", report: stock},
		"operator as text":   {file: ".rspec", body: "-e <<\n--dry-run\n", report: stock, want: true},
		"operator in env":    {specOpts: "--example & --dry-run", report: stock, want: true},
		"template quoting":   {file: ".rspec", body: "<%= '' %>'--'dry-run\n", report: stock, want: true},
		"template escape":    {file: ".rspec", body: "<%= \"--color\\t--dry-run\" %>\n", report: stock, want: true},
		"template comment":   {file: ".rspec", body: "# <%= \"\\n--dry-run\" %>\n", report: stock, want: true},
		"oversized file":     {file: ".rspec", body: strings.Repeat("--color\n", maxOptionsFileBytes/8+1), report: stock, want: true},
		"nested assignments": {file: ".rspec", body: strings.Repeat("SPEC_OPTS=", maxOptionsFileBytes/10-1), report: stock},
		"file in shell":      {file: "ci.rspec", body: "--dry-run\n", argv: []string{"sh -c 'rspec --options ci.rspec'"}, report: stock, want: true},
		"file in assignment": {file: "ci.rspec", body: "--dry-run\n", argv: []string{"RSPEC_OPTS=-O ci.rspec"}, report: stock, want: true},
		"attached text in O": {file: ".rspec", body: "--dry-run\n", argv: []string{"-tIO", "spec/models/user_spec.rb"}, report: stock, want: true},
		"command as text":    {file: ".rspec", body: "--example 'rspec --dry-run prints'\n", report: stock},
		"text after shorts":  {file: ".rspec", body: "-ce 'supports --dry-run'\n", report: stock},
		"file after shorts":  {file: "ci.rspec", body: "--dry-run\n", argv: []string{"-bOci.rspec"}, report: stock, want: true},
		"quoted option":      {file: ".rspec", body: "--example 'a b' \"--dry-run\"\n", report: stock, want: true},
		"missing custom":     {file: ".rspec", body: "--dry-run\n", argv: []string{"--options", "absent.rspec"}, report: stock, want: true},
		"environment":        {specOpts: "--color --dry-run", report: stock, want: true},
		"command":            {argv: []string{"--dry-run"}, report: stock, want: true},
		"formatter marker":   {formatter: FormatterCorvint, report: strings.Replace(dryRunReport, "CORVINT_RUNTIME", `,"corvint_runtime":{"dry_run":true}`, 1), want: true},
		"formatter no mark":  {formatter: FormatterCorvint, report: strings.Replace(dryRunReport, "CORVINT_RUNTIME", `,"corvint_runtime":{}`, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			root, home := repository(t), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("SPEC_OPTS", test.specOpts)
			write(t, filepath.Join(root, "clean.rspec"), "--color\n", 0o644)
			if test.file != "" {
				path := filepath.Join(root, test.file)
				if rest, ok := strings.CutPrefix(test.file, "~/"); ok {
					path = filepath.Join(home, rest)
				}
				write(t, path, test.body, 0o644)
			}
			rspec := append([]string{fakeRSpec(t, test.report, 0)}, test.argv...)
			requireDryRun(t, run(t, Config{Dir: root, RSpec: rspec, Formatter: test.formatter}), test.want)
		})
	}
}

// LPCV-V0-090: an options flag of a program before RSpec replaces none of
// RSpec's own files.
func TestLPCVV0090OnlyRSpecsOptionReplacesItsFiles(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SPEC_OPTS", "")
	write(t, filepath.Join(root, ".rspec"), "--dry-run\n", 0o644)
	for _, name := range []string{"wrap.py", "clean.rspec"} {
		write(t, filepath.Join(root, name), "", 0o644)
	}
	for command, want := range map[string]string{
		"python3 -O wrap.py rspec":                       ".rspec",
		"python3 -O wrap.py":                             ".rspec",
		"rspec --options clean.rspec":                    "",
		"bundle exec rspec -O clean.rspec":               "",
		"python3 -O wrap.py bin/rspec -Oclean.rspec":     "",
		"ruby run.rb -- --options clean.rspec":           "",
		"python3 -O wrap.py ruby run.rb -- --color":      ".rspec",
		"tool --options clean.rspec sh -c rspec":         ".rspec",
		"docker exec app rspec -e --options=clean.rspec": ".rspec",
		"rspec -O clean.rspec spec/rspec":                "",
	} {
		if got := dryRunRequested(root, strings.Fields(command)); got != want {
			t.Errorf("%s: %q, want %q", command, got, want)
		}
	}
}

// LPCV-V0-090, LPCV-V0-136: real RSpec, skipped without the rspec-core gem.
// The one example fails when it runs, so a pass can only be a dry run.
func TestLPCVV0090LiveRSpecDryRun(t *testing.T) {
	requireHost(t)
	ruby, err := exec.LookPath("ruby")
	if err != nil {
		t.Skip("ruby is unavailable")
	}
	if out, err := exec.Command(ruby, "-e", "gem 'rspec-core'").CombinedOutput(); err != nil {
		t.Skipf("the rspec-core gem is unavailable: %s", out)
	}
	rspec := []string{ruby, "-e", "require 'rspec/core'; $0 = 'rspec'; exit RSpec::Core::Runner.run(ARGV)", "--"}
	for name, test := range map[string]struct {
		options, specOpts, helper, formatter string
		argv                                 []string
		want                                 bool
	}{
		"stock runs":                {},
		"stock project file":        {options: "--dry-run\n", want: true},
		"stock replaced file":       {options: "--dry-run\n", argv: []string{"--options", "clean.rspec"}},
		"stock file in environment": {options: "--dry-run\n", specOpts: "--options clean.rspec", want: true},
		"stock environment":         {specOpts: "--dry-run", want: true},
		"corvint runs":              {formatter: FormatterCorvint},
		"corvint project file":      {options: "--dry-run\n", formatter: FormatterCorvint, want: true},
		"corvint environment":       {specOpts: "--dry-run", formatter: FormatterCorvint, want: true},
		"corvint set by a helper":   {helper: "RSpec.configure { |c| c.dry_run = true }\n", formatter: FormatterCorvint, want: true},
		"corvint comment in .rspec": {options: "# --dry-run\n", formatter: FormatterCorvint},
	} {
		t.Run(name, func(t *testing.T) {
			root := repository(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", "")
			t.Setenv("SPEC_OPTS", test.specOpts)
			if err := os.RemoveAll(filepath.Join(root, "spec")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, "spec", "only_spec.rb"), test.helper+"RSpec.describe('only') { it('fails') { raise 'ran' } }\n", 0o644)
			write(t, filepath.Join(root, ".rspec"), test.options, 0o644)
			write(t, filepath.Join(root, "clean.rspec"), "--color\n", 0o644)
			document := run(t, Config{Dir: root, RSpec: append(slices.Clip(rspec), test.argv...), Formatter: test.formatter})
			wantStatus := "failed"
			if test.want {
				wantStatus = "passed" // what RSpec reports for an example it did not run
			}
			if len(document.Examples) != 1 || document.Examples[0].Status != wantStatus {
				t.Fatalf("examples=%+v infrastructure=%+v", document.Examples, document.Infrastructure)
			}
			requireDryRun(t, document, test.want)
		})
	}
}

// LPCV-V0-090: before RSpec's own arguments, an option belongs to another
// program and a word may hold a command or an assignment, so any mention of the
// option counts there, even in text.
func TestLPCVV0090DryRunInACommandLine(t *testing.T) {
	for _, test := range []struct {
		argv []string
		want bool
	}{
		{[]string{"sh", "-c", "rspec --dry-run>log"}, true},
		{[]string{"sh", "-c", "rspec --dry-run 2>&1 | tee log"}, true},
		{[]string{"sh", "-c", `rspec "--dry"-run`}, true},
		{[]string{"sh", "-c", "OPTS=--dry-run; rspec $OPTS"}, true},
		{[]string{"env", "OPTS=--dry-run", "bin/test"}, true},
		{[]string{"make", "spec", "RSPEC_OPTS=--dry-run --color"}, true},
		{[]string{"ssh", "h", "-t", "cd /app && rspec --dry-run"}, true},
		{[]string{"ssh", "h", "-t", "bin/test --dry-run"}, true},
		{[]string{"kubectl", "exec", "pod", "--", "ssh", "h", "-t", "bin/test --dry-run"}, true},
		{[]string{"docker", "run", "-e", "SPEC_OPTS=--dry-run", "image", "rspec"}, true},
		{[]string{"docker", "run", "--name", "rspec", "-e", "SPEC_OPTS=--dry-run", "image", "rspec"}, true},
		{[]string{"docker", "run", "-w", "/srv/rspec", "-e", "SPEC_OPTS=--color --dry-run", "image", "bin/test"}, true},
		{[]string{"kubectl", "--dry-run=client", "run", "x", "--", "rspec"}, false},
		{[]string{"bundle", "exec", "rspec", "-t", "--dry-run"}, false},
		{[]string{"bundle", "exec", "rspec", "-e", "supports --dry-run"}, false},
		{[]string{"parallel_rspec", "--", "-e", "supports --dry-run"}, false},
		{[]string{"sh", "-c", `exec bundle exec rspec "$@"`, "--", "-e", "supports --dry-run"}, false},
		{[]string{"rspec", "-e", "rspec --dry-run prints examples"}, false},
		{[]string{"rspec", "-e", "supports --dry-run", "spec/rspec"}, false},
		{[]string{"env", "CI=1", "bundle", "exec", "ruby", "-S", "rspec", "-e", "supports --dry-run"}, false},
		{[]string{"docker", "exec", "app", "bundle", "exec", "rspec", "-e", "supports --dry-run"}, false},
		{[]string{"ssh", "rspec", "-t", "cd /app && SPEC_OPTS=--dry-run bundle exec rake spec"}, true},
		{[]string{"ssh", "rspec", "-t", "env SPEC_OPTS=--dry-run rake spec"}, true},
		{[]string{"docker", "exec", "rspec", "bash", "-ce", "bin/rspec.sh --dry-run"}, true},
		{[]string{"env", "APP_ROOT=/srv/rspec", "docker", "exec", "-e", "SPEC_OPTS=--dry-run", "app", "bundle", "exec", "rspec"}, true},
		{[]string{"env", "APP_ROOT=/srv/rspec", "docker", "exec", "app", "bash", "-ce", "bundle exec rspec --dry-run"}, true},
		{[]string{"npm", "run", "spec", "--", "-e", "SPEC_OPTS=--dry-run", "app"}, true},
		{[]string{"ssh", "ci", "bundle", "exec", "rspec", "-e", "supports --dry-run"}, true}, // the host splits it again
		// Text that cannot be told from the option is refused.
		{[]string{"docker", "exec", "app", "rspec", "-e", "supports --dry-run"}, true},
		{[]string{"sh", "-c", "bundle exec rspec -e 'supports --dry-run'"}, true},
		{[]string{"bin/test", "-e", "supports --dry-run"}, true},
	} {
		if got := OptionsAskDryRun(t.TempDir(), test.argv, ""); got != test.want {
			t.Errorf("%q: %t, want %t", test.argv, got, test.want)
		}
	}
}

// LPCV-V0-090: a selector that ends in rspec does not hide where RSpec's own
// arguments start.
func TestLPCVV0090SelectorNamedRSpec(t *testing.T) {
	requireHost(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SPEC_OPTS", "")
	rspec := []string{fakeRSpec(t, strings.Replace(dryRunReport, "CORVINT_RUNTIME", "", 1), 0), "-e", "supports --dry-run"}
	requireDryRun(t, run(t, Config{Dir: repository(t), RSpec: rspec, Specs: []string{"spec/rspec"}}), false)
}

// LPCV-V0-090: text given to a filter names no options file, and a real option
// in a command line that argv holds still does.
func TestLPCVV0090FilterTextNamesNoOptionsFile(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "dry.rspec"), "--dry-run\n", 0o644)
	for _, test := range []struct {
		argv []string
		want bool
	}{
		{[]string{"rspec", "--example", "--options=dry.rspec"}, false},
		{[]string{"rspec", "-e", "-Odry.rspec"}, false},
		{[]string{"rspec", "-e", "reads --options dry.rspec"}, false},
		{[]string{"rspec", "--example=reads --options dry.rspec"}, false},
		{[]string{"bundle", "exec", "rspec", "-e", "runs rspec with --options dry.rspec"}, false},
		{[]string{"rspec", "--options=dry.rspec"}, true},
		{[]string{"rspec", "-e", "reads", "-O", "dry.rspec"}, true},
		{[]string{"sh", "-c", "rspec -O dry.rspec"}, true},
		{[]string{"ssh", "h", "-t", "rspec -O dry.rspec"}, true},
		{[]string{"ssh", "rspec", "-t", "rspec -O dry.rspec"}, true},
		{[]string{"ssh", "rspec", "-t", "rspec --dry-run"}, true},
		{[]string{"ssh", "rspec", "-t", "SPEC_OPTS='-O dry.rspec' rake spec"}, true},
		{[]string{"docker", "exec", "rspec", "bash", "-ce", `rspec -O dry.rspec "$@"`, "--"}, true},
		{[]string{"docker", "run", "-w", "/srv/rspec", "image", "bash", "-ce", `bundle exec rspec -O dry.rspec "$@"`, "--"}, true},
	} {
		if got := OptionsAskDryRun(dir, test.argv, ""); got != test.want {
			t.Errorf("%q: %t, want %t", test.argv, got, test.want)
		}
	}
}
