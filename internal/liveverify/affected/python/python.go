// Package python is the Python implementation of the affected-selection
// language seam.
//
// A unit is one module — one .py file — because that is Python's compilation
// and import unit. Import edges are read from source text; no interpreter is
// started and nothing is imported, so the graph can be rebuilt on a dirty
// worktree with no virtual environment present.
package python

import (
	"context"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// Frontier reasons this plugin can raise.
const (
	// FrontierDynamicImport reports importlib or __import__ usage, whose target
	// is not visible in source text.
	FrontierDynamicImport = "python:dynamic-import"
	// FrontierRelativeImport reports a relative import that resolved to no
	// observed module.
	FrontierRelativeImport = "python:relative-import-unresolved"
	// FrontierUnreadableSource reports a file that could not be read or decoded.
	FrontierUnreadableSource = "python:unreadable-source"
	// FrontierConditionalImport reports an import nested inside a block, whose
	// execution is conditional. The edge is kept; the condition is the frontier.
	FrontierConditionalImport = "python:conditional-import"
	// FrontierPytestPlugins reports a pytest_plugins assignment whose value is
	// not only string literals, so the plugin modules it loads are not all
	// visible in source text (AFP-V0-188).
	FrontierPytestPlugins = "python:pytest-plugins-unresolved"
	// FrontierAbsoluteImport reports an absolute import whose first dotted
	// component names a directory or module of the repository's Python tree
	// but which resolves to no unit (SLF-V1-002). Its site is the importing
	// file and its direction OUTBOUND, so the plan selects the importer.
	FrontierAbsoluteImport = "python:absolute-import-unresolved"
)

// absoluteImportSiteBound caps the sites of one reason named in Result.Frontier; one
// `reason:+N` entry counts the rest (AFP-V0-120). FrontierSites records every
// site of FrontierAbsoluteImport (SLF-V1-002, as the TypeScript plugin bounds
// its own).
const absoluteImportSiteBound = 16

// SourceRoots are the directory prefixes stripped when deriving a dotted module
// name, in addition to the repository root itself. They cover the layouts a
// Python project uses to put importable modules somewhere other than the root.
var SourceRoots = []string{"src", "lib", "python"}

// Language observes Python modules under one repository root.
type Language struct{}

// New returns the Python language plugin.
func New() Language { return Language{} }

// Name is the plugin namespace.
func (Language) Name() string { return "python" }

// Owns reports whether a path is Python source text.
func (Language) Owns(relative string) bool { return strings.HasSuffix(relative, ".py") }

// Units observes every Python module in the repository rooted at root.
func (language Language) Units(ctx context.Context, root string) (affected.Result, error) {
	return language.UnitsSource(affected.DiskSourceContext(ctx, root))
}

// UnitsSource reads only the explicitly supplied source universe.
func (language Language) UnitsSource(root *affected.Source) (affected.Result, error) {
	// listed holds every file the walks saw and fileNames their base names:
	// what a string literal can name (AFP-V0-880, AFP-V0-881).
	var listed []string
	fileNames := make(map[string]bool)
	files, err := root.Files(func(relative, name string) bool {
		listed = append(listed, relative)
		fileNames[name] = true
		return strings.HasSuffix(name, ".py")
	})
	if err != nil {
		return affected.Result{}, err
	}
	// CI helper tests live below the hidden .github root. Use the explicit
	// cache-stamped reader rather than widening the shared walk (AZU-V0-9920).
	helpers, err := root.FilesUnder(".github", func(name string) bool {
		fileNames[name] = true
		return strings.HasSuffix(name, ".py")
	})
	if err != nil {
		return affected.Result{}, err
	}
	files = append(files, helpers...)
	slices.Sort(files)
	frontier := map[string]bool{}
	// tree names every directory that holds Python source and every module
	// stem: an absolute import whose first component is one of them is
	// in-repository (SLF-V1-002).
	tree := pythonTree(files)
	// roots are the configured and layout import roots of SLF-V1-001, read
	// only while its narrowing gate is on (SLF-V1-006).
	var roots []string
	if importRootsNarrowing {
		roots = importRoots(root, files)
	}
	// moduleNames maps each dotted name a file is importable under to its unit
	// identities. One file can be importable under several names because a
	// source root may or may not be on the interpreter's path, and one name can
	// belong to several files (lib/core.py and src/core.py are both `core`):
	// which one an interpreter loads depends on its path, so every owner is
	// kept, in file order, and an import of the name reaches all of them
	// (AFP-V0-682).
	moduleNames := make(map[string][]string, len(files)*2)
	// seenUnit maps a unit identity to its index in units. pkg.py and
	// pkg/__init__.py share the identity python:pkg, so the later file joins
	// the earlier one's unit and an edit to either has that owner (ACX-V0-855).
	seenUnit := make(map[string]int, len(files))
	units := make([]affected.Unit, 0, len(files))
	// pathTokens holds, by index in units, the tokens of each unit's string
	// literals.
	pathTokens := make([]map[string]bool, 0, len(files))
	// launchTokens holds, in the same order, the path tokens of the text that
	// may launch something, and launched the module names each unit launches
	// that are no path token (AFP-V0-884).
	launchTokens := make([]map[string]bool, 0, len(files))
	launched := make([]map[string]bool, 0, len(files))
	runsGo := make([]bool, 0, len(files))
	rawImports := make(map[string][]importRef, len(files))
	// importLines holds the first line of each reference; reasons holds where
	// each reason was raised (AFP-V0-120).
	importLines := make(map[importRef]int, len(files))
	reasons := make(reasonSites)
	for _, relative := range files {
		id := "python:" + primaryModuleName(relative)
		body, readErr := root.Read(relative)
		if readErr != nil {
			reasons.add(FrontierUnreadableSource, relative, 0)
			continue
		}
		text := string(body)
		scan := scanModule(relative, text)
		for reason, lines := range scan.reasons {
			for _, line := range lines {
				reasons.add(reason, relative, line)
			}
		}
		maps.Copy(importLines, scan.lines)
		index, seen := seenUnit[id]
		if !seen {
			index = len(units)
			seenUnit[id] = index
			units = append(units, affected.Unit{ID: id})
			pathTokens = append(pathTokens, make(map[string]bool))
			launchTokens = append(launchTokens, make(map[string]bool))
			launched = append(launched, make(map[string]bool))
			runsGo = append(runsGo, false)
		}
		literalTokens(text, fileNames, pathTokens[index])
		launching := launchingText(text)
		literalTokens(launching, fileNames, launchTokens[index])
		launchedNames(launching, launched[index])
		runsGo[index] = runsGo[index] || goCommand.MatchString(launching)
		if isTestFile(relative) {
			units[index].Tests = append(units[index].Tests, relative)
		} else {
			units[index].Sources = append(units[index].Sources, relative)
		}
		rawImports[id] = append(rawImports[id], scan.refs...)
		for _, name := range append(moduleAliases(relative), rootAliases(relative, roots)...) {
			if !slices.Contains(moduleNames[name], id) {
				moduleNames[name] = append(moduleNames[name], id)
			}
		}
	}
	absolute := map[string]bool{}
	resolve(units, rawImports, moduleNames, tree, absolute, func(ref importRef) {
		reasons.add(FrontierRelativeImport, ref.owner, importLines[ref])
	})
	reasons.raise(frontier)
	linkConftests(units)
	linkLaunches(units, launchTokens, launched, runsGo, append(slices.Clip(listed), helpers...), moduleNames)
	setPathTokens(units, pathTokens, listed)
	sort.Slice(units, func(left, right int) bool { return units[left].ID < units[right].ID })
	result := affected.Result{Units: units}
	if len(absolute) != 0 {
		sites := sortedKeys(absolute)
		raiseBounded(frontier, FrontierAbsoluteImport, sites)
		result.FrontierSites = map[string][]string{FrontierAbsoluteImport: sites}
	}
	result.Frontier = sortedKeys(frontier)
	return result, nil
}

// pythonTree returns the set of names an in-repository absolute import can
// start with (SLF-V1-002): every directory component of a Python file's path
// and every module stem. The plugin reads only `.py` files, so a directory
// holding no Python source below it cannot satisfy an import.
func pythonTree(files []string) map[string]bool {
	tree := make(map[string]bool, len(files))
	for _, relative := range files {
		parts := strings.Split(relative, "/")
		for _, part := range parts[:len(parts)-1] {
			tree[part] = true
		}
		tree[strings.TrimSuffix(parts[len(parts)-1], ".py")] = true
	}
	return tree
}

// linkConftests adds, to every unit declaring a test, an import edge to each
// conftest.py in the test's directory or an ancestor of it (AFP-V0-189).
// pytest loads those conftest files, and the fixtures and hooks they define,
// before it collects the test, although no import statement names them.
func linkConftests(units []affected.Unit) {
	conftests := make(map[string]string, 4)
	for _, unit := range units {
		for _, file := range append(append([]string(nil), unit.Sources...), unit.Tests...) {
			if path.Base(file) == "conftest.py" {
				conftests[path.Dir(file)] = unit.ID
			}
		}
	}
	if len(conftests) == 0 {
		return
	}
	for index := range units {
		unit := &units[index]
		edges := make(map[string]bool, len(unit.Imports)+len(conftests))
		for _, target := range unit.Imports {
			edges[target] = true
		}
		for _, test := range unit.Tests {
			for directory := path.Dir(test); ; directory = path.Dir(directory) {
				if id, ok := conftests[directory]; ok && id != unit.ID {
					edges[id] = true
				}
				if directory == "." {
					break
				}
			}
		}
		if len(edges) != len(unit.Imports) {
			unit.Imports = sortedKeys(edges)
		}
	}
}

type importRef struct {
	module string
	// dots is the leading-dot count of a relative import; zero for absolute.
	dots int
	// owner is the repository-relative path of the importing file, needed to
	// anchor a relative import.
	owner string
	// quoted marks a reference read from the text of a string literal. It can
	// be an edge, but raises no reason when it resolves to nothing.
	quoted bool
}

// resolve rewrites raw import references into unit identities.
//
// An absolute import is matched against every observed module name that
// prefixes it, so `from context_corvint.index import x` reaches
// `context_corvint.index` when that module exists and `context_corvint` when it
// is a package. Python runs every ancestor package's __init__ before the
// submodule, so the ancestors are edges too, not only the longest match
// (AFP-V0-681); each name reaches every file that owns it (AFP-V0-682).
//
// An absolute import that resolves to nothing although its first component
// names something in tree records its importing file in absolute, the sites
// of FrontierAbsoluteImport (SLF-V1-002); one naming nothing in the tree is
// third-party and records nothing.
//
// A name that only prefixes observed module names is a namespace package (a
// directory with no `__init__.py`): importing it loads no repository code, so
// it raises nothing.
func resolve(units []affected.Unit, rawImports map[string][]importRef, moduleNames map[string][]string, tree, absolute map[string]bool, unresolved func(importRef)) {
	namespaces := make(map[string]bool, len(moduleNames))
	for name := range moduleNames {
		for cut := strings.LastIndex(name, "."); cut > 0; cut = strings.LastIndex(name, ".") {
			name = name[:cut]
			namespaces[name] = true
		}
	}
	for index := range units {
		unit := &units[index]
		edges := make(map[string]bool, len(rawImports[unit.ID]))
		for _, ref := range rawImports[unit.ID] {
			targets, ok := resolveRef(ref, moduleNames)
			if !ok {
				if ref.quoted {
					continue
				}
				first, _, _ := strings.Cut(ref.module, ".")
				switch {
				case ref.dots > 0:
					unresolved(ref)
				case first != "" && tree[first] && !namespaces[ref.module]:
					absolute[ref.owner] = true
				}
				continue
			}
			for _, target := range targets {
				if target != unit.ID {
					edges[target] = true
				}
			}
		}
		unit.Imports = sortedKeys(edges)
	}
}

// resolveRef returns the owners of every observed module name that prefixes
// the reference, the longest name first, and whether there was one.
func resolveRef(ref importRef, moduleNames map[string][]string) ([]string, bool) {
	name := ref.module
	if ref.dots > 0 {
		base := path.Dir(ref.owner)
		for step := 1; step < ref.dots; step++ {
			base = path.Dir(base)
		}
		if base == "." || base == "/" {
			return nil, false
		}
		prefix := strings.ReplaceAll(base, "/", ".")
		if name == "" {
			name = prefix
		} else {
			name = prefix + "." + name
		}
	}
	var targets []string
	for name != "" {
		targets = append(targets, moduleNames[name]...)
		cut := strings.LastIndex(name, ".")
		if cut < 0 {
			break
		}
		name = name[:cut]
	}
	return targets, len(targets) != 0
}

// scanModule reads import statements line by line. A statement whose
// parentheses are still open at the end of its first line, or whose line ends
// in a backslash, continues on the following lines; those lines are joined to
// it, comments removed, before it is parsed, so every name of a multi-line
// `from X import (...)` is read (AFP-V0-187). A `pytest_plugins` assignment at
// module level is read the same way: each plugin module it names is an import
// (AFP-V0-188).
//
// A line can hold several statements separated by semicolons, and every one
// that is an import is read wherever it stands on the line (AFP-V0-680). The
// line is split both after its comment is removed, so the last statement can
// continue on the following lines, and as written, so a `#` inside a string
// does not hide a later import. Lines a continued statement spans are scanned
// again on their own, without the conditional-import flag: that can only add
// edges, so a string that merely looks like an open import never hides the
// imports after it. A reference already read from the file is not repeated.
//
// Semicolons inside string literals (single, double or triple quoted, with
// escapes) and in a comment do not separate statements, so `if ";" in v: import
// b` keeps its header; a line that ends inside a string literal and mentions
// `import` raises the conditional-import flag, since its statements are not
// known (V1-3044 review).
//
// A statement can also be the body of a compound statement on the same line
// (`if x: import a`, `try: import a`, `except ImportError: import b`, `def f():
// import a`): the header up to its colon is skipped and the body is read as an
// import, which is conditional, so it raises the conditional-import flag like
// an indented import (AFP-V0-680, V1-3044).
//
// A name that appears inside a string or comment can produce an edge that does
// not exist. That is conservative in the safe direction: a spurious edge widens
// selection, never narrows it. A flag is raised only outside comments and
// docstrings (readCode, AFP-V0-115): a line inside a docstring whose code
// imports nothing raises none, its references are marked quoted, and it hides
// no later line.
func scanModule(owner, text string) moduleScan {
	return scanModuleLines(owner, text, readCode(text))
}

// scanModuleLines is scanModule with the text that raises flags given.
func scanModuleLines(owner, text string, read codeText) moduleScan {
	scan := moduleScan{refs: make([]importRef, 0, 16), reasons: make(map[string][]int, 2), lines: make(map[importRef]int, 16)}
	lines := strings.Split(text, "\n")
	code, startsQuoted := read.lines()
	// continued is the last line an import statement already read spans; a
	// line up to it is scanned again but raises no conditional-import flag.
	continued := -1
	for index := 0; index < len(lines); index++ {
		number := index + 1
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		quoted := startsQuoted[index] && !strings.Contains(code[index], "import") && !strings.Contains(code[index], "pytest_plugins")
		if strings.Contains(code[index], "importlib") || strings.Contains(code[index], "__import__") {
			scan.raise(FrontierDynamicImport, number)
		}
		if plugins, ok := strings.CutPrefix(line, "pytest_plugins"); ok && pluginsAssignment(plugins) {
			statement := line
			if !quoted {
				statement, index = joinContinuation(lines, index)
			}
			names, literal := pluginModules(statement)
			if !literal && !quoted {
				scan.raise(FrontierPytestPlugins, number)
			}
			for _, name := range names {
				scan.refs = append(scan.refs, importRef{module: name, owner: owner, quoted: quoted})
			}
			continue
		}
		has, compound, ambiguous := hasImportStatement(trimmed)
		if ambiguous && strings.Contains(trimmed, "import") && index > continued && !quoted {
			// A string literal still open at the end of the line hides where
			// its statements end, so an import it may hide is a frontier.
			scan.raise(FrontierConditionalImport, number)
		}
		if !has {
			continue
		}
		if (len(line) != len(trimmed) || compound) && index > continued && !quoted {
			scan.raise(FrontierConditionalImport, number)
		}
		statement, next := joinContinuation(lines, index)
		if !quoted {
			continued = max(continued, next)
		}
		for _, text := range []string{statement, trimmed} {
			pieces, _ := splitStatements(text)
			for _, piece := range pieces {
				piece, _, ok := importStatement(strings.TrimSpace(piece))
				if !ok {
					continue
				}
				for _, ref := range parseImportLine(piece) {
					ref.owner, ref.quoted = owner, quoted
					if _, seen := scan.lines[ref]; !seen {
						scan.lines[ref] = number
						scan.refs = append(scan.refs, ref)
					}
				}
			}
		}
	}
	return scan
}

// moduleScan is what scanModule read: the references of one file, the first
// line of each imported one, and the lines each reason was raised on.
type moduleScan struct {
	refs    []importRef
	lines   map[importRef]int
	reasons map[string][]int
}

func (scan *moduleScan) raise(reason string, line int) {
	scan.reasons[reason] = append(scan.reasons[reason], line)
}

// hasImportStatement reports whether any semicolon-separated statement of the
// line is an import, whether one is the body of a compound statement, and
// whether the line ends inside a string literal, so its statements are not
// known.
func hasImportStatement(trimmed string) (has, compound, ambiguous bool) {
	pieces, ambiguous := splitStatements(trimmed)
	for _, piece := range pieces {
		if _, inBody, ok := importStatement(strings.TrimSpace(piece)); ok {
			has = true
			compound = compound || inBody
		}
	}
	return has, compound, ambiguous
}

// splitStatements splits a line at the semicolons that separate statements:
// those outside string literals (single, double and triple quoted, with
// backslash escapes) and before a `#` comment. ambiguous is true when the line
// ends inside a string literal; the text after its opening quote is then the
// last piece.
func splitStatements(line string) (pieces []string, ambiguous bool) {
	start := 0
	for index := 0; index < len(line); index++ {
		switch line[index] {
		case '"', '\'':
			end, closed := stringEnd(line, index)
			if !closed {
				return append(pieces, line[start:]), true
			}
			index = end
		case '#':
			return append(pieces, line[start:index]), false
		case ';':
			pieces = append(pieces, line[start:index])
			start = index + 1
		}
	}
	return append(pieces, line[start:]), false
}

// stringEnd returns the index of the closing quote of the string literal that
// opens at line[open], a single or triple quote, and whether it closes on the
// line. A backslash escapes the next character, as it does for tokenizing even
// in a raw string.
func stringEnd(line string, open int) (int, bool) {
	quote := line[open]
	delimiter := line[open : open+1]
	if strings.HasPrefix(line[open:], strings.Repeat(string(quote), 3)) {
		delimiter = line[open : open+3]
	}
	for index := open + len(delimiter); index < len(line); index++ {
		if line[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(line[index:], delimiter) {
			return index + len(delimiter) - 1, true
		}
	}
	return len(line) - 1, false
}

// compoundKeywords open a compound statement whose body may follow its header
// colon on the same line.
var compoundKeywords = []string{"if", "elif", "else", "try", "except", "finally", "with", "while", "for", "def", "class", "async", "case"}

// importStatement returns the import statement a semicolon-separated piece
// holds: the piece itself, or the body after the header colon of a one-line
// compound statement (V1-3044), in which case inBody is true.
func importStatement(piece string) (statement string, inBody, ok bool) {
	if isImportStatement(piece) {
		return piece, false, true
	}
	if body, found := compoundBody(piece); found && isImportStatement(body) {
		return body, true, true
	}
	return "", false, false
}

// compoundBody returns the text after the header colon of a piece that starts
// with a compound-statement keyword. The colon is the first one outside
// brackets and string literals that is not the walrus `:=`; a header with no
// such colon has no body on this line.
func compoundBody(piece string) (string, bool) {
	keyword := false
	for _, word := range compoundKeywords {
		if rest, found := strings.CutPrefix(piece, word); found && rest != "" && (rest[0] == ' ' || rest[0] == '\t' || rest[0] == ':' || rest[0] == '(') {
			keyword = true
			break
		}
	}
	if !keyword {
		return "", false
	}
	depth := 0
	for index := 0; index < len(piece); index++ {
		switch piece[index] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '"', '\'':
			index, _ = stringEnd(piece, index)
		case ':':
			if depth == 0 && (index+1 == len(piece) || piece[index+1] != '=') {
				return strings.TrimSpace(piece[index+1:]), true
			}
		}
	}
	return "", false
}

func isImportStatement(statement string) bool {
	return strings.HasPrefix(statement, "import ") || strings.HasPrefix(statement, "from ")
}

// joinContinuation returns the statement starting at lines[start], comments
// removed and continuation lines joined with single spaces, and the index of
// its last line. Parentheses and brackets are counted outside comments only;
// a statement still open at the end of the file ends there.
func joinContinuation(lines []string, start int) (string, int) {
	parts := make([]string, 0, 4)
	depth := 0
	index := start
	for ; index < len(lines); index++ {
		part := strings.TrimSpace(lines[index])
		if cut := strings.IndexByte(part, '#'); cut >= 0 {
			part = strings.TrimSpace(part[:cut])
		}
		depth += strings.Count(part, "(") + strings.Count(part, "[") - strings.Count(part, ")") - strings.Count(part, "]")
		backslash := strings.HasSuffix(part, "\\")
		part = strings.TrimSpace(strings.TrimSuffix(part, "\\"))
		if part != "" {
			parts = append(parts, part)
		}
		if depth <= 0 && !backslash {
			break
		}
	}
	if index == len(lines) {
		index--
	}
	return strings.Join(parts, " "), index
}

// pluginsAssignment reports whether the text after a column-zero
// `pytest_plugins` is an assignment to it.
func pluginsAssignment(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")
	return (strings.HasPrefix(rest, "=") && !strings.HasPrefix(rest, "==")) || strings.HasPrefix(rest, "+=")
}

// pluginLiteral is one quoted dotted module name in a pytest_plugins value.
var pluginLiteral = regexp.MustCompile(`"([A-Za-z_][A-Za-z0-9_.]*)"|'([A-Za-z_][A-Za-z0-9_.]*)'`)

// pluginModules lists the module names a pytest_plugins assignment names, and
// whether its value is only string literals in a list, tuple or bare string.
// Any other value (a variable, a call, a computed string) is not literal: the
// names it does show are still edges, and the caller raises a frontier.
func pluginModules(statement string) ([]string, bool) {
	_, value, _ := strings.Cut(statement, "=")
	names := make([]string, 0, 4)
	for _, match := range pluginLiteral.FindAllStringSubmatch(value, -1) {
		names = append(names, match[1]+match[2])
	}
	rest := pluginLiteral.ReplaceAllString(value, "")
	return names, strings.TrimSpace(value) != "" && strings.Trim(rest, " \t()[],") == ""
}

func parseImportLine(line string) []importRef {
	if strings.HasPrefix(line, "from ") {
		rest := strings.TrimSpace(strings.TrimPrefix(line, "from "))
		cut := strings.Index(rest, " import")
		if cut < 0 {
			return nil
		}
		target := strings.TrimSpace(rest[:cut])
		dots := 0
		for dots < len(target) && target[dots] == '.' {
			dots++
		}
		module := target[dots:]
		refs := []importRef{{module: module, dots: dots}}
		// Each imported name may itself be a submodule (`from pkg import
		// sub`), so it is tried as one; a name that is not resolves to the
		// same longest observed prefix as the statement's module. A
		// multi-line form arrives joined by scanModule (AFP-V0-187).
		names := rest[cut+len(" import"):]
		if stop := strings.IndexAny(names, "#;"); stop >= 0 {
			names = names[:stop]
		}
		for _, clause := range strings.Split(strings.Trim(strings.TrimSpace(names), "()"), ",") {
			name := strings.TrimSpace(strings.Trim(strings.TrimSpace(clause), "()"))
			if as := strings.Index(name, " as "); as >= 0 {
				name = strings.TrimSpace(name[:as])
			}
			if name == "" || name == "*" || strings.ContainsAny(name, " \t\\().") {
				continue
			}
			if module != "" {
				name = module + "." + name
			}
			refs = append(refs, importRef{module: name, dots: dots})
		}
		return refs
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "import "))
	refs := make([]importRef, 0, 2)
	for _, clause := range strings.Split(rest, ",") {
		name := strings.TrimSpace(clause)
		if cut := strings.Index(name, " as "); cut >= 0 {
			name = strings.TrimSpace(name[:cut])
		}
		if cut := strings.IndexAny(name, " \t#;"); cut >= 0 {
			name = name[:cut]
		}
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		refs = append(refs, importRef{module: name})
	}
	return refs
}

