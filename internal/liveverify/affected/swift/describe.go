// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// describeTimeout bounds one `swift package describe` (SATS-V0-766); tests
// shorten it.
var describeTimeout = 60 * time.Second

// describeCPUSeconds is the CPU time each process under the macOS describe
// sandbox may use, the length of describe's timeout; tests shorten it.
var describeCPUSeconds = int(describeTimeout / time.Second)

// describeStderr receives describe's standard error; it is nil, discarding
// it, except in tests that report why a real toolchain's describe failed.
var describeStderr io.Writer

// describeOutputLimit bounds the JSON describe may print.
const describeOutputLimit = 64 << 20

// describeXcrunCache matches the two names xcrun gives its lookup cache in
// the user's Darwin temporary directory: `xcrun_db`, and the `xcrun_db-` file
// with eight random characters it writes first and renames to it. The macOS
// describe sandbox allows exactly these files there, so the pattern is anchored and
// spells the eight characters out in the subset of regular expressions both
// the sandbox and Go read (SATS-V0-766).
const describeXcrunCache = `^/private/var/folders/[^/]+/[^/]+/T/xcrun_db(-` +
	`[A-Za-z0-9][A-Za-z0-9][A-Za-z0-9][A-Za-z0-9][A-Za-z0-9][A-Za-z0-9][A-Za-z0-9][A-Za-z0-9])?$`

// toolchainSwift returns the `swift` executable on PATH, or "" when none is.
func toolchainSwift() string {
	found, err := exec.LookPath("swift")
	if err != nil {
		return ""
	}
	return found
}

// environmentPattern matches manifest code whose result can depend on more
// than the manifest text: the process environment, SwiftPM's Context (the
// environment, git state, the package directory), or the file system. The
// describe copy holds no .git, no non-Swift files and empty Swift files, so
// such a manifest may describe a different package there (SATS-V0-766).
// The match errs wide: any `contentsOf` initializer or label (`Data`,
// `String`, `NSString`, `NSDictionary` and the rest), any file URL, the
// Foundation readers and the C file, directory and process calls.
var environmentPattern = regexp.MustCompile(`\bProcessInfo\b|\bgetenv\s*\(|\bContext\s*\.|\bFileManager\b|\bFileHandle\b|\bcontentsOf\w*|\bfileURLWithPath\b|\bfileURLWithFileSystemRepresentation\b|\bURL\s*\(\s*filePath\s*:|\b(?:InputStream|NSData|Bundle|Process)\b|\b(?:fopen|freopen|open|popen|opendir|readdir|readlink|realpath|stat|lstat|access|dlopen|system|posix_spawn)\s*\(|#filePath\b|#fileID\b|#file\b`)

// environmentRead reports whether manifest code reads the
// environment, git state or the file system.
func environmentRead(code string) bool { return environmentPattern.MatchString(code) }

// describedPackage is the part of `swift package describe --type json` the
// plugin reads.
type describedPackage struct {
	Targets []struct {
		Name                string   `json:"name"`
		Path                string   `json:"path"`
		Type                string   `json:"type"`
		Sources             []string `json:"sources"`
		TargetDependencies  []string `json:"target_dependencies"`
		ProductDependencies []string `json:"product_dependencies"`
	} `json:"targets"`
	Products []struct {
		Name    string                     `json:"name"`
		Targets []string                   `json:"targets"`
		Type    map[string]json.RawMessage `json:"type"`
	} `json:"products"`
}

