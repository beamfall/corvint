// Command gate-ledger is the memory of `make gate` (docs/specs/gate-ledger-v0.md).
// A gate step is keyed on the content it reads, never on the worktree or commit
// it ran in, so a step whose inputs are byte-identical to a recorded pass is not
// executed again, from any worktree of the same user. It only ever refuses to
// repeat a step; it never narrows what a step tests.
//
// Usage:
//
//	gate-ledger run STEP -- CMD [ARG...]   run CMD unless the ledger holds a pass for STEP's inputs
//	gate-ledger go-test [--packages LIST] -- GO_TEST [FLAG...]
//	                                        run the resolved packages through Go's own test cache
//	                                        and the unresolved packages under a tree-keyed record;
//	                                        --packages limits the run to LIST's go list patterns;
//	                                        GO_TEST_P=N replaces the -p value GO_TEST carries
//	gate-ledger plan STEP...                print HIT or RUN per step; reads nothing but the ledger
//	gate-ledger digest [--verify] FILE      write the worktree digest the run's steps share through
//	                                        GATE_LEDGER_SHARED_DIGEST, or check it still holds
//
// Every doubt is a RUN: a step with no declared scope, a worktree the tool cannot
// digest (skip-worktree or assume-unchanged entries, an ignored Go file, a failed
// git), a ledger directory it does not own, or a record it cannot read. A failed
// command leaves no whole-step record; resolved package passes record independently. CORVINT_GATE_LEDGER=off runs every command untouched;
// CORVINT_GATE_LEDGER_DIR overrides the per-user ledger directory.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	schema      = "gate-ledger/1"
	maxRecords  = 32768 // about 88 h at 370 records an hour (GL-V0-910)
	prefixOut   = "gate-ledger: "
	treeScope   = "tree"
	neverScope  = "never"
	goScope     = "@go"
	rootScope   = "@root"
	unresolved  = "go-test-unresolved"
	packageStep = "go-test-package"
	toolingPath = "Makefile"

	// goTestPVariable names the go test package parallelism (GOC-V0-094).
	goTestPVariable = "GO_TEST_P"
)

// listFields are the `go list -json` fields the per-package bound reads: the
// files compiled or embedded into a package's test binary and its dependencies.
const listFields = "ImportPath,Dir,Module,Deps,GoFiles,CgoFiles,IgnoredGoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,TestEmbedFiles,XTestEmbedFiles,SFiles,CFiles,HFiles,CXXFiles,MFiles,FFiles,SwigFiles,SwigCXXFiles,SysoFiles"

// tooling is read by every step: the gate's own definition and helpers.
var tooling = []string{toolingPath, "go.mod", "go.sum", "script/", "tools/"}

// scopes declares what each `make gate` step reads, as repository-relative
// directory prefixes (trailing slash), exact paths, `*.ext` suffix globs over
// the whole tree, `DIR/*.ext` globs whose `*` stays within one path component,
// `@root` (every root-level path) or `@go` (every Go build input: a *.go,
// go.mod, go.sum or go.work file, and every path under a directory that holds a
// .go file, so embedded files and testdata count; GL-V0-600). `tree` keys on
// the whole worktree; `never` always runs. A step absent here always runs and is
// never recorded (GL-V0-003).
var scopes = map[string][]string{
	"go-version":                    {},
	unresolved:                      {treeScope},
	"go-vet":                        {"*.go", "*.s", "*.c", "*.h"},
	"cross-vet":                     {"*.go", "*.s", "*.c", "*.h", "interop/"},
	"go-format-check":               {"*.go"},
	"go-format-test":                {},
	"go-lint":                       {goScope, ".golangci.yml"},
	"go-lint-test":                  {".golangci.yml", "script/go-lint_test.sh"},
	"go-archive-gate":               {neverScope},
	"go-archive-gate-test":          {},
	"interop-gate":                  {"interop/cem01-go/"},
	"spec-requirements-check":       {"docs/specs/"},
	"spec-requirements-test":        {},
	"requirement-definitions-check": {"docs/specs/"},
	"traceability-tests-check":      {"docs/specs/", "*.go"},
	"decision-numbers-check":        {"docs/decisions/"},
	"eol-policy-check":              {treeScope},
	"eol-policy-test":               {},
	"license-headers-check":         {"examples/"},
	"license-headers-test":          {},
	"line-citations-check":          {treeScope},
	"line-citations-test":           {},
	"ci-least-privilege-check":      {".github/"},
	"ci-least-privilege-test":       {},
	"release-checklist-test":        {treeScope},
	"gate-receipt-test":             {},
	"error-code-ownership-check":    {treeScope},
	"error-code-ownership-test":     {},
	"host-package-versions-check":   {treeScope},
	"host-package-versions-test":    {},
	"diagnostic-coverage-check":     {treeScope},
	// GL-V0-601 (V1-3580, V1-4099): the batch-precheck steps whose inputs
	// corvint-self-development-v0.md ASD-V0-944 and ASD-V0-051 declare, so a
	// post-seal precheck whose only new path is a CEM or a build log hits.
	"selection-baseline-check": {goScope, rootScope, ".github/cishards/", "benchmarks/selection-baseline/"},
	"capability-catalog-check": {goScope, rootScope, "docs/*.md"},
	// GL-V0-770 (V1-4194): the inputs ASD-V0-640 declares for the serial lane shell tests, so a
	// rebind rerun after a docs, spec or Go fix hits instead of repeating about 85 s.
	"lane-scripts-test": {"script/", "Makefile", "docs/DOGFOOD.md", "benchmarks/retained-data.tsv"},
}

type record struct {
	Schema     string   `json:"schema"`
	Step       string   `json:"step"`
	Key        string   `json:"key"`
	Tree       string   `json:"tree"`
	RecordedAt string   `json:"recorded_at"`
	DurationMS int64    `json:"duration_ms"`
	Host       string   `json:"host"`
	Packages   []string `json:"packages,omitempty"`
	Bound      string   `json:"bound,omitempty"` // how a per-package bound was proven (GL-V0-009)
	Scope      []string `json:"scope,omitempty"` // the --packages patterns of a scoped go-test (GL-V0-720)
	Label      string   `json:"label,omitempty"` // the caller's step name, never part of the key (ASC-V0-776)
}

// packageKey is one resolved package's per-package content key, or the reason
// it runs unrecorded when its bound cannot be proven.
type packageKey struct {
	pkg, key, bound, reason string
}

// listedPackage is the `go list -json` subset in listFields.
type listedPackage struct {
	ImportPath string
	Dir        string
	Module     *struct{ Path string }
	Deps       []string
	GoFiles, CgoFiles, IgnoredGoFiles, TestGoFiles, XTestGoFiles, EmbedFiles, TestEmbedFiles, XTestEmbedFiles,
	SFiles, CFiles, HFiles, CXXFiles, MFiles, FFiles, SwigFiles, SwigCXXFiles, SysoFiles []string
}

