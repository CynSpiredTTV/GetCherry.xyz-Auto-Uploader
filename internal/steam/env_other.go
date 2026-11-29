//go:build !windows

package steam

// SystemEnv has nothing to look at outside Windows.
func SystemEnv() Env { return Env{} }
