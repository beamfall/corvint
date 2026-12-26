// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// The scan keeps what a search of the whole script would find: the
// enclosing bracket at every offset, and what each pattern that ends at a
// bracket matches.
func TestScriptScanMatchesWholeScriptSearch(t *testing.T) {
	enclosing := func(text string, at int, spans [][]int) int {
		depth := 0
		for i := at - 1; i >= 0; i-- {
			inside := false
			for _, l := range spans {
				if l[0] <= i && i < l[1] {
					i, inside = l[0], true
					break
				}
			}
			if inside {
				continue
			}
			switch text[i] {
			case ')', ']', '}':
				depth++
			case '(', '[', '{':
				if depth == 0 {
					return i
				}
				depth--
			}
		}
		return -1
	}
	match := func(re *regexp.Regexp, text string) string {
		return strings.Join(re.FindStringSubmatch(text), "|")
	}
	parts := []string{"(", ")", "[", "]", "{", "}", `"a("`, `'}'`, `"`, " ", "\n", "\t", ".", "+", "=", "<", ">",
		"<String>", ",", ";", "Paths.", "Path.of", "File", "x1", "9", "srcDirs", ".add", "for", " in ", ":", "val ", "é", "?"}
	random := rand.New(rand.NewSource(1))
	for range 10000 {
		var b strings.Builder
		for range 1 + random.Intn(16) {
			b.WriteString(parts[random.Intn(len(parts))])
		}
		text := b.String()
		scan := scanLiterals(text)
		for at := 0; at <= len(text); at++ {
			if got, want := enclosingOpener(scan, at), enclosing(text, at, scan.spans); got != want {
				t.Fatalf("enclosingOpener(%q, %d) = %d, want %d", text, at, got, want)
			}
		}
		for _, re := range []*regexp.Regexp{trailingName(), receiverCall(), assignedList(), calledName()} {
			if got, want := match(re, nameTail(text)), match(re, text); got != want {
				t.Fatalf("%s on the tail of %q = %q, want %q", re, text, got, want)
			}
		}
		if got, want := withoutTypeArguments(text), typeArguments().ReplaceAllString(text, ""); got != want {
			t.Fatalf("withoutTypeArguments(%q) = %q, want %q", text, got, want)
		}
	}
}