func (p listedPackage) files() []string {
	var files []string
	for _, list := range [][]string{p.GoFiles, p.CgoFiles, p.IgnoredGoFiles, p.TestGoFiles, p.XTestGoFiles, p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbedFiles, p.SFiles, p.CFiles, p.HFiles, p.CXXFiles, p.MFiles, p.FFiles, p.SwigFiles, p.SwigCXXFiles, p.SysoFiles} {
		files = append(files, list...)
	}
	return files
}

// ledger is one invocation's view: the repository root, the worktree digest and
// the per-user record directory. A nil digest or an empty dir means every step runs.
type ledger struct {
	inv       invocation
	root      string
	tree      string
	entries   []treeEntry
	digestErr string
	dir       string
	dirErr    string
	identity  string
	scope     []string // go-test --packages patterns; nil means ./... (GL-V0-720)
	stage     string   // where a shared-digest process stages passes until digest --verify (GL-V0-786)
	stdout    io.Writer
	stderr    io.Writer
}

type treeEntry struct {
	path string
	line string
}

func main() {
	os.Exit(run(processInvocation(), os.Args[1:], os.Stdout, os.Stderr))
}

// invocation is the working directory and environment one run reads (V1-4188):
// the process's own in main, a fixture's in a test. Every command, Git call,
// environment lookup, home and temporary directory of the run comes from it,
// so runs in one process never share cwd or env.
type invocation struct {
	dir string
	env []string
}

// processInvocation is the process's working directory and environment.
func processInvocation() invocation {
	dir, err := os.Getwd()
	if err != nil {
		dir = ""
	}
	return invocation{dir: dir, env: os.Environ()}
}

// getenv returns key's value in the invocation's environment, the last entry
// winning as it does in exec.Cmd.Env, or "" when key is unset.
func (i invocation) getenv(key string) string {
	for j := len(i.env) - 1; j >= 0; j-- {
		if k, v, ok := strings.Cut(i.env[j], "="); ok && k == key {
			return v
		}
	}
	return ""
}

// command is exec.Command run in dir (the invocation's directory when dir is
// empty) with the invocation's environment, name resolved on its PATH.
func (i invocation) command(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Path, cmd.Err = lookPath(name, i)
	cmd.Dir = dir
	if dir == "" {
		cmd.Dir = i.dir
	}
	cmd.Env = slices.Clone(i.env)
	return cmd
}

func run(inv invocation, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		return usage(stderr)
	}
	switch args[0] {
	case "run":
		step, command, ok := splitCommand(args[1:])
		if !ok {
			return usage(stderr)
		}
		return open(inv, stdout, stderr).runStep(step, nil, command)
	case "go-test":
		scope, rest, ok := packagesFlag(args[1:])
		if !ok {
			return usage(stderr)
		}
		_, command, ok := splitCommand(append([]string{unresolved}, rest...))
		if !ok {
			return usage(stderr)
		}
		command, inv, err := goTestParallelism(command, inv, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "%s%v\n", prefixOut, err)
			return 2
		}
		l := open(inv, stdout, stderr)
		l.scope = scope
		return l.goTest(command)
	case "digest":
		return digestCommand(inv, args[1:], stdout, stderr)
	case "plan":
		if len(args) < 2 {
			return usage(stderr)
		}
		return open(inv, stdout, stderr).plan(args[1:])
	}
	return usage(stderr)
}

func usage(stderr io.Writer) int {
	fmt.Fprintln(stderr, "usage: gate-ledger run STEP -- CMD [ARG...] | go-test [--packages LIST] -- GO_TEST [FLAG...] | plan STEP... | digest [--verify] FILE")
	return 2
}

