package store

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/miese-gg/lan/hub/internal/manifest"
)

type entry struct {
	name, content string
	mode          int64
	kind          byte
}

func tarGz(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for _, e := range entries {
		if err := archive.WriteHeader(&tar.Header{Name: e.name, Mode: e.mode, Typeflag: e.kind, Size: int64(len(e.content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(e.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func writeAll(t *testing.T, folder string, files map[string][]byte) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(folder, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// clientFolder contains a small client for Linux.
func clientFolder(t *testing.T, version string) string {
	t.Helper()
	folder := t.TempDir()
	writeAll(t, folder, map[string][]byte{"VERSION": []byte(version + "\n"), "linux.tar.gz": tarGz(t, entry{"miesegg", "linux " + version, 0o755, tar.TypeReg})})
	return folder
}

func (s *Store) folderIsEmpty(t *testing.T, name string) bool {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(s.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return len(files) == 0
}

func TestSharedPublishingCases(t *testing.T) {
	var file struct {
		Publishing []struct {
			Name     string
			Releases []struct {
				Version string
				Seq     int64 `json:"version_seq"`
				Signer  string
				Yanked  bool
			}
			Starts []struct {
				BuiltIn *struct {
					Version string
					Intact  bool
				} `json:"built_in"`
				CommitOK bool `json:"commit_ok"`
			}
			Expected []struct {
				Seq *int64 `json:"published_seq"`
			}
			Final struct {
				Offered *string `json:"offered_version"`
				Audit   int     `json:"audit_events"`
			}
		}
	}
	readVectors(t, "client-v1.json", &file)
	if len(file.Publishing) == 0 {
		t.Fatal("no cases")
	}
	for _, test := range file.Publishing {
		t.Run(test.Name, func(t *testing.T) {
			ctx, store := t.Context(), mustOpen(t, t.TempDir())
			for _, r := range test.Releases {
				signer := store.HubPubkey()
				if r.Signer != "hub" {
					signer = strings.Repeat("a", 64)
				}
				var at, reason any
				if r.Yanked {
					at, reason = 5, "broken"
				}
				manifestJSON := `{"artifacts":[{"arch":"x86_64","filename":"f","files":[{"executable":true,"path":"p","sha256":"` + strings.Repeat("b", 64) + `","size":1}],"format":"tar.gz","launch":{"args":[],"path":"p","working_dir":"."},"os":"linux","piece_sha256":["` +
					strings.Repeat("b", 64) + `"],"sha256":"` + strings.Repeat("b", 64) + `","size":1}],"changelog_md":"","created_at":"2026-12-29T12:00:00Z","game_id":"@miese-client","manifest_version":1,"signer_pubkey":"` + signer + `","version":"1","version_seq":1}`
				store.mustExec(t, "INSERT INTO releases VALUES (?, ?, ?, ?, ?, ?, '', '[]', 1, ?, ?)", "r"+r.Version, ClientGameID, r.Version, r.Seq, signer, manifestJSON, at, reason)
			}
			for index, begin := range test.Starts {
				folder := ""
				if begin.BuiltIn != nil {
					folder = clientFolder(t, begin.BuiltIn.Version)
					if !begin.BuiltIn.Intact {
						if err := os.Truncate(filepath.Join(folder, "linux.tar.gz"), 30); err != nil {
							t.Fatal(err)
						}
					}
				}
				if !begin.CommitOK {
					store.mustExec(t, "CREATE TRIGGER broken BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'broken'); END")
				}
				version, err := store.PublishBuiltIn(ctx, folder, "release_new_"+string(rune('a'+index)), start)
				if !begin.CommitOK {
					store.mustExec(t, "DROP TRIGGER broken")
					if !store.folderIsEmpty(t, "artifacts") {
						t.Error("a failed start left files behind")
					}
				}
				want := test.Expected[index].Seq
				if (version != "") != (want != nil) || version != "" && (err != nil || version != begin.BuiltIn.Version) {
					t.Fatalf("start %d: published %q, %v; want %v", index+1, version, err, want)
				}
				if want != nil {
					game, err := store.Game(ctx, ClientGameID)
					if last := game.Releases[len(game.Releases)-1]; err != nil || last.Seq != *want || last.Version != version {
						t.Errorf("start %d: got %+v, %v", index+1, last, err)
					}
				}
				if !store.folderIsEmpty(t, "uploads") {
					t.Error("temporary files were left behind")
				}
			}
			files, err := store.Client(ctx)
			if err != nil {
				t.Fatal(err)
			}
			offered := ""
			if test.Final.Offered != nil {
				offered = *test.Final.Offered
			}
			if files["linux"].Version != offered {
				t.Errorf("offers %q, want %q", files["linux"].Version, offered)
			}
			rows := auditRows(t, store)
			if len(rows) != test.Final.Audit {
				t.Errorf("%d audit entries, want %d", len(rows), test.Final.Audit)
			}
			for _, row := range rows {
				if row.Action != "release_publish" || row.ActorType != "host" || row.Details["game_id"] != ClientGameID || len(row.Details) != 3 {
					t.Errorf("audit entry %+v", row)
				}
			}
		})
	}
}

func TestBuiltInClientForAllSystems(t *testing.T) {
	const app = "miese.gg LAN client.app/Contents/"
	var windows bytes.Buffer
	archive := zip.NewWriter(&windows)
	for _, name := range []string{"miesegg.exe", "WebView2Loader.dll"} {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	files := map[string][]byte{
		"VERSION":      []byte("0.1.0\n"),
		"windows.zip":  windows.Bytes(),
		"linux.tar.gz": tarGz(t, entry{"./miesegg", "program", 0o755, tar.TypeReg}, entry{"./LICENSE.txt", "text", 0o644, tar.TypeReg}),
		"macos.tar.gz": tarGz(t, entry{app, "", 0o755, tar.TypeDir}, entry{app + "Info.plist", "text", 0o644, tar.TypeReg}, entry{app + "MacOS/miesegg", "program", 0o755, tar.TypeReg}),
	}
	writeAll(t, folder, files)
	dir := t.TempDir()
	store := mustOpen(t, dir)
	if version, err := store.PublishBuiltIn(t.Context(), folder, "release_1", start); err != nil || version != "0.1.0" {
		t.Fatal(version, err)
	}

	release, err := store.Release(t.Context(), "release_1")
	if err != nil {
		t.Fatal(err)
	}
	verified, err := manifest.Verify(release.ManifestJSON, release.Signature, store.HubPubkey())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, a := range verified.Artifacts {
		got = append(got, a.OS+" "+a.Arch+" "+a.LaunchPath)
		// The archives stay exactly as they were built.
		content, err := os.ReadFile(store.artifactPath(a.SHA256))
		if err != nil || !bytes.Equal(content, files[a.OS+"."+a.Format]) {
			t.Errorf("%s: other bytes, %v", a.OS, err)
		}
		for _, file := range a.Files {
			if want := strings.Contains(file.Path, "miesegg"); file.Executable != want {
				t.Errorf("%s: executable is %t", file.Path, file.Executable)
			}
		}
	}
	want := []string{"windows x86_64 miesegg.exe", "linux x86_64 miesegg", "macos aarch64 " + app + "MacOS/miesegg", "macos x86_64 " + app + "MacOS/miesegg"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}

	// The key stays the same after a restart.
	pubkey := store.HubPubkey()
	store.Close()
	if again := mustOpen(t, dir).HubPubkey(); again != pubkey || again == mustOpen(t, t.TempDir()).HubPubkey() {
		t.Errorf("key %s after %s", again, pubkey)
	}
}

func TestDamagedBuiltInClients(t *testing.T) {
	good := tarGz(t, entry{"miesegg", "program", 0o755, tar.TypeReg})
	for name, files := range map[string]map[string][]byte{
		"no version":      {"linux.tar.gz": good},
		"no archive":      {"VERSION": []byte("0.1.0")},
		"no program":      {"VERSION": []byte("0.1.0"), "linux.tar.gz": tarGz(t, entry{"other", "x", 0o755, tar.TypeReg})},
		"two programs":    {"VERSION": []byte("0.1.0"), "linux.tar.gz": tarGz(t, entry{"miesegg", "x", 0o755, tar.TypeReg}, entry{"a/miesegg", "x", 0o755, tar.TypeReg})},
		"a link":          {"VERSION": []byte("0.1.0"), "linux.tar.gz": tarGz(t, entry{"miesegg", "x", 0o755, tar.TypeReg}, entry{"link", "", 0o777, tar.TypeSymlink})},
		"dangerous path":  {"VERSION": []byte("0.1.0"), "linux.tar.gz": tarGz(t, entry{"../miesegg", "x", 0o755, tar.TypeReg})},
		"damaged end":     {"VERSION": []byte("0.1.0"), "linux.tar.gz": append(slices.Clone(good[:len(good)-4]), 1, 2, 3, 4)},
		"not a zip":       {"VERSION": []byte("0.1.0"), "windows.zip": []byte("text")},
		"one bad archive": {"VERSION": []byte("0.1.0"), "linux.tar.gz": good, "windows.zip": []byte("text")},
	} {
		folder, store := t.TempDir(), mustOpen(t, t.TempDir())
		writeAll(t, folder, files)
		version, err := store.PublishBuiltIn(t.Context(), folder, "release_1", start)
		if err == nil || version != "" {
			t.Errorf("%s: published %q", name, version)
		}
		if !store.folderIsEmpty(t, "uploads") || !store.folderIsEmpty(t, "artifacts") || len(auditRows(t, store)) != 0 {
			t.Errorf("%s: something was left behind", name)
		}
	}
	store := mustOpen(t, t.TempDir())
	for _, folder := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		if version, err := store.PublishBuiltIn(t.Context(), folder, "release_1", start); err != nil || version != "" {
			t.Errorf("%q: %q, %v", folder, version, err)
		}
	}
}

func TestSharedHubRelease(t *testing.T) {
	var file struct {
		HubPubkey string `json:"hub_pubkey"`
		Release   struct {
			JSON      string `json:"manifest_json"`
			Signature string `json:"manifest_sig"`
		}
	}
	readVectors(t, "client-v1.json", &file)
	verified, err := manifest.Verify(file.Release.JSON, file.Release.Signature, file.HubPubkey)
	if err != nil || verified.GameID != ClientGameID || verified.SignerPubkey != file.HubPubkey {
		t.Errorf("%+v, %v", verified, err)
	}
}
