package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cherry-app/internal/api"
	"cherry-app/internal/config"
	"cherry-app/internal/hotkey"
	"cherry-app/internal/logx"
	"cherry-app/internal/secret"
	"cherry-app/internal/steam"
	"cherry-app/internal/watch"
)

const testKey = "ck_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"

// fakeCherry is enough of the site to drive the core.
type fakeCherry struct {
	mu        sync.Mutex
	scenarios []string
	posts     []api.RunBody
	deletes   []string
	states    int
	newDays   int
	down      bool
	late      bool
	sent      []map[string]any
	answer    func(b api.RunBody) (int, string) // nil means accept
}

func (f *fakeCherry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		w.WriteHeader(502)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+testKey {
		w.WriteHeader(401)
		w.Write([]byte(`{"error":"bad key","code":"key"}`))
		return
	}
	switch r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/app/v1") {
	case "GET /state":
		f.states++
		today, yesterday := time.Now().Format("2006-01-02"), time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		active := today
		if f.late {
			active = yesterday
		}
		day := func(date string, done int) map[string]any {
			return map[string]any{"date": date, "done": done, "total": 15,
				"next": map[string]any{"scenario": "A", "block": "Warm-up", "run_no": 2, "of": 2, "key": "Warm-up|a"},
				"open": []map[string]any{{"key": "Main|a", "scenario": "A", "block": "Main", "runs": 3, "logged": 1}}}
		}
		json.NewEncoder(w).Encode(map[string]any{
			"user": map[string]any{"username": "tester"}, "bench": map[string]any{"key": "medium", "label": "Medium"},
			"scenarios": f.scenarios, "min_version": "0.1.0", "sent": f.sent,
			"days": map[string]any{"real": today, "active": active, "late": f.late, "options": []any{day(today, 4), day(yesterday, 9)}},
		})
	case "POST /run":
		var b api.RunBody
		json.NewDecoder(r.Body).Decode(&b)
		f.posts = append(f.posts, b)
		if f.answer != nil {
			if status, body := f.answer(b); status != 0 {
				w.WriteHeader(status)
				w.Write([]byte(body))
				return
			}
		}
		w.WriteHeader(201)
		fmt.Fprintf(w, `{"ok":true,"label":"Warm-up 1/2","scenario":%q,"score":%v,"done":5,"total":15}`, b.Scenario, b.Score)
	case "DELETE /run":
		var b struct {
			ExtID string `json:"ext_id"`
		}
		json.NewDecoder(r.Body).Decode(&b)
		f.deletes = append(f.deletes, b.ExtID)
		w.Write([]byte(`{"ok":true}`))
	case "POST /newday":
		f.newDays++
		f.late = false
		w.Write([]byte(`{"ok":true}`))
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeCherry) set(change func()) { f.mu.Lock(); change(); f.mu.Unlock() }
func (f *fakeCherry) posted() []api.RunBody {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.posts)
}

type recorder struct {
	mu             sync.Mutex
	sounds, toasts []string
}

func (r *recorder) Sound(n string) { r.mu.Lock(); r.sounds = append(r.sounds, n); r.mu.Unlock() }
func (r *recorder) Toast(t string) { r.mu.Lock(); r.toasts = append(r.toasts, t); r.mu.Unlock() }
func (r *recorder) all() (string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.sounds, ","), strings.Join(r.toasts, "\n")
}

type keys struct{ pressed func() }

func (k *keys) Register(_ hotkey.Combo, f func()) error { k.pressed = f; return nil }
func (k *keys) Unregister()                             { k.pressed = nil }

type clock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *clock) now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return time.Now().Add(c.offset) }
func (c *clock) advance(d time.Duration) { c.mu.Lock(); c.offset += d; c.mu.Unlock() }

type rig struct {
	t      *testing.T
	core   *Core
	site   *fakeCherry
	server *httptest.Server
	rec    *recorder
	keys   *keys
	clock  *clock
	stats  string
	data   string
	store  *secret.Memory
	opts   Options
	n      int
}