// packagesFlag strips a leading `--packages LIST` or `--packages=LIST` (GL-V0-720): LIST's
// whitespace- or comma-separated go list patterns. It refuses an empty LIST and a pattern
// that looks like a flag; without the flag it returns args unchanged and a nil scope.
func packagesFlag(args []string) ([]string, []string, bool) {
	var list string
	switch {
	case len(args) > 1 && args[0] == "--packages":
		list, args = args[1], args[2:]
	case len(args) > 0 && strings.HasPrefix(args[0], "--packages="):
		list, args = strings.TrimPrefix(args[0], "--packages="), args[1:]
	case len(args) > 0 && args[0] == "--packages":
		return nil, nil, false
	default:
		return nil, args, true
	}
	scope := strings.FieldsFunc(list, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if len(scope) == 0 {
		return nil, nil, false
	}
	for _, pattern := range scope {
		if strings.HasPrefix(pattern, "-") {
			return nil, nil, false
		}
	}
	return scope, args, true
}

// splitCommand parses `STEP -- CMD ARG...`.
func splitCommand(args []string) (string, []string, bool) {
	if len(args) < 3 || args[1] != "--" {
		return "", nil, false
	}
	return args[0], args[2:], true
}

func open(inv invocation, stdout, stderr io.Writer) *ledger {
	l := &ledger{inv: inv, stdout: stdout, stderr: stderr}
	if inv.getenv("CORVINT_GATE_LEDGER") == "off" {
		l.dirErr = "CORVINT_GATE_LEDGER=off"
		l.stdout = io.Discard
		return l
	}
	if shared, ok := openShared(inv, stdout, stderr); ok {
		return shared
	}
	root, err := inv.gitOutput("", "rev-parse", "--show-toplevel")
	if err != nil {
		l.dirErr = "not inside a git worktree: " + err.Error()
		return l
	}
	l.root = strings.TrimSpace(root)
	l.identity = inv.toolIdentity()
	l.dir, l.dirErr = inv.ledgerDirectory()
	l.tree, l.entries, l.digestErr = inv.worktreeDigest(l.root)
	return l
}

// plan prints one HIT or RUN line per step without executing or recording anything.
func (l *ledger) plan(steps []string) int {
	for _, step := range steps {
		key, reason := l.key(step, nil)
		if reason != "" {
			fmt.Fprintf(l.stdout, "%sRUN %s: %s\n", prefixOut, step, reason)
			continue
		}
		if _, hit := l.lookup(key); hit {
			fmt.Fprintf(l.stdout, "%sHIT %s %s\n", prefixOut, step, short(key))
		} else {
			fmt.Fprintf(l.stdout, "%sRUN %s: no recorded pass for %s\n", prefixOut, step, short(key))
		}
	}
	return 0
}

// runStep executes command unless a pass for step's current inputs is recorded
// before it takes the step's lock, and records a pass when the command exits
// zero and the step's key, derived again from the worktree immediately before
// and after it, is unchanged (GL-V0-786).
func (l *ledger) runStep(step string, packages []string, command []string) int {
	key, reason := l.key(step, packages)
	if reason != "" {
		fmt.Fprintf(l.stdout, "%sRUN %s: %s\n", prefixOut, step, reason)
		return l.inv.execute(command)
	}
	if rec, hit := l.lookup(key); hit {
		fmt.Fprintf(l.stdout, "%sHIT %s %s (recorded %s on %s)\n", prefixOut, step, short(key), rec.RecordedAt, rec.Host)
		return 0
	}
	unlock, err := l.lock(key, step)
	if err != nil {
		fmt.Fprintf(l.stdout, "%sRUN %s: ledger lock unavailable: %s\n", prefixOut, step, err)
		return l.inv.execute(command)
	}
	defer unlock()
	fmt.Fprintf(l.stdout, "%sRUN %s: %s\n", prefixOut, step, l.afterLock(key))
	moved := l.stepMoved(movedBefore, step, packages, key)
	started := time.Now()
	code := l.inv.execute(command)
	if code != 0 {
		return code
	}
	if moved == "" {
		moved = l.stepMoved(movedDuring, step, packages, key)
	}
	if moved != "" {
		fmt.Fprintf(l.stdout, "%sRECORD %s skipped: %s\n", prefixOut, step, moved)
		return 0
	}
	if err := l.record(record{Schema: schema, Step: step, Key: key, Tree: l.tree, RecordedAt: started.UTC().Format(time.RFC3339), DurationMS: time.Since(started).Milliseconds(), Host: hostname(), Packages: packages, Scope: l.scope, Label: l.stepLabel()}); err != nil {
		fmt.Fprintf(l.stderr, "%sRECORD %s failed: %s\n", prefixOut, step, err)
		return 0
	}
	fmt.Fprintf(l.stdout, "%sRECORD %s %s%s\n", prefixOut, step, short(key), l.stagedNote())
	return 0
}

// maxGoTestP bounds GO_TEST_P, so a mistyped value never asks for thousands of packages at once.
const maxGoTestP = 256

// goTestParallelism applies GO_TEST_P, the host-sized package parallelism the Makefile exports, to
// the go test command's own -p value (GOC-V0-094). It changes how many packages run at once and
// nothing else: the command enters no ledger key, and the variable is dropped from the returned
// invocation, so neither a key nor a test under it can depend on the host. Unset or empty, or with
// no -p in the command, the command is returned as given; an invalid value is an error before any
// package runs.
func goTestParallelism(goTest []string, inv invocation, stdout io.Writer) ([]string, invocation, error) {
	value := inv.getenv(goTestPVariable)
	inv.env = slices.DeleteFunc(slices.Clone(inv.env), func(entry string) bool {
		return strings.HasPrefix(entry, goTestPVariable+"=")
	})
	if value == "" {
		return goTest, inv, nil
	}
	if n, err := strconv.Atoi(value); err != nil || n < 1 || n > maxGoTestP || strconv.Itoa(n) != value {
		return nil, inv, fmt.Errorf("invalid %s=%q (want 1..%d)", goTestPVariable, value, maxGoTestP)
	}
	at := slices.Index(goTest, "-p")
	if at < 0 || at+1 >= len(goTest) {
		return goTest, inv, nil
	}
	goTest = slices.Clone(goTest)
	goTest[at+1] = value
	fmt.Fprintf(stdout, "%sPARALLEL -p %s from %s\n", prefixOut, value, goTestPVariable)
	return goTest, inv, nil
}

// goTest partitions `./...` into the packages whose reads their literals bound,
// which run under one content key each (GL-V0-009) and Go's own test cache,
// and the unresolved packages, which run with -count=1 under a tree-keyed
// record (GL-V0-004). When the partition cannot be computed every package runs
// with -count=1 under the tree key; when the bounds cannot be computed the
// resolved packages run through the Go test cache alone, unrecorded. A --packages
// scope (GL-V0-720) replaces `./...` with its patterns throughout.
func (l *ledger) goTest(goTest []string) int {
	patterns := []string{"./..."}
	if l.scope != nil {
		patterns = l.scope
		fmt.Fprintf(l.stdout, "%sSCOPE packages %s\n", prefixOut, strings.Join(patterns, " "))
	}
	resolved, unresolvedPkgs, reason := l.partition(patterns)
	if reason != "" {
		fmt.Fprintf(l.stdout, "%sPARTITION unavailable: %s; every package runs uncached\n", prefixOut, reason)
		return l.runStep(unresolved, patterns, append(append(append([]string{}, goTest...), "-count=1"), patterns...))
	}
	if l.scope != nil && len(resolved)+len(unresolvedPkgs) == 0 {
		fmt.Fprintf(l.stderr, "%sSCOPE packages %s matches no packages to test\n", prefixOut, strings.Join(patterns, " "))
		return 1
	}
	fmt.Fprintf(l.stdout, "%sPARTITION %d resolved packages under per-package keys, %d unresolved under the tree key\n", prefixOut, len(resolved), len(unresolvedPkgs))
	code := 0
	if len(resolved) > 0 {
		keyed, reason := l.packageKeys(resolved)
		if reason != "" {
			fmt.Fprintf(l.stdout, "%sBOUNDS unavailable: %s; resolved packages run through the Go test cache\n", prefixOut, reason)
			code = l.inv.execute(append(append([]string{}, goTest...), resolved...))
		} else {
			code = l.runPackages(keyed, goTest)
		}
	}
	// A failing resolved batch must not hide the unresolved packages' failures, as one
	// `go test ./...` would not (GL-V0-004).
	if len(unresolvedPkgs) == 0 {
		return code
	}
	if rest := l.runStep(unresolved, unresolvedPkgs, append(append(append([]string{}, goTest...), "-count=1"), unresolvedPkgs...)); code == 0 {
		code = rest
	}
	return code
}

func (l *ledger) partition(patterns []string) (resolved, unresolvedPkgs []string, reason string) {
	if l.root == "" {
		return nil, nil, "no repository root"
	}
	module, err := modulePath(filepath.Join(l.root, "go.mod"))
	if err != nil {
		return nil, nil, err.Error()
	}
	listed, err := l.inv.output(l.root, "go", append([]string{"list"}, patterns...)...)
	if err != nil {
		return nil, nil, "go list " + strings.Join(patterns, " ") + " failed: " + err.Error()
	}
	flagged, err := l.inv.output(l.root, "go", "run", "./tools/gate-affected-select", "-unresolved", module, l.root)
	if err != nil {
		return nil, nil, "gate-affected-select -unresolved failed: " + err.Error()
	}
	isUnresolved := map[string]bool{}
	for _, line := range strings.Split(flagged, "\n") {
		if !strings.HasPrefix(line, "unresolved ") {
			continue
		}
		pkg, _, ok := strings.Cut(strings.TrimPrefix(line, "unresolved "), ": ")
		if !ok {
			return nil, nil, "unreadable unresolved line: " + line
		}
		isUnresolved[pkg] = true
	}
	for _, pkg := range strings.Fields(listed) {
		if !strings.HasPrefix(pkg, module+"/") && pkg != module {
			return nil, nil, "go list named a package outside the module: " + pkg
		}
		if isUnresolved[pkg] {
			unresolvedPkgs = append(unresolvedPkgs, pkg)
		} else {
			resolved = append(resolved, pkg)
		}
	}
	sort.Strings(resolved)
	sort.Strings(unresolvedPkgs)
	return resolved, unresolvedPkgs, ""
}

// key derives the content key for step, or a reason the step must run.
func (l *ledger) key(step string, packages []string) (string, string) {
	if l.dirErr != "" {
		return "", l.dirErr
	}
	// NAME+SALT keys like NAME, with the caller's salt (its command and
	// environment) in the key; an undeclared salted NAME keys on the whole
	// tree (GL-V0-051).
	name, salt, salted := strings.Cut(step, "+")
	scope, ok := scopes[name]
	if !ok {
		if !salted || salt == "" || name == "" {
			return "", "no declared input scope"
		}
		scope = []string{treeScope}
	}
	if len(scope) == 1 && scope[0] == neverScope {
		return "", "always runs"
	}
	if l.digestErr != "" {
		return "", l.digestErr
	}
	return l.digestKey(step, l.scopedInputs(scope), packages), ""
}

// digestKey is the key of step over inputs: the schema, the tool identity,
// the test environment (including mandatory host coverage), and the packages the step names.
func (l *ledger) digestKey(step, inputs string, packages []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\nstep %s\ntool %s\nenv GO_TEST_TIMEOUT=%s\nenv GOFLAGS=%s\nenv CORVINT_REQUIRE_NODE=%s\nenv CI=%s\ninputs %s\n", schema, step, l.identity, l.inv.getenv("GO_TEST_TIMEOUT"), l.inv.getenv("GOFLAGS"), l.inv.getenv("CORVINT_REQUIRE_NODE"), l.inv.getenv("CI"), inputs)
	for _, pkg := range packages {
		fmt.Fprintf(h, "package %s\n", pkg)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// packageKeys derives one content key per resolved package (GL-V0-009) over
// its proven bound: every file `go list -deps -test` compiles or embeds into
// the package's test binary, every path the affected-plan selector's rules (a)
// to (c) attribute to the package, and the gate tooling. A package whose bound
// cannot be proven carries a reason instead and runs unrecorded; a bound the
// tool cannot compute at all returns the reason for every package.
func (l *ledger) packageKeys(resolved []string) ([]packageKey, string) {
	if l.dirErr != "" {
		return nil, l.dirErr
	}
	if l.digestErr != "" {
		return nil, l.digestErr
	}
	module, err := modulePath(filepath.Join(l.root, "go.mod"))
	if err != nil {
		return nil, err.Error()
	}
	bounds, err := l.selectorBounds(module)
	if err != nil {
		return nil, err.Error()
	}
	listed, err := l.listedFiles(module)
	if err != nil {
		return nil, err.Error()
	}
	present := map[string]bool{}
	for _, entry := range l.entries {
		present[entry.path] = true
	}
	var keyed []packageKey
	for _, pkg := range resolved {
		keyed = append(keyed, l.packageKey(pkg, bounds[pkg], listed[pkg], present))
	}
	return keyed, ""
}

func (l *ledger) packageKey(pkg string, bound map[string]string, files []string, present map[string]bool) packageKey {
	if bound == nil {
		return packageKey{pkg: pkg, reason: "the selector attributes no path to it"}
	}
	if files == nil {
		return packageKey{pkg: pkg, reason: "go list does not list it"}
	}
	inputs := map[string]bool{}
	rules := map[string]int{}
	for p, rule := range bound {
		inputs[p] = true
		rules[rule]++
	}
	for _, f := range files {
		if !present[f] {
			return packageKey{pkg: pkg, reason: "go list names " + f + ", which the worktree digest does not hold"}
		}
		inputs[f] = true
	}
	h := sha256.New()
	digested := 0
	for _, entry := range l.entries {
		if inputs[entry.path] || inScope(entry.path, tooling) {
			fmt.Fprintf(h, "%s\n", entry.line)
			digested++
		}
	}
	proof := fmt.Sprintf("go list -deps -test %d files; selector frontier %d, reader %d paths; %d entries digested with the gate tooling", len(files), rules["frontier"], rules["reader"], digested)
	if rules["declared"] > 0 {
		proof += fmt.Sprintf("; declared read scope %d paths", rules["declared"])
	}
	return packageKey{pkg: pkg, key: l.digestKey(packageStep, "entries "+hex.EncodeToString(h.Sum(nil)), []string{pkg}), bound: proof}
}

// selectorBounds asks gate-affected-select for the paths rules (a) to (c)
// attribute to each resolved package, over the exact worktree entries.
func (l *ledger) selectorBounds(module string) (map[string]map[string]string, error) {
	var paths strings.Builder
	for _, entry := range l.entries {
		paths.WriteString(entry.path + "\n")
	}
	out, err := l.inv.outputInput(l.root, strings.NewReader(paths.String()), "go", "run", "./tools/gate-affected-select", "-bounds", module, l.root)
	if err != nil {
		return nil, errors.New("gate-affected-select -bounds failed: " + err.Error())
	}
	bounds := map[string]map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "bound ") {
			continue
		}
		fields := strings.SplitN(strings.TrimPrefix(line, "bound "), " ", 3)
		if len(fields) != 3 {
			return nil, errors.New("unreadable bound line: " + line)
		}
		if bounds[fields[0]] == nil {
			bounds[fields[0]] = map[string]string{}
		}
		bounds[fields[0]][fields[2]] = fields[1]
	}
	return bounds, nil
}

// listedFiles maps every root-module package to the repository-relative files
// of its test binary's transitive closure within the module, from one
// `go list -deps -test -json ./...`.
func (l *ledger) listedFiles(module string) (map[string][]string, error) {
	return l.listedFilesFor(module, "./...")
}

// listedFilesFor is listedFiles over the packages patterns match and their deps.
func (l *ledger) listedFilesFor(module string, patterns ...string) (map[string][]string, error) {
	out, err := l.inv.output(l.root, "go", append([]string{"list", "-deps", "-test", "-json=" + listFields}, patterns...)...)
	if err != nil {
		return nil, errors.New("go list -deps -test failed: " + err.Error())
	}
	root, err := filepath.EvalSymlinks(l.root)
	if err != nil {
		return nil, err
	}
	packages := map[string]listedPackage{}
	decoder := json.NewDecoder(strings.NewReader(out))
	for decoder.More() {
		var p listedPackage
		if err := decoder.Decode(&p); err != nil {
			return nil, errors.New("go list output: " + err.Error())
		}
		packages[p.ImportPath] = p
	}
	files := map[string][]string{}
	for name, p := range packages {
		if p.Module == nil || p.Module.Path != module || strings.Contains(name, " [") || strings.HasSuffix(name, ".test") {
			continue
		}
		closure := p
		if test, ok := packages[name+".test"]; ok {
			closure = test
		}
		set := map[string]bool{}
		for _, dep := range append([]string{name}, closure.Deps...) {
			d, ok := packages[dep]
			if !ok || d.Module == nil || d.Module.Path != module {
				continue
			}
			dir, err := relativeDirectory(root, d.Dir)
			if err != nil {
				return nil, err
			}
			for _, f := range d.files() {
				set[path.Join(dir, filepath.ToSlash(f))] = true
			}
		}
		files[name] = sortedKeys(set)
	}
	return files, nil
}

func relativeDirectory(root, dir string) (string, error) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return "", nil
	}
	if strings.HasPrefix(rel, "..") {
		return "", errors.New("go list names a directory outside the worktree: " + dir)
	}
	return filepath.ToSlash(rel), nil
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// runPackages runs the resolved packages whose key had no recorded pass before
// it took the key's lock in one go test invocation, holding each key's lock,
// and records each package on a proven package pass, even on batch failure
// (GL-V0-002/009), when the worktree digested to the keys' tree immediately
// before and after the batch (GL-V0-786).
// A package with a reason runs in the same invocation and is not recorded.
func (l *ledger) runPackages(keyed []packageKey, goTest []string) int {
	var pending []packageKey
	for _, p := range keyed {
		if p.reason != "" {
			fmt.Fprintf(l.stdout, "%sRUN %s %s: %s\n", prefixOut, packageStep, p.pkg, p.reason)
			pending = append(pending, p)
			continue
		}
		if rec, hit := l.lookup(p.key); hit {
			fmt.Fprintf(l.stdout, "%sHIT %s %s %s (recorded %s on %s)\n", prefixOut, packageStep, p.pkg, short(p.key), rec.RecordedAt, rec.Host)
			continue
		}
		pending = append(pending, p)
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].key < pending[j].key })
	var unlocks []func()
	defer func() {
		for _, unlock := range unlocks {
			unlock()
		}
	}()
	var run []packageKey
	for _, p := range pending {
		if p.reason != "" {
			run = append(run, p)
			continue
		}
		unlock, err := l.lock(p.key, packageStep+" "+p.pkg)
		if err != nil {
			fmt.Fprintf(l.stdout, "%sRUN %s %s: ledger lock unavailable: %s\n", prefixOut, packageStep, p.pkg, err)
			p.reason = err.Error()
			run = append(run, p)
			continue
		}
		unlocks = append(unlocks, unlock)
		fmt.Fprintf(l.stdout, "%sRUN %s %s: %s\n", prefixOut, packageStep, p.pkg, l.afterLock(p.key))
		run = append(run, p)
	}
	if len(run) == 0 {
		return 0
	}
	sort.Slice(run, func(i, j int) bool { return run[i].pkg < run[j].pkg })
	command := append(append([]string{}, goTest...), "-json")
	recordable := false
	for _, p := range run {
		command = append(command, p.pkg)
		recordable = recordable || p.reason == ""
	}
	moved := ""
	if recordable {
		moved = l.treeMoved(movedBefore)
	}
	started := time.Now()
	outcomes := newPackageOutcomes(run, os.Stdout)
	code := l.inv.executeOutput(command, outcomes, os.Stderr)
	passes := outcomes.passes()
	if passes == nil {
		fmt.Fprintf(l.stderr, "%sresolved output incomplete or invalid; no package records\n", prefixOut)
	}
	checked := moved != ""
	for _, p := range run {
		if p.reason != "" || !passes[p.pkg] || code >= 128 {
			continue
		}
		if !checked {
			moved, checked = l.treeMoved(movedDuring), true
		}
		if moved != "" {
			fmt.Fprintf(l.stdout, "%sRECORD %s %s skipped: %s\n", prefixOut, packageStep, p.pkg, moved)
			continue
		}
		rec := record{Schema: schema, Step: packageStep, Key: p.key, Tree: l.tree, RecordedAt: started.UTC().Format(time.RFC3339), DurationMS: time.Since(started).Milliseconds(), Host: hostname(), Packages: []string{p.pkg}, Bound: p.bound, Scope: l.scope}
		if err := l.record(rec); err != nil {
			fmt.Fprintf(l.stderr, "%sRECORD %s %s failed: %s\n", prefixOut, packageStep, p.pkg, err)
			continue
		}
		fmt.Fprintf(l.stdout, "%sRECORD %s %s %s%s\n", prefixOut, packageStep, p.pkg, short(p.key), l.stagedNote())
	}
	return code
}

