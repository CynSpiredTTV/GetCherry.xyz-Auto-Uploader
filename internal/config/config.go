// Package config loads and saves config.json. The app key is never in it.
package config

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultServer is the live site.
const DefaultServer = "https://getcherry.xyz"

// Send modes.
const (
	ModeAuto   = "auto"
	ModeHotkey = "hotkey"
)

// ScenarioCache is the list from the last good /state, used when Cherry can't be reached.
type ScenarioCache struct {
	Bench string    `json:"bench"`
	Label string    `json:"label"`
	Names []string  `json:"names"`
	At    time.Time `json:"at"`
}

// Window is the remembered position and size.
type Window struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Config is everything remembered between starts.
type Config struct {
	Version        int            `json:"version"`
	Server         string         `json:"server"`
	StatsDir       string         `json:"stats_dir"`
	StatsDirManual bool           `json:"stats_dir_manual"`
	SetupDone      bool           `json:"setup_done"`
	Mode           string         `json:"mode"`
	Hotkey         string         `json:"hotkey"`
	Sound          bool           `json:"sound"`
	Toasts         bool           `json:"toasts"`
	Autostart      bool           `json:"autostart"`
	ScenarioCache  *ScenarioCache `json:"scenario_cache,omitempty"`
	Window         *Window        `json:"window,omitempty"`
}

// Default is a fresh configuration.
func Default() Config {
	return Config{Version: 1, Server: DefaultServer, Mode: ModeAuto, Hotkey: "Ctrl+Alt+C", Sound: true, Toasts: true}
}

// Dir is %APPDATA%\Cherry. CHERRY_DATA_DIR moves it, which keeps a test copy apart from the real one.
func Dir() (string, error) {
	if d := os.Getenv("CHERRY_DATA_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Cherry"), nil
}

// Load reads the file. A corrupt one is renamed to .bad and the defaults are returned with the reason.
func Load(path string) (Config, error) {
	c := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		os.Rename(path, path+".bad")
		return Default(), err
	}
	if c.Server == "" {
		c.Server = DefaultServer
	}
	if c.Mode != ModeHotkey {
		c.Mode = ModeAuto
	}
	if c.Hotkey == "" {
		c.Hotkey = "Ctrl+Alt+C"
	}
	return c, nil
}

// Save writes atomically: a temp file, then a rename over the old one.
func Save(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// CheckServer validates a server address and returns it without a trailing slash. https is required, except for
// this PC (local development), or any address when the app was started with --dev.
func CheckServer(raw string, dev bool) (string, error) {
	bad := errors.New("Enter an address like https://getcherry.xyz.")
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || u.Hostname() == "" {
		return "", bad
	}
	switch u.Scheme {
	case "https":
	case "http":
		host, port, err := net.SplitHostPort(u.Host)
		local := err == nil && port != "" && (host == "localhost" || host == "127.0.0.1")
		if !dev && !local {
			return "", errors.New("The address must start with https://.")
		}
	default:
		return "", bad
	}
	return u.Scheme + "://" + u.Host, nil
}
