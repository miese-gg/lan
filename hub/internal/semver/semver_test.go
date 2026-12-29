package semver

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSharedVersions(t *testing.T) {
	data, err := os.ReadFile("../../../spec/protocol/test-vectors/client-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Ascending []string `json:"ascending_versions"`
		Invalid   []string `json:"invalid_versions"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Ascending) == 0 || len(file.Invalid) == 0 {
		t.Fatal("no versions")
	}
	for i, a := range file.Ascending {
		if !Valid(a) {
			t.Errorf("%s is valid", a)
		}
		for j, b := range file.Ascending {
			if got := Compare(a, b); got < 0 != (i < j) || got > 0 != (i > j) {
				t.Errorf("%s and %s: got %d", a, b, got)
			}
		}
	}
	for _, version := range file.Invalid {
		if Valid(version) {
			t.Errorf("%q is invalid", version)
		}
	}
}
