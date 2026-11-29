package steam

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseTwoLibraries(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "libraryfolders.vdf"))
	if err != nil {
		t.Fatal(err)
	}
	libs, err := ParseLibraryFolders(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Library{{Path: `C:\Program Files (x86)\Steam`}, {Path: `D:\SteamLibrary`, HasKovaaks: true}}
	if !slices.Equal(libs, want) {
		t.Fatalf("got %+v", libs)
	}
}

func TestParseBroken(t *testing.T) {
	for _, src := range []string{`"libraryfolders" {`, `"libraryfolders" { "0" { "path" "C:`, `}`} {
		if _, err := ParseLibraryFolders([]byte(src)); err == nil {
			t.Errorf("%q should fail", src)
		}
	}
}

func TestCandidateOrderAndFind(t *testing.T) {
	root := t.TempDir()
	steamRoot := mkdir(t, root, "Steam")
	second := mkdir(t, root, "Second")
	esc := func(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }
	vdf := `"libraryfolders" { "0" { "path" "` + esc(steamRoot) + `" "apps" { "1" "2" } }
		"1" { "path" "` + esc(second) + `" "apps" { "824270" "5" } } }`
	mkdir(t, steamRoot, "steamapps")
	if err := os.WriteFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"), []byte(vdf), 0o600); err != nil {
		t.Fatal(err)
	}
	env := Env{SteamPaths: []string{filepath.ToSlash(steamRoot)}}
	c := Candidates(env)
	if len(c) != 2 || c[0] != statsIn(second) || c[1] != statsIn(steamRoot) {
		t.Fatalf("order %v", c)
	}
	if _, ok := Find(env); ok {
		t.Fatal("found nothing installed")
	}
	// game installed, no run finished yet
	mkdir(t, filepath.Dir(statsIn(second)))
	if got, ok := Find(env); !ok || got != statsIn(second) {
		t.Fatalf("got %q %v", got, ok)
	}
	// an existing stats folder beats an empty install
	mkdir(t, statsIn(steamRoot))
	if got, _ := Find(env); got != statsIn(steamRoot) {
		t.Fatalf("got %q", got)
	}
}

func TestValidateWalksDown(t *testing.T) {
	root := t.TempDir()
	stats := mkdir(t, statsIn(root))
	if err := os.WriteFile(filepath.Join(stats, "A - Challenge - 2026.01.01-00.00.00 Stats.csv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	game := filepath.Dir(stats)
	for _, picked := range []string{root, game, filepath.Dir(game)} {
		dir, notes, err := Validate(picked)
		if err != nil || dir != stats || !slices.Equal(notes, []string{NoteInside}) {
			t.Errorf("%s: %q %v %v", picked, dir, notes, err)
		}
	}
	dir, notes, err := Validate(stats)
	if err != nil || dir != stats || len(notes) != 0 {
		t.Errorf("itself: %q %v %v", dir, notes, err)
	}
	empty := t.TempDir()
	if _, notes, err := Validate(empty); err != nil || !slices.Equal(notes, []string{NoteEmpty}) {
		t.Errorf("empty: %v %v", notes, err)
	}
	if _, _, err := Validate(filepath.Join(empty, "nope")); err == nil {
		t.Error("missing folder must fail")
	}
}
