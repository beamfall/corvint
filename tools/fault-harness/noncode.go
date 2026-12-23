// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var lockfileNames = []string{
	"go.sum", "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
	"poetry.lock", "uv.lock", "pdm.lock", "Pipfile.lock", "Gemfile.lock", "Cargo.lock",
}
var fixtureDirs = []string{"testdata", "fixtures", "fixture", "__fixtures__", "golden", "goldens"}
var configurationExts = []string{".json", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".env", ".properties"}
var configurationNames = []string{"go.mod", ".python-version", ".ruby-version", ".node-version", ".nvmrc", ".tool-versions"}

var generatedMark = regexp.MustCompile(`(?i)generated\b.*\bDO NOT EDIT|@generated\b`)

// nonCodeCategory names the FIH-V1-002 category of one file, or "" for none.
// A file that fits several takes the first of lockfile, snapshot, fixture,
// generated and configuration.
func nonCodeCategory(name string, body []byte) string {
	base := path.Base(name)
	dirs := strings.Split(path.Dir(name), "/")
	within := func(names ...string) bool {
		return slices.ContainsFunc(dirs, func(d string) bool { return slices.Contains(names, d) })
	}
	head := body[:min(len(body), 2048)]
	switch {
	case within("vendor", "node_modules"):
		return ""
	case slices.Contains(lockfileNames, base):
		return "lockfile"
	case within("__snapshots__") || path.Ext(base) == ".snap" || path.Ext(base) == ".ambr":
		return "snapshot"
	case within(fixtureDirs...):
		return "fixture"
	case generatedMark.Match(head):
		return "generated"
	case slices.Contains(configurationExts, path.Ext(base)) || slices.Contains(configurationNames, base):
		return "configuration"
	}
	return ""
}

var (
	booleanWord = regexp.MustCompile(`\b(?:true|false)\b`)
	integerWord = regexp.MustCompile(`(?:^|[^0-9A-Za-z_.])(0|[1-9][0-9]{0,17})(?:$|[^0-9A-Za-z_.])`)
	anyWord     = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_]*`)
)

// nonCodeEdit picks the one edit a line offers: its first boolean swapped,
// else its first whole number raised by one, else its last word changed.
func nonCodeEdit(line []byte) (at int, before, after string, ok bool) {
	if m := booleanWord.FindIndex(line); m != nil {
		before = string(line[m[0]:m[1]])
		return m[0], before, map[string]string{"true": "false", "false": "true"}[before], true
	}
	if m := integerWord.FindSubmatchIndex(line); m != nil {
		before = string(line[m[2]:m[3]])
		n, err := strconv.ParseInt(before, 10, 64)
		return m[2], before, strconv.FormatInt(n+1, 10), err == nil
	}
	if all := anyWord.FindAllIndex(line, -1); len(all) > 0 {
		m := all[len(all)-1]
		before = string(line[m[0]:m[1]])
		return m[0], before, before + "X", true
	}
	return 0, "", "", false
}

// nonCodeSites lists one site for each changed line that offers an edit.
// Comment lines count only where the bytes themselves are the test's input.
func nonCodeSites(name, category string, src []byte, changed lineSet) []fault {
	data := category == "fixture" || category == "snapshot"
	var sites []fault
	offset := 0
	for i, line := range bytes.SplitAfter(src, []byte("\n")) {
		start := offset
		offset += len(line)
		text := bytes.TrimSpace(line)
		comment := bytes.HasPrefix(text, []byte("#")) || bytes.HasPrefix(text, []byte("//")) || bytes.HasPrefix(text, []byte(";"))
		if !changed[i+1] || (comment && !data) {
			continue
		}
		if at, before, after, ok := nonCodeEdit(line); ok {
			sites = append(sites, fault{Path: name, Line: i + 1, Offset: start + at, Before: before, After: after, Operator: "non-code", Category: category})
		}
	}
	return sites
}

// regularFiles returns the paths of commit that are plain files: a fault in a
// symlink or a submodule could not be applied.
func regularFiles(ctx context.Context, root, commit string) (map[string]bool, error) {
	tree, err := gitRaw(ctx, root, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, entry := range strings.Split(string(tree), "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		if ok && (strings.HasPrefix(meta, "100644 ") || strings.HasPrefix(meta, "100755 ")) {
			out[name] = true
		}
	}
	return out, nil
}

// generateNonCode builds the one non-code fault of a PR: a seeded pick among
// the edits its changed lines offer in configuration, fixture, snapshot,
// lockfile and generated files. The runner's own test files are no input.
func generateNonCode(ctx context.Context, root, runner, base, head string, pr int, seed int64) (fault, error) {
	changed, err := prChangedLines(ctx, root, base, head)
	if err != nil {
		return fault{}, err
	}
	regular, err := regularFiles(ctx, root, head)
	if err != nil {
		return fault{}, err
	}
	var names []string
	for name, lines := range changed {
		if _, test := ownedByRunner(runner, name); regular[name] && len(lines) > 0 && !test && validPath(name) == nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var sites []fault
	for _, name := range names {
		src, err := gitRaw(ctx, root, "show", head+":"+name)
		if err != nil {
			return fault{}, err
		}
		category := nonCodeCategory(name, src)
		if category == "" || bytes.IndexByte(src, 0) >= 0 {
			continue
		}
		sites = append(sites, nonCodeSites(name, category, src, changed[name])...)
	}
	picked, err := pickMutants(sites, seed, pr, 1, 1)
	if err != nil {
		return fault{}, err
	}
	picked[0].ID = fmt.Sprintf("pr%d-nc1", pr)
	return picked[0], nil
}

func runGenerateNonCodeCommand(ctx context.Context, args []string, w io.Writer) int {
	fs := flags("generate-non-code", "--preregistration FILE --hash FILE --root DIR --pr N --base SHA --head SHA",
		"--preregistration go.prereg.json --hash go.prereg.json.sha256 --root REPO_DIR --pr 1234 --base BASE_SHA --head HEAD_SHA", w)
	prereg := fs.String("preregistration", "", "pre-registration file; its \"non-code\" seed picks the fault")
	hash := fs.String("hash", "", "committed SHA-256 file of the pre-registration")
	root := fs.String("root", "", "repository holding both commits (read only)")
	pr := fs.String("pr", "", "PR number")
	base := fs.String("base", "", "the PR's base commit")
	head := fs.String("head", "", "the PR's merged commit")
	if code := parse(fs, args, prereg, root, pr, base, head); code >= 0 {
		return code
	}
	p, err := loadPreregistration(*prereg, *hash)
	if err != nil {
		return refused(w, err)
	}
	seed, ok := p.Seeds["non-code"]
	if !ok {
		return refused(w, refuse("preregistration-invalid", "seeds.non-code is required to pick non-code faults"))
	}
	n, err := strconv.Atoi(*pr)
	if err != nil || n <= 0 || !hexSHA1.MatchString(*base) || !hexSHA1.MatchString(*head) {
		fs.Usage()
		return 2
	}
	f, err := generateNonCode(ctx, *root, p.Runner, *base, *head, n, seed)
	if err != nil {
		return refused(w, err)
	}
	c := harnessCase{ID: fmt.Sprintf("pr%d-nc", n), Kind: "non-code", PR: n, BaseSHA: *base, HeadSHA: *head, Faults: []fault{f}}
	if err := report(w, "", c); err != nil {
		return refused(w, err)
	}
	return 0
}
