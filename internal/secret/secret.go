// Package secret keeps the app key.
package secret

import (
	"errors"
	"regexp"
	"sync"
)

// ErrNone means no key is saved.
var ErrNone = errors.New("no key saved")

var keyRe = regexp.MustCompile(`^ck_[A-Za-z0-9]{32}$`)

// ValidKey reports whether s looks like an app key.
func ValidKey(s string) bool { return keyRe.MatchString(s) }

// Store holds one key and the username it belongs to.
type Store interface {
	Get() (key, user string, err error)
	Set(key, user string) error
	Delete() error
}

// Memory is a Store that forgets on exit, for tests.
type Memory struct {
	mu        sync.Mutex
	key, user string
}

// Get returns the saved key.
func (m *Memory) Get() (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key == "" {
		return "", "", ErrNone
	}
	return m.key, m.user, nil
}

// Set saves a key.
func (m *Memory) Set(key, user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key, m.user = key, user
	return nil
}

// Delete forgets the key.
func (m *Memory) Delete() error { return m.Set("", "") }
