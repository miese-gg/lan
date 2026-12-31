package builtin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVersion(t *testing.T) {
	folder := t.TempDir()
	for name, missing := range map[string]string{"not set": "", "missing": filepath.Join(folder, "missing"), "empty": folder} {
		if version, err := Version(missing); version != "" || err != nil {
			t.Errorf("%s: got %q, %v", name, version, err)
		}
	}
	// Clients without a version are a mistake that the log must show.
	if err := os.WriteFile(filepath.Join(folder, "windows.zip"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Version(folder); err == nil {
		t.Error("a missing VERSION was accepted")
	}
	if err := os.WriteFile(filepath.Join(folder, "VERSION"), []byte("0.1.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if version, err := Version(folder); version != "0.1.4" || err != nil {
		t.Errorf("got %q, %v", version, err)
	}
}
