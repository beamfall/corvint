// SPDX-License-Identifier: Apache-2.0

package shell

import (
	"bytes"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// ForeignCallerReference compiles the literal and constructed reference check
// for a declared callee. The repository gate applies it to every tracked
// executable-source candidate, including files outside the plugin's walk.
func ForeignCallerReference(script string) func([]byte) bool {
	base := []byte(path.Base(script))
	constructed := constructedForeignMatcher(script)
	return func(body []byte) bool { return bytes.Contains(body, base) || constructed(body) }
}

// constructedForeignMatcher is deliberately conservative. In addition to
// shell command expansion, a foreign caller can assemble a callee with a
// directory concatenation or a path-join call. Every script below that
// directory is a possible target; the project must list that caller for each.
// AZU-V0-004, AZU-V0-8901. This is a completeness guard, not an edge inference.
func constructedForeignMatcher(script string) func([]byte) bool {
	directory := path.Dir(script)
	dir := regexp.QuoteMeta(directory)
	patterns := []string{
		// The separator may be in the next operand: "run" + "/" + name.
		`["'\x60](?:\./)?` + dir + `/?["'\x60]\s*\+`,
		`(?:[Jj]oin|joinpath)\s*\(\s*["'\x60](?:\./)?` + dir + `/?["'\x60]\s*,`,
	}
	if directory == "." {
		// A computed basename needs no directory literal. Without one we
		// cannot exclude a root callee from joins, concatenations or formats;
		// conservatively require these possible callers to be declared.
		patterns = []string{
			`(?:[Jj]oin|joinpath)\s*\(`,
			`["'\x60][^"'\x60\n]*["'\x60]\s*\+|\+\s*["'\x60]`,
		}
	}
	// Keep the substitution vocabulary shared for root and nested scripts.
	// Root callees have no directory literal with which to exclude a basename.
	prefix := ""
	backtickPrefix := `[^"'\x60\n]*`
	if directory != "." {
		prefix = `(?:\./)?` + dir + `/`
		backtickPrefix = prefix
	}
	patterns = append(patterns,
		`["'\x60]`+prefix+`[^"'\x60\n]*[$%{]`,
		// Stop at whitespace after a nested directory so backticks in later
		// prose are not part of its path. A raw-string closing delimiter
		// alone is not a substitution.
		`["']`+backtickPrefix+`[^"'\s\x60]*\x60`,
	)
	if directory != "." {
		// A quoted command can precede the path ("sh run/$(name).sh").
		// Bound this extension to command words and a single path token;
		// markers in later arguments or diagnostic prose are not basenames.
		commandPrefix := `(?:[A-Za-z0-9_./=-]+[ \t]+)+` + prefix
		patterns = append(patterns,
			`["'\x60]`+commandPrefix+`[^"'\x60\s]*[$%{]`,
			`["']`+commandPrefix+`[^"'\s\x60]*\x60`,
		)
	}
	// One alternation scans each body once instead of once per pattern.
	compiled := regexp.MustCompile(`(?:` + strings.Join(patterns, `)|(?:`) + `)`)
	literal := []byte(directory)
	return func(body []byte) bool {
		if (directory == "." || foreignDirectoryMention(body, literal)) && compiled.Match(body) {
			return true
		}
		return normalizedForeignJoin(body, script)
	}
}

// foreignDirectoryMention reports whether body names directory right after
// a quote, "./", or a command word's blank: every nested-directory pattern
// needs one, so a body without it cannot match and skipping keeps the verdict.
func foreignDirectoryMention(body, directory []byte) bool {
	for offset := 0; ; {
		index := bytes.Index(body[offset:], directory)
		if index < 0 {
			return false
		}
		index += offset
		if index > 0 && strings.IndexByte("\"'`/ \t", body[index-1]) >= 0 {
			return true
		}
		offset = index + 1
	}
}

var foreignJoinNeedle = []byte("oin")
var foreignJoinLiteral = regexp.MustCompile("^\\s*(\"(?:\\\\.|[^\"\\\\])*\"|'(?:\\\\.|[^'\\\\])*'|`[^`]*`)\\s*([,)])")

// foreignJoinNext returns the offset just after the next join call's opening
// parenthesis at or after from, or -1. It finds what the expression
// `\b(?:[Jj]oin|joinpath)\s*\(` matches; matching that expression itself cost
// 15% of an uncached plan's CPU time, once per file and callee directory.
func foreignJoinNext(body []byte, from int) int {
	for {
		index := bytes.Index(body[from:], foreignJoinNeedle)
		if index < 0 {
			return -1
		}
		start := from + index - 1
		from += index + len(foreignJoinNeedle)
		if start < 0 || body[start] != 'j' && body[start] != 'J' || start > 0 && foreignJoinWordByte(body[start-1]) {
			continue
		}
		rest := body[from:]
		if body[start] == 'j' {
			rest = bytes.TrimPrefix(rest, []byte("path"))
		}
		rest = bytes.TrimLeft(rest, " \t\n\f\r")
		if len(rest) > 0 && rest[0] == '(' {
			return len(body) - len(rest) + 1
		}
	}
}

func foreignJoinWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// AZU-V0-8901: consume whole literal operands before deciding which directory
// a join can reach. An unresolved intermediate operand may traverse out of
// any literal prefix. Fully literal joins match the callee directory,
// so results remain invariant across the directory cache in callers.go.
func normalizedForeignJoin(body []byte, script string) bool {
	directory := path.Dir(script)
	if !bytes.Contains(body, foreignJoinNeedle) {
		return false // Every join call contains "oin".
	}
	for offset := foreignJoinNext(body, 0); offset >= 0; offset = foreignJoinNext(body, offset) {
		args, prefix, seen := body[offset:], "", false
		for {
			literal := foreignJoinLiteral.FindSubmatch(args)
			if literal == nil {
				if seen && (foreignJoinMayTraverse(args) || prefix == "." || prefix == directory || strings.HasPrefix(directory, prefix+"/")) {
					return true
				}
				break
			}
			quoted := string(literal[1])
			value, ok := foreignJoinString(quoted)
			if !ok {
				return true // Unsupported string escapes cannot prove exclusion.
			}
			prefix, seen = path.Clean(path.Join(prefix, value)), true
			if literal[2][0] == ')' {
				if path.Dir(prefix) == directory {
					return true
				}
				break
			}
			args = args[len(literal[0]):]
		}
	}
	return false
}

// A dynamic directory operand can be "..", cancelling an unrelated prefix
// before later operands supply the callee directory. Inspect only the current
// call: commas inside strings or nested expressions are not operand boundaries.
// A suffixed dynamic final operand traverses too (foreignJoinSuffixedDynamic).
func foreignJoinMayTraverse(args []byte) bool {
	depth, quote, last, more := 0, byte(0), 0, false
	for i := 0; i < len(args); i++ {
		c := args[i]
		if quote != 0 {
			if c == '\\' && quote != '`' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return (more || foreignJoinSuffixedDynamic(args[last:i])) && !foreignJoinNonShellTail(args[last:i])
			}
			depth--
		case ',':
			if depth == 0 {
				if bytes.HasPrefix(bytes.TrimSpace(args[i+1:]), []byte(")")) {
					return (more || foreignJoinSuffixedDynamic(args[last:i])) && !foreignJoinNonShellTail(args[last:i])
				}
				more, last = true, i+1
			}
		}
	}
	return more // An incomplete call cannot prove exclusion.
}

