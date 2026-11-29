package secret

import (
	"errors"

	"github.com/danieljoos/wincred"
)

type credential struct{ target string }

// New keeps the key in Windows Credential Manager, encrypted for this Windows user.
func New(target string) Store { return credential{target} }

func (c credential) Get() (string, string, error) {
	g, err := wincred.GetGenericCredential(c.target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", "", ErrNone
	}
	if err != nil {
		return "", "", err
	}
	return string(g.CredentialBlob), g.UserName, nil
}

func (c credential) Set(key, user string) error {
	g := wincred.NewGenericCredential(c.target)
	g.CredentialBlob = []byte(key)
	g.UserName = user
	g.Persist = wincred.PersistLocalMachine
	return g.Write()
}

func (c credential) Delete() error {
	g, err := wincred.GetGenericCredential(c.target)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return g.Delete()
}
