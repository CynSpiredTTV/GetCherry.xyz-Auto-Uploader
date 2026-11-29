//go:build !windows

// Package autostart sets "Start with Windows" for the current user.
package autostart

// Set does nothing outside Windows.
func Set(bool, string) error { return nil }
