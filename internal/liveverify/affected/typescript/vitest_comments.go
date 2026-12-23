// SPDX-License-Identifier: Apache-2.0

package typescript

import (
	"path"
	"regexp"
	"strings"
)

// A command file is read without its comments, and a `#` that is text hides the rest of a command
// when it is taken for one. So a comment is taken out only where the `#` surely starts it
// (TJAA-V0-1188); any other stays in its line, and the grammar refuses the line if it names Vitest.

var (
	// yamlScalar matches a line whose value is the block of text below it.
	yamlScalar = regexp.MustCompile(`(?:^|\s)[|>][0-9+-]*$`)
	// plainComment matches where a comment starts in a value without quotes.
	plainComment = regexp.MustCompile(`(?:^|\s)#`)
	// windowsShells matches what a YAML file needs to give a step to a shell whose `\` is a letter
	// and whose escape is another one.
	windowsShells = regexp.MustCompile(`(?i)windows|pwsh|powershell|\bcmd\b`)
	// batchSteps matches a step that cmd runs, where `#` starts no comment. A `script` item is one on
	// a Windows host.
	batchSteps = regexp.MustCompile(`(?mi)^\s*(?:-\s+)?["']?(?:shell["']?\s*:.*\bcmd\b|script["']?\s*:)`)
)

// commentReader follows the quotes of a text from line to line, by the rules of a POSIX shell.
type commentReader struct {
	// quote is the open one: 0, `'`, `"`, or `$` for the `$'` of bash, where a `\` escapes; opened
	// is where in its line it starts.
	quote  byte
	opened int
	// joined says the line before ends in a word that goes on in this one.
	joined bool
	// apart says that a quote may not reach the next line: a heredoc, or no single script.
	apart bool
	// strict says that a quote inside a word is no quote, as in YAML.
	strict bool
	// doubt says that some quote above may be open or not; nothing is a comment from there on.
	doubt bool
}

// cut returns line without its comment.
func (read *commentReader) cut(line string) string {
	read.apart = read.apart || strings.Contains(line, "<<")
	starts := !read.joined // whether a `#` here starts a word
	seen, inner, continued := false, false, false
	unclosed := func(text string) bool {
		return inner && strings.Count(text, "(") > strings.Count(text, ")") || strings.Count(text, "${") > strings.Count(text, "}") || strings.Count(text, "`")%2 != 0
	}
	for index := 0; index < len(line); index++ {
		character := line[index]
		blank := character == ' ' || character == '\t'
		switch {
		case character == '\\' && read.quote != '\'':
			index++
			continued = index == len(line)
		case read.quote != 0:
			inner = inner || read.quote == '"' && strings.HasPrefix(line[index:], "$(")
			if character == read.quote || character == '\'' && read.quote == '$' {
				read.quote = 0
			}
		case character == '\'' || character == '"':
			read.doubt = read.doubt || read.strict && index > 0 && !strings.ContainsRune(" \t[{,:!'\"", rune(line[index-1]))
			read.quote, read.opened = character, index
			if character == '\'' && index > 0 && line[index-1] == '$' {
				read.quote = '$'
				// After another character the `$` may belong to that one, as in `$$'` and `\$'`.
				read.doubt = read.doubt || index == 1 && read.joined || index > 1 && !strings.ContainsRune(" \t=", rune(line[index-2]))
			}
		case character == '#' && starts:
			read.doubt = read.doubt || unclosed(line[:index]) || strings.Contains(line[index:], "#>")
			if read.doubt {
				return line
			}
			read.joined = false
			return line[:index]
		}
		seen = seen || !blank
		starts = blank && (seen || !read.joined)
	}
	read.doubt = read.doubt || unclosed(line) || read.apart && read.quote != 0 && !continued
	read.joined = continued && strings.TrimRight(line[:len(line)-1], " \t") == line[:len(line)-1]
	return line
}

// withoutComments returns the lines of a command file without the comments that surely are ones.
func withoutComments(kind commandKind, name string, lines []string) []string {
	body := strings.Join(lines, "\n")
	if extension := path.Ext(name); kind == batchText || extension == ".ps1" || extension == ".fish" {
		return lines // quotes and comments of their own
	}
	if kind == yamlText {
		windows := windowsShells.MatchString(body)
		return yamlWithoutComments(lines, windows, windows && batchSteps.MatchString(body))
	}
	read := commentReader{apart: kind != shellText}
	clean := make([]string, 0, len(lines))
	for _, line := range lines {
		if kind == dockerText && strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") && !strings.Contains(body, "<<") {
			clean = append(clean, "") // a comment line, inside an instruction too
			continue
		}
		clean = append(clean, read.cut(strings.TrimSuffix(line, "\r")))
	}
	return clean
}

// yamlValue returns the value of a key or list item that starts in the line and the column of that
// key or item. Any other line is its own value.
func yamlValue(line string) (at int, value string, known bool) {
	if key := yamlKey.FindStringSubmatch(line); key != nil && strings.Count(line[:len(line)-len(key[3])], `"`)%2 == 0 && strings.Count(line[:len(line)-len(key[3])], "'")%2 == 0 {
		return len(key[1]), key[3], !strings.HasPrefix(key[3], "- ")
	}
	if item := yamlItem.FindStringSubmatch(line); item != nil {
		return len(item[1]), item[2], !strings.HasPrefix(item[2], "- ")
	}
	text := strings.TrimLeft(line, " ")
	return len(line) - len(text), text, false
}

// yamlWithoutComments follows the values of a YAML file. A block of text is a script of its own; a
// quoted value can go on in the lines below; the first ` #` ends any other value.
func yamlWithoutComments(lines []string, windows, batch bool) []string {
	clean := make([]string, 0, len(lines))
	column := -1    // of the key or item whose block of text this is
	unsure := false // whether a quoted value above may go on
	var read commentReader
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		text := strings.TrimLeft(line, " ")
		if column >= 0 && (text == "" || len(line)-len(text) > column) {
			read.doubt = read.doubt || batch || windows && strings.ContainsAny(line, "\\`")
			clean = append(clean, read.cut(line))
			continue
		}
		if column >= 0 {
			column, read = -1, commentReader{}
		}
		if read.quote != 0 { // a quoted value goes on
			clean = append(clean, read.cut(line))
			continue
		}
		at, value, known := yamlValue(line)
		start := len(line) - len(value)
		plain := known && value != "" && !strings.ContainsRune("\"'[{&!*?-", rune(value[0]))
		read = commentReader{doubt: unsure, strict: true}
		if comment := plainComment.FindStringIndex(value); plain && !unsure {
			if comment != nil {
				line = line[:start+comment[0]]
			}
		} else {
			line = read.cut(line)
		}
		clean = append(clean, line)
		block := yamlScalar.MatchString(strings.TrimRight(line, " \t"))
		unsure = unsure || block && !known || !plain && (read.doubt || read.quote != 0 && read.opened != start)
		if block {
			column = at
		}
		if block || plain || unsure {
			read = commentReader{doubt: unsure}
		}
	}
	return clean
}
