package notify

import (
	"bytes"
	"embed"
	"encoding/xml"
	"runtime"
	"unsafe"

	"git.sr.ht/~jackmordaunt/go-toast/v2/wintoast"
	"golang.org/x/sys/windows"
)

//go:embed sounds/*.wav
var files embed.FS

var playSound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

const (
	sndAsync     = 0x0001
	sndNoDefault = 0x0002
	sndMemory    = 0x0004

	appID = "Cherry"
)

type system struct {
	sounds map[string][]byte // kept for the life of the app: PlaySound reads them while it plays
	toasts chan string
	logf   func(string, ...any)
}

// New returns the Windows notifier.
func New(logf func(string, ...any)) Notifier {
	s := &system{sounds: map[string][]byte{}, toasts: make(chan string, 16), logf: logf}
	for _, name := range []string{Sent, Practice, Held, Error} {
		data, err := files.ReadFile("sounds/" + name + ".wav")
		if err != nil {
			logf("sound %s missing: %v", name, err)
			continue
		}
		s.sounds[name] = data
	}
	go s.run()
	return s
}

// Sound plays one of the embedded sounds.
func (s *system) Sound(name string) {
	if data := s.sounds[name]; len(data) > 0 {
		playSound.Call(uintptr(unsafe.Pointer(&data[0])), 0, sndMemory|sndAsync|sndNoDefault)
	}
}

// Toast queues a notification; if Windows is slow the newest is dropped rather than blocking.
func (s *system) Toast(text string) {
	select {
	case s.toasts <- text:
	default:
	}
}

// run shows toasts from one thread. It calls the Windows Runtime directly: wintoast.Push without options
// never starts PowerShell (the library's own Notification.Push would, as a fallback).
func (s *system) run() {
	runtime.LockOSThread()
	registered := false
	for text := range s.toasts {
		if !registered {
			if err := wintoast.SetAppData(wintoast.AppData{AppID: appID}); err != nil {
				s.logf("notifications could not be set up: %v", err)
			}
			registered = true
		}
		var escaped bytes.Buffer
		xml.EscapeText(&escaped, []byte(text))
		doc := `<toast><visual><binding template="ToastGeneric"><text>Cherry</text><text>` + escaped.String() +
			`</text></binding></visual><audio silent="true"/></toast>`
		if err := wintoast.Push(appID, doc); err != nil {
			s.logf("notification not shown: %v", err)
		}
	}
}
