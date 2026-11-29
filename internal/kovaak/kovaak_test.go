package kovaak

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func london(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

const file = "Smoothsphere Viscose - Challenge - 2026.11.29-21.04.11 Stats.csv"
const body = "Kills:,0\nScore:,3412.584\nScenario:,Smoothsphere Viscose\nHash:,abc\n"

func TestNormalFile(t *testing.T) {
	r, err := Parse(file, []byte(body), london(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Scenario != "Smoothsphere Viscose" || r.Score != 3412.584 {
		t.Fatalf("got %+v", r)
	}
	if r.ExtID != "Smoothsphere Viscose|2026.11.29-21.04.11" {
		t.Fatalf("ext_id %q", r.ExtID)
	}
	if r.PlayedAt != "2026-11-29T21:04:11Z" {
		t.Fatalf("played_at %q", r.PlayedAt)
	}
}

func TestSummerTimeOffset(t *testing.T) {
	r, err := Parse("A - Challenge - 2026.07.01-21.04.11 Stats.csv", []byte(body), london(t))
	if err != nil || r.PlayedAt != "2026-07-01T21:04:11+01:00" {
		t.Fatalf("got %q %v", r.PlayedAt, err)
	}
}

func TestVariants(t *testing.T) {
	loc := london(t)
	cases := []struct{ label, name, data, scenario string }{
		{"dash in name", "Air - Hard - Challenge - 2026.11.29-21.04.11 Stats.csv", "Score:,1.5\n", "Air - Hard"},
		{"crlf", file, "Score:,1.5\r\nScenario:,Smoothsphere Viscose\r\n", "Smoothsphere Viscose"},
		{"bom", file, "\xEF\xBB\xBFScore:,1.5\nScenario:,Smoothsphere Viscose\n", "Smoothsphere Viscose"},
		{"no scenario line", file, "Score:,1.5\n", "Smoothsphere Viscose"},
		{"comma in name", file, "Score:,1.5\nScenario:,Pop, Click,,\n", "Pop, Click"},
		{"body wins over filename", file, "Score:,1.5\nScenario:,Other\n", "Other"},
	}
	for _, c := range cases {
		r, err := Parse(c.name, []byte(c.data), loc)
		if err != nil || r.Scenario != c.scenario || r.Score != 1.5 {
			t.Errorf("%s: got %q %v %v", c.label, r.Scenario, r.Score, err)
		}
	}
}

func TestIncomplete(t *testing.T) {
	for _, data := range []string{"", "Kills:,0\n", "Score:,34", "Score:,3412.5\nScenario:,Smoo"} {
		if _, err := Parse(file, []byte(data), london(t)); !errors.Is(err, ErrIncomplete) {
			t.Errorf("%q: want ErrIncomplete, got %v", data, err)
		}
	}
}

func TestBadScoreAndLongName(t *testing.T) {
	r, err := Parse(file, []byte("Score:,abc\n"), london(t))
	if err != nil || r.Score != 0 {
		t.Fatalf("got %v %v", r.Score, err)
	}
	long := strings.Repeat("x", 190)
	if _, err := Parse(file, []byte("Score:,1\nScenario:,"+long+"\n"), london(t)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("want ErrTooLong, got %v", err)
	}
}

func TestNonChallengeName(t *testing.T) {
	for _, name := range []string{"notes.txt", "A - Freeplay - 2026.11.29-21.04.11 Stats.csv", "A - Challenge - 2026.11.29 Stats.csv"} {
		if _, ok := ParseName(name); ok {
			t.Errorf("%s should not match", name)
		}
	}
}

func TestReadRetriesUntilWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), file)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		os.WriteFile(path, []byte(body), 0o600)
	}()
	r, err := Read(path, london(t), 20, 20*time.Millisecond)
	if err != nil || r.Score != 3412.584 {
		t.Fatalf("got %v %v", r.Score, err)
	}
}

// The real files copied from this PC must all parse.
func TestRealFiles(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "kovaak")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("no sample files")
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "synthetic-") {
			continue
		}
		r, err := Read(filepath.Join(dir, e.Name()), london(t), 0, 0)
		if err != nil || r.Score <= 0 || r.Scenario == "" {
			t.Errorf("%s: %+v %v", e.Name(), r, err)
		}
	}
}
