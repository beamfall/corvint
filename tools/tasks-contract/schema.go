// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

// schemaSet holds the vendored schemas by ID. It reads the JSON Schema keywords those files use and
// refuses any other keyword, so a constraint added upstream is never skipped.
type schemaSet map[string]map[string]any

// violation is one failed constraint at a dotted member path such as effects.resources[0].class.
type violation struct {
	path, message string
	// shape marks a value of the wrong type or a wrong constant: the document was not written for
	// this branch of an anyOf.
	shape bool
}

func (v violation) String() string { return fmt.Sprintf("%q: %s", v.path, v.message) }

func decodeJSON(raw []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("data after the JSON document")
	}
	return v, nil
}

func (set schemaSet) add(id string, raw []byte) error {
	v, err := decodeJSON(raw)
	if err != nil {
		return err
	}
	root, ok := v.(map[string]any)
	if !ok || root["$id"] != id {
		return fmt.Errorf("want a schema with $id %s", id)
	}
	if set[id] != nil {
		return fmt.Errorf("schema %s appears twice", id)
	}
	set[id] = root
	return lint(root, root)
}

// lint refuses a keyword or a keyword value that apply would not enforce.
func lint(root map[string]any, node any) error {
	s, ok := node.(map[string]any)
	if !ok {
		return errors.New("a schema is not an object")
	}
	for key, value := range s {
		good := true
		var below []any
		switch key {
		case "$schema", "$id", "title", "description", "const":
		case "type":
			good = len(stringList(value)) > 0
		case "enum":
			_, good = value.([]any)
		case "required":
			list, isList := value.([]any)
			good = isList && len(stringList(value)) == len(list)
		case "uniqueItems":
			_, good = value.(bool)
		case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
			_, good = bound(s, key)
		case "pattern":
			text, isText := value.(string)
			_, err := regexp.Compile(text)
			good = isText && err == nil
		case "$ref":
			good = resolve(root, value) != nil
		case "properties", "$defs":
			members, isMap := value.(map[string]any)
			good = isMap
			for _, m := range members {
				below = append(below, m)
			}
		case "allOf", "anyOf":
			below, good = value.([]any)
		case "additionalProperties":
			if _, isBool := value.(bool); !isBool {
				below = []any{value}
			}
		case "items", "if", "then", "else":
			below = []any{value}
		default:
			return fmt.Errorf("keyword %q is not supported by this check", key)
		}
		if !good {
			return fmt.Errorf("keyword %q has a value this check cannot enforce", key)
		}
		for _, sub := range below {
			if err := lint(root, sub); err != nil {
				return err
			}
		}
	}
	return nil
}

// resolve finds "#/$defs/NAME" in root; the vendored schemas use no other reference form.
func resolve(root map[string]any, ref any) map[string]any {
	text, _ := ref.(string)
	name, ok := strings.CutPrefix(text, "#/$defs/")
	defs, _ := root["$defs"].(map[string]any)
	node, _ := defs[name].(map[string]any)
	if !ok {
		return nil
	}
	return node
}

