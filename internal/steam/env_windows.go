package steam

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

// SystemEnv reads where Steam is on this PC. It needs no admin rights.
func SystemEnv() Env {
	env := Env{Common: []string{`C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`}}
	p := regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	if p == "" {
		p = regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath")
	}
	if p != "" {
		env.SteamPaths = []string{p}
	}
	for c := 'C'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		ptr, err := windows.UTF16PtrFromString(root)
		if err == nil && windows.GetDriveType(ptr) == windows.DRIVE_FIXED {
			env.Drives = append(env.Drives, root)
		}
	}
	return env
}
