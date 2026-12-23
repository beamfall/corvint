// SPDX-License-Identifier: Apache-2.0
package testid

import "strings"

// FromUnit reads a legacy execution-unit key at its own granularity
// (CTI-V1-012): `go:<import path>` is the Go package-level ID of the
// directory goDir resolves, `typescript:<runner>:<path>` for Vitest, Jest
// or Playwright is the file-level ID `<runner>:<path>`, and
// `ruby:rspec:<stem>`, `ruby:minitest:<stem>` and `ruby:rails-test:<stem>`
// are the file-level IDs of `<stem>.rb` (the Ruby plugin drops the
// extension; a Rails test is a Minitest test). Any other key, such as a
// `python:<module>` unit, which names a module rather than a file, or a
// nested-module `go-module:<dir>` unit, which names a runner instance, has
// no ID and false is returned; its reader keeps the unit key.
func FromUnit(unit string, goDir func(importPath string) (string, bool)) (ID, bool) {
	language, rest, ok := strings.Cut(unit, ":")
	if !ok {
		return ID{}, false
	}
	var id ID
	var err error
	switch language {
	case "go":
		if goDir == nil {
			return ID{}, false
		}
		dir, ok := goDir(rest)
		if !ok {
			return ID{}, false
		}
		id, err = New(Go, dir)
	case "typescript":
		runner, file, ok := strings.Cut(rest, ":")
		if !ok || (runner != Vitest && runner != Jest && runner != Playwright) {
			return ID{}, false
		}
		id, err = New(runner, file)
	case "ruby":
		kind, stem, ok := strings.Cut(rest, ":")
		runner := rubyRunners[kind]
		if !ok || runner == "" || stem == "" {
			return ID{}, false
		}
		id, err = New(runner, stem+".rb")
	default:
		return ID{}, false
	}
	return id, err == nil
}

// UnknownRunner is the runner UnitRunner reports for a TypeScript test file
// whose runner Corvint could not name.
const UnknownRunner = "unknown"

// typescriptRunners are the runner tokens of `typescript:<runner>:<path>`
// unit keys.
var typescriptRunners = map[string]bool{
	Vitest: true, Jest: true, Playwright: true, "mocha": true, "ava": true, "node-test": true, "bun-test": true, "deno-test": true,
	"cypress": true, "webdriverio": true, "testcafe": true, "nightwatch": true, "detox": true,
	"storybook-test-runner": true, "storybook-vitest": true, UnknownRunner: true,
}

// UnitRunner names the runner that executes a legacy unit key
// (CTI-V1-012): one of the seven tokens for a `go:`, `python:`,
// `typescript:<runner>:` or `ruby:<kind>:` key, the runner's own name for
// another TypeScript runner, and the language for a language with one runner.
// It is false for a key in no known namespace, which a reader must refuse
// rather than skip.
func UnitRunner(unit string) (string, bool) {
	language, rest, ok := strings.Cut(unit, ":")
	if !ok || rest == "" {
		return "", false
	}
	switch language {
	case "go":
		return Go, true
	case "python":
		return Pytest, true
	case "typescript":
		runner, file, ok := strings.Cut(rest, ":")
		return runner, ok && file != "" && typescriptRunners[runner]
	case "ruby":
		kind, stem, _ := strings.Cut(rest, ":")
		runner := rubyRunners[kind]
		return runner, runner != "" && stem != ""
	case "shell", "rust", "swift", "java", "kotlin", "dotnet", "cfamily":
		return language, true
	}
	return "", false
}

// rubyRunners maps the kind of a `ruby:<kind>:<stem>` key to its runner.
var rubyRunners = map[string]string{"rspec": RSpec, "minitest": Minitest, "rails-test": Minitest}
