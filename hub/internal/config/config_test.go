package config

import (
	"strings"
	"testing"
)

func load(env map[string]string) (Config, error) {
	return Load(func(name string) string { return env[name] })
}

func TestDefaults(t *testing.T) {
	got, err := load(map[string]string{"MIESE_PUBLIC_URL": "http://lanbox.local:8080/"})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		PublicURL: "http://lanbox.local:8080",
		MumbleURL: "lanbox.local:64738",
		Listen:    ":8080",
		DataDir:   "data/hub",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestExplicitSettings(t *testing.T) {
	got, err := load(map[string]string{
		"MIESE_PUBLIC_URL": "https://hub.example",
		"MIESE_MUMBLE_URL": "voice.example:1234",
		"MIESE_LISTEN":     "127.0.0.1:9000",
		"MIESE_DATA_DIR":   "/srv/hub",
		"MIESE_CLIENT_DIR": "/client",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{"https://hub.example", "voice.example:1234", "127.0.0.1:9000", "/srv/hub", "/client"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestInvalidSettings(t *testing.T) {
	const good = "http://lanbox.local:8080"
	for name, env := range map[string]map[string]string{
		"missing URL":      {},
		"no scheme":        {"MIESE_PUBLIC_URL": "lanbox.local:8080"},
		"wrong scheme":     {"MIESE_PUBLIC_URL": "ftp://lanbox.local"},
		"no host":          {"MIESE_PUBLIC_URL": "http://:8080"},
		"empty port":       {"MIESE_PUBLIC_URL": "http://lanbox.local:"},
		"large port":       {"MIESE_PUBLIC_URL": "http://lanbox.local:70000"},
		"default port":     {"MIESE_PUBLIC_URL": "http://lanbox.local:80"},
		"uppercase host":   {"MIESE_PUBLIC_URL": "http://LanBox.local:8080"},
		"path":             {"MIESE_PUBLIC_URL": good + "/hub"},
		"query":            {"MIESE_PUBLIC_URL": good + "?a=b"},
		"empty query":      {"MIESE_PUBLIC_URL": good + "?"},
		"user":             {"MIESE_PUBLIC_URL": "http://me@lanbox.local"},
		"voice scheme":     {"MIESE_PUBLIC_URL": good, "MIESE_MUMBLE_URL": "mumble://lanbox.local:64738"},
		"voice port":       {"MIESE_PUBLIC_URL": good, "MIESE_MUMBLE_URL": "lanbox.local"},
		"voice empty host": {"MIESE_PUBLIC_URL": good, "MIESE_MUMBLE_URL": ":64738"},
	} {
		t.Run(name, func(t *testing.T) {
			if cfg, err := load(env); err == nil {
				t.Errorf("accepted: %+v", cfg)
			} else if !strings.HasPrefix(err.Error(), "MIESE_") {
				t.Errorf("error does not name the setting: %v", err)
			}
		})
	}
}
