// SPDX-License-Identifier: Apache-2.0
package swift

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/liveverify/affected"
)

// describeTimeout bounds one `swift package describe` (SATS-V0-766).
const describeTimeout = 60 * time.Second

// describeOutputLimit bounds the JSON describe may print.
const describeOutputLimit = 64 << 20

// toolchainSwift returns the `swift` executable on PATH, or "" when none is.
func toolchainSwift() string {
	found, err := exec.LookPath("swift")
	if err != nil {
		return ""
	}
	return found
}

// environmentPattern matches manifest code that reads the process
// environment, which describe evaluated only once (SATS-V0-766).
var environmentPattern = regexp.MustCompile(`\bProcessInfo\b|\bgetenv\s*\(`)

// environmentRead reports whether masked manifest code reads the environment.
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
func (language Language) describePackage(root *affected.Source, manifest string, swiftFiles []string) (targets []packageTarget, files map[string][]string, products map[string][]string, ok bool) {
	if language.swift == "" {
		return nil, nil, nil, false
	}
	packageDirectory := path.Dir(manifest)
	work, err := os.MkdirTemp("", "corvint-swift-describe-")
	if err != nil {
		return nil, nil, nil, false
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
				return nil, nil, nil, false
			}
		}
		target := filepath.Join(copyRoot, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return nil, nil, nil, false
		}
		if err := os.WriteFile(target, body, 0o600); err != nil {
			return nil, nil, nil, false
		}
	}
	output, ok := language.runDescribe(copyRoot, filepath.Join(work, "scratch"), work)
	if !ok {
		return nil, nil, nil, false
	}
	return parseDescribed(output, packageDirectory, known)
}

// manifestName reports whether a base name is a SwiftPM manifest, whose
// content the describe copy keeps.
func manifestName(base string) bool {
	return base == "Package.swift" || strings.HasPrefix(base, "Package@swift-") && strings.HasSuffix(base, ".swift")
}

// runDescribe runs describe on directory with scratch as its scratch path
// and temporary as the toolchain's TMPDIR, so every file it writes lands in
// the caller's temporary directory.
func (language Language) runDescribe(directory, scratch, temporary string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), describeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, language.swift, "package", "--package-path", directory,
		"--scratch-path", scratch, "--manifest-cache", "none", "describe", "--type", "json")
	command.Dir = directory
	command.Env = append(os.Environ(), "TMPDIR="+temporary)
	var output limitedBuffer
	output.limit = describeOutputLimit
	command.Stdout = &output
	if err := command.Run(); err != nil || output.exceeded {
		return nil, false
	}
	return output.Bytes(), true
}

// limitedBuffer keeps at most limit bytes and records an overflow.
type limitedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("describe output limit exceeded")
	}
	return b.Buffer.Write(p)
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
