package protocol

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestCopiesAreUnchanged fails if a pinned file was edited by hand.
func TestCopiesAreUnchanged(t *testing.T) {
	data, err := os.ReadFile("source.json")
	if err != nil {
		t.Fatal(err)
	}
	var source struct{ Files map[string]string }
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	copies, err := filepath.Glob("test-vectors/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != len(source.Files) || len(copies) == 0 {
		t.Errorf("%d copies, but source.json lists %d", len(copies), len(source.Files))
	}
	for name, want := range source.Files {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Error(err)
		} else if got := fmt.Sprintf("%x", sha256.Sum256(content)); got != want {
			t.Errorf("%s was changed; change it in the spec repository instead", name)
		}
	}
}