// describePackage reads the package of manifest through SwiftPM
// (SATS-V0-766): it copies the package's manifests and, as empty files, its
// other Swift files into a new temporary directory outside the repository,
// runs describe there with a temporary scratch path and no manifest cache,
// and removes the directory. It returns the targets, each target's
// repository-relative Swift files, and the executable product names of each
// target; ok is false when no toolchain is configured or describe cannot
// produce a package the copy holds, and the caller keeps the static scan.
// reads is true when any manifest variant of the package reads the
// environment, git state or the file system, which the copy does not carry.
func (language Language) describePackage(root *affected.Source, manifest string, swiftFiles []string) (targets []packageTarget, files map[string][]string, products map[string][]string, reads, ok bool) {
	if language.swift == "" || !describeSupported() {
		return nil, nil, nil, false, false
	}
	packageDirectory := path.Dir(manifest)
	work, err := os.MkdirTemp("", "corvint-swift-describe-")
	if err != nil {
		return nil, nil, nil, false, false
	}
	defer os.RemoveAll(work)
	copyRoot := filepath.Join(work, "package")
	inPackage := func(file string) (string, bool) {
		if packageDirectory == "." {
			return file, true
		}
		return strings.CutPrefix(file, packageDirectory+"/")
	}
	known := map[string]bool{}
	for _, file := range append([]string{manifest}, swiftFiles...) {
		relative, inside := inPackage(file)
		if !inside || known[file] {
			continue
		}
		known[file] = true
		var body []byte
		if manifestName(path.Base(file)) {
			if body, err = root.Read(file); err != nil {
				return nil, nil, nil, false, false
			}
			// Every manifest variant of this package counts: describe
			// evaluates whichever one the toolchain's version selects.
			// String literals stay in the text, so a read inside an
			// interpolation (`"\(ProcessInfo.processInfo.environment)"`)
			// counts; a name in a plain string only errs toward the
			// whole package.
			if path.Dir(relative) == "." {
				reads = reads || environmentRead(swiftWithoutComments(string(body)))
			}
		}
		target := filepath.Join(copyRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return nil, nil, nil, false, false
		}
		if err := os.WriteFile(target, body, 0o600); err != nil {
			return nil, nil, nil, false, false
		}
	}
	output, ok := language.runDescribe(root.Context(), copyRoot, work)
	if !ok {
		return nil, nil, nil, false, false
	}
	targets, files, products, ok = parseDescribed(output, packageDirectory, known)
	return targets, files, products, reads, ok
}

// manifestName reports whether a base name is a SwiftPM manifest, whose
// content the describe copy keeps.
func manifestName(base string) bool {
	return base == "Package.swift" || strings.HasPrefix(base, "Package@swift-") && strings.HasSuffix(base, ".swift")
}

// runDescribe runs describe on directory with every path SwiftPM and the
// toolchain write (scratch, cache, configuration, security, module cache,
// HOME and TMPDIR) inside work. Where the platform offers one, describe runs
// in a sandbox that denies the network and any write outside work, so a
// toolchain that ignores those paths fails rather than writes elsewhere.
func (language Language) runDescribe(parent context.Context, directory, work string) ([]byte, bool) {
	work, err := filepath.EvalSymlinks(work)
	if err != nil {
		return nil, false
	}
	for _, name := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(work, name), 0o700); err != nil {
			return nil, false
		}
	}
	arguments := []string{"package", "--package-path", directory,
		"--scratch-path", filepath.Join(work, "scratch"),
		"--cache-path", filepath.Join(work, "cache"),
		"--config-path", filepath.Join(work, "config"),
		"--security-path", filepath.Join(work, "security"),
		"--manifest-cache", "none", "describe", "--type", "json"}
	name, arguments, ok := describeSandbox(language.swift, arguments, work)
	if !ok {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(parent, describeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, name, arguments...) //nolint:gosec // name is /usr/bin/sandbox-exec or the swift found on PATH; arguments are fixed flags and paths under a private temporary directory, never shell text.
	command.Dir = directory
	command.Env = append(describeEnvironment(),
		"HOME="+filepath.Join(work, "home"),
		"XDG_CACHE_HOME="+filepath.Join(work, "home", "cache"),
		"CLANG_MODULE_CACHE_PATH="+filepath.Join(work, "modules"),
		"TMPDIR="+filepath.Join(work, "tmp")+string(filepath.Separator))
	// A child the toolchain starts may outlive a killed swift and hold the
	// output pipe open; the process group is killed with it, and Wait gives
	// up shortly after.
	describeProcessGroup(command)
	command.WaitDelay = 5 * time.Second
	var output limitedBuffer
	output.limit = describeOutputLimit
	command.Stdout = &output
	command.Stderr = describeStderr
	err = command.Run()
	describeKillGroup(command)
	if err != nil || output.exceeded {
		return nil, false
	}
	return output.buffer.Bytes(), true
}

// describeInherited names the only variables describe inherits: the search
// path and the toolchain selection xcrun and swift read. Manifest code runs
// in the describe process, so no other variable, a credential included,
// reaches it (SATS-V0-766).
var describeInherited = []string{"PATH", "DEVELOPER_DIR", "SDKROOT", "TOOLCHAINS", "LANG", "LC_ALL"}

// describeEnvironment is the inherited part of describe's environment;
// runDescribe adds the paths it points inside the temporary directory.
func describeEnvironment() []string {
	environment := make([]string, 0, len(describeInherited)+4)
	for _, name := range describeInherited {
		if value, set := os.LookupEnv(name); set {
			environment = append(environment, name+"="+value)
		}
	}
	return environment
}

