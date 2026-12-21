package rubylinecov

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// withoutLocale is env with every locale variable removed, so the child Ruby
// runs in the C locale, whose encoding is US-ASCII.
func withoutLocale(env []string) []string {
	var out []string
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); name != "LANG" && name != "LANGUAGE" && !strings.HasPrefix(name, "LC_") {
			out = append(out, kv)
		}
	}
	return out
}

// TestRubySyntaxReadsUTF8WithoutLocale: the syntax check reads a source as
// Ruby loads a source file, UTF-8 unless a magic comment says otherwise,
// whatever the caller's locale (LPCV-V0-7605, V1-5789).
func TestRubySyntaxReadsUTF8WithoutLocale(t *testing.T) {
	if _, err := exec.LookPath("ruby"); err != nil {
		t.Skip("needs ruby on PATH")
	}
	check := RubySyntax(context.Background(), "ruby", withoutLocale(os.Environ()))
	for _, c := range []struct {
		name, src, refusal string
	}{
		{name: "no-break space in code", src: "puts\u00a0x = 1\n"},
		{name: "non-ASCII string literal", src: "x = \"€\"\nputs x\n"},
		{name: "magic comment names another encoding", src: "# encoding: Shift_JIS\nx = \"\x82\xa0\"\nputs x\n"},
		{name: "invalid UTF-8 refused", src: "x = \"\xff\xfe\"\nputs x\n", refusal: "lib/r.rb:1:"}, // Prism (3.4+) puts the detail on a later line
		{name: "syntax error names the path", src: "def (\n", refusal: "lib/r.rb:1:"},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := check("lib/r.rb", []byte(c.src))
			switch {
			case c.refusal == "" && err != nil:
				t.Fatalf("does not parse without a locale: %v", err)
			case c.refusal != "" && err == nil:
				t.Fatalf("parses, want a refusal containing %q", c.refusal)
			case c.refusal != "" && !strings.Contains(err.Error(), c.refusal):
				t.Fatalf("refusal %q does not contain %q", err, c.refusal)
			case c.refusal != "" && strings.Contains(err.Error(), "source.rb"):
				t.Fatalf("refusal %q names the staged file", err)
			}
		})
	}
}

// TestRubySyntaxRefusesAnUnusableInterpreter: an empty interpreter name, or
// one Ruby's launcher would read as an option, is refused without running
// anything (V1-5789).
func TestRubySyntaxRefusesAnUnusableInterpreter(t *testing.T) {
	for _, name := range []string{"", "-e"} {
		if err := RubySyntax(context.Background(), name, os.Environ())("lib/r.rb", []byte("x = 1\n")); err == nil || !strings.Contains(err.Error(), "no usable Ruby") {
			t.Fatalf("interpreter %q: err %v, want a no-usable-Ruby refusal", name, err)
		}
	}
}