// packageOutcomes consumes newline-delimited go test JSON without retaining the
// full test log. Nothing records until the command ends and all requested package
// outcomes are complete. An invalid stream is drained and shown, never evidence.
type packageOutcome struct {
	started, failed bool
	terminal        string
	tests           map[string]bool
	benchmarks      map[string]bool
}

type packageOutcomes struct {
	packages map[string]*packageOutcome
	line     []byte
	invalid  bool
	stdout   io.Writer
}

func newPackageOutcomes(packages []packageKey, stdout io.Writer) *packageOutcomes {
	o := &packageOutcomes{packages: map[string]*packageOutcome{}, stdout: stdout}
	for _, p := range packages {
		o.packages[p.pkg] = &packageOutcome{tests: map[string]bool{}, benchmarks: map[string]bool{}}
	}
	return o
}

func (o *packageOutcomes) Write(data []byte) (int, error) {
	n := len(data)
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			i = len(data) - 1
		}
		chunk := data[:i+1]
		data = data[i+1:]
		// A single event is bounded to 1 MiB; excess output remains visible.
		if o.invalid {
			_, _ = o.stdout.Write(chunk)
			continue
		}
		if len(o.line)+len(chunk) > 1<<20 {
			o.invalid = true
			_, _ = o.stdout.Write(o.line)
			o.line = nil
			_, _ = o.stdout.Write(chunk)
			continue
		}
		o.line = append(o.line, chunk...)
		if chunk[len(chunk)-1] == '\n' {
			o.event(o.line)
			o.line = nil
		}
	}
	return n, nil
}

