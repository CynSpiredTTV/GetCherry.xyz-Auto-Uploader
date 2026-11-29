package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripAndCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	c, err := Load(path)
	if err != nil || c.Server != DefaultServer || !c.Sound || !c.Toasts || c.Autostart {
		t.Fatal(c, err)
	}
	c.Mode, c.StatsDir = ModeHotkey, `D:\x`
	c.Sound = false
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path)
	if err != nil || r.Mode != ModeHotkey || r.StatsDir != `D:\x` || r.Sound {
		t.Fatal(r, err)
	}
	os.WriteFile(path, []byte("nope"), 0o600)
	r, err = Load(path)
	if err == nil || r.Server != DefaultServer {
		t.Fatal("corrupt file should give defaults")
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Error("not renamed")
	}
}

func TestCheckServer(t *testing.T) {
	good := map[string]string{
		"https://getcherry.xyz/": "https://getcherry.xyz",
		"http://localhost:3110":  "http://localhost:3110",
		"http://127.0.0.1:3110":  "http://127.0.0.1:3110",
	}
	for in, want := range good {
		if got, err := CheckServer(in, false); err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "getcherry.xyz", "http://getcherry.xyz", "http://192.168.0.5:3110", "http://localhost",
		"http://localhost.evil.com:80", "https://a@b.com", "https://x.com/path", "https://x.com?q=1", "ftp://x.com"} {
		if got, err := CheckServer(in, false); err == nil {
			t.Errorf("%s accepted as %q", in, got)
		}
	}
	if _, err := CheckServer("http://192.168.0.5:3110", true); err != nil {
		t.Error("--dev allows the LAN", err)
	}
}