func stringList(v any) []string {
	if one, ok := v.(string); ok {
		return []string{one}
	}
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if text, ok := x.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

func bound(s map[string]any, key string) (int, bool) {
	number, _ := s[key].(json.Number)
	n, err := number.Int64()
	return int(n), err == nil && n >= 0
}

func (set schemaSet) check(id string, raw []byte) ([]violation, error) {
	root := set[id]
	if root == nil {
		return nil, fmt.Errorf("unknown schema %q", id)
	}
	doc, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return apply(root, root, "", doc), nil
}

func apply(root, s map[string]any, path string, v any) []violation {
	if want, ok := s["type"]; ok && !hasType(stringList(want), v) {
		return []violation{{path, fmt.Sprintf("want type %v", want), true}}
	}
	var found []violation
	fail := func(at, format string, args ...any) {
		found = append(found, violation{path: at, message: fmt.Sprintf(format, args...)})
	}
	if want, ok := s["const"]; ok && !reflect.DeepEqual(want, v) {
		found = append(found, violation{path, fmt.Sprintf("want %v", want), true})
	}
	if list, ok := s["enum"].([]any); ok && !contains(list, v) {
		found = append(found, violation{path, fmt.Sprintf("want one of %v", list), true})
	}
	size := func(unit, low, high string, n int) {
		if least, ok := bound(s, low); ok && n < least {
			fail(path, "has %d %s, want at least %d", n, unit, least)
		}
		if most, ok := bound(s, high); ok && n > most {
			fail(path, "has %d %s, want at most %d", n, unit, most)
		}
	}
	switch value := v.(type) {
	case string:
		size("characters", "minLength", "maxLength", utf8.RuneCountInString(value))
		if p, ok := s["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(value) {
			fail(path, "does not match %s", p)
		}
	case []any:
		size("elements", "minItems", "maxItems", len(value))
		items, _ := s["items"].(map[string]any)
		for i, x := range value {
			at := fmt.Sprintf("%s[%d]", path, i)
			if s["uniqueItems"] == true && contains(value[:i], x) {
				fail(at, "repeats an element")
			}
			if items != nil {
				found = append(found, apply(root, items, at, x)...)
			}
		}
	case map[string]any:
		size("members", "minProperties", "maxProperties", len(value))
		found = append(found, applyMembers(root, s, path, value)...)
	}
	return append(found, applyCombined(root, s, path, v)...)
}

func applyMembers(root, s map[string]any, path string, value map[string]any) []violation {
	var found []violation
	at := func(name string) string { return strings.TrimPrefix(path+"."+name, ".") }
	for _, name := range stringList(s["required"]) {
		if _, ok := value[name]; !ok {
			found = append(found, violation{path: at(name), message: "is required"})
		}
	}
	declared, _ := s["properties"].(map[string]any)
	for name, x := range value {
		sub, known := declared[name].(map[string]any)
		if !known {
			sub, known = s["additionalProperties"].(map[string]any)
		}
		if known {
			found = append(found, apply(root, sub, at(name), x)...)
		} else if s["additionalProperties"] == false {
			found = append(found, violation{path: at(name), message: "is not declared by the schema"})
		}
	}
	return found
}

func applyCombined(root, s map[string]any, path string, v any) []violation {
	var found []violation
	if ref, ok := s["$ref"]; ok {
		found = append(found, apply(root, resolve(root, ref), path, v)...)
	}
	all, _ := s["allOf"].([]any)
	for _, sub := range all {
		found = append(found, apply(root, sub.(map[string]any), path, v)...)
	}
	if branches, ok := s["anyOf"].([]any); ok {
		found = append(found, nearest(root, branches, path, v)...)
	}
	if condition, ok := s["if"].(map[string]any); ok {
		branch := "then"
		if len(apply(root, condition, path, v)) > 0 {
			branch = "else"
		}
		if sub, ok := s[branch].(map[string]any); ok {
			found = append(found, apply(root, sub, path, v)...)
		}
	}
	return found
}

// nearest returns nothing when a branch accepts v, else the violations of the branch v was most
// likely written for: the fewest shape violations, then the fewest violations.
func nearest(root map[string]any, branches []any, path string, v any) []violation {
	var best []violation
	bestShape := -1
	for _, branch := range branches {
		found := apply(root, branch.(map[string]any), path, v)
		if len(found) == 0 {
			return nil
		}
		shape := 0
		for _, f := range found {
			if f.shape {
				shape++
			}
		}
		if bestShape < 0 || shape < bestShape || shape == bestShape && len(found) < len(best) {
			best, bestShape = found, shape
		}
	}
	return best
}

func contains(list []any, v any) bool {
	for _, x := range list {
		if reflect.DeepEqual(x, v) {
			return true
		}
	}
	return false
}

func hasType(names []string, v any) bool {
	got := "object"
	switch value := v.(type) {
	case nil:
		got = "null"
	case bool:
		got = "boolean"
	case string:
		got = "string"
	case []any:
		got = "array"
	case json.Number:
		got = "number"
		if _, err := value.Int64(); err == nil {
			got = "integer"
		}
	}
	for _, name := range names {
		if name == got || name == "number" && got == "integer" {
			return true
		}
	}
	return false
}