// time.Time checks calendar validity, but Go's RFC3339 parser also accepts
// single-digit hours, comma fractions and out-of-range timezone offsets.
var eventTimeSyntax = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

var benchmarkCPUSuffix = regexp.MustCompile(`-[1-9][0-9]*$`)

// encoding/json otherwise permits duplicate keys with last-wins semantics,
// which could erase a fail action. Require one object with unique field names.
// Defined fields may be omitted, but must not be null: unmarshaling null into
// a string, number or time.Time would otherwise silently accept it.
func uniqueEventFields(line []byte) bool {
	d := json.NewDecoder(bytes.NewReader(line))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return false
		}
		name, ok := token.(string)
		// Match encoding/json's Unicode folding, including long s and Kelvin
		// sign aliases; plain ToLower would miss duplicates and null fields.
		name = strings.Map(func(r rune) rune {
			for {
				next := unicode.SimpleFold(r)
				if next <= r {
					return next
				}
				r = next
			}
		}, name)
		if !ok || seen[name] {
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return false
		}
		switch name {
		case "TIME", "ACTION", "PACKAGE", "IMPORTPATH", "TEST", "ELAPSED", "OUTPUT", "OUTPUTTYPE", "FAILEDBUILD", "KEY", "VALUE", "PATH":
			if bytes.Equal(value, []byte("null")) {
				return false
			}
			if name == "TIME" {
				var timestamp string
				if json.Unmarshal(value, &timestamp) != nil || !eventTimeSyntax.MatchString(timestamp) {
					return false
				}
			}
		}
	}
	if _, err := d.Token(); err != nil {
		return false
	}
	var extra json.RawMessage
	return d.Decode(&extra) == io.EOF
}

