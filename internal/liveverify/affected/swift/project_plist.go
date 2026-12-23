// SPDX-License-Identifier: Apache-2.0
package swift

import "strings"

// maxPlistDepth bounds the nesting of one project object.
const maxPlistDepth = 32

// dictionary reads the whole object as an old-style property list: a value is
// a string, a []any or a map[string]any. It reports false for text it cannot
// read to the end and for a repeated key, so a proof never rests on a field
// that field's first textual match would misread.
func (object pbxObject) dictionary() (map[string]any, bool) {
	reader := plistReader{text: "{" + string(object) + "}"}
	value, ok := reader.value(0)
	fields, isDictionary := value.(map[string]any)
	reader.space()
	return fields, ok && isDictionary && reader.at == len(reader.text)
}

type plistReader struct {
	text string
	at   int
}

// space skips white space and comments.
func (reader *plistReader) space() {
	for reader.at < len(reader.text) {
		rest := reader.text[reader.at:]
		closing := ""
		switch {
		case strings.ContainsRune(" \t\r\n", rune(rest[0])):
			reader.at++
			continue
		case strings.HasPrefix(rest, "/*"):
			closing = "*/"
		case strings.HasPrefix(rest, "//"):
			closing = "\n"
		default:
			return
		}
		end := strings.Index(rest[2:], closing)
		if end < 0 {
			return
		}
		reader.at += 2 + end + len(closing)
	}
}

// take consumes char when it is the next token.
func (reader *plistReader) take(char byte) bool {
	reader.space()
	if reader.at < len(reader.text) && reader.text[reader.at] == char {
		reader.at++
		return true
	}
	return false
}

func (reader *plistReader) value(depth int) (any, bool) {
	switch {
	case depth > maxPlistDepth:
		return nil, false
	case reader.take('{'):
		fields := map[string]any{}
		for !reader.take('}') {
			key, ok := reader.word()
			if _, repeated := fields[key]; !ok || repeated || !reader.take('=') {
				return nil, false
			}
			if fields[key], ok = reader.value(depth + 1); !ok || !reader.take(';') {
				return nil, false
			}
		}
		return fields, true
	case reader.take('('):
		items := []any{}
		for !reader.take(')') {
			item, ok := reader.value(depth + 1)
			if !ok {
				return nil, false
			}
			items = append(items, item)
			if !reader.take(',') {
				return items, reader.take(')')
			}
		}
		return items, true
	}
	return reader.word()
}

// word reads one quoted or bare string.
func (reader *plistReader) word() (string, bool) {
	if !reader.take('"') {
		start := reader.at
		for reader.at < len(reader.text) && !strings.ContainsRune(" \t\r\n{}()=;,\"'<>\\", rune(reader.text[reader.at])) {
			reader.at++
		}
		return reader.text[start:reader.at], reader.at > start
	}
	var decoded strings.Builder
	for reader.at < len(reader.text) {
		char := reader.text[reader.at]
		reader.at++
		if char == '"' {
			return decoded.String(), true
		}
		if char == '\\' {
			if reader.at == len(reader.text) {
				return "", false
			}
			char = reader.text[reader.at]
			reader.at++
			if index := strings.IndexByte("nrt", char); index >= 0 {
				char = "\n\r\t"[index]
			} else if !strings.ContainsRune(`"'\`, rune(char)) {
				// An octal or Unicode escape names a character this does not decode.
				return "", false
			}
		}
		decoded.WriteByte(char)
	}
	return "", false
}

// textList returns the strings of a list field, none when it is absent.
func textList(fields map[string]any, name string) ([]string, bool) {
	value, present := fields[name]
	if !present {
		return nil, true
	}
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	texts := make([]string, 0, len(items))
	for _, item := range items {
		text, isText := item.(string)
		if !isText {
			return nil, false
		}
		texts = append(texts, text)
	}
	return texts, true
}
