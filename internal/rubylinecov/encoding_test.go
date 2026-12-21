package rubylinecov

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// LPCV-V0-7605, V1-5799: Ruby's lexer reads a source in the encoding its
// magic comment names, as `ruby -c` and the project's own loading do, even
// though the lexer script forces the source to UTF-8 first. In Shift_JIS the
// two bytes 0x95 0x5C are one character, so the literal below closes on its
// line; read as UTF-8 the 0x5C is a backslash escaping the closing quote.
// The Go reader takes the UTF-8 reading, so misread must report the
// disagreement and line selection falls back for the file. Every locale
// variable is removed from Ruby's environment, so the result cannot rest on
// the caller's locale.
func TestLiveRubyLexerFollowsMagicCommentEncoding(t *testing.T) {
	requireRuby(t, "minitest")
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "LANG=") && !strings.HasPrefix(kv, "LC_") {
			env = append(env, kv)
		}
	}
	src := "# encoding: Shift_JIS\nx = \"\x95\x5c\"\ny = 1 # c\n"

	path := filepath.Join(t.TempDir(), "sjis.rb")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	check := exec.Command("ruby", "-c", path)
	check.Env = env
	if out, err := check.CombinedOutput(); err != nil || !strings.Contains(string(out), "Syntax OK") {
		t.Fatalf("ruby -c does not accept the Shift_JIS source: %v %s", err, out)
	}

	lex := RubyLexer(context.Background(), "ruby", env)
	states, err := lex("lib/sjis.rb", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 4 {
		t.Fatalf("Ruby reads %d lines, want 4: %+v", len(states), states)
	}
	for _, c := range []struct {
		line int
		code string
	}{
		{2, "x ="},
		{3, "y = 1"},
	} {
		s := states[c.line-1]
		if got := strings.TrimRight(s.Code, " "); got != c.code || s.Inside || s.Open {
			t.Errorf("line %d: Ruby reads code %q inside=%v open=%v, want %q outside any literal", c.line, got, s.Inside, s.Open, c.code)
		}
	}

	ours := readSide(src)
	if !ours.state[1].Open {
		t.Fatalf("the Go reader now closes the literal on line 2; this test no longer pins a disagreement: %+v", ours.state[1])
	}
	if why := ours.misread(lex, "lib/sjis.rb", []byte(src)); why != "line 2" {
		t.Errorf("misread = %q, want \"line 2\", so selection falls back for the file", why)
	}
}
