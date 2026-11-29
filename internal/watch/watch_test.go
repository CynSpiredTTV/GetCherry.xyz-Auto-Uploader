package watch

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

const full = "Score:,100.5\nScenario:,A\n"

func name(at time.Time) string {
	return "A - Challenge - " + at.Format("2006.01.02-15.04.05") + " Stats.csv"
}

func write(t *testing.T, dir, file, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

type collector struct {
	mu   sync.Mutex
	got  []Event
	gone int
}

func (c *collector) add(e Event) { c.mu.Lock(); c.got = append(c.got, e); c.mu.Unlock() }
func (c *collector) lost()       { c.mu.Lock(); c.gone++; c.mu.Unlock() }
func (c *collector) files() []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Event(nil), c.got...)
}

func opts() Options {
	return Options{Debounce: 30 * time.Millisecond, Rescan: 100 * time.Millisecond, Wait: 50 * time.Millisecond}
}

func start(t *testing.T, dir string, o Options, c *collector) *Watcher {
	t.Helper()
	w, err := Start(dir, o, c.add, c.lost)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

const settle = 600 * time.Millisecond

func TestOnlyNewFiles(t *testing.T) {
	for _, noNotify := range []bool{false, true} {
		dir := t.TempDir()
		now := time.Now()
		write(t, dir, name(now), full) // there before we started
		c := &collector{}
		o := opts()
		o.NoNotify = noNotify
		w := start(t, dir, o, c)
		write(t, dir, name(now.Add(time.Second)), full)
		write(t, dir, name(now.Add(-time.Hour)), full) // an old file copied in
		write(t, dir, "notes.txt", "hello")
		time.Sleep(settle)
		write(t, dir, name(now.Add(time.Second)), full+"\n") // touched again
		time.Sleep(settle)
		w.Stop()
		got := c.files()
		if len(got) != 1 || got[0].File != name(now.Add(time.Second)) || got[0].Run.Score != 100.5 {
			t.Fatalf("noNotify=%v got %+v", noNotify, got)
		}
	}
}

func TestWrittenInTwoSteps(t *testing.T) {
	dir := t.TempDir()
	c := &collector{}
	w := start(t, dir, opts(), c)
	defer w.Stop()
	file := name(time.Now())
	write(t, dir, file, "")
	time.Sleep(120 * time.Millisecond)
	write(t, dir, file, full)
	time.Sleep(settle)
	got := c.files()
	if len(got) != 1 || got[0].Err != nil || got[0].Run.Score != 100.5 {
		t.Fatalf("got %+v", got)
	}
}

func TestUnreadableIsReported(t *testing.T) {
	dir := t.TempDir()
	c := &collector{}
	o := opts()
	o.Retries, o.Wait = 2, 20*time.Millisecond
	w := start(t, dir, o, c)
	defer w.Stop()
	write(t, dir, name(time.Now()), "Kills:,0\n")
	time.Sleep(settle)
	if got := c.files(); len(got) != 1 || got[0].Err == nil {
		t.Fatalf("got %+v", got)
	}
}

func TestPausedFilesAreNeverReported(t *testing.T) {
	dir := t.TempDir()
	c := &collector{}
	start(t, dir, opts(), c).Stop() // pause
	write(t, dir, name(time.Now()), full)
	w := start(t, dir, opts(), c) // resume: new baseline
	time.Sleep(settle)
	if got := c.files(); len(got) != 0 {
		t.Fatalf("paused file reported: %+v", got)
	}
	write(t, dir, name(time.Now().Add(time.Second)), full)
	time.Sleep(settle)
	w.Stop()
	if got := c.files(); len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestNewFolderAndGone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "stats")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	since := time.Now()
	write(t, dir, name(since.Add(time.Second)), full) // the first run, which created the folder
	c := &collector{}
	o := opts()
	o.FolderIsNew, o.Since = true, since
	w := start(t, dir, o, c)
	defer w.Stop()
	time.Sleep(settle)
	if got := c.files(); len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	time.Sleep(settle)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone != 1 {
		t.Fatalf("gone called %d times", c.gone)
	}
}
