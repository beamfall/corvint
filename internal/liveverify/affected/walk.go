package affected

import (
	"github.com/Beamfall/corvint/internal/gitstatus"
	"github.com/Beamfall/corvint/internal/repopath"

	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ErrWalkLimit reports a repository larger than the fixed walk bound
// (repopath.ErrWalkLimit).
var ErrWalkLimit = repopath.ErrWalkLimit

// ErrWalkUnreadable reports a directory or entry the walk could not read.
var ErrWalkUnreadable = errors.New("affected: source walk hit an unreadable entry")

// ErrWalkUnrepresentable reports an accepted file whose repository-relative
// path is no canonical unit path, so no unit could name it.
var ErrWalkUnrepresentable = errors.New("affected: source walk hit a file path no unit can name")

const (
	// MaxWalkEntries bounds one repository walk.
	MaxWalkEntries = repopath.MaxWalkEntries
	// MaxIncludedDirectoryEntries bounds each language-opted directory subtree.
	MaxIncludedDirectoryEntries = 20_000
	// MaxSourceBytes bounds one source file a plugin may read for imports.
	MaxSourceBytes = repopath.MaxSourceBytes
)

// IncludedDirectoryBound is the MaxIncludedDirectoryEntries bound the walks
// apply. No flag, file or environment variable sets it; tests lower it so that
// passing the bound does not take 20,000 files.
var IncludedDirectoryBound = MaxIncludedDirectoryEntries

// SkippedDirectories are not descended by SourceFiles. A language plugin may
// explicitly admit names that can hold its first-party source through
// SourceFilesIncluding.
var SkippedDirectories = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "__pycache__": true,
	".venv": true, "venv": true, ".tox": true, ".mypy_cache": true,
	".pytest_cache": true, ".ruff_cache": true, "site-packages": true,
	"dist": true, "build": true, "target": true, ".idea": true, ".vscode": true,
}

// SourceFiles walks root and returns every repository-relative file path whose
// name satisfies accept, sorted.
//
// Directories in SkippedDirectories and directories whose name begins with "."
// are not descended. Symbolic links are never followed: a link is reported as
// the link itself and, because no plugin accepts a link as source text, it is
// simply not a unit member.
func SourceFiles(root string, accept func(name string) bool) ([]string, error) {
	files, _, err := SourceFilesIncluding(root, accept)
	return files, err
}

// SourceFilesIncluding is SourceFiles with explicit language-owned exceptions
// to SkippedDirectories. Each exception applies at every depth. The special
// name "." admits hidden source directories except the skipped metadata names.
func SourceFilesIncluding(root string, accept func(name string) bool, includedDirectories ...string) ([]string, bool, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, false, fmt.Errorf("%w: root %q is not absolute", ErrInvalidLanguage, root)
	}
	all, bounded, err := sourceFilesIncluding(root, accept, includedDirectories)
	if err != nil {
		return nil, false, err
	}
	files, err := nameableFiles(all, func(relative string) bool { return accept(path.Base(relative)) })
	if err != nil {
		return nil, false, err
	}
	return files, bounded, nil
}

// sourceFilesIncluding is SourceFilesIncluding before nameableFiles: it may
// hold a deferred path below a hidden directory that no unit can name.
func sourceFilesIncluding(root string, accept func(name string) bool, includedDirectories []string) ([]string, bool, error) {
	shared := heldWalk(root, includedDirectories)
	if shared == nil {
		return walkSourceFiles(root, accept, includedDirectories)
	}
	shared.once.Do(func() {
		shared.files, shared.bounded, shared.err = walkSourceFiles(root, acceptEveryName, includedDirectories)
	})
	if shared.err != nil {
		return nil, false, shared.err
	}
	return shared.files, shared.bounded, nil
}

// nameableFiles keeps the walked files accept claims. A claimed path no unit
// can name refuses ErrWalkUnrepresentable. The walk defers such a path only
// below a hidden directory, which the "." marker admits for Go packages
// (AZU-V0-005): an unclaimed name there, such as retained metadata, cannot
// narrow any unit set, so it no longer refuses every plugin (AZU-V0-9900).
func nameableFiles(all []string, accept func(relative string) bool) ([]string, error) {
	files := make([]string, 0, len(all))
	for _, relative := range all {
		if !accept(relative) {
			continue
		}
		if !ValidRelativePath(relative) {
			return nil, fmt.Errorf("%w: %q", ErrWalkUnrepresentable, relative)
		}
		files = append(files, relative)
	}
	return files, nil
}