func (o *packageOutcomes) event(line []byte) {
	var e struct {
		Time                                      time.Time
		Elapsed                                   float64
		Action, Package, ImportPath, Test, Output string
		OutputType, FailedBuild, Key, Value, Path string
	}
	if !uniqueEventFields(line) || json.Unmarshal(line, &e) != nil {
		o.invalid = true
		_, _ = o.stdout.Write(line)
		return
	}
	_, _ = io.WriteString(o.stdout, e.Output)
	// Go's build events use ImportPath, and may name dependencies outside
	// the requested set. A requested package still needs its terminal outcome.
	if e.Action == "build-output" || e.Action == "build-fail" {
		if e.ImportPath == "" {
			o.invalid = true
		}
		if p := o.packages[e.ImportPath]; p != nil && e.Action == "build-fail" {
			p.failed = true
			if p.terminal != "" {
				o.invalid = true
			}
		}
		return
	}
	p := o.packages[e.Package]
	if p == nil || p.terminal != "" {
		o.invalid = true
		return
	}
	if e.FailedBuild != "" {
		p.failed = true
	}
	if e.Action == "start" && e.Test == "" {
		if p.started {
			o.invalid = true
		}
		p.started = true
		return
	}
	if !p.started {
		o.invalid = true
		return
	}
	if e.Test != "" {
		switch e.Action {
		case "run":
			if p.tests[e.Test] || len(p.tests) >= 100000 {
				o.invalid = true
			}
			p.tests[e.Test] = true
			if strings.HasPrefix(e.Test, "Benchmark") {
				if !p.benchmarks[e.Test] && len(p.benchmarks) >= 100000 {
					o.invalid = true
				}
				p.benchmarks[e.Test] = true
			}
		case "pass", "skip", "fail":
			test := e.Test
			// Go can add a CPU suffix to a benchmark terminal after an
			// unsuffixed run. Prefer exact names, including subbenchmark names.
			// Repeated benchmark terminals under -count may have no new run.
			// Remember run names so they remain valid after the active run closes.
			if !p.tests[test] && !p.benchmarks[test] && strings.HasPrefix(test, "Benchmark") {
				test = benchmarkCPUSuffix.ReplaceAllString(test, "")
			}
			if !p.tests[test] && !p.benchmarks[test] {
				o.invalid = true
			}
			delete(p.tests, test)
		case "pause", "cont":
			if !p.tests[e.Test] {
				o.invalid = true
			}
		case "bench":
			// Bench reports may have no preceding run. They close benchmark
			// runs only; they cannot close an unfinished ordinary test.
			if strings.HasPrefix(e.Test, "Benchmark") {
				delete(p.tests, e.Test)
			}
		}
	}
	switch e.Action {
	case "output", "attr", "artifacts", "bench":
		// Metadata and benchmark reports are output-like, not test or package
		// terminals. In particular, benchmarks may have no preceding run event.
	case "run", "pause", "cont":
		if e.Test == "" {
			o.invalid = true
		}
	case "pass", "fail", "skip":
		if e.Action == "fail" {
			p.failed = true
		}
		if e.Test == "" {
			p.terminal = e.Action
			// Framed benchmarks (including subbenchmarks) may emit run and
			// output with no individual terminal. The package outcome closes
			// those runs; ordinary tests still require their own terminal.
			for test := range p.tests {
				if !strings.HasPrefix(test, "Benchmark") {
					o.invalid = true
				}
			}
			if e.Action == "pass" && p.failed {
				o.invalid = true
			}
		}
	default:
		o.invalid = true
	}
}

func (o *packageOutcomes) passes() map[string]bool {
	if len(o.line) > 0 {
		_, _ = o.stdout.Write(o.line)
		o.line = nil
		o.invalid = true
	}
	if o.invalid {
		return nil
	}
	passes := map[string]bool{}
	for name, p := range o.packages {
		if !p.started || p.terminal == "" {
			return nil
		}
		passes[name] = p.terminal == "pass" && !p.failed
	}
	return passes
}

// inputs digests the tree entries scope selects; a tree scope is the tree id itself.
func (l *ledger) inputs(scope []string) string {
	for _, s := range scope {
		if s == treeScope {
			return "tree " + l.tree
		}
	}
	var goDirs map[string]bool
	for _, s := range scope {
		if s == goScope {
			goDirs = goDirectories(l.entries)
		}
	}
	h := sha256.New()
	for _, entry := range l.entries {
		if inScope(entry.path, scope) || inScope(entry.path, tooling) || (goDirs != nil && goInput(entry.path, goDirs)) {
			fmt.Fprintf(h, "%s\n", entry.line)
		}
	}
	return "entries " + hex.EncodeToString(h.Sum(nil))
}

// goDirectories is every directory ("." for the root) that holds a .go entry.
func goDirectories(entries []treeEntry) map[string]bool {
	dirs := map[string]bool{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.path, ".go") {
			dirs[path.Dir(entry.path)] = true
		}
	}
	return dirs
}

// goInput reports whether p is a Go build input under `@go` (GL-V0-600): a Go
// source or module file anywhere, or any path below a directory that holds a
// .go file, which covers every file a //go:embed pattern can name.
func goInput(p string, goDirs map[string]bool) bool {
	switch path.Base(p) {
	case "go.mod", "go.sum", "go.work", "go.work.sum":
		return true
	}
	if strings.HasSuffix(p, ".go") {
		return true
	}
	for d := path.Dir(p); ; d = path.Dir(d) {
		if goDirs[d] {
			return true
		}
		if d == "." || d == "/" {
			return false
		}
	}
}

func inScope(p string, scope []string) bool {
	for _, s := range scope {
		switch {
		case s == goScope:
			// Matched by goInput, which needs the whole tree.
		case s == rootScope:
			if !strings.Contains(p, "/") {
				return true
			}
		case strings.HasPrefix(s, "*."):
			if strings.HasSuffix(p, s[1:]) {
				return true
			}
		case strings.Contains(s, "*"):
			if ok, err := path.Match(s, p); err == nil && ok {
				return true
			}
		case strings.HasSuffix(s, "/"):
			if strings.HasPrefix(p, s) {
				return true
			}
		default:
			if p == s {
				return true
			}
		}
	}
	return false
}

