// SPDX-License-Identifier: Apache-2.0
package sessiontest

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSTRV0010GoEventsNameRunTests reads the package streams of go test -json with and without a test.
func TestSTRV0010GoEventsNameRunTests(t *testing.T) {
	for _, test := range []struct {
		name   string
		stream []string
		want   bool
	}{
		{"a test", []string{`{"Action":"start","Package":"p"}`, `{"Action":"run","Package":"p","Test":"TestA"}`, `{"Action":"pass","Package":"p","Test":"TestA"}`, `{"Action":"pass","Package":"p"}`}, true},
		{"a skipped test", []string{`{"Action":"run","Package":"p","Test":"TestA"}`, `{"Action":"skip","Package":"p","Test":"TestA"}`, `{"Action":"pass","Package":"p"}`}, true},
		{"no match", []string{`{"Action":"start","Package":"p"}`, `{"Action":"output","Package":"p","Output":"testing: warning: no tests to run\n"}`, `{"Action":"output","Package":"p","Output":"ok  \tp\t0.1s [no tests to run]\n"}`, `{"Action":"pass","Package":"p"}`}, false},
		{"no test files", []string{`{"Action":"output","Package":"p","Output":"?   \tp\t[no test files]\n"}`, `{"Action":"skip","Package":"p"}`}, false},
	} {
		if got := ReadGoEvents(strings.NewReader(strings.Join(test.stream, "\n")+"\n"), io.Discard).ran["p"]; got != test.want {
			t.Errorf("%s: ran %v, want %v", test.name, got, test.want)
		}
	}
}

// TestSTRV0010ReceiptWithAndWithoutUntested round trips the member and reads a receipt older than it.
func TestSTRV0010ReceiptWithAndWithoutUntested(t *testing.T) {
	before, err := ReadReceipt(filepath.Join("testdata", "receipt-before-testid.json"))
	if err != nil {
		t.Fatal(err)
	}
	write := func(raw []byte) string {
		t.Helper()
		name := filepath.Join(t.TempDir(), "receipt.json")
		if err := os.WriteFile(name, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	for _, untested := range []Untested{nil, {}, {"go:example.test/m/a"}} {
		before.Invocations[0].Untested = untested
		raw, err := Encode(before)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte(`"untested"`)) != (untested != nil) {
			t.Errorf("%#v: wire %s", untested, raw)
		}
		read, err := ReadReceipt(write(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got := read.Invocations[0].Untested; (got == nil) != (untested == nil) || !slices.Equal(got, untested) {
			t.Errorf("read %#v, want %#v", got, untested)
		}
		if read.Invocations[1].Untested != nil {
			t.Errorf("another invocation has it: %#v", read.Invocations[1].Untested)
		}
	}
	raw, err := Encode(before)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{`7`, `null`, `[7]`, `"go:example.test/m/a"`} {
		if _, err := ReadReceipt(write(bytes.Replace(raw, []byte(`"untested":["go:example.test/m/a"]`), []byte(`"untested":`+value), 1))); err == nil {
			t.Errorf("the strict reader accepted %s", value)
		}
	}
}
