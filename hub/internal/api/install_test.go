package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestInstallScript runs the script for macOS with stand-ins for the commands that only exist there.
func TestInstallScript(t *testing.T) {
	for _, command := range []string{"sh", "curl", "shasum", "tar"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skipf("%s is missing", command)
		}
	}
	now := time.Unix(1_800_000_000, 0)
	hub := newTestHub(t, now)
	web := httptest.NewServer(newHandler(hub.server))
	defer web.Close()
	hub.config.PublicURL = web.URL
	hub.addUser(newSigner(1).pubkey())
	publish := func(seq int, content string) {
		t.Helper()
		var out bytes.Buffer
		zipped := gzip.NewWriter(&out)
		archive := tar.NewWriter(zipped)
		if err := archive.WriteHeader(&tar.Header{Name: "miese.gg LAN client.app/Contents/MacOS/miesegg", Mode: 0o755, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if err := zipped.Close(); err != nil {
			t.Fatal(err)
		}
		hash := hub.upload("user_flo_1234", out.Bytes(), "application/gzip")
		text := newSigner(1).publication(t, "@miese-client", fmt.Sprint("1.", seq), seq, hash, out.Len())["manifest_json"]
		text = strings.Replace(text, `"os":"linux"`, `"os":"macos"`, 1)
		hub.exec("INSERT INTO releases VALUES (?, '@miese-client', ?, ?, '', ?, '', '[]', ?, NULL, NULL)", fmt.Sprint("r", seq), fmt.Sprint("1.", seq), seq, text, seq)
	}

	home, stubs := t.TempDir(), t.TempDir()
	stub := func(name, script string) {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub("uname", "echo Darwin")
	stub("pgrep", "exit 1")
	stub("open", `echo "opened $1"`)
	app := filepath.Join(home, "Applications", "miese.gg LAN client.app", "Contents", "MacOS", "miesegg")
	install := func(want string, succeeds bool) {
		t.Helper()
		command := exec.Command("sh", "-c", "curl -fsSL "+web.URL+"/install.sh | sh")
		command.Env = []string{"HOME=" + home, "PATH=" + stubs + ":" + os.Getenv("PATH")}
		output, err := command.CombinedOutput()
		if (err == nil) != succeeds || !strings.Contains(string(output), want) {
			t.Errorf("want %q, got %v:\n%s", want, err, output)
		}
	}
	installed := func(want string) {
		t.Helper()
		content, err := os.ReadFile(app)
		if err != nil || string(content) != want {
			t.Errorf("installed %q, %v; want %q", content, err, want)
		}
	}

	if response, err := web.Client().Get(web.URL + "/install.sh"); err != nil || response.StatusCode != 404 {
		t.Errorf("without a release: %v, %v", response, err)
	}
	publish(1, "first")
	if response, err := web.Client().Get(web.URL + "/"); err != nil {
		t.Error(err)
	} else if page, _ := io.ReadAll(response.Body); !strings.Contains(string(page), `href="/download/macos"`) || !strings.Contains(string(page), "/install.sh | sh") {
		t.Errorf("start page:\n%s", page)
	}
	install("opened", true)
	installed("first")
	if details, err := os.Stat(app); err != nil || details.Mode()&0o111 == 0 {
		t.Errorf("not executable: %v, %v", details, err)
	}

	publish(2, "second")
	stub("pgrep", "exit 0")
	install("is running", false)
	installed("first")
	stub("pgrep", "exit 1")
	install("Downloading the miese.gg LAN client 1.2", true)
	installed("second")

	// A changed download keeps the installed version.
	stub("shasum", "exit 1")
	publish(3, "third")
	install("damaged", false)
	installed("second")
	stub("uname", "echo Linux")
	install("This script is for macOS", false)
}
