//go:build !windows

package hotkey

type none struct{}

func (none) Register(Combo, func()) error { return nil }
func (none) Unregister()                  {}

// New does nothing outside Windows.
func New() Registrar { return none{} }
