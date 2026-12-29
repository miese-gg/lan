// Package config reads the hub settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

type Config struct {
	// PublicURL is the exact origin clients use, such as http://lanbox.local:8080. Signed
	// requests contain it, so it must match what clients see. It has no trailing slash.
	PublicURL string
	// MumbleURL is the voice server's host and port.
	MumbleURL string
	// Listen is the local address the hub accepts connections on.
	Listen string
	// DataDir holds the database and game files.
	DataDir string
	// ClientDir holds the client that the hub distributes. Empty or missing means none.
	ClientDir string
}

// Load reads the settings through getenv and reports the first invalid one.
func Load(getenv func(string) string) (Config, error) {
	withDefault := func(name, value string) string {
		if set := getenv(name); set != "" {
			return set
		}
		return value
	}
	origin, err := parseOrigin(getenv("MIESE_PUBLIC_URL"))
	if err != nil {
		return Config{}, fmt.Errorf("MIESE_PUBLIC_URL: %w", err)
	}
	cfg := Config{
		PublicURL: origin.Scheme + "://" + origin.Host,
		MumbleURL: withDefault("MIESE_MUMBLE_URL", net.JoinHostPort(origin.Hostname(), "64738")),
		Listen:    withDefault("MIESE_LISTEN", ":8080"),
		DataDir:   withDefault("MIESE_DATA_DIR", "data/hub"),
		ClientDir: getenv("MIESE_CLIENT_DIR"),
	}
	host, port, err := net.SplitHostPort(cfg.MumbleURL)
	if err != nil || host == "" || !validPort(port) || strings.ContainsAny(host, "/ \t") {
		return Config{}, errors.New("MIESE_MUMBLE_URL: expected host:port without a scheme")
	}
	return cfg, nil
}

func parseOrigin(value string) (*url.URL, error) {
	if value == "" {
		return nil, errors.New("must be set, for example http://lanbox.local:8080")
	}
	origin, err := url.Parse(strings.TrimSuffix(value, "/"))
	if err != nil {
		return nil, errors.New("not a valid URL")
	}
	if origin.Scheme != "http" && origin.Scheme != "https" {
		return nil, errors.New("must start with http:// or https://")
	}
	if origin.Hostname() == "" || strings.HasSuffix(origin.Host, ":") {
		return nil, errors.New("host or port is missing")
	}
	if port := origin.Port(); port != "" && !validPort(port) {
		return nil, errors.New("port must be between 1 and 65535")
	}
	// Browsers and clients send the short lowercase form, which must match exactly.
	if origin.Host != strings.ToLower(origin.Host) {
		return nil, errors.New("host must be lowercase")
	}
	if (origin.Scheme == "http" && origin.Port() == "80") || (origin.Scheme == "https" && origin.Port() == "443") {
		return nil, errors.New("leave out the default port")
	}
	if *origin != (url.URL{Scheme: origin.Scheme, Host: origin.Host}) {
		return nil, errors.New("must contain only scheme, host, and port")
	}
	return origin, nil
}

func validPort(value string) bool {
	port, err := strconv.ParseUint(value, 10, 16)
	return err == nil && port > 0
}