// worktreeDigest writes the exact worktree (tracked and untracked, ignored
// excluded) as a tree object through a private index and lists its entries.
// It refuses a worktree `git status` cannot see fully (GL-V0-005).
func (inv invocation) worktreeDigest(root string) (string, []treeEntry, string) {
	if flagged, err := inv.gitOutput(root, "ls-files", "-v"); err != nil {
		return "", nil, "git ls-files -v failed: " + err.Error()
	} else if hasFlaggedEntry(flagged) {
		return "", nil, "a tracked file is skip-worktree or assume-unchanged"
	}
	ignored, err := inv.gitOutput(root, "ls-files", "--others", "--ignored", "--exclude-standard", "--", "*.go")
	if err != nil {
		return "", nil, "git ls-files --ignored failed: " + err.Error()
	}
	if name := compiledIgnored(ignored); name != "" {
		return "", nil, "an ignored Go file is inside the build: " + name
	}
	entriesInput, err := inv.gitOutput(root, "ls-files", "--stage", "-z")
	if err != nil {
		return "", nil, "git ls-files --stage failed: " + err.Error()
	}
	private, err := os.CreateTemp(tempDir(inv), "corvint-gate-ledger-index.")
	if err != nil {
		return "", nil, "private index: " + err.Error()
	}
	defer os.Remove(private.Name())
	defer os.Remove(private.Name() + ".lock")
	if err := private.Close(); err != nil {
		return "", nil, "private index: " + err.Error()
	}
	env := "GIT_INDEX_FILE=" + private.Name()
	if _, err := inv.gitOutputEnv(root, env, "read-tree", "--empty"); err != nil {
		return "", nil, "private index initialization failed: " + err.Error()
	}
	// Retain tracked membership (including ignored and intent-to-add paths),
	// but discard cached stats so restored timestamps cannot conceal changed bytes.
	if _, err := inv.gitOutputEnvInput(root, env, strings.NewReader(entriesInput), "update-index", "-z", "--index-info"); err != nil {
		return "", nil, "private index import failed: " + err.Error()
	}
	if _, err := inv.gitOutputEnv(root, env, "add", "-A", "--", "."); err != nil {
		return "", nil, "git add -A into the private index failed: " + err.Error()
	}
	tree, err := inv.gitOutputEnv(root, env, "write-tree")
	if err != nil {
		return "", nil, "git write-tree failed: " + err.Error()
	}
	tree = strings.TrimSpace(tree)
	listing, err := inv.gitOutput(root, "ls-tree", "-r", "-z", tree)
	if err != nil {
		return "", nil, "git ls-tree failed: " + err.Error()
	}
	var entries []treeEntry
	for _, line := range strings.Split(listing, "\x00") {
		if line == "" {
			continue
		}
		_, path, ok := strings.Cut(line, "\t")
		if !ok {
			return "", nil, "unreadable ls-tree entry"
		}
		entries = append(entries, treeEntry{path: path, line: line})
	}
	return tree, entries, ""
}

// hasFlaggedEntry mirrors script/gate-receipt: `ls-files -v` tags a
// skip-worktree entry S and an assume-unchanged entry in lower case.
func hasFlaggedEntry(listing string) bool {
	for _, line := range strings.Split(listing, "\n") {
		if line == "" {
			continue
		}
		if c := line[0]; c == 'S' || (c >= 'a' && c <= 'z') {
			return true
		}
	}
	return false
}

// compiledIgnored returns an ignored .go path that `go ./...` would still compile:
// one outside `.`- and `_`-prefixed and testdata directories.
func compiledIgnored(listing string) string {
	for _, name := range strings.Split(listing, "\n") {
		if name == "" {
			continue
		}
		hidden := false
		for _, part := range strings.Split(filepath.Dir(name), "/") {
			if part == "testdata" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
				hidden = true
			}
		}
		if !hidden {
			return name
		}
	}
	return ""
}

// ledgerDirectory returns the per-user record directory once it is a private,
// owned, non-symlink directory, or the reason it cannot be used.
func (inv invocation) ledgerDirectory() (string, string) {
	dir := inv.getenv("CORVINT_GATE_LEDGER_DIR")
	if dir == "" {
		base := inv.getenv("XDG_CACHE_HOME")
		if base == "" {
			home, err := userHomeDir(inv)
			if err != nil {
				return "", "no home directory: " + err.Error()
			}
			base = filepath.Join(home, ".cache")
		}
		dir = filepath.Join(base, "corvint", "gate-ledger")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "ledger directory: " + err.Error()
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", "ledger directory: " + err.Error()
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", "ledger directory is not a plain directory"
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", "ledger directory is group- or world-accessible"
	}
	if !ownedByInvokingUser(info) {
		return "", "ledger directory is not owned by this user"
	}
	return dir, ""
}

func (l *ledger) recordPath(key string) string { return filepath.Join(l.dir, key+".json") }

func (l *ledger) lookup(key string) (record, bool) {
	data, err := os.ReadFile(l.recordPath(key))
	if err != nil {
		return record{}, false
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil || rec.Schema != schema || rec.Key != key {
		return record{}, false
	}
	return rec, true
}

func (l *ledger) record(rec record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	dir := l.dir
	if l.stage != "" {
		// GL-V0-786: a shared-digest pass stays private to its run until
		// digest --verify finds the tree unchanged and promotes it.
		if err := privateStage(l.stage); err != nil {
			return err
		}
		dir = l.stage
	}
	tmp, err := os.CreateTemp(dir, "record.")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, rec.Key+".json")); err != nil {
		return err
	}
	if l.stage != "" {
		return nil
	}
	return l.prune()
}

// pruneStamp names the file whose modification time is the last prune scan, and
// pruneInterval how long a scan stays fresh (GL-V0-911).
const (
	pruneStamp    = "prune.stamp"
	pruneInterval = 5 * time.Minute
)

// prune keeps the ledger bounded at maxRecords, dropping the oldest records, and
// reclaims free lock files. It scans the directory at most once per pruneInterval;
// any other call costs one stat (GL-V0-911).
func (l *ledger) prune() error {
	stamp := filepath.Join(l.dir, pruneStamp)
	if info, err := os.Lstat(stamp); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) < pruneInterval {
		return nil
	}
	now := time.Now()
	if err := os.Chtimes(stamp, now, now); err != nil {
		if err := os.WriteFile(stamp, nil, 0o600); err != nil {
			return err
		}
	}
	l.reclaimLocks()
	matches, err := filepath.Glob(filepath.Join(l.dir, "*.json"))
	if err != nil || len(matches) <= maxRecords {
		return err
	}
	type aged struct {
		name string
		at   time.Time
	}
	var records []aged
	for _, name := range matches {
		info, err := os.Lstat(name)
		if err != nil {
			continue
		}
		records = append(records, aged{name, info.ModTime()})
	}
	sort.Slice(records, func(i, j int) bool { return records[i].at.Before(records[j].at) })
	for _, old := range overflow(records, maxRecords) {
		os.Remove(old.name)
	}
	return nil
}

