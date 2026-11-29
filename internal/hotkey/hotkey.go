// Package hotkey registers one global shortcut with RegisterHotKey. It is not a keyboard hook: the app never
// sees any other keystroke.
package hotkey

import (
	"errors"
	"strconv"
	"strings"
)

// Modifier bits, as RegisterHotKey takes them.
const (
	ModAlt   = 0x1
	ModCtrl  = 0x2
	ModShift = 0x4
	ModWin   = 0x8
)

// ErrTaken means another program already has the combination.
var ErrTaken = errors.New("That shortcut is already used by another program. Pick another one.")

// Combo is a parsed shortcut.
type Combo struct {
	Mods uint32
	Key  uint32 // Windows virtual key code
	name string
}

// String is the shortcut in a fixed order, such as "Ctrl+Alt+C".
func (c Combo) String() string {
	var parts []string
	for _, m := range []struct {
		bit  uint32
		name string
	}{{ModCtrl, "Ctrl"}, {ModAlt, "Alt"}, {ModShift, "Shift"}, {ModWin, "Win"}} {
		if c.Mods&m.bit != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, c.name), "+")
}

var named = map[string]struct {
	code uint32
	name string
}{
	"space": {0x20, "Space"}, "pageup": {0x21, "PageUp"}, "pagedown": {0x22, "PageDown"}, "end": {0x23, "End"},
	"home": {0x24, "Home"}, "left": {0x25, "Left"}, "up": {0x26, "Up"}, "right": {0x27, "Right"},
	"down": {0x28, "Down"}, "insert": {0x2D, "Insert"}, "delete": {0x2E, "Delete"},
}

// Parse reads "modifiers plus one key". At least one modifier is required.
func Parse(s string) (Combo, error) {
	invalid := errors.New("Use Ctrl, Alt, Shift or Win together with one key.")
	var c Combo
	for _, part := range strings.Split(s, "+") {
		p := strings.ToLower(strings.TrimSpace(part))
		var mod uint32
		switch p {
		case "ctrl", "control":
			mod = ModCtrl
		case "alt":
			mod = ModAlt
		case "shift":
			mod = ModShift
		case "win", "meta":
			mod = ModWin
		}
		if mod != 0 {
			c.Mods |= mod
			continue
		}
		if c.Key != 0 || p == "" {
			return Combo{}, invalid
		}
		switch {
		case len(p) == 1 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= '0' && p[0] <= '9'):
			c.name = strings.ToUpper(p)
			c.Key = uint32(c.name[0])
		case named[p].code != 0:
			c.Key, c.name = named[p].code, named[p].name
		case strings.HasPrefix(p, "numpad") && len(p) == 7 && p[6] >= '0' && p[6] <= '9':
			c.Key, c.name = 0x60+uint32(p[6]-'0'), "Numpad"+p[6:]
		case p[0] == 'f':
			n, err := strconv.Atoi(p[1:])
			if err != nil || n < 1 || n > 24 {
				return Combo{}, invalid
			}
			c.Key, c.name = 0x70+uint32(n-1), "F"+strconv.Itoa(n)
		default:
			return Combo{}, invalid
		}
	}
	if c.Mods == 0 || c.Key == 0 {
		return Combo{}, invalid
	}
	return c, nil
}

// Registrar holds the app's one shortcut.
type Registrar interface {
	// Register replaces any earlier shortcut. pressed is called on its own goroutine.
	Register(c Combo, pressed func()) error
	Unregister()
}
