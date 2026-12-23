// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// FrontierSymlinkedSource is the plugin-wide entry of a symbolic link that a
// target may read through and whose files the plugin could not place
// (SATS-V0-794). A change to what the link leads to is a change to another
// path, so no target can bear the entry.
const FrontierSymlinkedSource = "swift:symlinked-source-unattributed"

// linkedSource is one symbolic link of the tree. The source walk drops it,
// while SwiftPM and Xcode read what it leads to.
type linkedSource struct {
	path string
	// target is the file or directory at the end of the chain, and files the
	// listed files there. Neither is known unless resolved is set.
	target    string
	directory bool
	files     []string
	resolved  bool
}

type linkedSources []*linkedSource

// readLinks resolves every link of the tree. A link is unresolved when it
// dangles, leaves the repository, leads to no listed file, leads to a directory
// with a link that leaves that directory, or leads to too many files.
func readLinks(root *affected.Source) (linkedSources, error) {
	paths, err := root.Links()
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	everyFile, err := root.Files(func(_, _ string) bool { return true })
	if err != nil {
		return nil, err
	}
	links := make(linkedSources, 0, len(paths))
	for _, value := range paths {
		link := &linkedSource{path: value}
		link.target, link.directory, link.resolved = root.LinkedPath(value)
		links = append(links, link)
	}
	unresolved := map[*linkedSource]bool{}
	for _, link := range links {
		if !link.resolved {
			continue
		}
		link.files = filterPaths(everyFile, func(file string) bool {
			return file == link.target || link.directory && within(file, link.target)
		})
		if len(link.files) == 0 || len(link.files) > affected.MaxPathsPerUnit || link.directory && links.leave(link.target) {
			unresolved[link] = true
		}
	}
	for link := range unresolved {
		link.resolved, link.files = false, nil
	}
	return links, nil
}

// within reports whether file is directory or lies below it.
func within(file, directory string) bool {
	return directory == "." || file == directory || strings.HasPrefix(file, directory+"/")
}

// leaves reports whether the link stands at, above or below location and leads
// to a place outside it, so the files listed below location are not all that a
// reader of it finds. A file link that changes the extension counts too: the
// reader goes by the name of the link, the graph by the file's.
func (link *linkedSource) leaves(location string) bool {
	return (within(link.path, location) || within(location, link.path)) &&
		(!link.resolved || !within(link.target, location) || !link.directory && path.Ext(link.path) != path.Ext(link.target))
}

// leave reports whether a link leaves location.
func (links linkedSources) leave(location string) bool {
	return slices.ContainsFunc(links, func(link *linkedSource) bool { return link.leaves(location) })
}

// leaveAny is leave for every link below location, listed or not.
func (links linkedSources) leaveAny(root *affected.Source, everyFile []string, location string) bool {
	found, ok := links.all(root, everyFile, location)
	return !ok || found.leave(location)
}

// hideSwift reports whether a link that leaves location leads to a Swift file,
// or to files that are not known.
func (links linkedSources) hideSwift(location string) bool {
	return slices.ContainsFunc(links, func(link *linkedSource) bool {
		return link.leaves(location) && (!link.resolved ||
			slices.ContainsFunc(link.files, func(file string) bool { return strings.HasSuffix(file, ".swift") }))
	})
}

