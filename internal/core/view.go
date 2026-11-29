package core

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"cherry-app/internal/config"
)

// UI is the whole of what the window shows. The frontend only draws it.
type UI struct {
	Setup     string   `json:"setup"` // "key", "folder" or "done"
	Version   string   `json:"version"`
	Server    string   `json:"server"`
	DevServer bool     `json:"devServer"`
	User      User     `json:"user"`
	Bench     string   `json:"bench"`
	KeyPrefix string   `json:"keyPrefix"`
	Status    Status   `json:"status"`
	Folder    Folder   `json:"folder"`
	Days      Days     `json:"days"`
	Session   []Row    `json:"session"`
	Waiting   []Row    `json:"waiting"`
	SendAll   bool     `json:"sendAll"`
	Settings  Settings `json:"settings"`
	Notice    Notice   `json:"notice"`
}

// User is who the key belongs to.
type User struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// Action is a button: the bound method it calls.
type Action struct {
	Label  string `json:"label"`
	Method string `json:"method"`
}

// Status is the status line.
type Status struct {
	Tone   string  `json:"tone"`
	Text   string  `json:"text"`
	Action *Action `json:"action"`
}

// Folder is the stats folder.
type Folder struct {
	Path   string `json:"path"`
	Found  bool   `json:"found"`
	Manual bool   `json:"manual"`
}

// Option is one choice of "Send runs to".
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Date  string `json:"date"`
}

// Late says runs still go to last night's session.
type Late struct {
	Text   string `json:"text"`
	Button string `json:"button"`
}

// TaskRow is an entry of the "Change task" list.
type TaskRow struct {
	Key      string `json:"key"`
	Scenario string `json:"scenario"`
	Detail   string `json:"detail"`
}

// Days is the "Send runs to" block.
type Days struct {
	Choice   string    `json:"choice"`
	Options  []Option  `json:"options"`
	Late     *Late     `json:"late"`
	Progress string    `json:"progress"`
	UpNext   string    `json:"upNext"`
	Tasks    []TaskRow `json:"tasks"`
	Armed    string    `json:"armed"`
}

// Row is one run in a list.
type Row struct {
	ID       string   `json:"id"`
	Time     string   `json:"time"`
	Scenario string   `json:"scenario"`
	Score    string   `json:"score"`
	Note     string   `json:"note"`
	Tone     string   `json:"tone"`
	Actions  []Action `json:"actions"`
}

// Settings are the choices on the settings view.
type Settings struct {
	Mode        string `json:"mode"`
	Hotkey      string `json:"hotkey"`
	HotkeyError string `json:"hotkeyError"`
	Sound       bool   `json:"sound"`
	Toasts      bool   `json:"toasts"`
	Autostart   bool   `json:"autostart"`
}

// Notice is a passing message; a new ID means a new message.
type Notice struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

