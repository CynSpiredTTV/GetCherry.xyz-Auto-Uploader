// Package core is the app: it owns the state, decides what happens to each run and tells the window what to show.
package core

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cherry-app/internal/api"
	"cherry-app/internal/config"
	"cherry-app/internal/hotkey"
	"cherry-app/internal/logx"
	"cherry-app/internal/notify"
	"cherry-app/internal/queue"
	"cherry-app/internal/secret"
	"cherry-app/internal/steam"
	"cherry-app/internal/watch"
)

// Options are what the core is built from. Zero durations are the shipped behaviour; tests shorten them.
type Options struct {
	DataDir   string
	Version   string
	Dev       bool // --dev: any http:// server is allowed
	Secret    func(server string) secret.Store
	Notify    notify.Notifier
	Hotkey    hotkey.Registrar
	Autostart func(on bool) error
	SteamEnv  func() steam.Env
	Log       *logx.Logger
	OnUI      func(UI)
	Now       func() time.Time
	Location  *time.Location
	Watch     watch.Options

	Gap          time.Duration // between run posts
	Tick         time.Duration
	StateEvery   time.Duration
	OfflineRetry time.Duration
	FolderRetry  time.Duration
	AfterSend    time.Duration // from a send to the /state refresh
}

func (o *Options) defaults() {
	set := func(d *time.Duration, v time.Duration) {
		if *d == 0 {
			*d = v
		}
	}
	set(&o.Gap, queue.Gap)
	set(&o.Tick, 200*time.Millisecond)
	set(&o.StateEvery, 5*time.Minute)
	set(&o.OfflineRetry, 30*time.Second)
	set(&o.FolderRetry, 10*time.Second)
	set(&o.AfterSend, time.Second)
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Location == nil {
		o.Location = time.Local
	}
	if o.OnUI == nil {
		o.OnUI = func(UI) {}
	}
	if o.Autostart == nil {
		o.Autostart = func(bool) error { return nil }
	}
	if o.SteamEnv == nil {
		o.SteamEnv = steam.SystemEnv
	}
	if o.Notify == nil {
		o.Notify = notify.New(o.Log.Error)
	}
	if o.Hotkey == nil {
		o.Hotkey = hotkey.New()
	}
	if o.Secret == nil {
		mem := &secret.Memory{}
		o.Secret = func(string) secret.Store { return mem }
	}
}

// Line statuses.
const (
	stPending   = "pending"
	stHeld      = "held"
	stSent      = "sent"
	stPractice  = "practice"
	stQuiet     = "quiet"
	stBad       = "bad"
	stReadError = "read_error"
	stTakenBack = "taken_back"
	stUndoing   = "undoing"
)

// What Retry does to a refused run.
const (
	retryNone = iota
	retrySame
	retryNoOverride // resend without the day and task the user chose
)

type line struct {
	id       string
	scenario string
	path     string // the stats file, for a read that failed
	score    float64
	at       time.Time
	status   string
	note     string
	retry    int
	body     api.RunBody
	undoFrom string // status to go back to if an undo fails
}

type override struct {
	key, scenario, text string
}

// Core is safe for concurrent use.
type Core struct {
	o Options

	mu      sync.Mutex
	cfg     config.Config
	cfgPath string
	store   secret.Store
	q       *queue.Queue
	client  *api.Client
	gen     int // raised whenever the key or server changes, so late answers are ignored
	user    string
	display string
	prefix  string // first characters of the key, safe to show

	state   *api.State
	stateAt time.Time
	stateOK bool // a /state has succeeded for this key and server

	keyBad       bool
	banned       string
	update       string // minimum version, when this one is too old
	rateUntil    time.Time
	wrongAddress bool
	offline      bool
	benchMsg     string
	outage       bool
	savedSent    int // runs sent since an outage

	watcher    *watch.Watcher
	watchGen   int
	paused     bool
	folderGone bool
	folderAt   time.Time // next look for a missing folder
	newSince   time.Time // set while waiting for a stats folder that has never existed

	lines []*line // newest first

	manualDay string
	manualAt  time.Time
	lastSend  time.Time
	lastPost  time.Time
	armed     *override

	toldNotViscose map[string]bool
	toldKey        bool
	toldUpdate     bool
	hotkeyError    string
	noticeID       int
	notice         string

	stateDue   time.Time
	stateTried time.Time
	refreshing bool

	stateMu sync.Mutex // one /state at a time
	emitMu  sync.Mutex
	lastUI  string

	wake    chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	stopped bool
}

