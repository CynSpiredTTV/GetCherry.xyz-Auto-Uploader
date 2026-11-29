//go:build !windows

package secret

// New keeps the key in memory only: the app ships for Windows.
func New(string) Store { return &Memory{} }