// formatScore matches the site: thousands separators, no decimals.
func formatScore(v float64) string {
	if v <= 0 || math.IsNaN(v) {
		return ""
	}
	s := strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func dayName(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.Format("Mon 2 Jan")
}

// Snapshot is the current window contents.
func (c *Core) Snapshot() UI {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.view()
}

// emit tells the window when anything it shows has changed. Never call it with c.mu held.
func (c *Core) emit() {
	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	ui := c.Snapshot()
	data, err := json.Marshal(ui)
	if err != nil || string(data) == c.lastUI {
		return
	}
	c.lastUI = string(data)
	c.o.OnUI(ui)
}

func (c *Core) status() Status {
	now := c.o.Now()
	action := func(label, method string) *Action { return &Action{Label: label, Method: method} }
	switch {
	case c.banned != "":
		return Status{Tone: "bad", Text: c.banned}
	case c.update != "":
		return Status{Tone: "bad", Text: "This version is too old. Download version " + c.update + " or newer.", Action: action("Download", "Download")}
	case c.client == nil:
		return Status{Tone: "bad", Text: "Not connected. Paste your app key from Cherry's settings page.", Action: action("Enter key", "EnterKey")}
	case c.keyBad:
		return Status{Tone: "bad", Text: "Key not accepted. Make a new one on Cherry's settings page.", Action: action("Enter a new key", "EnterKey")}
	case c.paused:
		return Status{Tone: "quiet", Text: "Paused. Runs you play now won't be sent.", Action: action("Resume", "Resume")}
	case c.folderGone:
		return Status{Tone: "bad", Text: "Stats folder not found", Action: action("Browse", "BrowseFolder")}
	case now.Before(c.rateUntil):
		return Status{Tone: "accent", Text: fmt.Sprintf("Sending too fast. Carrying on in %d s.", int(math.Ceil(c.rateUntil.Sub(now).Seconds())))}
	case c.wrongAddress:
		return Status{Tone: "accent", Text: "Can't reach Cherry at this address. Check the server setting."}
	case c.offline:
		return Status{Tone: "accent", Text: "Offline. Runs will be sent when Cherry is back."}
	case c.benchMsg != "":
		return Status{Tone: "accent", Text: c.benchMsg}
	}
	return Status{Tone: "good", Text: "Watching for new runs", Action: action("Pause", "Pause")}
}

func (c *Core) days() Days {
	d := Days{Choice: "auto", Options: []Option{{ID: "auto", Label: "Auto"}, {ID: "today", Label: "Today"}, {ID: "yesterday", Label: "Yesterday"}}, Tasks: []TaskRow{}}
	if c.armed != nil {
		d.Armed = c.armed.text
	}
	s := c.state
	if s == nil || len(s.Days.Options) != 2 {
		return d
	}
	d.Options[0].Date = dayName(s.Days.Active)
	d.Options[1].Date = dayName(s.Days.Options[0].Date)
	d.Options[2].Date = dayName(s.Days.Options[1].Date)
	switch c.manualDay {
	case "":
	case s.Days.Options[0].Date:
		d.Choice = "today"
	default:
		d.Choice = "yesterday"
	}
	if s.Days.Late && c.manualDay == "" {
		d.Late = &Late{
			Text:   "Still on last night's session. Runs go to " + dayName(s.Days.Active) + " until you start a new day.",
			Button: "Start " + dayName(s.Days.Real),
		}
	}
	day := c.chosenDay()
	if day == nil {
		return d
	}
	d.Progress = fmt.Sprintf("%d of %d done", day.Done, day.Total)
	switch {
	case day.Next != nil:
		d.UpNext = fmt.Sprintf("%s %d/%d, %s", day.Next.Block, day.Next.RunNo, day.Next.Of, day.Next.Scenario)
	case day.Total > 0:
		d.UpNext = "Plan complete"
	default:
		d.UpNext = "Nothing planned"
	}
	for _, t := range day.Open {
		detail := fmt.Sprintf("%s, %d of %d logged", t.Block, t.Logged, t.Runs)
		if t.Optional {
			detail += ", optional"
		}
		d.Tasks = append(d.Tasks, TaskRow{Key: t.Key, Scenario: t.Scenario, Detail: detail})
	}
	return d
}

// rows splits the runs into "This session" and "Waiting to send".
func (c *Core) rows() (session, waiting []Row) {
	session, waiting = []Row{}, []Row{}
	now := c.o.Now()
	blocked := c.blockedReason()
	for _, l := range c.lines {
		r := Row{ID: l.id, Time: l.at.In(c.o.Location).Format("15:04"), Scenario: l.scenario, Score: formatScore(l.score), Note: l.note, Tone: l.status, Actions: []Action{}}
		act := func(label, method string) { r.Actions = append(r.Actions, Action{Label: label, Method: method}) }
		wait := false
		switch l.status {
		case stHeld:
			wait = true
			r.Tone, r.Note = "waiting", "Waiting for your shortcut"
			act("Send", "SendNow")
			act("Discard", "Dismiss")
		case stPending:
			r.Tone, r.Note = "waiting", "Sending…"
			e := c.q.Get(l.id)
			if e != nil && (e.Attempts > 0 || blocked != "" || !c.stateOK) {
				wait = true
				switch {
				case c.keyBad:
					r.Note = "Key not accepted"
				case c.update != "":
					r.Note = "Update needed"
				case c.client == nil:
					r.Note = "Not connected"
				case now.Before(c.rateUntil):
					r.Note = "Sending too fast"
				default:
					reason := e.LastError
					if reason == "" {
						reason = "Waiting for Cherry"
					}
					r.Note = reason
					if left := e.NextAt.Sub(now); left > 0 {
						r.Note = fmt.Sprintf("%s, next try in %d s", strings.TrimSuffix(reason, "."), int(math.Ceil(left.Seconds())))
					}
				}
				act("Send now", "SendNow")
			}
		case stSent:
			act("Undo", "Undo")
		case stPractice:
			act("Undo", "Undo")
		case stUndoing:
			r.Tone, r.Note = "waiting", "Taking back…"
		case stTakenBack:
			r.Tone = "quiet"
			act("Send again", "Retry")
		case stReadError:
			r.Tone = "bad"
			act("Retry", "Retry")
			act("Dismiss", "Dismiss")
		case stBad:
			if l.retry != retryNone {
				act("Retry", "Retry")
			}
			act("Dismiss", "Dismiss")
		}
		if wait {
			waiting = append(waiting, r)
		} else {
			session = append(session, r)
		}
	}
	return session, waiting
}

func (c *Core) view() UI {
	ui := UI{
		Setup:     "key",
		Version:   c.o.Version,
		Server:    c.cfg.Server,
		DevServer: c.cfg.Server != config.DefaultServer,
		User:      User{Username: c.user, DisplayName: c.display},
		Status:    c.status(),
		Folder:    Folder{Path: c.cfg.StatsDir, Found: c.cfg.StatsDir != "" && !c.folderGone, Manual: c.cfg.StatsDirManual},
		Days:      c.days(),
		Settings: Settings{Mode: c.cfg.Mode, Hotkey: c.cfg.Hotkey, HotkeyError: c.hotkeyError,
			Sound: c.cfg.Sound, Toasts: c.cfg.Toasts, Autostart: c.cfg.Autostart},
		Notice: Notice{ID: c.noticeID, Text: c.notice},
	}
	if c.client != nil {
		ui.Setup = "folder"
		if c.cfg.SetupDone {
			ui.Setup = "done"
		}
		ui.KeyPrefix = c.prefix
	}
	if _, label, _ := c.scenarios(); label != "" {
		ui.Bench = "Viscose " + label
	}
	ui.Session, ui.Waiting = c.rows()
	ui.SendAll = c.cfg.Mode == config.ModeAuto && slices.ContainsFunc(c.lines, func(l *line) bool { return l.status == stHeld })
	return ui
}