var foreignJoinWholeLiteral = regexp.MustCompile("^\\s*(?:\"(?:\\\\.|[^\"\\\\])*\"|'(?:\\\\.|[^'\\\\])*'|`[^`]*`)\\s*$")

// A dynamic final operand concatenated with a literal suffix, such as
// name+".sh" or name+(".sh"), can itself carry ".." (name="../run/run"). A
// bare identifier keeps the terminal-basename bound; a non-shell suffix is
// excluded later.
// An operand whose concatenation sits beside other structure, such as
// (name if flag else name+".sh"), is treated as possibly traversing.
func foreignJoinSuffixedDynamic(operand []byte) bool {
	term, concatenated, proven := foreignJoinFinalTerm(operand)
	return concatenated && (!proven || foreignJoinWholeLiteral.Match(term))
}

// foreignJoinFinalTerm returns the last top-level "+" term of operand with
// grouping parentheses removed, descending into a grouped concatenation such
// as (".s"+"h"), and reports whether any concatenation was crossed. proven is
// false when any level it crossed is not a plain "+" chain of simple terms:
// in (name if flag else name+".json") or (flag ? name : name+".json") the
// last term applies only on one branch, so it cannot prove the whole suffix.
func foreignJoinFinalTerm(operand []byte) (term []byte, concatenated, proven bool) {
	proven = true
	for {
		operand = foreignJoinUnparen(operand)
		plus := -1
		started, gap := false, false
		foreignJoinScan(operand, func(i, depth int) bool {
			c := operand[i]
			if depth != 0 && !(depth == 1 && (c == '(' || c == '[' || c == '{')) {
				return true // Inside a call or index argument.
			}
			switch {
			case c == '+' && depth == 0:
				plus, started, gap = i, false, false
			case c == ' ' || c == '\t' || c == '\n' || c == '\r':
				gap = started
			case foreignJoinSimpleTermByte(c):
				if gap {
					proven = false // Two words, such as "if flag" or "or name".
				}
				started = true
			default:
				proven = false // An operator other than "+", such as ?, :, | or %.
			}
			return true
		})
		if plus < 0 {
			return operand, concatenated, proven
		}
		operand, concatenated = operand[plus+1:], true
	}
}

