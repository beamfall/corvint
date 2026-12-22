package affected

import "testing"

// TestDriverModulePathReadsTheDeclaredPath: driverModulePath gives the path the
// go tool reads, decoding a quoted one.
func TestDriverModulePathReadsTheDeclaredPath(t *testing.T) {
	t.Parallel()
	for content, want := range map[string]string{
		"module example.com/m\n":                  "example.com/m",
		"module example.com/m // note\n":          "example.com/m",
		"module \"example.com/m\"// note\n":       "example.com/m",
		"module \"example.com/esc\\x61ped\"\n":    "example.com/escaped",
		"module (\n\texample.com/m\n)\n":          "example.com/m",
		"// module example.com/no\n\ngo 1.27.0\n": "",
	} {
		if got := driverModulePath([]byte(content)); got != want {
			t.Errorf("driverModulePath(%q) = %q, want %q", content, got, want)
		}
	}
}
