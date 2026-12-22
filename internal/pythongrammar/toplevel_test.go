package pythongrammar

import (
	"math/rand"
	"testing"
)

// TopLevel resumes its bracket count between calls, so any order of questions over any mix of spans
// must still get the answer a count from the span's start gives.
func TestTopLevelMatchesACountFromTheStart(t *testing.T) {
	source := []byte("([{a:,)]}")
	random := rand.New(rand.NewSource(1))
	for round := 0; round < 200; round++ {
		tokens := make([]Token, 40)
		for index := range tokens {
			start := random.Intn(len(source))
			tokens[index] = Token{Kind: KindSymbol, Start: start, End: start + 1}
			if source[start] == 'a' {
				tokens[index].Kind = KindName
			}
		}
		parser := &Parser{Source: source, Tokens: tokens}
		for question := 0; question < 400; question++ {
			start := random.Intn(3) * 7
			span := tokens[start : start+1+random.Intn(len(tokens)-start)]
			target, depth := random.Intn(len(span)+1), 0
			for _, token := range span[:target] {
				switch parser.Text(token) {
				case "(", "[", "{":
					depth++
				case ")", "]", "}":
					depth--
				}
			}
			if got := parser.TopLevel(span, target); got != (depth == 0) {
				t.Fatalf("round %d: TopLevel(tokens[%d:], %d) = %v at depth %d", round, start, target, got, depth)
			}
		}
	}
}
