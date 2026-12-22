// SPDX-License-Identifier: Apache-2.0
package typescript

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// AFP-V0-9951: the pooled scans are the serial ones, at their own offsets, and
// a module without a body keeps the zero scan its caller skips.
func TestAFPV09951PooledScansAreTheSerialScans(t *testing.T) {
	var owned []string
	bodies := map[string]string{}
	for index := range 64 {
		name := fmt.Sprintf("src/m%d.ts", index)
		owned = append(owned, name)
		switch index % 5 {
		case 0:
			bodies[name] = fmt.Sprintf("import {a} from './m%d';\nexport const b = a;\n", index+1)
		case 1:
			bodies[name] = "const name = './x';\nimport(name);\nconst r = require('./y');\n"
		case 2:
			bodies[name] = "import x from './x'; /* unterminated"
		case 3:
			bodies[name] = "const all = import.meta.glob('./*.ts');\nvi.mock('./z');\n"
		}
	}
	scans := scanOwned(owned, bodies)
	if len(scans) != len(owned) {
		t.Fatalf("%d scans of %d modules", len(scans), len(owned))
	}
	for offset, name := range owned {
		want := importScan{}
		if body, readable := bodies[name]; readable {
			want = scanImportSites(name, body)
		}
		if !reflect.DeepEqual(scans[offset], want) {
			t.Fatalf("%s: pooled %#v, serial %#v", name, scans[offset], want)
		}
	}
	if got := scanOwned(nil, nil); len(got) != 0 {
		t.Fatalf("no modules gave %d scans", len(got))
	}
}

// TJAA-V0-771: the text a static import pattern is matched against holds every
// match the whole module has, whatever follows the last specifier.
func TestStaticImportTextKeepsEveryMatch_TJAAV0771(t *testing.T) {
	pieces := []string{"import", "export", "from", "type", " ", " ", "\t", "\n", "\r", ";", "'", "\"", "'./a'", "\"./b\"", "{x}", "*", "}", "x", "\u00a0", "\ufeff", "\u2003", "\x0b", "\xff", "''", "import './c'", "export * from './d'", "import type './e'", "typefrom", "Array.from(x)"}
	random := rand.New(rand.NewPCG(3, 7))
	matched, cut := 0, 0
	for range 40000 {
		var text strings.Builder
		for range 1 + random.IntN(14) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		for index, pattern := range staticImportPatterns {
			start := staticImportText(text.String(), staticImportWords[index])
			got, want := pattern.FindAllStringSubmatchIndex(start, -1), pattern.FindAllStringSubmatchIndex(text.String(), -1)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("pattern %d over %q matched %v, want %v (text cut to %q)", index, text.String(), got, want, start)
			}
			if len(want) != 0 {
				matched++
				if len(start) < text.Len() {
					cut++
				}
			}
		}
	}
	if matched < 1000 || cut < 1000 {
		t.Fatalf("the cases do not exercise a match in a cut text: %d matched, %d cut", matched, cut)
	}
}
