// Command update copies the shared test vectors from the spec repository.
//
//	go run ./protocol/update <path to the spec repository>
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// files lists what the hub's tests use, relative to protocol/ in both repositories.
var files = []string{
	"test-vectors/admin-codes-state-v1.json",
	"test-vectors/admin-codes-v1.json",
	"test-vectors/artifact-download-state-v1.json",
	"test-vectors/artifact-upload-state-v1.json",
	"test-vectors/artifact-uploads-v1.json",
	"test-vectors/audit-log-v1.json",
	"test-vectors/game-editing-v1.json",
	"test-vectors/game-state-v1.json",
	"test-vectors/game-v1.json",
	"test-vectors/nip98-v1.json",
	"test-vectors/registration-v1.json",
	"test-vectors/release-control-v1.json",
	"test-vectors/release-manifest-semantics-v1.json",
	"test-vectors/release-manifest-signing-v1.json",
	"test-vectors/release-manifest-v1.json",
	"test-vectors/release-publication-state-v1.json",
	"test-vectors/release-publication-v1.json",
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: go run ./protocol/update <path to the spec repository>")
		os.Exit(2)
	}
	if err := update(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "update:", err)
		os.Exit(1)
	}
}

func update(spec string) error {
	// Reads committed content only, so the recorded commit always matches the copies.
	git := func(args ...string) ([]byte, error) {
		command := exec.Command("git", append([]string{"-C", spec}, args...)...)
		command.Stderr = os.Stderr
		return command.Output()
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	commit := strings.TrimSpace(string(head))
	version, err := git("show", commit+":protocol/VERSION")
	if err != nil {
		return err
	}
	hashes := map[string]string{}
	for _, name := range files {
		content, err := git("show", commit+":protocol/"+name)
		if err != nil {
			return err
		}
		target := filepath.Join("protocol", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(content))
	}
	source, err := json.MarshalIndent(map[string]any{
		"repository": "miesegg/spec",
		"version":    strings.TrimSpace(string(version)),
		"commit":     commit,
		"files":      hashes,
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join("protocol", "source.json"), append(source, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("Pinned %d files from spec commit %.7s\n", len(files), commit)
	return nil
}