// deferredUnrepresentable reports a path below a hidden directory, whose
// unnameable entry the walk leaves to nameableFiles.
func deferredUnrepresentable(relative string) bool {
	directory := path.Dir(relative)
	if directory == "." {
		return false
	}
	for _, component := range strings.Split(directory, "/") {
		if strings.HasPrefix(component, ".") {
			return true
		}
	}
	return false
}

// walks shares one traversal per root and directory exceptions among the
// plugins of one Build, which used to walk the repository once per plugin
// call. A traversal is shared only while a Build holds its root, so a caller
// outside Build still observes the tree as it is at the call.
var walks = struct {
	sync.Mutex
	holders map[string]int
	shared  map[walkKey]*sharedWalk
}{holders: map[string]int{}, shared: map[walkKey]*sharedWalk{}}

type walkKey struct{ root, included string }

type sharedWalk struct {
	once    sync.Once
	files   []string
	links   []string
	bounded bool
	err     error
}

// holdWalks shares traversals of root until the returned release is called.
func holdWalks(root string) func() {
	walks.Lock()
	walks.holders[root]++
	walks.Unlock()
	return func() {
		walks.Lock()
		defer walks.Unlock()
		walks.holders[root]--
		if walks.holders[root] > 0 {
			return
		}
		delete(walks.holders, root)
		for key := range walks.shared {
			if key.root == root {
				delete(walks.shared, key)
			}
		}
	}
}

func heldWalk(root string, includedDirectories []string) *sharedWalk {
	walks.Lock()
	defer walks.Unlock()
	if walks.holders[root] == 0 {
		return nil
	}
	key := walkKey{root: root, included: strings.Join(includedDirectories, "\x00")}
	if walks.shared[key] == nil {
		walks.shared[key] = &sharedWalk{}
	}
	return walks.shared[key]
}

func acceptEveryName(string) bool { return true }

// walkSourceFiles is one traversal of root for SourceFilesIncluding.
func walkSourceFiles(root string, accept func(name string) bool, includedDirectories []string) ([]string, bool, error) {
	return walkSourceFilesContext(context.Background(), root, accept, includedDirectories, nil, nil, IncludedDirectoryBound, false, nil)
}

