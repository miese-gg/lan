// Package builtin reads the client that is shipped with the hub.
//
// Its folder contains a file named VERSION, and windows.zip, linux.tar.gz, macos.tar.gz, or only
// some of them.
package builtin

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Archive is the client for one system.
type Archive struct {
	OS     string
	Archs  []string
	Format string
	MIME   string
}

// Archives lists what a folder may contain. The macOS client runs on both kinds of processors.
var Archives = []Archive{
	{"windows", []string{"x86_64"}, "zip", "application/zip"},
	{"linux", []string{"x86_64"}, "tar.gz", "application/gzip"},
	{"macos", []string{"aarch64", "x86_64"}, "tar.gz", "application/gzip"},
}

// Name is the archive's file name in the folder.
func (a Archive) Name() string { return a.OS + "." + a.Format }

// File describes a file in an archive the way a manifest does.
type File struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	Executable bool   `json:"executable"`
}

// Version returns the version in a folder, or "" if there is no client.
func Version(folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	// The folder is empty in an image that was built without clients.
	if entries, err := os.ReadDir(folder); errors.Is(err, fs.ErrNotExist) || err == nil && len(entries) == 0 {
		return "", nil
	}
	content, err := os.ReadFile(filepath.Join(folder, "VERSION"))
	return strings.TrimSpace(string(content)), err
}

// Files reads a whole archive and returns its files and the path of the program.
func (a Archive) Files(name string) (files []File, program string, err error) {
	add := func(name string, mode fs.FileMode, content io.Reader) error {
		if mode.IsDir() {
			return nil
		}
		if !mode.IsRegular() {
			return fmt.Errorf("%s is not a file", name)
		}
		hash := sha256.New()
		size, err := io.Copy(hash, content)
		if err != nil {
			return err
		}
		file := File{strings.TrimPrefix(name, "./"), size, hex.EncodeToString(hash.Sum(nil)), mode&0o111 != 0}
		if base := path.Base(file.Path); base == "miesegg" || base == "miesegg.exe" {
			if program != "" {
				return errors.New("there are several programs")
			}
			program, file.Executable = file.Path, true
		}
		files = append(files, file)
		return nil
	}
	if a.Format == "zip" {
		err = readZip(name, add)
	} else {
		err = readTar(name, add)
	}
	if err == nil && program == "" {
		err = errors.New("there is no program")
	}
	return files, program, err
}

type adder func(name string, mode fs.FileMode, content io.Reader) error

func readZip(name string, add adder) error {
	archive, err := zip.OpenReader(name)
	if err != nil {
		return err
	}
	defer archive.Close()
	for _, entry := range archive.File {
		content, err := entry.Open()
		if err != nil {
			return err
		}
		err = add(entry.Name, entry.Mode(), content)
		if err := errors.Join(err, content.Close()); err != nil {
			return err
		}
	}
	return nil
}

func readTar(name string, add adder) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	archive := tar.NewReader(unzipped)
	for {
		entry, err := archive.Next()
		if errors.Is(err, io.EOF) {
			// Reads the rest, so that a damaged end is noticed too.
			_, err := io.Copy(io.Discard, unzipped)
			return err
		}
		if err != nil {
			return err
		}
		if err := add(entry.Name, entry.FileInfo().Mode(), archive); err != nil {
			return err
		}
	}
}