// limitedBuffer keeps at most limit bytes and records an overflow. The
// buffer is a named field, not embedded, so no promoted ReadFrom or
// WriteString bypasses the cap (GPK-V0-9930).
type limitedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("describe output limit exceeded")
	}
	return b.buffer.Write(p)
}

// parseDescribed maps describe's JSON onto the scanner's package targets.
// Every target must keep at least one Swift file of the copy (known), or the
// package falls back: a target with sources the copy omitted (C, resources)
// was described from a tree that differs from the repository.
func parseDescribed(output []byte, packageDirectory string, known map[string]bool) ([]packageTarget, map[string][]string, map[string][]string, bool) {
	var described describedPackage
	if err := json.Unmarshal(output, &described); err != nil {
		return nil, nil, nil, false
	}
	targets := make([]packageTarget, 0, len(described.Targets))
	files := make(map[string][]string, len(described.Targets))
	for _, target := range described.Targets {
		kind := "target"
		switch target.Type {
		case "test":
			kind = "testTarget"
		case "executable":
			kind = "executableTarget"
		case "library", "macro":
		default:
			// A plugin, binary or system target has no Swift source the
			// graph can own; its package keeps the static scan.
			return nil, nil, nil, false
		}
		if target.Name == "" || !validDescribedPath(target.Path) {
			return nil, nil, nil, false
		}
		var targetFiles []string
		for _, source := range target.Sources {
			if !validDescribedPath(source) {
				return nil, nil, nil, false
			}
			file := joinRelative(packageDirectory, path.Join(target.Path, source))
			if !strings.HasSuffix(file, ".swift") {
				continue
			}
			if !known[file] {
				return nil, nil, nil, false
			}
			targetFiles = append(targetFiles, file)
		}
		if len(targetFiles) == 0 {
			return nil, nil, nil, false
		}
		dependencies := append(append([]string{}, target.TargetDependencies...), target.ProductDependencies...)
		targets = append(targets, packageTarget{kind: kind, name: target.Name, path: target.Path, dependencies: dependencies})
		files[target.Name] = uniqueSorted(targetFiles)
	}
	products := map[string][]string{}
	for _, product := range described.Products {
		if _, executable := product.Type["executable"]; !executable {
			continue
		}
		for _, target := range product.Targets {
			if product.Name != target {
				products[target] = append(products[target], product.Name)
			}
		}
	}
	return targets, files, products, true
}

// validDescribedPath reports whether value is a relative slash path that
// stays inside its parent.
func validDescribedPath(value string) bool {
	if value == "" || path.IsAbs(value) || strings.Contains(value, "\\") {
		return false
	}
	clean := path.Clean(value)
	return clean != ".." && !strings.HasPrefix(clean, "../")
}

// ToolchainIdentity names the toolchain the planning plugin describes
// manifests with: the swift on PATH, its resolved file, size and
// modification time, and the selections that switch toolchains behind a
// shim, and on macOS the compiler the /usr/bin/swift shim runs. It is
// empty when no swift is on PATH. The graph cache keys on it, so
// a graph described by one toolchain, which may pick another
// Package@swift-* variant, is never reused under another (SATS-V0-766).
func ToolchainIdentity() string {
	found := toolchainSwift()
	if found == "" {
		return ""
	}
	identity := []string{"swift=" + found}
	if resolved, err := filepath.EvalSymlinks(found); err == nil {
		identity = append(identity, "resolved="+resolved)
		identity = append(identity, toolchainFileIdentity(resolved)...)
		identity = append(identity, toolchainCompilerIdentity(resolved)...)
	}
	// xcode-select keeps its choice in /var/select/developer_dir on macOS
	// 14 and later and in /var/db/xcode_select_link before; describe reads
	// either, so both key the graph.
	for _, link := range []string{"/var/select/developer_dir", "/var/db/xcode_select_link"} {
		if selected, err := os.Readlink(link); err == nil {
			identity = append(identity, "xcode-select:"+link+"="+selected)
		}
	}
	identity = append(identity, "DEVELOPER_DIR="+os.Getenv("DEVELOPER_DIR"), "TOOLCHAINS="+os.Getenv("TOOLCHAINS"))
	return strings.Join(identity, "\n")
}

// toolchainFileIdentity names a toolchain file by its size and modification
// time, which an in-place toolchain update changes.
func toolchainFileIdentity(name string) []string {
	info, err := os.Stat(name)
	if err != nil {
		return nil
	}
	return []string{"size=" + strconv.FormatInt(info.Size(), 10), "mtime=" + info.ModTime().UTC().Format(time.RFC3339Nano)}
}