// walkSourceFilesContext is one traversal of root. visitDirectory, when set,
// is called with each directory's repository-relative path ("." for root)
// before its entries are read, so a graph cache can stamp every directory
// whose listing the walk observed (AFP-V0-391). completeness, when set, makes
// the walk usable as a proof that no accepted name is missing: it also reports
// an accepted name whose entry is not a regular file (a symlinked .go file or
// go.mod), which the Go toolchain would read through the link (V1-5793), and
// refuses a directory no canonical path can name, whose listing a graph cache
// may be unable to stamp (V1-5822). links, when set, receives the path of every
// symbolic link the walk meets and does not follow, whatever its name
// (SATS-V0-794).
func walkSourceFilesContext(ctx context.Context, root string, accept func(name string) bool, includedDirectories []string, visitDirectory func(string), source *Source, includedBound int, completeness bool, links *[]string) ([]string, bool, error) {
	if root == "" || !filepath.IsAbs(root) {
		return nil, false, fmt.Errorf("%w: root %q is not absolute", ErrInvalidLanguage, root)
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	included := make(map[string]bool, len(includedDirectories))
	for _, name := range includedDirectories {
		included[name] = true
	}
	// ignored is the held exclusion of ignored paths HEAD does not track
	// (TJAA-V0-100). A recording walk (a graph cache stamp, visitDirectory
	// set) never applies it, so no persisted graph depends on a hold.
	var ignored []string
	if visitDirectory == nil {
		ignored = heldIgnored(root)
	}
	ignoredDirectory := func(current string) bool {
		if len(ignored) == 0 {
			return false
		}
		relative, err := filepath.Rel(root, current)
		return err == nil && IgnoredMatch(ignored, filepath.ToSlash(relative))
	}
	files := make([]string, 0, 1024)
	entries := 0
	bounded := false
	visit := func(current string) error {
		if visitDirectory == nil && !completeness {
			return nil
		}
		relative, err := filepath.Rel(root, current)
		slashed := filepath.ToSlash(relative)
		if completeness && (err != nil || slashed != "." && !ValidRelativePath(slashed)) {
			return fmt.Errorf("%w: %q", ErrWalkUnrepresentable, current)
		}
		if err == nil && visitDirectory != nil {
			visitDirectory(slashed)
		}
		return nil
	}
	// recordFile refuses an accepted file it cannot name: dropping it would
	// silently narrow the unit set while Select still reported BOUNDED scope.
	recordFile := func(current string, entry fs.DirEntry) error {
		if links != nil && entry.Type()&fs.ModeSymlink != 0 {
			relative, err := filepath.Rel(root, current)
			if err != nil {
				return fmt.Errorf("%w: %q", ErrWalkUnrepresentable, current)
			}
			if slashed := filepath.ToSlash(relative); !IgnoredMatch(ignored, slashed) {
				*links = append(*links, slashed)
			}
		}
		if !entry.Type().IsRegular() && !completeness || !accept(entry.Name()) {
			return nil
		}
		relative, err := filepath.Rel(root, current)
		if err != nil {
			return fmt.Errorf("%w: %q", ErrWalkUnrepresentable, current)
		}
		slashed := filepath.ToSlash(relative)
		if IgnoredMatch(ignored, slashed) {
			return nil
		}
		if !ValidRelativePath(slashed) && !deferredUnrepresentable(slashed) {
			return fmt.Errorf("%w: %q", ErrWalkUnrepresentable, slashed)
		}
		files = append(files, slashed)
		return nil
	}
	// Only skip an independently registered checkout, never an arbitrary
	// hidden package. Keep its module manifest for the nested reach checks.
	var checkout func(string) bool
	separate := func(dir string) bool {
		// Stateless walks cannot carry exclusions to the module selector.
		if source == nil {
			return false
		}
		if checkout == nil {
			checkout = foreignCheckouts(ctx, root)
		}
		if !checkout(dir) {
			return false
		}
		// A child module may import the outer tree even when the two root
		// manifests match. Charge this proof to the repository walk budget.
		manifest := filepath.Join(dir, "go.mod")
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if path == dir {
				return nil
			}
			entries++
			if entries > MaxWalkEntries {
				return ErrWalkLimit
			}
			name := entry.Name()
			if name == "go.mod" && path != manifest {
				return errors.New("nested module requires normal traversal")
			}
			if entry.IsDir() && SkippedDirectories[name] && !includedSourceDirectory(name, included) {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil {
			return false
		}
		if source.record != nil {
			source.record.refuse("linked checkout membership is not cache-stamped")
		}
		relative, err := filepath.Rel(root, dir)
		if err != nil || !ValidRelativePath(filepath.ToSlash(relative)) {
			return false
		}
		relative = filepath.ToSlash(relative)
		source.mu.Lock()
		source.skippedCheckouts = append(source.skippedCheckouts, relative)
		source.mu.Unlock()
		files = append(files, relative+"/go.mod")
		return true
	}
	var walkIncluded func(string) (bool, error)
	walkIncluded = func(includedRoot string) (bool, error) {
		includedEntries := 1
		subtreeBounded := false
		err := filepath.WalkDir(includedRoot, func(current string, entry fs.DirEntry, err error) error {
			if cancelled := ctx.Err(); cancelled != nil {
				return cancelled
			}
			if err != nil {
				return fmt.Errorf("%w: %s", ErrWalkUnreadable, current)
			}
			if current == includedRoot {
				return visit(current)
			}
			entries++
			if entries > MaxWalkEntries {
				return ErrWalkLimit
			}
			includedEntries++
			if includedEntries > includedBound {
				subtreeBounded = true
				return fs.SkipAll
			}
			name := entry.Name()
			if entry.IsDir() {
				if strings.HasPrefix(name, ".") && !includedSourceDirectory(name, included) || ignoredDirectory(current) {
					return fs.SkipDir
				}
				if SkippedDirectories[name] && !includedSourceDirectory(name, included) {
					return fs.SkipDir
				}
				if included["."] && strings.HasPrefix(filepath.Base(includedRoot), ".") && separate(current) {
					return fs.SkipDir
				}
				if (SkippedDirectories[name] || strings.HasPrefix(name, ".")) && includedSourceDirectory(name, included) {
					childBounded, childErr := walkIncluded(current)
					subtreeBounded = subtreeBounded || childBounded
					if childErr != nil {
						return childErr
					}
					return fs.SkipDir
				}
				return visit(current)
			}
			return recordFile(current, entry)
		})
		return subtreeBounded, err
	}
	err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, err error) error {
		if cancelled := ctx.Err(); cancelled != nil {
			return cancelled
		}
		if err != nil {
			// A subtree the walk cannot read would silently narrow the unit
			// set while Select still reported BOUNDED scope; refuse instead.
			return fmt.Errorf("%w: %s", ErrWalkUnreadable, current)
		}
		entries++
		if entries > MaxWalkEntries {
			return ErrWalkLimit
		}
		name := entry.Name()
		if entry.IsDir() {
			if current == root {
				return visit(current)
			}
			if strings.HasPrefix(name, ".") && !includedSourceDirectory(name, included) || ignoredDirectory(current) {
				return fs.SkipDir
			}
			if SkippedDirectories[name] && !includedSourceDirectory(name, included) {
				return fs.SkipDir
			}
			if (SkippedDirectories[name] || strings.HasPrefix(name, ".")) && includedSourceDirectory(name, included) {
				if included["."] && strings.HasPrefix(name, ".") && separate(current) {
					return fs.SkipDir
				}
				subtreeBounded, subtreeErr := walkIncluded(current)
				bounded = bounded || subtreeBounded
				if subtreeErr != nil {
					return subtreeErr
				}
				return fs.SkipDir
			}
			return visit(current)
		}
		return recordFile(current, entry)
	})
	if err != nil {
		return nil, false, err
	}
	if entries > MaxWalkEntries {
		return nil, false, ErrWalkLimit
	}
	sort.Strings(files)
	return files, bounded, nil
}

