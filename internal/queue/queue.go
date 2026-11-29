// Package queue holds runs that still have to reach Cherry, on disk so they survive a crash or quit.
package queue

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"cherry-app/internal/api"
)

// MaxAge is when a queued run is given up on. The server refuses at 36 hours.
const MaxAge = 35*time.Hour + 30*time.Minute

// Gap is the least time between two run posts, which stays under the server's 20 a minute.
const Gap = 3500 * time.Millisecond

// Entry is one run waiting to be sent. Body is the exact request and is never rebuilt from the file.
type Entry struct {
	ExtID     string      `json:"ext_id"`
	Body      api.RunBody `json:"body"`
	File      string      `json:"file"`
	AddedAt   time.Time   `json:"added_at"`
	Attempts  int         `json:"attempts"`
	NextAt    time.Time   `json:"next_at"`
	LastError string      `json:"last_error"`
	User      string      `json:"user,omitempty"` // whose run it is, so a different account never receives it

	BusyRetried bool `json:"-"`
}

// Expired reports whether the run is too old to send.
func Expired(playedAt string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, playedAt)
	return err != nil || now.Sub(t) > MaxAge
}

// Backoff is the wait after the nth failure.
func Backoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return 5 * time.Second
	case attempts == 2:
		return 30 * time.Second
	}
	return 2 * time.Minute
}

// Queue is not safe for concurrent use; its owner locks.
type Queue struct {
	path    string
	entries []*Entry
	// OnSaveError is told when the file could not be written; the runs stay in memory.
	OnSaveError func(error)
}

// Load reads the queue file. A damaged file is set aside and an empty queue returned with the reason.
func Load(path string) (*Queue, error) {
	q := &Queue{path: path, OnSaveError: func(error) {}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return q, nil
	}
	if err != nil {
		return q, err
	}
	if err := json.Unmarshal(data, &q.entries); err != nil {
		q.entries = nil
		os.Rename(path, path+".bad")
		return q, err
	}
	q.entries = slices.DeleteFunc(q.entries, func(e *Entry) bool { return e == nil || e.ExtID == "" })
	return q, nil
}

func (q *Queue) save() {
	data, err := json.MarshalIndent(q.entries, "", " ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(q.path), 0o700)
	}
	if err == nil {
		err = os.WriteFile(q.path+".tmp", data, 0o600)
	}
	if err == nil {
		err = os.Rename(q.path+".tmp", q.path)
	}
	if err != nil {
		q.OnSaveError(err)
	}
}

// Len is the number of waiting runs.
func (q *Queue) Len() int { return len(q.entries) }

// All returns the entries, oldest first.
func (q *Queue) All() []*Entry { return slices.Clone(q.entries) }

// Get finds an entry by run id.
func (q *Queue) Get(extID string) *Entry {
	for _, e := range q.entries {
		if e.ExtID == extID {
			return e
		}
	}
	return nil
}

// Add appends a run; one that is already waiting is replaced.
func (q *Queue) Add(e Entry) {
	q.entries = slices.DeleteFunc(q.entries, func(x *Entry) bool { return x.ExtID == e.ExtID })
	q.entries = append(q.entries, &e)
	q.save()
}

// Remove drops a run.
func (q *Queue) Remove(extID string) {
	q.entries = slices.DeleteFunc(q.entries, func(x *Entry) bool { return x.ExtID == extID })
	q.save()
}

// Clear empties the queue.
func (q *Queue) Clear() {
	q.entries = nil
	q.save()
}

// Due is the oldest run whose time has come.
func (q *Queue) Due(now time.Time) *Entry {
	for _, e := range q.entries {
		if !e.NextAt.After(now) {
			return e
		}
	}
	return nil
}

// Failed records a failure and schedules the next try.
func (q *Queue) Failed(extID, reason string, now time.Time) {
	if e := q.Get(extID); e != nil {
		e.Attempts++
		e.LastError = reason
		e.NextAt = now.Add(Backoff(e.Attempts))
		q.save()
	}
}

// Defer holds a run until a given time without counting a failure.
func (q *Queue) Defer(extID, reason string, until time.Time) {
	if e := q.Get(extID); e != nil {
		e.LastError = reason
		e.NextAt = until
		q.save()
	}
}

// ResetAll makes every run due now: the server just answered.
func (q *Queue) ResetAll(now time.Time) {
	changed := false
	for _, e := range q.entries {
		if e.NextAt.After(now) {
			e.NextAt = now
			changed = true
		}
	}
	if changed {
		q.save()
	}
}

// Expire removes and returns the runs that are too old to send.
func (q *Queue) Expire(now time.Time) []Entry {
	var gone []Entry
	q.entries = slices.DeleteFunc(q.entries, func(e *Entry) bool {
		if !Expired(e.Body.PlayedAt, now) {
			return false
		}
		gone = append(gone, *e)
		return true
	})
	if len(gone) > 0 {
		q.save()
	}
	return gone
}
