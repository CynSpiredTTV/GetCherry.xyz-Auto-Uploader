package queue

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"cherry-app/internal/api"
)

func entry(id string, played time.Time) Entry {
	return Entry{ExtID: id, Body: api.RunBody{ExtID: id, Score: 1.5, PlayedAt: played.Format(time.RFC3339), Day: "auto"}, NextAt: played, AddedAt: played}
}

func TestPersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	now := time.Now().Truncate(time.Second)
	q, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	q.Add(entry("a", now))
	q.Add(entry("b", now))
	q.Add(entry("a", now)) // replaced, not doubled
	q.Failed("b", "Offline", now)

	r, err := Load(path)
	if err != nil || r.Len() != 2 {
		t.Fatal(r.Len(), err)
	}
	b := r.Get("b")
	if b.Attempts != 1 || b.LastError != "Offline" || !b.NextAt.Equal(now.Add(5*time.Second)) || b.Body != q.Get("b").Body {
		t.Fatalf("%+v", b)
	}
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Error("temp file left behind")
	}
}

func TestBackoffAndReset(t *testing.T) {
	for n, want := range map[int]time.Duration{1: 5 * time.Second, 2: 30 * time.Second, 3: 2 * time.Minute, 9: 2 * time.Minute} {
		if got := Backoff(n); got != want {
			t.Errorf("%d: %v", n, got)
		}
	}
	q, _ := Load(filepath.Join(t.TempDir(), "queue.json"))
	now := time.Now()
	q.Add(entry("a", now))
	q.Failed("a", "x", now)
	if q.Due(now) != nil {
		t.Fatal("not due yet")
	}
	q.ResetAll(now)
	if q.Due(now) == nil || q.Get("a").Attempts != 1 {
		t.Fatal("should be due, attempts kept")
	}
}

func TestExpiry(t *testing.T) {
	q, _ := Load(filepath.Join(t.TempDir(), "queue.json"))
	now := time.Now()
	q.Add(entry("old", now.Add(-MaxAge-time.Minute)))
	q.Add(entry("fine", now.Add(-35*time.Hour)))
	gone := q.Expire(now)
	if len(gone) != 1 || gone[0].ExtID != "old" || q.Len() != 1 {
		t.Fatal(gone, q.Len())
	}
	if Gap != 3500*time.Millisecond {
		t.Error("pacing", Gap)
	}
}

func TestDamagedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.json")
	os.WriteFile(path, []byte("{{{"), 0o600)
	q, err := Load(path)
	if err == nil || q.Len() != 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Error("not set aside")
	}
}
