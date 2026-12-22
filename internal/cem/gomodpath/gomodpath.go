// Package gomodpath reads the module path a go.mod declares, without the
// module tooling, for every reader that names packages by it.
package gomodpath

import (
	"fmt"
	"strconv"
	"strings"
)

// Declared is the module path data declares, "" for none. It reads the
// directive as the go tool does: alone on its line or in a parenthesized
// block, with a quoted path decoded as a Go string literal. A path the go tool
// refuses is an error.
func Declared(data []byte) (string, error) {
	block := false
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if !block {
			rest, found := strings.CutPrefix(line, "module")
			if !found || rest == "" || !strings.ContainsAny(rest[:1], " \t(") {
				continue
			}
			line = strings.TrimSpace(rest)
			if line == "(" {
				block = true
				continue
			}
		}
		if line == ")" {
			block = false
			continue
		}
		if line == "" || len(strings.Fields(line)) != 1 {
			continue
		}
		if !strings.ContainsAny(line, "\"`(),") {
			return line, nil
		}
		path, err := strconv.Unquote(line)
		if err != nil || line[0] != '"' {
			return "", fmt.Errorf("the go tool does not read go.mod module path %s", line)
		}
		return path, nil
	}
	return "", nil
}
