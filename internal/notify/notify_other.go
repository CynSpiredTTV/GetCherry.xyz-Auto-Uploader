//go:build !windows

package notify

type silent struct{}

func (silent) Sound(string) {}
func (silent) Toast(string) {}

// New does nothing outside Windows.
func New(func(string, ...any)) Notifier { return silent{} }