// New loads what was remembered. Start begins the work.
func New(o Options) *Core {
	o.defaults()
	c := &Core{o: o, toldNotViscose: map[string]bool{}, wake: make(chan struct{}, 1)}
	c.ctx, c.cancel = context.WithCancel(context.Background())

	c.cfgPath = filepath.Join(o.DataDir, "config.json")
	cfg, err := config.Load(c.cfgPath)
	if err != nil {
		o.Log.Error("config.json could not be read, using defaults: %v", err)
	}
	if server, err := config.CheckServer(cfg.Server, o.Dev); err != nil {
		o.Log.Error("saved server %q is not allowed, using the default: %v", cfg.Server, err)
		cfg.Server = config.DefaultServer
		cfg.ScenarioCache = nil
	} else {
		cfg.Server = server
	}
	c.cfg = cfg
	c.openServer()
	return c
}

// openServer loads the key and the queue that belong to the configured server. Each server has its own, so a
// key or a queued run never reaches a server it was not made for.
func (c *Core) openServer() {
	name := "queue.json"
	if c.cfg.Server != config.DefaultServer {
		u, _ := url.Parse(c.cfg.Server)
		name = "queue-" + strings.NewReplacer(":", "_", "[", "", "]", "").Replace(u.Host) + ".json"
	}
	q, err := queue.Load(filepath.Join(c.o.DataDir, name))
	if err != nil {
		c.o.Log.Error("queue could not be read: %v", err)
	}
	q.OnSaveError = func(err error) { c.o.Log.Error("queue not saved: %v", err) }
	c.q = q

	c.gen++
	c.store = c.o.Secret(c.cfg.Server)
	c.client, c.user, c.display, c.prefix = nil, "", "", ""
	key, user, err := c.store.Get()
	if err == nil && secret.ValidKey(key) {
		c.user = user
		c.client, c.prefix = c.newClient(key), key[:7]
	} else if err != nil && err != secret.ErrNone {
		c.o.Log.Error("saved key could not be read: %v", err)
	}

	c.state, c.stateAt, c.stateOK = nil, time.Time{}, false
	c.clearBlocks()
	c.lines = nil
	for _, e := range c.q.All() { // runs from an earlier session the app was watching
		t, _ := time.Parse(time.RFC3339, e.Body.PlayedAt)
		c.lines = append([]*line{{id: e.ExtID, scenario: e.Body.Scenario, score: e.Body.Score, at: t, status: stPending, body: e.Body}}, c.lines...)
	}
}

func (c *Core) newClient(key string) *api.Client {
	cl := api.New(c.cfg.Server, key, c.o.Version)
	cl.Logf = c.o.Log.Info
	return cl
}

func (c *Core) clearBlocks() {
	c.keyBad, c.banned, c.update, c.benchMsg = false, "", "", ""
	c.rateUntil = time.Time{}
	c.wrongAddress, c.offline, c.outage, c.savedSent = false, false, false, 0
	c.toldKey, c.toldUpdate = false, false
}

// Start begins watching and sending.
func (c *Core) Start() {
	c.mu.Lock()
	c.o.Log.Info("start, version %s, server %s", c.o.Version, c.cfg.Server)
	if !c.cfg.StatsDirManual {
		c.detectFolder()
	}
	c.applyHotkey()
	c.startWatching()
	c.stateDue = c.o.Now()
	c.mu.Unlock()

	c.wg.Add(2)
	go c.loop(c.tick)
	go c.sendLoop()
	c.emit()
}

// Stop ends all work. Queued runs stay on disk.
func (c *Core) Stop() {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	c.stopWatching()
	c.o.Log.Info("stop, %d runs queued", c.q.Len())
	c.mu.Unlock()
	c.cancel()
	c.o.Hotkey.Unregister()
	c.wg.Wait()
}

func (c *Core) loop(f func()) {
	defer c.wg.Done()
	t := time.NewTicker(c.o.Tick)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
			f()
		}
	}
}

func (c *Core) wakeSender() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *Core) saveConfig() {
	if err := config.Save(c.cfgPath, c.cfg); err != nil {
		c.o.Log.Error("config.json not saved: %v", err)
	}
}

// tz is the PC's current offset in minutes east of UTC.
func (c *Core) tz() int {
	_, off := c.o.Now().In(c.o.Location).Zone()
	return off / 60
}

func (c *Core) tell(text string) {
	c.noticeID++
	c.notice = text
}

func (c *Core) sound(name string) {
	if c.cfg.Sound {
		c.o.Notify.Sound(name)
	}
}