// all adds to links those below location that the source walk did not list,
// because they stand in a directory it does not descend: `vendor`, `build`, one
// with a dot, one git ignores. SwiftPM and Xcode read those too. Only the names
// and the links are read. A link that stays below location and leads to no
// listed file is left out: a change to what it leads to is UNKNOWN by its own
// path. The result is false when some directory was not read.
func (links linkedSources) all(root *affected.Source, everyFile []string, location string) (linkedSources, bool) {
	if slices.Contains(everyFile, location) {
		return links, true
	}
	listed := make(map[string]*linkedSource, len(links))
	for _, link := range links {
		listed[link.path] = link
	}
	found := slices.Clone(links)
	follow := func(name string) (*linkedSource, bool) {
		if link := listed[name]; link != nil {
			return link, true
		}
		link := &linkedSource{path: name}
		link.target, link.directory, link.resolved = root.LinkedPath(name)
		if link.resolved {
			link.files = filterPaths(everyFile, func(file string) bool {
				return file == link.target || link.directory && within(file, link.target)
			})
		}
		if len(link.files) == 0 && link.resolved && within(link.target, location) {
			return link, false
		}
		if len(link.files) == 0 || len(link.files) > affected.MaxPathsPerUnit {
			link.resolved, link.files = false, nil
		}
		found = append(found, link)
		return link, true
	}
	for parent := location; parent != "."; parent = path.Dir(parent) {
		if info, err := root.Lstat(parent); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			follow(parent)
		}
	}
	info, err := root.Stat(location)
	if err != nil || !info.IsDir() {
		// What is not there is a gap of the declaration, not of the links.
		return found, err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
	}
	entries := 0
	seen := map[string]bool{}
	for pending := []string{location}; len(pending) != 0; {
		directory := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		children, err := root.ReadDir(directory)
		if err != nil {
			return found, false
		}
		if entries += len(children); entries > affected.MaxWalkEntries {
			return found, false
		}
		for _, child := range children {
			name := path.Join(directory, child.Name())
			switch {
			case child.IsDir() && child.Name() != ".git":
				pending = append(pending, name)
			case child.Type()&fs.ModeSymlink != 0:
				link, reads := follow(name)
				if reads && link.directory && link.resolved && !within(link.target, location) && !seen[link.target] {
					seen[link.target] = true
					pending = append(pending, name)
				}
			}
		}
	}
	return found, true
}

// climbs reports whether a declared path goes up with `..` from below what may
// be a link: the parent is then the one of the link's target, and the text of
// the path does not say where that is.
func (links linkedSources) climbs(value string) bool {
	parts := strings.Split(value, "/")
	up := slices.Index(parts, "..")
	for up >= 0 && up < len(parts) {
		if parts[up] == ".." && slices.ContainsFunc(links, func(link *linkedSource) bool { return slices.Contains(parts[:up], path.Base(link.path)) }) {
			return true
		}
		up++
	}
	return false
}

// below returns files with the path of every link, so a directory that holds
// only links exists.
func (links linkedSources) below(files []string) []string {
	if len(links) == 0 {
		return files
	}
	files = slices.Clone(files)
	for _, link := range links {
		files = append(files, link.path)
	}
	return uniqueSorted(files)
}

// packageFiles returns what a SwiftPM target reads through the links below its
// directory: the Swift files it compiles, as the paths they really have, and
// the other files. `sources` and `exclude` apply to the link's own path, and a
// value that points below a link admits the whole link: too many files only
// widen a selection. main reports a link named main.swift, and placed is false
// when a link leads to files that are not known. A link that only a declared
// resource reaches is not followed, so it is not placed either.
func (links linkedSources) packageFiles(targetRoot string, target packageTarget) (sources, others []string, main, placed bool) {
	placed = true
	if targetRoot == "" {
		return nil, nil, false, true
	}
	admits := func(link *linkedSource) bool {
		if slices.ContainsFunc(target.exclude, func(value string) bool { return within(link.path, joinRelative(targetRoot, value)) }) {
			return false
		}
		if len(target.sources) == 0 {
			return within(link.path, targetRoot)
		}
		return slices.ContainsFunc(target.sources, func(value string) bool {
			wanted := joinRelative(targetRoot, value)
			return within(link.path, wanted) || within(wanted, link.path)
		})
	}
	for _, link := range links {
		if !admits(link) {
			placed = placed && !slices.ContainsFunc(target.resources, func(value string) bool { return link.leaves(joinRelative(targetRoot, value)) })
			continue
		}
		named := strings.HasSuffix(link.path, ".swift")
		if !link.resolved || !link.directory && named != strings.HasSuffix(link.target, ".swift") || link.directory && named {
			// SwiftPM goes by the name of the link, the graph by the file's.
			placed = false
			continue
		}
		main = main || path.Base(link.path) == "main.swift"
		for _, file := range link.files {
			switch {
			case packageManifestName(path.Base(file)):
				placed = false
			case strings.HasSuffix(file, ".swift"):
				sources = append(sources, file)
			default:
				others = append(others, file)
			}
		}
	}
	return uniqueSorted(sources), uniqueSorted(others), main, placed
}

