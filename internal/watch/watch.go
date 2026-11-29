// Package watch reports runs that finished after watching began, and nothing else.
package watch

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"cherry-app/internal/kovaak"

	"github.com/fsnotify/fsnotify"
)

// Event is one new file: either a parsed run, or the reason it could not be read.
type Event struct {
	File string
	Path string
	Run  kovaak.Run
	Err  error
}

// Options tune a watcher. Zero values are the shipped behaviour.
type Options struct {
	Location *time.Location
	Now      func() time.Time
	Debounce time.Duration // per file, default 300 ms
	Rescan   time.Duration // default 5 s, 2 s without file notifications
	Retries  int           // default 5
	Wait     time.Duration // between retries, default 500 ms
	NoNotify bool          // rescan only

	// FolderIsNew is for a stats folder that did not exist when the user started waiting for it: everything
	// in it is new, as long as it was played after Since.
	FolderIsNew bool
	Since       time.Time

	Logf func(format string, args ...any)
}

func (o *Options) defaults() {
	if o.Location == nil {
		o.Location = time.Local
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Debounce == 0 {
		o.Debounce = 300 * time.Millisecond
	}
	if o.Retries == 0 {
		o.Retries = 5
	}
	if o.Wait == 0 {
		o.Wait = 500 * time.Millisecond
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
}

// Watcher watches one stats folder. A new one is made for every start and resume, so it has a fresh baseline.
type Watcher struct {
	dir       string
	o         Options
	startedAt time.Time
	baseline  map[string]bool
	handled   map[string]bool // only touched by loop
	ready     chan string
	stop      chan struct{}
	done      chan struct{}
	onEvent   func(Event)
	onGone    func()
}

func list(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.IsDir() {
		return nil, errors.New("not a folder")
	}
	return f.Readdirnames(-1) // names only: stats folders can hold tens of thousands of files
}

// Start records what is already there and begins watching. onGone is called once if the folder disappears.
func Start(dir string, o Options, onEvent func(Event), onGone func()) (*Watcher, error) {
	o.defaults()
	w := &Watcher{
		dir: dir, o: o, startedAt: o.Now(),
		baseline: map[string]bool{}, handled: map[string]bool{},
		ready: make(chan string, 64), stop: make(chan struct{}), done: make(chan struct{}),
		onEvent: onEvent, onGone: onGone,
	}

	var notify *fsnotify.Watcher
	if !o.NoNotify {
		n, err := fsnotify.NewWatcher()
		if err == nil {
			if err = n.Add(dir); err != nil {
				n.Close()
				n = nil
			}
		}
		if err != nil {
			o.Logf("file notifications unavailable, rescanning only: %v", err)
		}
		notify = n
	}
	if w.o.Rescan == 0 {
		w.o.Rescan = 5 * time.Second
		if notify == nil {
			w.o.Rescan = 2 * time.Second
		}
	}

	// the baseline is read after notifications are on, so nothing can slip between the two
	names, err := list(dir)
	if err != nil {
		if notify != nil {
			notify.Close()
		}
		return nil, err
	}
	if o.FolderIsNew {
		w.startedAt = o.Since
	} else {
		for _, n := range names {
			w.baseline[n] = true
		}
	}
	go w.loop(notify)
	return w, nil
}

// Stop ends watching. No events are delivered once it has returned.
func (w *Watcher) Stop() {
	close(w.stop)
	<-w.done
}

func (w *Watcher) stopped() bool {
	select {
	case <-w.stop:
		return true
	default:
		return false
	}
}

func (w *Watcher) loop(notify *fsnotify.Watcher) {
	defer close(w.done)
	var events chan fsnotify.Event
	var errs chan error
	if notify != nil {
		defer notify.Close()
		events, errs = notify.Events, notify.Errors
	}
	timers := map[string]*time.Timer{}
	defer func() {
		for _, t := range timers {
			t.Stop()
		}
	}()
	debounce := func(name string) {
		if w.baseline[name] || w.handled[name] {
			return
		}
		if _, ok := kovaak.ParseName(name); !ok {
			return
		}
		if t, ok := timers[name]; ok {
			t.Reset(w.o.Debounce)
			return
		}
		timers[name] = time.AfterFunc(w.o.Debounce, func() {
			select {
			case w.ready <- name:
			case <-w.stop:
			}
		})
	}
	tick := time.NewTicker(w.o.Rescan)
	defer tick.Stop()
	// anything that appeared while the baseline was being read
	if w.o.FolderIsNew {
		w.scan(debounce)
	}
	for {
		select {
		case <-w.stop:
			return
		case e, ok := <-events:
			if !ok {
				events = nil
			} else if e.Has(fsnotify.Create) || e.Has(fsnotify.Write) {
				debounce(filepath.Base(e.Name))
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
			} else {
				w.o.Logf("file notification error: %v", err)
			}
		case <-tick.C:
			if !w.scan(debounce) {
				if !w.stopped() && w.onGone != nil {
					go w.onGone()
				}
				<-w.stop
				return
			}
		case name := <-w.ready:
			delete(timers, name)
			w.handle(name)
		}
	}
}

func (w *Watcher) scan(found func(string)) bool {
	names, err := list(w.dir)
	if err != nil {
		w.o.Logf("stats folder can't be read: %v", err)
		return false
	}
	for _, n := range names {
		found(n)
	}
	return true
}

func (w *Watcher) handle(name string) {
	if w.handled[name] || w.baseline[name] {
		return
	}
	w.handled[name] = true
	n, ok := kovaak.ParseName(name)
	if !ok {
		return
	}
	// Old files copied into the folder are not new runs. Five seconds of grace for a run that ended as we started.
	t, err := n.Time(w.o.Location)
	if err != nil || t.Before(w.startedAt.Add(-5*time.Second)) {
		return
	}
	path := filepath.Join(w.dir, name)
	go func() {
		run, err := kovaak.Read(path, w.o.Location, w.o.Retries, w.o.Wait)
		if !w.stopped() {
			w.onEvent(Event{File: name, Path: path, Run: run, Err: err})
		}
	}()
}