// foreignJoinSimpleTermByte reports whether c may appear unquoted at the top
// level of one concatenation term: a name, selector, call or index.
func foreignJoinSimpleTermByte(c byte) bool {
	return c == '_' || c == '.' || c == '$' || c == '(' || c == ')' || c == '[' || c == ']' || c == '{' || c == '}' ||
		'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// foreignJoinUnparen strips grouping parentheses that enclose a whole operand,
// so (name+".sh") is judged like name+".sh".
func foreignJoinUnparen(operand []byte) []byte {
	for {
		operand = bytes.TrimSpace(operand)
		if len(operand) < 2 || operand[0] != '(' || operand[len(operand)-1] != ')' {
			return operand
		}
		whole := true
		foreignJoinScan(operand, func(i, depth int) bool {
			if operand[i] == ')' && depth == 0 && i != len(operand)-1 {
				whole = false
			}
			return whole
		})
		if !whole {
			return operand
		}
		operand = operand[1 : len(operand)-1]
	}
}

// foreignJoinScan visits each unquoted byte of operand with its bracket depth
// after that byte, so a closing bracket reports its outer depth. Quoted
// strings are skipped whole: "(" or "+" inside a literal is not structure.
func foreignJoinScan(operand []byte, visit func(i, depth int) bool) {
	depth, quote := 0, byte(0)
	for i := 0; i < len(operand); i++ {
		c := operand[i]
		if quote != 0 {
			if c == '\\' && quote != '`' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
			continue
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		}
		if !visit(i, depth) {
			return
		}
	}
}

// A fixed final suffix such as .json cannot become a shell filename through
// an earlier traversal. Check every supported shell suffix, keeping this proof
// independent of the callee basename for the directory-level match cache.
func foreignJoinNonShellTail(operand []byte) bool {
	term, _, proven := foreignJoinFinalTerm(operand)
	if !proven || !foreignJoinWholeLiteral.Match(term) {
		return false
	}
	value, ok := foreignJoinString(string(bytes.TrimSpace(term)))
	// A foreign caller may run on Windows, where a backslash is a separator.
	value = strings.ReplaceAll(value, `\`, "/")
	if !ok || value == "" || strings.HasSuffix(value, "/") || strings.ContainsAny(value, "$%{}:") {
		return false
	}
	tail := path.Base(value)
	if tail == "." || tail == ".." {
		return false // Cleaning may remove this operand and expose an earlier one.
	}
	// Windows may ignore case and trailing dots/spaces in a filename.
	tail = strings.ToLower(strings.TrimRight(tail, " ."))
	if tail == "" {
		return false
	}
	for _, suffix := range Suffixes {
		if strings.HasSuffix(tail, suffix) || strings.HasSuffix(suffix, tail) {
			return false
		}
	}
	return true
}

// Single quotes delimit strings in other source languages, not just Go runes.
// Decode them a character at a time; their common short NUL spelling is also
// a string-join separator, and cannot name a file in the repository.
func foreignJoinString(quoted string) (string, bool) {
	if quoted[0] == '`' {
		value, err := strconv.Unquote(quoted)
		return value, err == nil
	}
	var value strings.Builder
	for rest := quoted[1 : len(quoted)-1]; rest != ""; {
		if strings.HasPrefix(rest, `\0`) && (len(rest) == 2 || rest[2] < '0' || rest[2] > '7') {
			value.WriteByte(0)
			rest = rest[2:]
			continue
		}
		char, multibyte, tail, err := strconv.UnquoteChar(rest, quoted[0])
		if err != nil {
			return "", false
		}
		if multibyte {
			value.WriteRune(char)
		} else {
			value.WriteByte(byte(char))
		}
		rest = tail
	}
	return value.String(), true
}

func constructedForeignReference(body []byte, script string) bool {
	return constructedForeignMatcher(script)(body)
}
