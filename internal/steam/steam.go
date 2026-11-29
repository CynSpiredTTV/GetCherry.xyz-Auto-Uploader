// Package steam finds KovaaK's stats folder. It only reads.
package steam

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// AppID is KovaaK's on Steam.
const AppID = "824270"

// Library is one entry of libraryfolders.vdf.
type Library struct {
	Path       string
	HasKovaaks bool
}

type token struct {
	text   string
	quoted bool
}

// tokenize splits Valve KeyValues text into quoted strings and braces.
func tokenize(src string) ([]token, error) {
	var out []token
	for i := 0; i < len(src); i++ {
		switch c := src[i]; {
		case c == '{' || c == '}':
			out = append(out, token{text: string(c)})
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '"':
			var b strings.Builder
			closed := false
			for i++; i < len(src); i++ {
				if src[i] == '\\' && i+1 < len(src) {
					i++
					switch src[i] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(src[i])
					}
					continue
				}
				if src[i] == '"' {
					closed = true
					break
				}
				b.WriteByte(src[i])
			}
			if !closed {
				return nil, errors.New("unterminated string")
			}
			out = append(out, token{text: b.String(), quoted: true})
		}
	}
	return out, nil
}

// ParseLibraryFolders reads the text of libraryfolders.vdf.
func ParseLibraryFolders(data []byte) ([]Library, error) {
	toks, err := tokenize(string(data))
	if err != nil {
		return nil, err
	}
	var libs []Library
	var stack []string // keys of the open blocks
	var cur Library
	key, haveKey := "", false
	for _, t := range toks {
		switch {
		case !t.quoted && t.text == "{":
			if !haveKey {
				return nil, errors.New("block without a name")
			}
			stack = append(stack, strings.ToLower(key))
			haveKey = false
			if len(stack) == 2 {
				cur = Library{}
			}
		case !t.quoted && t.text == "}":
			if len(stack) == 0 {
				return nil, errors.New("unbalanced braces")
			}
			if len(stack) == 2 && cur.Path != "" {
				libs = append(libs, cur)
			}
			stack = stack[:len(stack)-1]
			haveKey = false
		case !haveKey:
			key, haveKey = t.text, true
			if len(stack) == 3 && stack[2] == "apps" && key == AppID {
				cur.HasKovaaks = true
			}
		default:
			if len(stack) == 2 && strings.EqualFold(key, "path") {
				cur.Path = t.text
			}
			haveKey = false
		}
	}
	if len(stack) != 0 {
		return nil, errors.New("unbalanced braces")
	}
	return libs, nil
}

// Env is what detection looks at, so tests can supply their own.
type Env struct {
	SteamPaths []string // from the registry
	Drives     []string // fixed drive roots, such as `C:\`
	Common     []string // usual install folders
}

func statsIn(library string) string {
	return filepath.Join(library, "steamapps", "common", "FPSAimTrainer", "FPSAimTrainer", "stats")
}

// Candidates lists the stats folders to try, best first, each once.
func Candidates(env Env) []string {
	var out []string
	seen := map[string]bool{}
	add := func(library string) {
		if library == "" {
			return
		}
		p := statsIn(filepath.Clean(filepath.FromSlash(library)))
		if !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	for _, steamPath := range env.SteamPaths {
		root := filepath.Clean(filepath.FromSlash(steamPath))
		data, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			add(root)
			continue
		}
		libs, err := ParseLibraryFolders(data)
		if err != nil {
			add(root)
			continue
		}
		for _, l := range libs { // the library that says it holds KovaaK's first
			if l.HasKovaaks {
				add(l.Path)
			}
		}
		for _, l := range libs {
			add(l.Path)
		}
		add(root)
	}
	for _, c := range env.Common {
		add(c)
	}
	for _, d := range env.Drives {
		add(filepath.Join(d, "SteamLibrary"))
		add(filepath.Join(d, "Steam"))
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// Find returns the first stats folder that exists. Failing that, the stats path inside an installed game that
// has not finished a run yet.
func Find(env Env) (string, bool) {
	c := Candidates(env)
	for _, p := range c {
		if isDir(p) {
			return p, true
		}
	}
	for _, p := range c {
		if isDir(filepath.Dir(p)) {
			return p, true
		}
	}
	return "", false
}

// Notes shown after a folder is picked by hand.
const (
	NoteInside = "Using the stats folder inside it."
	NoteEmpty  = "No KovaaK's runs in this folder yet. If you have played before, this is probably the wrong folder."
)

// Validate checks a folder the user picked, walking down into it when they picked the game folder or a parent.
func Validate(picked string) (dir string, notes []string, err error) {
	dir = filepath.Clean(picked)
	for _, sub := range [][]string{
		{"FPSAimTrainer", "stats"},
		{"stats"},
		{"steamapps", "common", "FPSAimTrainer", "FPSAimTrainer", "stats"},
	} {
		p := filepath.Join(append([]string{dir}, sub...)...)
		if isDir(p) {
			dir = p
			notes = append(notes, NoteInside)
			break
		}
	}
	f, err := os.Open(dir)
	if err != nil {
		return "", nil, errors.New("That folder can't be opened. Pick another one.")
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.IsDir() {
		return "", nil, errors.New("That is not a folder. Pick another one.")
	}
	names, err := f.Readdirnames(-1)
	if err != nil {
		return "", nil, errors.New("That folder can't be read. Pick another one.")
	}
	for _, n := range names {
		if strings.HasSuffix(n, " Stats.csv") {
			return dir, notes, nil
		}
	}
	return dir, append(notes, NoteEmpty), nil
}
