// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"path"
	"slices"
	"strings"
)

// This file places the directory forms inside a longer text (AFP-V0-787).
// The resolver places one only at the start of a target, itself or through a
// name set once, so a form in a default, in one of several values or in a
// value a written script inherits needs its directory written out.

// located replaces each directory form of text by the repository directory it
// names, and `$PWD` and `$(pwd)` by the working directory, which a relative
// name is read against as well. In a written script a form of its own place
// becomes opaque (AFP-V0-781).
func (r *resolver) located(text string) string {
	if !strings.ContainsAny(text, "$`") {
		return text
	}
	var out strings.Builder
	for index := 0; index < len(text); {
		if text[index] == '$' || text[index] == '`' {
			if directory, length := r.directoryAt(text[index:]); length != 0 {
				out.WriteString(directory)
				index += length
				continue
			}
		}
		out.WriteByte(text[index])
		index++
	}
	return out.String()
}

// directoryAt returns the directory of the form text starts with and the
// form's length, or 0.
func (r *resolver) directoryAt(text string) (string, int) {
	for _, form := range []string{"${PWD}", "$PWD"} {
		if strings.HasPrefix(text, form) && !nameContinues(text[len(form):], form) && r.counts["PWD"] == 0 {
			return ".", len(form)
		}
	}
	inner, rest, substituted := substitution(text)
	length := len(text) - len(rest)
	if substituted {
		if words := dropFlags(fieldsTop(redirection.ReplaceAllString(inner, ""))); len(words) == 1 && words[0] == "pwd" {
			return ".", length
		}
	}
	place := func() (string, bool) {
		if substituted {
			return r.substituted(inner, 0)
		}
		for _, form := range directoryForms {
			if strings.HasPrefix(text, form) && !nameContinues(text[len(form):], form) {
				length = len(form)
				directory, _, ok := r.base(text[:length], 0)
				return directory, ok
			}
		}
		return "", false
	}
	directory, ok := place()
	if !ok && r.written {
		r.written = false
		_, ok = place()
		r.written = true
		directory = opaque
	}
	if !ok {
		return "", 0
	}
	if directory == "" {
		directory = "."
	}
	return directory, length
}

// placedValues returns values with every directory form located, or nil when
// none holds one.
func placedValues(resolve *resolver, values map[string][]string) map[string][]string {
	var placed map[string][]string
	for name, given := range values {
		for index, value := range given {
			located := resolve.located(value)
			if located == value {
				continue
			}
			if placed == nil {
				placed = make(map[string][]string, len(values))
				for name, given := range values {
					placed[name] = given
				}
			}
			if &placed[name][0] == &given[0] {
				placed[name] = slices.Clone(given)
			}
			placed[name][index] = located
		}
	}
	return placed
}

// placedValues returns the values with located directories.
func (s *scope) placedValues() map[string][]string {
	if s.placed != nil {
		return s.placed
	}
	return s.values
}

// changedDirectory lists the directories `cd A && cd B && pwd` and
// `dirname X` print, for the values of their operands.
func changedDirectory(inner string, values map[string][]string, depth int) []string {
	var out []string
	parts := splitTop(redirection.ReplaceAllString(inner, ""))
	if len(parts) == 0 {
		return nil
	}
	expanded := func(word string) []string {
		cut := false
		names := expandMarked(unquote(word), values, depth+1, &cut)
		if cut {
			return nil
		}
		return names
	}
	last := dropFlags(fieldsTop(parts[len(parts)-1]))
	switch {
	case len(parts) == 1 && len(last) == 2 && last[0] == "dirname":
		for _, name := range expanded(last[1]) {
			if strings.Trim(name, unknownParts+"/.") != "" {
				out = append(out, path.Dir(name))
			}
		}
	case len(parts) > 1 && len(last) == 1 && last[0] == "pwd":
		out = []string{"."}
		for _, part := range parts[:len(parts)-1] {
			words := dropFlags(dropAssignments(fieldsTop(part)))
			if len(words) != 2 || words[0] != "cd" {
				return nil
			}
			var next []string
			for _, from := range out {
				for _, to := range expanded(words[1]) {
					if strings.HasPrefix(to, "/") || strings.HasPrefix(to, wildcard) {
						from = "."
					}
					if len(next) < maxNameValues {
						next = append(next, path.Join(from, to))
					}
				}
			}
			out = next
		}
	}
	return out
}
