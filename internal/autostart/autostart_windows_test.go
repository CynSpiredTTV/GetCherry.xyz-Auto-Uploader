package autostart

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Uses a throwaway key, never the real Run key.
func TestSetAndRemove(t *testing.T) {
	const key = `Software\CherryAppTest`
	old := RunKey
	RunKey = key
	defer func() {
		RunKey = old
		registry.DeleteKey(registry.CURRENT_USER, key)
	}()

	read := func() (string, error) {
		k, err := registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
		if err != nil {
			return "", err
		}
		defer k.Close()
		v, _, err := k.GetStringValue("Cherry")
		return v, err
	}
	if err := Set(true, `C:\a b\Cherry.exe`); err != nil {
		t.Fatal(err)
	}
	if v, err := read(); err != nil || v != `"C:\a b\Cherry.exe" --minimized` {
		t.Fatal(v, err)
	}
	if err := Set(false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := read(); err == nil {
		t.Fatal("value still there")
	}
	if err := Set(false, ""); err != nil {
		t.Fatal("removing twice is fine:", err)
	}
}
