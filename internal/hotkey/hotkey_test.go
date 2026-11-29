package hotkey

import (
	"errors"
	"runtime"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"alt+ctrl+c": "Ctrl+Alt+C", "Ctrl+Shift+F12": "Ctrl+Shift+F12", "Win+Numpad5": "Win+Numpad5", "Ctrl+pageup": "Ctrl+PageUp"} {
		c, err := Parse(in)
		if err != nil || c.String() != want {
			t.Errorf("%s: %v %v", in, c, err)
		}
	}
	for _, in := range []string{"", "C", "Ctrl+Alt", "Ctrl+A+B", "Ctrl+F99", "Ctrl+§"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

// Registers a combination nobody uses, then checks that a second holder is told it is taken.
func TestRegisterAndTaken(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	c, _ := Parse("Ctrl+Alt+Shift+F23")
	first, second := New(), New()
	if err := first.Register(c, func() {}); err != nil {
		t.Skip("combination already taken on this PC")
	}
	if err := second.Register(c, func() {}); !errors.Is(err, ErrTaken) {
		t.Error("want ErrTaken, got", err)
	}
	first.Unregister()
	if err := second.Register(c, func() {}); err != nil {
		t.Error("should be free again:", err)
	}
	second.Unregister()
}
