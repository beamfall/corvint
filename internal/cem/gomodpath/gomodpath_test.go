package gomodpath

import "testing"

func TestDeclaredReadsTheModuleDirectiveAsTheGoToolDoes(t *testing.T) {
	t.Parallel()
	for content, want := range map[string]string{
		"module example.com/m\n":                                      "example.com/m",
		"module example.com/m // note\r\n":                            "example.com/m",
		"module \"example.com/esc\\x61ped\"// note\n":                 "example.com/escaped",
		"module (\n\texample.com/m\n)\n\ngo 1.27.0\n":                 "example.com/m",
		"module( // note\n\n\t// note\n\t\"example.com/m\" // n\n)\n": "example.com/m",
		"// module example.com/no\n\ngo 1.27.0\n":                     "",
		"modules example.com/no\n":                                    "",
		"module (\n)\nrequire example.com/no v1.0.0\n":                "",
		"": "",
	} {
		if got, err := Declared([]byte(content)); got != want || err != nil {
			t.Errorf("Declared(%q) = %q, %v, want %q", content, got, err, want)
		}
	}
	for _, content := range []string{"module `example.com/m`\n", "module \"example.com/m\n", "module exa\"mple\n", "module (example.com/m)\n"} {
		if got, err := Declared([]byte(content)); got != "" || err == nil {
			t.Errorf("Declared(%q) = %q, %v, want an error", content, got, err)
		}
	}
}