// ReadSource reads one repository-relative source file under root, bounded by
// MaxSourceBytes. A file at or over the bound is refused rather than truncated,
// because a truncated read would silently drop import edges (repopath.ReadSource).
func ReadSource(root, relative string) ([]byte, error) { return repopath.ReadSource(root, relative) }

// includedSourceDirectory keeps hidden-source opt-in separate from metadata:
// the Go plugin can observe .github packages without descending .git or caches.
func includedSourceDirectory(name string, included map[string]bool) bool {
	if name == ".git" || name == ".hg" || name == ".svn" {
		return false
	}
	return included[name] || included["."] && strings.HasPrefix(name, ".")
}

// foreignCheckouts requires positive registration and absence from both
// HEAD and the index. A workspace can explicitly list a nested module, so
// retain the normal traversal when go.work exists or evidence is unavailable.
func foreignCheckouts(ctx context.Context, root string) func(string) bool {
	none := func(string) bool { return false }
	if _, err := os.Lstat(filepath.Join(root, "go.work")); !os.IsNotExist(err) {
		return none
	}
	common, err := gitstatus.CommonDirectory(root)
	if err != nil {
		return none
	}
	module := checkoutModule(root)
	if module == "" {
		return none
	}
	run := boundedGitRunner(gitstatus.Executable())
	list, err := run(ctx, root, MaxStatusBytes, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return none
	}
	roots := map[string]bool{}
	for field := range bytes.SplitSeq(list, []byte{0}) {
		dir, ok := strings.CutPrefix(string(field), "worktree ")
		if ok && strings.HasPrefix(dir, root+string(filepath.Separator)+".") {
			roots[dir] = true
		}
	}
	if len(roots) == 0 {
		return none
	}
	// A tracked spelling with different case may still name this checkout.
	tracked := map[string]bool{}
	for _, args := range [][]string{{"ls-tree", "-rz", "--name-only", "HEAD"}, {"ls-files", "--cached", "-z"}} {
		paths, err := run(ctx, root, MaxStatusBytes, args...)
		if err != nil {
			return none
		}
		for field := range bytes.SplitSeq(paths, []byte{0}) {
			if len(field) == 0 || field[0] != '.' {
				continue
			}
			dir := filepath.Join(root, filepath.FromSlash(string(field)))
			for len(dir) > len(root) {
				tracked[strings.ToLower(dir)] = true
				dir = filepath.Dir(dir)
			}
		}
	}
	return func(dir string) bool {
		if !roots[dir] || tracked[strings.ToLower(dir)] || checkoutModule(dir) != module {
			return false
		}
		// Check both directions without following an arbitrary gitdir pointer.
		marker, err := ReadSource(dir, ".git")
		if err != nil {
			return false
		}
		target, ok := strings.CutPrefix(strings.TrimSpace(string(marker)), "gitdir: ")
		if !ok || filepath.Dir(target) != filepath.Join(common, "worktrees") {
			return false
		}
		backlink, err := ReadSource(common, "worktrees/"+filepath.Base(target)+"/gitdir")
		return err == nil && strings.TrimSpace(string(backlink)) == filepath.Join(dir, ".git")
	}
}

// Only compare the module identity. Dependencies may vary across branches.
// A replacement could couple the two checkouts, so retain the full walk.
func checkoutModule(root string) string {
	data, err := ReadSource(root, "go.mod")
	if err != nil || bytes.Contains(data, []byte("replace")) {
		return ""
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	fields := strings.Fields(string(first))
	if len(fields) != 2 || fields[0] != "module" {
		return ""
	}
	return fields[1]
}