func (c *Core) toast(text string) {
	if c.cfg.Toasts {
		c.o.Notify.Toast(text)
	}
}

// ---------- the stats folder and the watcher ----------

func (c *Core) detectFolder() bool {
	dir, ok := steam.Find(c.o.SteamEnv())
	if !ok {
		return false
	}
	if dir != c.cfg.StatsDir {
		c.cfg.StatsDir = dir
		c.o.Log.Info("stats folder found automatically: %s", dir)
		c.saveConfig()
	}
	return true
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return p != "" && err == nil && st.IsDir()
}

func (c *Core) shouldWatch() bool {
	return !c.stopped && c.client != nil && c.cfg.SetupDone && !c.paused && c.banned == ""
}

// startWatching starts over with a new baseline, if the app is in a state to watch.
func (c *Core) startWatching() {
	c.stopWatching()
	if !c.shouldWatch() {
		return
	}
	dir := c.cfg.StatsDir
	missing := func() {
		c.folderGone = true
		c.folderAt = c.o.Now().Add(c.o.FolderRetry)
	}
	if !isDir(dir) {
		if dir != "" && c.newSince.IsZero() && isDir(filepath.Dir(dir)) {
			c.newSince = c.o.Now() // KovaaK's makes the folder with the first finished run
		}
		missing()
		return
	}
	gen := c.watchGen
	o := c.o.Watch
	o.Location, o.Now = c.o.Location, c.o.Now
	o.Logf = c.o.Log.Info
	if !c.newSince.IsZero() {
		o.FolderIsNew, o.Since = true, c.newSince
	}
	w, err := watch.Start(dir, o,
		func(e watch.Event) { c.onFile(gen, e) },
		func() { c.onFolderGone(gen) })
	if err != nil {
		c.o.Log.Error("can't watch %s: %v", dir, err)
		missing()
		return
	}
	c.watcher, c.folderGone, c.newSince = w, false, time.Time{}
	c.o.Log.Info("watching %s", dir)
}

func (c *Core) stopWatching() {
	c.watchGen++ // anything still on its way from the old watcher is ignored
	if c.watcher != nil {
		c.watcher.Stop()
		c.watcher = nil
		c.o.Log.Info("watching stopped")
	}
}

func (c *Core) onFolderGone(gen int) {
	c.mu.Lock()
	if gen == c.watchGen {
		c.o.Log.Error("stats folder is gone")
		c.stopWatching()
		c.folderGone, c.newSince = true, time.Time{}
		c.folderAt = c.o.Now().Add(c.o.FolderRetry)
	}
	c.mu.Unlock()
	c.emit()
}

func (c *Core) restartAfterFolderChange() {
	c.folderGone, c.newSince = false, time.Time{}
	if !isDir(c.cfg.StatsDir) {
		c.folderGone = c.cfg.StatsDir == "" || c.cfg.SetupDone
	}
	c.startWatching()
}

// ChooseFolder takes a folder the user picked.
func (c *Core) ChooseFolder(picked string) string {
	dir, notes, err := steam.Validate(picked)
	if err != nil {
		return err.Error()
	}
	c.mu.Lock()
	c.cfg.StatsDir, c.cfg.StatsDirManual = dir, true
	c.o.Log.Info("stats folder chosen by hand: %s", dir)
	c.saveConfig()
	c.restartAfterFolderChange()
	if len(notes) > 0 {
		c.tell(strings.Join(notes, " "))
	}
	c.mu.Unlock()
	c.emit()
	return ""
}

// FindFolder goes back to automatic detection.
func (c *Core) FindFolder() string {
	c.mu.Lock()
	c.cfg.StatsDirManual = false
	if !c.detectFolder() {
		c.cfg.StatsDir = ""
		c.tell("Couldn't find KovaaK's stats folder. Use Browse to pick it.")
	}
	c.saveConfig()
	c.restartAfterFolderChange()
	c.mu.Unlock()
	c.emit()
	return ""
}

// FinishSetup accepts the folder on first run and starts watching.
func (c *Core) FinishSetup() string {
	c.mu.Lock()
	c.cfg.SetupDone = true
	c.saveConfig()
	c.restartAfterFolderChange()
	c.mu.Unlock()
	c.emit()
	return ""
}

// Pause stops watching. Files that appear while paused are never sent.
func (c *Core) Pause() string {
	c.mu.Lock()
	c.paused = true
	c.stopWatching()
	c.o.Log.Info("paused")
	c.mu.Unlock()
	c.emit()
	return ""
}

