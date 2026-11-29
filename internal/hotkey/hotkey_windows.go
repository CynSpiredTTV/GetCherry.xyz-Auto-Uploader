package hotkey

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	registerHotKey   = user32.NewProc("RegisterHotKey")
	unregisterHotKey = user32.NewProc("UnregisterHotKey")
	getMessage       = user32.NewProc("GetMessageW")
	peekMessage      = user32.NewProc("PeekMessageW")
	postThreadMsg    = user32.NewProc("PostThreadMessageW")
)

const (
	wmQuit      = 0x0012
	wmHotkey    = 0x0312
	modNoRepeat = 0x4000
)

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
}

type system struct {
	mu     sync.Mutex
	thread uint32
	done   chan struct{}
}

// New returns the Windows registrar.
func New() Registrar { return &system{} }

// Register runs a message loop on its own thread, which is where Windows delivers the hotkey.
func (s *system) Register(c Combo, pressed func()) error {
	s.Unregister()
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make(chan uint32, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
		defer close(done)
		var m msg
		peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // make sure the thread has a message queue
		if ok, _, _ := registerHotKey.Call(0, 1, uintptr(c.Mods|modNoRepeat), uintptr(c.Key)); ok == 0 {
			result <- 0
			return
		}
		defer unregisterHotKey.Call(0, 1)
		result <- windows.GetCurrentThreadId()
		for {
			r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			if m.message == wmHotkey {
				go pressed()
			}
		}
	}()
	id := <-result
	if id == 0 {
		<-done
		return ErrTaken
	}
	s.thread, s.done = id, done
	return nil
}

// Unregister releases the shortcut, if one is held.
func (s *system) Unregister() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.thread == 0 {
		return
	}
	postThreadMsg.Call(uintptr(s.thread), wmQuit, 0, 0)
	<-s.done
	s.thread = 0
}
