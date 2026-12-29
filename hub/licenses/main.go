// Command licenses writes the licenses of the hub and of everything that is part of it.
//
//	go run ./licenses          writes the file that the hub offers on its start page
//	go run ./licenses check    fails if that file is out of date
package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const target = "internal/api/pages/assets/licenses.txt"

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)`)

func main() {
	if err := run(slices.Contains(os.Args[1:], "check")); err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	text, err := collect()
	if err != nil {
		return err
	}
	if !check {
		return os.WriteFile(target, text, 0o644)
	}
	if current, err := os.ReadFile(target); err != nil || !bytes.Equal(current, text) {
		return errors.New(target + " is out of date; run: make licenses")
	}
	return nil
}

func collect() ([]byte, error) {
	var out bytes.Buffer
	section := func(name string, files ...string) error {
		fmt.Fprintf(&out, "%s\n%s\n%[1]s\n\n", strings.Repeat("=", 80), name)
		for _, file := range files {
			text, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			clean := strings.ReplaceAll(string(text), "\r\n", "\n")
			fmt.Fprintf(&out, "%s\n\n", strings.TrimSpace(clean))
		}
		return nil
	}
	out.WriteString("The miese.gg LAN hub is free software under the GNU Affero General Public License, version 3 or later.\n" +
		"It contains software by others, whose licenses follow after its own.\n\n")
	if err := section("miese.gg LAN hub", "../LICENSE"); err != nil {
		return nil, err
	}
	if err := section("JetBrains Mono, https://github.com/JetBrains/JetBrainsMono", "internal/api/pages/assets/JetBrainsMono-OFL.txt"); err != nil {
		return nil, err
	}
	modules, err := modules()
	if err != nil {
		return nil, err
	}
	for _, module := range modules {
		name, folder, _ := strings.Cut(module, "\t")
		files, err := filesIn(folder)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("%s has no license file", name)
		}
		if strings.HasPrefix(name, "golang.org/x/text ") {
			name += ", and the Go standard library, which has the same license"
		}
		if err := section(name, files...); err != nil {
			return nil, err
		}
	}
	return append(bytes.TrimSpace(out.Bytes()), '\n'), nil
}

// modules lists the name and folder of all modules in the Linux program, which runs in Docker.
func modules() ([]string, error) {
	command := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
	command.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	command.Stderr = os.Stderr
	list, err := command.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(list)), "\n")
	slices.Sort(lines)
	return slices.Compact(lines), nil
}

func filesIn(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && licenseFile.MatchString(entry.Name()) {
			files = append(files, filepath.Join(folder, entry.Name()))
		}
	}
	return files, nil
}
