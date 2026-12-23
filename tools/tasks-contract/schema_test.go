// SPDX-License-Identifier: Apache-2.0
package main

import (
	"strings"
	"testing"
)

func TestTINV1004SchemaKeywordsAreEnforced(t *testing.T) {
	const schema = `{"$id":"s","type":"object","required":["a"],"additionalProperties":false,"$defs":{"word":{"type":"string","pattern":"^[a-z]+$","minLength":2,"maxLength":3}},
"properties":{"a":{"$ref":"#/$defs/word"},"b":{"type":["integer","null"]},"c":{"const":"x"},"d":{"enum":["p","q"]},
"e":{"type":"array","minItems":1,"maxItems":2,"uniqueItems":true,"items":{"$ref":"#/$defs/word"}},
"f":{"type":"object","minProperties":1,"maxProperties":1,"additionalProperties":{"type":"boolean"}},
"g":{"anyOf":[{"type":"null"},{"type":"object","required":["k"]}]},"h":{"allOf":[{"type":"number"}]}},
"if":{"required":["c"]},"then":{"required":["d"]},"else":{"properties":{"d":{"const":"p"}}}}`
	set := schemaSet{}
	if err := set.add("s", []byte(schema)); err != nil {
		t.Fatal(err)
	}
	for document, want := range map[string]string{
		`{"a":"ab","b":null,"c":"x","d":"q","e":["ab","cd"],"f":{"z":true},"g":{"k":1},"h":1.5}`: "",
		`{"a":"ab","b":2}`:                   "",
		`{}`:                                 "a",
		`{"a":"A1"}`:                         "a",
		`{"a":"a"}`:                          "a",
		`{"a":"abcd"}`:                       "a",
		`{"a":"ab","b":1.5}`:                 "b",
		`{"a":"ab","c":"y","d":"p"}`:         "c",
		`{"a":"ab","c":"x"}`:                 "d",
		`{"a":"ab","d":"q"}`:                 "d",
		`{"a":"ab","c":"x","d":"r"}`:         "d",
		`{"a":"ab","e":[]}`:                  "e",
		`{"a":"ab","e":["ab","ab"]}`:         "e[1]",
		`{"a":"ab","e":["ab","c"]}`:          "e[1]",
		`{"a":"ab","e":["a","b","c"]}`:       "e",
		`{"a":"ab","f":{}}`:                  "f",
		`{"a":"ab","f":{"z":1}}`:             "f.z",
		`{"a":"ab","f":{"y":true,"z":true}}`: "f",
		`{"a":"ab","g":{}}`:                  "g.k",
		`{"a":"ab","h":"1"}`:                 "h",
		`{"a":"ab","other":1}`:               "other",
	} {
		found, err := set.check("s", []byte(document))
		if err != nil {
			t.Fatal(err)
		}
		if want == "" && len(found) > 0 {
			t.Errorf("%s: refused at %v", document, found)
		}
		hit := want == ""
		for _, v := range found {
			hit = hit || v.path == want
		}
		if !hit {
			t.Errorf("%s: want a violation at %s, got %v", document, want, found)
		}
	}
}

func TestTINV1004UnenforcedSchemaIsRefused(t *testing.T) {
	for schema, want := range map[string]string{
		`{"$id":"s","dependentRequired":{}}`:               "not supported",
		`{"$id":"s","properties":{"a":{"format":"date"}}}`: "not supported",
		`{"$id":"s","$ref":"other.json"}`:                  "cannot enforce",
		`{"$id":"s","pattern":"(?=a)"}`:                    "cannot enforce",
		`{"$id":"s","minLength":-1}`:                       "cannot enforce",
		`{"$id":"s","required":["a",1]}`:                   "cannot enforce",
		`{"$id":"t"}`:                                      "$id s",
		`{"$id":"s"} {}`:                                   "after the JSON document",
	} {
		if err := (schemaSet{}).add("s", []byte(schema)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error with %q, got %v", schema, want, err)
		}
	}
}