// Resume starts over with a new baseline.
func (c *Core) Resume() string {
	c.mu.Lock()
	c.paused, c.folderGone, c.newSince = false, false, time.Time{}
	c.o.Log.Info("resumed")
	c.startWatching()
	c.stateDue = c.o.Now()
	c.mu.Unlock()
	c.emit()
	return ""
}

// ---------- settings ----------

// SetMode picks automatic or hotkey sending. Runs already waiting stay waiting.
func (c *Core) SetMode(mode string) string {
	if mode != config.ModeAuto && mode != config.ModeHotkey {
		return "Unknown sending mode."
	}
	c.mu.Lock()
	c.cfg.Mode = mode
	c.saveConfig()
	c.applyHotkey()
	msg := c.hotkeyError
	c.mu.Unlock()
	c.emit()
	return msg
}

// applyHotkey holds the shortcut only in hotkey mode.
func (c *Core) applyHotkey() {
	c.hotkeyError = ""
	if c.cfg.Mode != config.ModeHotkey {
		c.o.Hotkey.Unregister()
		return
	}
	combo, err := hotkey.Parse(c.cfg.Hotkey)
	if err == nil {
		err = c.o.Hotkey.Register(combo, c.SendNewest)
	}
	if err != nil {
		c.hotkeyError = err.Error()
		c.o.Log.Error("shortcut %s not registered: %v", c.cfg.Hotkey, err)
	}
}

// SetHotkey records a new shortcut, keeping the old one if the new one can't be had.
func (c *Core) SetHotkey(s string) string {
	combo, err := hotkey.Parse(s)
	if err != nil {
		return err.Error()
	}
	c.mu.Lock()
	old := c.cfg.Hotkey
	c.cfg.Hotkey = combo.String()
	c.applyHotkey()
	msg := c.hotkeyError
	if msg != "" {
		c.cfg.Hotkey = old
		c.applyHotkey()
	} else {
		c.saveConfig()
	}
	c.mu.Unlock()
	c.emit()
	return msg
}

func (c *Core) setFlag(set func(*config.Config)) string {
	c.mu.Lock()
	set(&c.cfg)
	c.saveConfig()
	c.mu.Unlock()
	c.emit()
	return ""
}

// SetSound turns sounds on or off.
func (c *Core) SetSound(on bool) string {
	return c.setFlag(func(cfg *config.Config) { cfg.Sound = on })
}

// SetToasts turns notifications on or off.
func (c *Core) SetToasts(on bool) string {
	return c.setFlag(func(cfg *config.Config) { cfg.Toasts = on })
}

// SetAutostart turns "Start with Windows" on or off.
func (c *Core) SetAutostart(on bool) string {
	if err := c.o.Autostart(on); err != nil {
		c.o.Log.Error("start with Windows: %v", err)
		c.emit()
		return "Windows didn't let the app change that setting."
	}
	return c.setFlag(func(cfg *config.Config) { cfg.Autostart = on })
}

// SetServer switches to another Cherry server, with that server's own key and queue.
func (c *Core) SetServer(raw string) string {
	server, err := config.CheckServer(raw, c.o.Dev)
	if err != nil {
		c.emit()
		return err.Error()
	}
	c.mu.Lock()
	if server != c.cfg.Server {
		c.stopWatching()
		c.cfg.Server, c.cfg.ScenarioCache = server, nil
		c.saveConfig()
		c.manualDay, c.armed = "", nil
		c.o.Log.Info("server is now %s", server)
		c.openServer()
		c.startWatching()
		c.stateDue = c.o.Now()
	}
	c.mu.Unlock()
	c.emit()
	return ""
}

// ---------- window ----------

// Server is the configured server address.
func (c *Core) Server() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Server
}

// Window is the remembered geometry, or nil.
func (c *Core) Window() *config.Window {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Window
}

// SaveWindow remembers where the window was.
func (c *Core) SaveWindow(w config.Window) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg.Window = &w
	c.saveConfig()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// CloseWarning is what to ask before quitting, or "" when nothing would be left behind.
func (c *Core) CloseWarning() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var parts []string
	held := 0
	for _, l := range c.lines {
		if l.status == stHeld {
			held++
		}
	}
	if n := c.q.Len(); n > 0 {
		parts = append(parts, plural(n, "run hasn't been sent yet. It", "runs haven't been sent yet. They")+" will be sent next time you open the app.")
	}
	if held > 0 {
		parts = append(parts, plural(held, "run is", "runs are")+" waiting to be sent and will be lost.")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n\nQuit anyway?"
}