// newRig is a connected, set-up app watching a temp folder, pointed at the fake site.
func newRig(t *testing.T, change ...func(*rig)) *rig {
	t.Helper()
	r := &rig{t: t, site: &fakeCherry{scenarios: []string{"A", "B Viscose"}}, rec: &recorder{}, keys: &keys{}, clock: &clock{},
		stats: t.TempDir(), data: t.TempDir(), store: &secret.Memory{}}
	r.server = httptest.NewServer(r.site)
	t.Cleanup(r.server.Close)
	cfg := config.Default()
	cfg.Server, cfg.StatsDir, cfg.StatsDirManual, cfg.SetupDone = r.server.URL, r.stats, true, true
	if err := config.Save(filepath.Join(r.data, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	r.store.Set(testKey, "tester")
	for _, c := range change {
		c(r)
	}
	r.start()
	return r
}

func (r *rig) start() {
	log, err := logx.Open(r.data)
	if err != nil {
		r.t.Fatal(err)
	}
	r.opts = Options{
		DataDir: r.data, Version: "0.1.0", Log: log, Now: r.clock.now,
		Secret: func(string) secret.Store { return r.store }, Notify: r.rec, Hotkey: r.keys,
		SteamEnv: func() steam.Env { return steam.Env{} },
		Watch:    watch.Options{Debounce: 20 * time.Millisecond, Rescan: 100 * time.Millisecond, Wait: 20 * time.Millisecond},
		Gap:      30 * time.Millisecond, Tick: 10 * time.Millisecond, AfterSend: 20 * time.Millisecond,
		OfflineRetry: 100 * time.Millisecond, FolderRetry: 50 * time.Millisecond,
	}
	r.core = New(r.opts)
	r.core.Start()
	c := r.core
	r.t.Cleanup(func() { c.Stop(); log.Close() })
}

func (r *rig) wait(what string, ok func() bool) {
	r.t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	ui, _ := json.Marshal(r.core.Snapshot())
	r.t.Fatalf("timed out waiting for %s\n%s", what, ui)
}

func (r *rig) ready() {
	r.t.Helper()
	r.wait("first /state", func() bool { return r.core.Snapshot().Days.Progress != "" })
}

// play writes a stats file as KovaaK's would and returns the run id.
func (r *rig) play(scenario string, score float64) string {
	r.t.Helper()
	r.n++
	stamp := r.clock.now().Add(time.Duration(r.n) * time.Second).Format("2006.01.02-15.04.05")
	path := filepath.Join(r.stats, scenario+" - Challenge - "+stamp+" Stats.csv")
	body := fmt.Sprintf("Score:,%v\r\nScenario:,%s\r\n", score, scenario)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
	return scenario + "|" + stamp
}

func (r *rig) row(id string) (Row, bool) {
	ui := r.core.Snapshot()
	for _, row := range append(ui.Session, ui.Waiting...) {
		if row.ID == id {
			return row, true
		}
	}
	return Row{}, false
}

func (r *rig) waitRow(id, tone string) Row {
	r.t.Helper()
	r.wait("row "+id+" "+tone, func() bool { row, ok := r.row(id); return ok && row.Tone == tone })
	row, _ := r.row(id)
	return row
}

func TestSendsANewRun(t *testing.T) {
	r := newRig(t)
	r.ready()
	id := r.play("A", 3412.584)
	row := r.waitRow(id, "sent")
	if row.Note != "Warm-up 1/2" || row.Score != "3,413" || row.Actions[0].Method != "Undo" {
		t.Fatalf("%+v", row)
	}
	p := r.site.posted()
	if len(p) != 1 || p[0].ExtID != id || p[0].Day != "auto" || p[0].Task != "" || p[0].Score != 3412.584 {
		t.Fatalf("%+v", p)
	}
	sounds, toasts := r.rec.all()
	if sounds != "sent" || !strings.Contains(toasts, "A 3,413, logged to Warm-up 1/2. 5 of 15 done.") {
		t.Fatal(sounds, toasts)
	}
}

func TestFilter(t *testing.T) {
	r := newRig(t)
	r.ready()
	// case and surrounding space do not matter, as on the server
	r.waitRow(r.play("b viscose", 10), "sent")
	one := r.play("1wall6targets", 10)
	two := r.play("1wall6targets", 11)
	row := r.waitRow(one, "quiet")
	r.waitRow(two, "quiet")
	if row.Note != "Not in Viscose Medium, not sent" {
		t.Fatal(row.Note)
	}
	if _, toasts := r.rec.all(); strings.Count(toasts, "1wall6targets isn't part") != 1 {
		t.Fatal("one toast per scenario:", toasts)
	}
	if len(r.site.posted()) != 1 {
		t.Fatal("non-Viscose runs must not be sent")
	}
	// an unknown name refreshes /state once the list is more than a minute old
	r.site.set(func() { r.site.scenarios = append(r.site.scenarios, "C") })
	r.clock.advance(2 * time.Minute)
	r.waitRow(r.play("C", 10), "sent")
}

func TestUsesCachedListOffline(t *testing.T) {
	r := newRig(t, func(r *rig) {
		r.site.down = true
		cfg, _ := config.Load(filepath.Join(r.data, "config.json"))
		cfg.ScenarioCache = &config.ScenarioCache{Label: "Medium", Names: []string{"A"}, At: time.Now()}
		config.Save(filepath.Join(r.data, "config.json"), cfg)
	})
	r.waitRow(r.play("other", 10), "quiet")
	r.waitRow(r.play("A", 10), "waiting")
}

func TestOfflineThenBack(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.site.set(func() { r.site.down = true })
	one := r.play("A", 100)
	two := r.play("A", 200)
	r.wait("two waiting", func() bool { return len(r.core.Snapshot().Waiting) == 2 })
	r.wait("offline status", func() bool { return strings.HasPrefix(r.core.Snapshot().Status.Text, "Offline.") })
	data, err := os.ReadFile(filepath.Join(r.data, "queue-"+strings.ReplaceAll(strings.TrimPrefix(r.server.URL, "http://"), ":", "_")+".json"))
	if err != nil || !strings.Contains(string(data), one) || strings.Contains(string(data), testKey) {
		t.Fatal("queue file", err, string(data))
	}
	if w := r.core.CloseWarning(); !strings.Contains(w, "2 runs haven't been sent yet") {
		t.Fatal(w)
	}

	// quit and start again while still down: the queue survives
	r.core.Stop()
	r.start()
	r.wait("loaded", func() bool {
		ui := r.core.Snapshot()
		return len(ui.Waiting) == 2 && strings.HasPrefix(ui.Status.Text, "Offline.")
	})
	r.site.set(func() { r.site.down = false; r.site.posts = nil })
	r.waitRow(one, "sent")
	r.waitRow(two, "sent")
	p := r.site.posted()
	if len(p) != 2 || p[0].ExtID != one || p[1].ExtID != two {
		t.Fatalf("each once, oldest first: %+v", p)
	}
	r.wait("back online toast", func() bool {
		_, toasts := r.rec.all()
		return strings.Contains(toasts, "Back online. Sent 2 saved runs.")
	})
	if _, toasts := r.rec.all(); strings.Count(toasts, "Can't reach Cherry") > 2 {
		t.Fatal("one offline toast per outage per start:", toasts)
	}
}

func TestAlreadyOnCherryIsNotResent(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.site.set(func() { r.site.down = true })
	id := r.play("A", 100)
	r.wait("queued", func() bool { return len(r.core.Snapshot().Waiting) == 1 })
	r.core.Stop()
	r.site.set(func() {
		r.site.down, r.site.posts = false, nil
		r.site.sent = []map[string]any{{"ext_id": id, "block": "Main", "run_no": 2, "score": 100, "scenario": "A"}}
	})
	r.start()
	if row := r.waitRow(id, "sent"); row.Note != "Main 2" {
		t.Fatal(row)
	}
	time.Sleep(100 * time.Millisecond)
	if len(r.site.posted()) != 0 {
		t.Fatal("resent")
	}
}

func TestKeyRefusedKeepsRunsUntilNewKey(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.store.Set(testKey, "tester")
	revoked := true
	r.site.set(func() {
		r.site.answer = func(api.RunBody) (int, string) {
			if revoked {
				return 401, `{"error":"x","code":"key"}`
			}
			return 0, ""
		}
	})
	id := r.play("A", 100)
	r.wait("refused", func() bool { return strings.HasPrefix(r.core.Snapshot().Status.Text, "Key not accepted") })
	second := r.play("A", 200)
	r.wait("both kept", func() bool { return len(r.core.Snapshot().Waiting) == 2 })
	n := len(r.site.posted())
	time.Sleep(200 * time.Millisecond)
	if len(r.site.posted()) != n {
		t.Fatal("requests must stop")
	}
	r.site.set(func() { revoked = false })
	if msg := r.core.SaveKey(testKey); msg != "" {
		t.Fatal(msg)
	}
	r.waitRow(id, "sent")
	r.waitRow(second, "sent")
}

func TestRefusals(t *testing.T) {
	r := newRig(t)
	r.ready()
	answer := ""
	status := 422
	r.site.set(func() {
		r.site.answer = func(api.RunBody) (int, string) {
			if answer == "" {
				return 0, ""
			}
			return status, answer
		}
	})
	check := func(code, note, actions string) string {
		t.Helper()
		r.site.set(func() { answer = `{"error":"Server says no.","code":"` + code + `","bench":"hard"}` })
		id := r.play("A", 100)
		tone := "bad"
		if code == "not_viscose" {
			tone = "quiet"
		}
		row := r.waitRow(id, tone)
		var got []string
		for _, a := range row.Actions {
			got = append(got, a.Method)
		}
		if row.Note != note || strings.Join(got, ",") != actions {
			t.Fatalf("%s: %q %v", code, row.Note, got)
		}
		return id
	}
	check("too_fast", "Not sent: Server says no.", "Dismiss")
	check("too_old", "Not sent: Server says no.", "Dismiss")
	check("full", "Not sent: Server says no.", "Dismiss")
	check("not_viscose", "Not in Viscose", "")
	check("other_bench", "Not sent: this scenario is from Viscose Hard and you are training on Medium.", "Retry,Dismiss")
	check("future", "Not sent: Server says no.", "Retry,Dismiss")
	n := len(r.site.posted())
	time.Sleep(200 * time.Millisecond)
	if len(r.site.posted()) != n {
		t.Fatal("refused runs are never resent by themselves")
	}
}

func TestBusyAndRate(t *testing.T) {
	r := newRig(t)
	r.ready()
	calls := 0
	r.site.set(func() {
		r.site.answer = func(api.RunBody) (int, string) {
			calls++
			switch calls {
			case 1:
				return 409, `{"code":"busy"}`
			case 3:
				return 429, `{"error":"slow","code":"rate","retry_after":1}`
			}
			return 0, ""
		}
	})
	start := time.Now()
	r.waitRow(r.play("A", 100), "sent")
	if d := time.Since(start); d < time.Second {
		t.Fatal("busy is retried after a second, not", d)
	}
	id := r.play("A", 200)
	r.wait("rate status", func() bool { return strings.HasPrefix(r.core.Snapshot().Status.Text, "Sending too fast") })
	r.waitRow(id, "sent")
}

func TestHotkeyModeNewestFirst(t *testing.T) {
	r := newRig(t)
	r.ready()
	if msg := r.core.SetMode(config.ModeHotkey); msg != "" || r.keys.pressed == nil {
		t.Fatal(msg)
	}
	one := r.play("A", 100)
	r.waitRow(one, "waiting")
	two := r.play("A", 200)
	r.waitRow(two, "waiting")
	three := r.play("A", 300)
	r.waitRow(three, "waiting")
	if w := r.core.CloseWarning(); !strings.Contains(w, "3 runs are waiting to be sent") {
		t.Fatal(w)
	}
	if len(r.site.posted()) != 0 {
		t.Fatal("held runs must not be sent")
	}
	r.keys.pressed()
	r.waitRow(three, "sent")
	r.keys.pressed()
	r.waitRow(two, "sent")
	r.core.SetMode(config.ModeAuto)
	if r.keys.pressed != nil || !r.core.Snapshot().SendAll {
		t.Fatal("waiting runs stay, with Send all")
	}
	r.core.SendAll()
	r.waitRow(one, "sent")
	if sounds, _ := r.rec.all(); !strings.HasPrefix(sounds, "held,held,held,sent") {
		t.Fatal(sounds)
	}
}

func TestPauseAndResume(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.core.Pause()
	paused := r.play("A", 100)
	time.Sleep(200 * time.Millisecond)
	r.core.Resume()
	time.Sleep(300 * time.Millisecond)
	if _, ok := r.row(paused); ok || len(r.site.posted()) != 0 {
		t.Fatal("a run played while paused was picked up")
	}
	r.waitRow(r.play("A", 200), "sent")
}

func TestDayChoice(t *testing.T) {
	r := newRig(t)
	r.ready()
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if msg := r.core.SetDay("yesterday"); msg != "" {
		t.Fatal(msg)
	}
	if d := r.core.Snapshot().Days; d.Choice != "yesterday" || d.Progress != "9 of 15 done" || d.UpNext != "Warm-up 2/2, A" {
		t.Fatalf("%+v", d)
	}
	r.waitRow(r.play("A", 100), "sent")
	if p := r.site.posted(); p[0].Day != yesterday {
		t.Fatal(p[0].Day)
	}
	r.clock.advance(4*time.Hour + time.Minute)
	r.wait("back to auto", func() bool {
		ui := r.core.Snapshot()
		return ui.Days.Choice == "auto" && ui.Notice.Text == "Back to Auto"
	})

	// not remembered across a restart
	r.core.SetDay("today")
	r.core.Stop()
	r.start()
	r.ready()
	if d := r.core.Snapshot().Days; d.Choice != "auto" {
		t.Fatal(d.Choice)
	}

	// bad_day switches back and offers Retry, which sends with auto
	first := true
	r.site.set(func() {
		r.site.answer = func(api.RunBody) (int, string) {
			if first {
				first = false
				return 422, `{"error":"Wrong day.","code":"bad_day"}`
			}
			return 0, ""
		}
	})
	r.core.SetDay("yesterday")
	id := r.play("A", 200)
	r.waitRow(id, "bad")
	if d := r.core.Snapshot().Days; d.Choice != "auto" {
		t.Fatal("bad_day should return to Auto")
	}
	r.core.Retry(id)
	r.waitRow(id, "sent")
	if p := r.site.posted(); p[len(p)-1].Day != "auto" {
		t.Fatal(p[len(p)-1].Day)
	}
}

func TestStaleDayResets(t *testing.T) {
	r := newRig(t)
	r.ready()
	r.core.SetDay("yesterday")
	r.core.mu.Lock()
	r.core.manualDay = "2001-01-01"
	r.core.mu.Unlock()
	r.wait("reset", func() bool { return r.core.Snapshot().Days.Choice == "auto" })
}

func TestTaskOverrideUsedOnceForItsScenario(t *testing.T) {
	r := newRig(t)
	r.ready()
	if msg := r.core.ArmTask("Main|a"); msg != "" {
		t.Fatal(msg)
	}
	if got := r.core.Snapshot().Days.Armed; got != "Next A run goes to Main 2/3" {
		t.Fatal(got)
	}
	r.waitRow(r.play("B Viscose", 1), "sent")
	r.waitRow(r.play("A", 2), "sent")
	r.waitRow(r.play("A", 3), "sent")
	p := r.site.posted()
	if p[0].Task != "" || p[1].Task != "Main|a" || p[2].Task != "" {
		t.Fatalf("%q %q %q", p[0].Task, p[1].Task, p[2].Task)
	}
	r.core.ArmTask("Main|a")
	r.core.SetDay("today")
	if r.core.Snapshot().Days.Armed != "" {
		t.Fatal("a new day choice clears the override")
	}
}

func TestUndoNeverResendsByItself(t *testing.T) {
	r := newRig(t)
	r.ready()
	id := r.play("A", 100)
	r.waitRow(id, "sent")
	if msg := r.core.Undo(id); msg != "" {
		t.Fatal(msg)
	}
	row := r.waitRow(id, "quiet")
	if row.Note != "Taken back" || row.Actions[0].Label != "Send again" {
		t.Fatalf("%+v", row)
	}
	time.Sleep(200 * time.Millisecond)
	if len(r.site.posted()) != 1 || len(r.site.deletes) != 1 {
		t.Fatal("must not resend")
	}
	r.core.Retry(id)
	r.waitRow(id, "sent")
	if len(r.site.posted()) != 2 {
		t.Fatal("Send again sends")
	}
}

func TestStartNewDayAndLate(t *testing.T) {
	r := newRig(t, func(r *rig) { r.site.late = true })
	r.ready()
	d := r.core.Snapshot().Days
	if d.Late == nil || !strings.HasPrefix(d.Late.Button, "Start ") || d.Progress != "9 of 15 done" {
		t.Fatalf("%+v", d)
	}
	if msg := r.core.StartNewDay(); msg != "" {
		t.Fatal(msg)
	}
	if d := r.core.Snapshot().Days; d.Late != nil || r.site.newDays != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestMissingFolderAndFirstRun(t *testing.T) {
	game := t.TempDir()
	r := newRig(t, func(r *rig) {
		r.stats = filepath.Join(game, "stats") // KovaaK's has not made it yet
		cfg, _ := config.Load(filepath.Join(r.data, "config.json"))
		cfg.StatsDir = r.stats
		config.Save(filepath.Join(r.data, "config.json"), cfg)
	})
	r.ready()
	r.wait("not found", func() bool { return r.core.Snapshot().Status.Text == "Stats folder not found" })
	os.Mkdir(r.stats, 0o700)
	id := r.play("A", 100) // the run that created the folder still counts
	r.waitRow(id, "sent")
	os.RemoveAll(r.stats)
	r.wait("gone", func() bool { return r.core.Snapshot().Status.Text == "Stats folder not found" })
}

func TestKeyChecksAndRemove(t *testing.T) {
	r := newRig(t, func(r *rig) { r.store.Delete() })
	if ui := r.core.Snapshot(); ui.Setup != "key" {
		t.Fatal(ui.Setup)
	}
	if msg := r.core.SaveKey("nonsense"); !strings.HasPrefix(msg, "That doesn't look like an app key") {
		t.Fatal(msg)
	}
	if msg := r.core.SaveKey("ck_" + strings.Repeat("z", 32)); !strings.HasPrefix(msg, "Cherry didn't accept that key") {
		t.Fatal(msg)
	}
	r.site.set(func() { r.site.down = true })
	if msg := r.core.SaveKey(testKey); !strings.HasPrefix(msg, "Can't reach Cherry") {
		t.Fatal(msg)
	}
	r.site.set(func() { r.site.down = false })
	if msg := r.core.SaveKey(testKey); msg != "" {
		t.Fatal(msg)
	}
	ui := r.core.Snapshot()
	if ui.Setup != "done" || ui.KeyPrefix != testKey[:7] || ui.User.Username != "tester" || ui.Bench != "Viscose Medium" {
		t.Fatalf("%+v", ui)
	}
	r.core.RemoveKey()
	if ui := r.core.Snapshot(); ui.Setup != "key" || ui.KeyPrefix != "" {
		t.Fatalf("%+v", ui)
	}
	// the key is never written to disk by the app
	entries, _ := os.ReadDir(r.data)
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(r.data, e.Name()))
		if strings.Contains(string(data), testKey) {
			t.Fatal("key found in", e.Name())
		}
	}
}

func TestServerChangeKeepsKeysApart(t *testing.T) {
	stores := map[string]*secret.Memory{}
	r := newRig(t)
	r.ready()
	r.core.Stop()
	o := r.opts
	o.Secret = func(server string) secret.Store {
		if stores[server] == nil {
			stores[server] = &secret.Memory{}
		}
		return stores[server]
	}
	stores[r.server.URL] = r.store
	c := New(o)
	c.Start()
	defer c.Stop()
	if msg := c.SetServer("http://example.com"); msg == "" {
		t.Fatal("plain http to another host must be refused")
	}
	if msg := c.SetServer("https://getcherry.invalid"); msg != "" {
		t.Fatal(msg)
	}
	if ui := c.Snapshot(); ui.Setup != "key" || !ui.DevServer {
		t.Fatalf("the other server's key must not be used: %+v", ui)
	}
	c.SetServer(r.server.URL)
	if ui := c.Snapshot(); ui.Setup != "done" {
		t.Fatalf("%+v", ui)
	}
}