// primaryModuleName is the dotted name derived from the repository root. It is
// the unit identity regardless of source-root layout; pkg.py and
// pkg/__init__.py share it and so share one unit (ACX-V0-855).
func primaryModuleName(relative string) string {
	trimmed := strings.TrimSuffix(relative, ".py")
	trimmed = strings.TrimSuffix(trimmed, "/__init__")
	return strings.ReplaceAll(trimmed, "/", ".")
}

// moduleAliases lists every dotted name this file is importable under: the
// root-relative name, and the name relative to each recognized source root.
func moduleAliases(relative string) []string {
	aliases := []string{primaryModuleName(relative)}
	for _, sourceRoot := range SourceRoots {
		prefix := sourceRoot + "/"
		if !strings.HasPrefix(relative, prefix) {
			continue
		}
		aliases = append(aliases, primaryModuleName(strings.TrimPrefix(relative, prefix)))
	}
	return aliases
}

// isTestFile applies the discovery conventions pytest and unittest share.
func isTestFile(relative string) bool {
	name := path.Base(relative)
	if strings.HasPrefix(name, "test_") || strings.HasSuffix(name, "_test.py") {
		return true
	}
	for _, component := range strings.Split(path.Dir(relative), "/") {
		if component == "tests" || component == "test" {
			return true
		}
	}
	return false
}

func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
