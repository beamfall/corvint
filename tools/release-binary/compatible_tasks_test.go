// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTINV1003ManifestNamesTheCompatibleTasksLine(t *testing.T) {
	for version, want := range map[string]string{"1.0.0": "1.0.x", "1.0.3-rc.5": "1.0.x", "1.1.0": "", "0.9.0": "", "": ""} {
		base := Manifest{Binaries: map[string]Record{}}
		if version != "" {
			base.Binaries["corvint"] = Record{Version: version}
		}
		merged := mergeManifest(Catalog{}, base, nil, nil)
		if merged.CompatibleTasks != want {
			t.Errorf("corvint %q: compatibleTasks is %q, want %q", version, merged.CompatibleTasks, want)
		}
		raw, err := json.Marshal(merged)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "compatibleTasks") != (want != "") {
			t.Errorf("corvint %q: %s", version, raw)
		}
	}
	entry := Entry{Name: "corvint", Version: "1.0.0"}
	if merged := mergeManifest(Catalog{}, Manifest{}, []Entry{entry}, nil); merged.CompatibleTasks != "1.0.x" {
		t.Errorf("the entry's version was not used: %+v", merged)
	}
}

func TestTINV1003ManifestRefusesAnotherTasksLine(t *testing.T) {
	m := Manifest{Schema: manifestSchema, Binaries: map[string]Record{}, DeclaredSkew: []SkewDeclaration{}}
	if err := m.validate(Catalog{}); err != nil {
		t.Fatalf("a manifest without the member was refused: %v", err)
	}
	m.CompatibleTasks = "1.0.x"
	if err := m.validate(Catalog{}); err == nil || !strings.Contains(err.Error(), "compatible-tasks-mismatch") {
		t.Fatalf("want compatible-tasks-mismatch, got %v", err)
	}
}