// report raises the entry of a link whose name says a package, a project or a
// default target directory stands there: the walk found none of them. It
// returns the links named as Swift files that lead to no known one, which are
// unmapped like a file no target compiles. Any other link needs no entry of its
// own: what it leads to is in the graph, or unmapped, by its real path.
func (links linkedSources) report(manifests []string, frontier map[string]bool) []string {
	var unmapped []string
	for _, link := range links {
		name := path.Base(link.path)
		switch {
		case packageManifestName(name):
			frontier[FrontierManifestUnresolved] = true
		case name == "project.pbxproj" || strings.HasSuffix(name, ".xcodeproj"):
			frontier[FrontierXcodeProjectUnresolved] = true
		case slices.Contains(testDirectories, name) && slices.ContainsFunc(manifests, func(manifest string) bool { return path.Dir(manifest) == path.Dir(link.path) }):
			// SwiftPM takes the first default directory that exists.
			frontier[FrontierSymlinkedSource] = true
		}
		if strings.HasSuffix(link.path, ".swift") && !(link.resolved && strings.HasSuffix(link.target, ".swift")) {
			unmapped = append(unmapped, link.path)
		}
	}
	return unmapped
}

// named reports whether texts, read from directory, name a link or a path below
// one, or reads covers a link: neither says which file is read there.
//
// A link the source walk did not list counts when it stands below a directory
// that reads covers or a path that a text names.
func (links linkedSources) named(root *affected.Source, everyFile, texts []string, directory string, reads []string, anywhere bool) bool {
	if links.declared(texts, directory, reads, anywhere) {
		return true
	}
	top := map[string]bool{}
	if entries, err := root.ReadDir("."); err == nil {
		for _, entry := range entries {
			top[entry.Name()] = true
		}
	}
	locations := map[string]bool{}
	for _, read := range reads {
		if strings.HasSuffix(read, "/") {
			locations[strings.TrimSuffix(read, "/")] = true
		}
	}
	_, paths := textPaths(texts, directory, anywhere)
	for location, written := range paths {
		if !written {
			continue
		}
		if first, _, _ := strings.Cut(location, "/"); top[first] {
			locations[location] = true
		}
	}
	return slices.ContainsFunc(sortedKeys(locations), func(location string) bool {
		found, ok := links.all(root, everyFile, location)
		return !ok || len(found) != len(links)
	})
}

func (links linkedSources) declared(texts []string, directory string, reads []string, anywhere bool) bool {
	paths := links.below(nil)
	return slices.ContainsFunc(paths, func(link string) bool {
		return slices.ContainsFunc(reads, func(read string) bool { return covers(read, link) }) ||
			slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(text, path.Base(link)+"/") })
	}) || len(undeclaredNames(texts, directory, reads, paths, anywhere)) != 0
}

// harnesses raises the entries of links that may lead to a Maestro flow or an
// Appium manifest: detectExternalHarnesses knows both by their names.
func (links linkedSources) harnesses(root *affected.Source, frontier map[string]bool) {
	for _, link := range links {
		lower := strings.ToLower(link.path)
		flow := strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")
		if strings.Contains(lower, "maestro") && (flow || link.directory || !link.resolved) {
			frontier[FrontierMaestroExternal] = true
		}
		if flow || !appiumManifest(path.Base(lower)) {
			continue
		}
		body, err := root.Read(link.target)
		if !link.resolved || err != nil || strings.Contains(strings.ToLower(string(body)), "appium") {
			frontier[FrontierAppiumExternal] = true
		}
	}
}