// locksDirName is the lock namespace (GL-V0-912). Older binaries create KEY.lock at the
// top of the ledger directory and never re-check the inode, so this protocol uses a
// directory they never touch, and the top-level files are never unlinked (GL-V0-913).
const (
	locksDirName    = "locks"
	maxLockAttempts = 8
)

// lockHook, nil outside tests, observes each lock attempt: "open" after the lock file is
// opened and "flock" once it is locked, before the inode re-check.
var lockHook func(step, event string)

// locksDir returns the lock namespace, creating it private; an entry there that is not a
// plain directory makes locking unavailable.
func (l *ledger) locksDir() (string, error) {
	dir := filepath.Join(l.dir, locksDirName)
	if err := os.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is not a plain directory", dir)
	}
	return dir, nil
}

// reclaimLocks removes every lock file of the namespace that no run holds, taking each
// lock without waiting and removing the file while holding it (GL-V0-913).
func (l *ledger) reclaimLocks() {
	matches, _ := filepath.Glob(filepath.Join(l.dir, locksDirName, "*.lock"))
	for _, name := range matches {
		f, err := os.OpenFile(name, os.O_RDWR, 0o600)
		if err != nil {
			continue
		}
		if lockExclusive(f, true) == nil {
			if sameFile(f, name) {
				os.Remove(name)
			}
			unlock(f)
		}
		f.Close()
	}
}

// sameFile reports whether path, not followed, still names the open file f.
func sameFile(f *os.File, path string) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	named, err := os.Lstat(path)
	return err == nil && os.SameFile(held, named)
}

// overflow is the head of oldest-first records beyond keep, or nothing when at most keep
// remain. A concurrent prune may remove records between the glob and the stat, so fewer than
// the glob's count can survive; that must never be a negative slice bound (GL-V0-1920, V1-4262).
func overflow[T any](records []T, keep int) []T {
	if len(records) <= keep {
		return nil
	}
	return records[:len(records)-keep]
}

// afterLock is why a run that now holds key's lock executes its step. A pass
// recorded since the run's own lookup, while it waited for the lock, was tested
// on the holder's tree, and this worktree may have moved after it was digested,
// so it is never reused: the step runs again under the stepMoved checks.
// Disabled for 1.0 (GL-V0-786, amends GL-V0-008).
func (l *ledger) afterLock(key string) string {
	if _, hit := l.lookup(key); hit {
		return "a pass for " + short(key) + " recorded while this run waited for its lock is not reused"
	}
	return "no recorded pass for " + short(key)
}

// lock serialises concurrent runs of one key; the waiter then runs the step
// again (afterLock). The holder removes locks/KEY.lock before releasing it,
// and an acquirer whose file was removed or replaced meanwhile opens the path
// again, at most maxLockAttempts times, so no lock file outlives its run, two
// holders never coexist, and a symlinked lock file cannot loop (GL-V0-912).
func (l *ledger) lock(key, step string) (func(), error) {
	dir, err := l.locksDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, key+".lock")
	waited := false
	for attempt := 0; attempt < maxLockAttempts; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, err
		}
		if lockHook != nil {
			lockHook(step, "open")
		}
		if err := lockExclusive(f, true); err != nil {
			if !waited {
				fmt.Fprintf(l.stdout, "%sWAIT %s: another run holds %s\n", prefixOut, step, short(key))
				waited = true
			}
			if err := lockExclusive(f, false); err != nil {
				f.Close()
				return nil, err
			}
		}
		if lockHook != nil {
			lockHook(step, "flock")
		}
		if sameFile(f, path) {
			return func() { os.Remove(path); unlock(f); f.Close() }, nil
		}
		unlock(f)
		f.Close()
	}
	return nil, fmt.Errorf("%s kept changing under %d lock attempts", path, maxLockAttempts)
}

// execute runs command with inherited stdio and returns its exit status; a
// command killed by a signal exits 128+signal.
func (inv invocation) execute(command []string) int {
	return inv.executeOutput(command, os.Stdout, os.Stderr)
}

func (inv invocation) executeOutput(command []string, stdout, stderr io.Writer) int {
	cmd := inv.command("", command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	cmd.Env = withoutJobserver(cmd.Env)
	err := cmd.Run()
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if code, ok := signalExit(exit); ok {
			return code
		}
		return exit.ExitCode()
	}
	fmt.Fprintf(stderr, "%s%s: %s\n", prefixOut, command[0], err)
	return 1
}

// withoutJobserver drops make's jobserver handles from MAKEFLAGS: os/exec closes the
// descriptors they name, so a sub-make would otherwise warn and fall back anyway.
func withoutJobserver(env []string) []string {
	for i, entry := range env {
		if !strings.HasPrefix(entry, "MAKEFLAGS=") {
			continue
		}
		var kept []string
		for _, flag := range strings.Fields(strings.TrimPrefix(entry, "MAKEFLAGS=")) {
			if !strings.HasPrefix(flag, "--jobserver-") {
				kept = append(kept, flag)
			}
		}
		env[i] = "MAKEFLAGS=" + strings.Join(kept, " ")
	}
	return env
}

func (inv invocation) toolIdentity() string {
	out, err := inv.output("", "go", "env", "GOVERSION", "GOOS", "GOARCH")
	if err != nil {
		return "unknown"
	}
	return strings.Join(strings.Fields(out), " ")
}

func modulePath(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "module" {
			return fields[1], nil
		}
	}
	return "", errors.New("go.mod declares no module path")
}

func (inv invocation) gitOutput(dir string, args ...string) (string, error) {
	return inv.gitOutputEnv(dir, "", args...)
}

func (inv invocation) gitOutputEnv(dir, env string, args ...string) (string, error) {
	return inv.gitOutputEnvInput(dir, env, nil, args...)
}

func (inv invocation) gitOutputEnvInput(dir, env string, input io.Reader, args ...string) (string, error) {
	operation := args[0]
	// Every call, not only private-index ones: a repository with core.fsmonitor
	// set makes git wait on its monitor daemon, which a loaded host can stall
	// past the test timeout (V1-0355).
	args = append([]string{"-c", "core.fsmonitor=false", "-c", "core.ignorestat=false"}, args...)
	cmd := inv.command(dir, "git", args...)
	cmd.Stdin = input
	if env != "" {
		cmd.Env = append(cmd.Env, env)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", operation, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func (inv invocation) output(dir string, name string, args ...string) (string, error) {
	return inv.outputInput(dir, nil, name, args...)
}

func (inv invocation) outputInput(dir string, input io.Reader, name string, args ...string) (string, error) {
	cmd := inv.command(dir, name, args...)
	cmd.Stdin = input
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %s", strings.TrimSpace(stderr.String()), err)
	}
	return string(out), nil
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return name
}

func short(key string) string { return key[:12] }
