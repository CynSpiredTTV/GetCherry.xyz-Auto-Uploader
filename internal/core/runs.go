package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"cherry-app/internal/api"
	"cherry-app/internal/config"
	"cherry-app/internal/kovaak"
	"cherry-app/internal/notify"
	"cherry-app/internal/queue"
	"cherry-app/internal/watch"
)

const maxLines = 100

func (c *Core) find(id string) *line {
	for _, l := range c.lines {
		if l.id == id {
			return l
		}
	}
	return nil
}

func (c *Core) remove(id string) {
	c.lines = slices.DeleteFunc(c.lines, func(l *line) bool { return l.id == id })
}

// add puts a line at the top, replacing one for the same run.
func (c *Core) add(l *line) *line {
	c.remove(l.id)
	c.lines = append([]*line{l}, c.lines...)
	for i := len(c.lines) - 1; i >= 0 && len(c.lines) > maxLines; i-- {
		if s := c.lines[i].status; s != stPending && s != stHeld && s != stUndoing {
			c.lines = slices.Delete(c.lines, i, i+1)
		}
	}
	return l
}

// onFile receives one new stats file from the watcher.
func (c *Core) onFile(gen int, e watch.Event) {
	c.mu.Lock()
	current := gen == c.watchGen
	c.mu.Unlock()
	if !current {
		return
	}
	if e.Err != nil {
		c.mu.Lock()
		c.fileProblem(e)
		c.mu.Unlock()
		c.emit()
		return
	}
	c.handleRun(gen, e.Run)
}

func (c *Core) fileProblem(e watch.Event) {
	c.o.Log.Error("file %q: %v", e.File, e.Err)
	l := &line{id: "file:" + e.File, scenario: e.File, path: e.Path, at: c.o.Now(), status: stReadError, note: "Couldn't read this run's file"}
	if errors.Is(e.Err, kovaak.ErrTooLong) {
		l.status, l.note = stBad, "Not sent: the scenario name is too long."
		l.scenario, l.score = e.Run.Scenario, e.Run.Score
	}
	c.add(l)
}

func contains(names []string, scenario string) bool {
	s := strings.TrimSpace(scenario)
	return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), s) })
}

// scenarios is the filter list: from /state, else the one cached from last time.
func (c *Core) scenarios() (names []string, label string, at time.Time) {
	if c.state != nil {
		return c.state.Scenarios, c.state.Bench.Label, c.stateAt
	}
	if sc := c.cfg.ScenarioCache; sc != nil {
		return sc.Names, sc.Label, sc.At
	}
	return nil, "", time.Time{}
}

// handleRun filters a run and sends or holds it. gen 0 means a retry asked for by the user.
func (c *Core) handleRun(gen int, run kovaak.Run) {
	c.mu.Lock()
	names, label, at := c.scenarios()
	stale := names != nil && !contains(names, run.Scenario) && c.o.Now().Sub(at) > time.Minute
	c.mu.Unlock()
	if stale { // the user may have changed difficulty on the site
		c.refresh()
	}

	c.mu.Lock()
	defer func() {
		c.mu.Unlock()
		c.emit()
	}()
	if gen != 0 && gen != c.watchGen || c.banned != "" {
		return
	}
	names, label, _ = c.scenarios()
	l := &line{id: run.ExtID, scenario: run.Scenario, score: run.Score, at: run.Time}
	switch {
	case run.Score <= 0:
		l.status, l.note = stBad, "Score was 0, not sent"
		c.o.Log.Info("file %q: %s score %v, skipped", run.File, run.Scenario, run.Score)
		c.add(l)
	case names != nil && !contains(names, run.Scenario):
		l.status, l.note = stQuiet, "Not in Viscose "+label+", not sent"
		c.o.Log.Info("file %q: %s score %v, not in Viscose %s", run.File, run.Scenario, run.Score, label)
		c.add(l)
		if key := strings.ToLower(run.Scenario); !c.toldNotViscose[key] {
			c.toldNotViscose[key] = true
			c.toast(run.Scenario + " isn't part of Viscose " + label + ", so it wasn't sent.")
		}
	default:
		l.body = api.RunBody{Scenario: run.Scenario, Score: run.Score, PlayedAt: run.PlayedAt, ExtID: run.ExtID, Day: "auto"}
		c.add(l)
		if c.cfg.Mode == config.ModeHotkey {
			l.status = stHeld
			c.o.Log.Info("file %q: %s score %v, held", run.File, run.Scenario, run.Score)
			c.sound(notify.Held)
		} else {
			c.o.Log.Info("file %q: %s score %v, queued", run.File, run.Scenario, run.Score)
			c.enqueue(l)
		}
	}
}

// enqueue puts a run in the queue with the day and task in force now. The body is not rebuilt later.
func (c *Core) enqueue(l *line) {
	c.checkDayChoice()
	body := l.body
	body.Day = "auto"
	if c.manualDay != "" {
		body.Day = c.manualDay
	}
	body.Task = ""
	if a := c.armed; a != nil && strings.EqualFold(strings.TrimSpace(a.scenario), strings.TrimSpace(body.Scenario)) {
		body.Task, c.armed = a.key, nil
	}
	c.put(l, body)
}

func (c *Core) put(l *line, body api.RunBody) {
	now := c.o.Now()
	l.status, l.note, l.body, l.retry = stPending, "", body, retryNone
	c.q.Add(queue.Entry{ExtID: body.ExtID, Body: body, File: body.ExtID, AddedAt: now, NextAt: now, User: c.user})
	c.wakeSender()
}

// ---------- what the user does to a run ----------

// SendNow sends a held run, or tries a queued one again straight away.
func (c *Core) SendNow(id string) string {
	c.mu.Lock()
	if l := c.find(id); l != nil && l.status == stHeld {
		c.enqueue(l)
	} else if e := c.q.Get(id); e != nil {
		c.q.Defer(id, e.LastError, c.o.Now())
		c.wakeSender()
	}
	c.mu.Unlock()
	c.emit()
	return ""
}

// SendNewest is the hotkey: the newest waiting run goes.
func (c *Core) SendNewest() {
	c.mu.Lock()
	for _, l := range c.lines {
		if l.status == stHeld {
			c.o.Log.Info("shortcut: sending %s", l.id)
			c.enqueue(l)
			break
		}
	}
	c.mu.Unlock()
	c.emit()
}

// SendAll sends every held run, oldest first.
func (c *Core) SendAll() string {
	c.mu.Lock()
	for i := len(c.lines) - 1; i >= 0; i-- {
		if c.lines[i].status == stHeld {
			c.enqueue(c.lines[i])
		}
	}
	c.mu.Unlock()
	c.emit()
	return ""
}

// Dismiss takes a line off the list, discarding the run if it was held.
func (c *Core) Dismiss(id string) string {
	c.mu.Lock()
	if l := c.find(id); l != nil && l.status != stPending && l.status != stUndoing {
		c.remove(id)
	}
	c.mu.Unlock()
	c.emit()
	return ""
}

// Retry reads a file again, resends a refused run, or sends a taken-back run again.
func (c *Core) Retry(id string) string {
	c.mu.Lock()
	l := c.find(id)
	switch {
	case l == nil:
		c.mu.Unlock()
	case l.status == stReadError:
		path := l.path
		c.mu.Unlock()
		run, err := kovaak.Read(path, c.o.Location, 0, 0)
		if err != nil {
			return "Still couldn't read this run's file."
		}
		c.mu.Lock()
		c.remove(id)
		c.mu.Unlock()
		c.handleRun(0, run)
	case l.status == stTakenBack || l.status == stBad && l.retry != retryNone:
		body := l.body
		if l.retry == retryNoOverride {
			body.Day, body.Task = "auto", ""
		}
		c.put(l, body)
		c.mu.Unlock()
	default:
		c.mu.Unlock()
	}
	c.emit()
	return ""
}

// Undo takes back a run the app sent. The app never resends it by itself.
func (c *Core) Undo(id string) string {
	c.mu.Lock()
	l := c.find(id)
	if l == nil || l.status != stSent && l.status != stPractice {
		c.mu.Unlock()
		return ""
	}
	if msg := c.blockedReason(); msg != "" {
		c.mu.Unlock()
		return msg
	}
	l.undoFrom, l.status = l.status, stUndoing
	client, gen, tz := c.client, c.gen, c.tz()
	ext := l.body.ExtID
	c.mu.Unlock()
	c.emit()

	err := client.DeleteRun(c.ctx, ext, tz)

	c.mu.Lock()
	msg := ""
	if gen == c.gen {
		switch e := api.AsError(err); {
		case err == nil:
			c.answered()
			l.status, l.note = stTakenBack, "Taken back"
			c.stateDue = c.o.Now()
		case e.Kind == api.KindNotFound:
			l.status, l.note = stTakenBack, "Already removed on Cherry"
			c.stateDue = c.o.Now()
		default:
			l.status = l.undoFrom
			c.requestFailed(e)
			msg = "Couldn't take that run back. " + e.Message
		}
	}
	c.mu.Unlock()
	c.emit()
	return msg
}

// blockedReason is why no request may be made right now, or "".
func (c *Core) blockedReason() string {
	switch {
	case c.client == nil:
		return "The app is not connected."
	case c.banned != "":
		return c.banned
	case c.update != "":
		return "This version of the Cherry app is too old."
	case c.keyBad:
		return "Cherry didn't accept the key. Enter a new one."
	case c.o.Now().Before(c.rateUntil):
		return "Sending too fast. Try again in a moment."
	}
	return ""
}

// ---------- sending ----------

func (c *Core) sendLoop() {
	defer c.wg.Done()
	t := time.NewTicker(c.o.Tick)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.wake:
		case <-t.C:
		}
		c.sendOne()
	}
}

// sendOne posts the oldest run that is due, if anything may be sent now.
func (c *Core) sendOne() {
	c.mu.Lock()
	now := c.o.Now()
	// nothing goes before a /state has succeeded: it says which queued runs are already on Cherry
	if c.stopped || c.blockedReason() != "" || !c.stateOK || now.Sub(c.lastPost) < c.o.Gap {
		c.mu.Unlock()
		return
	}
	c.expireQueue()
	e := c.q.Due(now)
	if e == nil {
		c.mu.Unlock()
		return
	}
	if e.User != "" && e.User != c.user {
		c.o.Log.Info("dropping %s: it was played as @%s", e.ExtID, e.User)
		c.q.Remove(e.ExtID)
		c.remove(e.ExtID)
		c.mu.Unlock()
		c.emit()
		return
	}
	body, client, gen := e.Body, c.client, c.gen
	c.lastPost = now
	c.mu.Unlock()

	res, err := client.PostRun(c.ctx, body)

	c.mu.Lock()
	if gen == c.gen && c.ctx.Err() == nil {
		if err == nil {
			c.sentOK(body, res)
		} else {
			c.sendFailed(body, api.AsError(err))
		}
	}
	c.mu.Unlock()
	c.emit()
}

func (c *Core) lineFor(body api.RunBody) *line {
	if l := c.find(body.ExtID); l != nil {
		return l
	}
	t, _ := time.Parse(time.RFC3339, body.PlayedAt)
	return c.add(&line{id: body.ExtID, scenario: body.Scenario, score: body.Score, at: t, body: body})
}

func (c *Core) sentOK(body api.RunBody, res *api.RunResult) {
	c.q.Remove(body.ExtID)
	c.answered()
	c.lastSend = c.o.Now()
	c.stateDue = c.lastSend.Add(c.o.AfterSend)

	l := c.lineFor(body)
	l.status, l.note, l.body = stSent, res.Label, body
	if res.Practice {
		l.status = stPractice
	}
	l.score, l.scenario = res.Score, res.Scenario
	c.o.Log.Info("sent %s: %s, dup %v", body.ExtID, res.Label, res.Dup)

	if c.outage {
		if !res.Dup {
			c.savedSent++
		}
		c.endOutage()
		return
	}
	if res.Dup { // a resend: it was announced the first time
		return
	}
	what := l.scenario + " " + formatScore(l.score)
	if res.Practice {
		c.toast(what + ", added as practice.")
		c.sound(notify.Practice)
	} else {
		c.toast(fmt.Sprintf("%s, logged to %s. %d of %d done.", what, res.Label, res.Done, res.Total))
		c.sound(notify.Sent)
	}
}

// endOutage announces the saved runs once the queue has drained.
func (c *Core) endOutage() {
	if !c.outage || c.q.Len() > 0 {
		return
	}
	if c.savedSent > 0 {
		c.toast("Back online. Sent " + plural(c.savedSent, "saved run.", "saved runs."))
		c.sound(notify.Sent)
	}
	c.outage, c.savedSent = false, 0
}

// answered records a successful request: whatever was waiting can go now.
func (c *Core) answered() {
	c.offline, c.wrongAddress, c.benchMsg = false, false, ""
	c.q.ResetAll(c.o.Now())
	c.wakeSender()
}

func (c *Core) goOffline() {
	c.offline = true
	if !c.outage {
		c.outage = true
		c.toast("Can't reach Cherry. Your runs are saved and will be sent when it's back.")
	}
}

// requestFailed applies the failures that concern every request, whatever was being asked.
func (c *Core) requestFailed(e *api.Error) {
	switch e.Kind {
	case api.KindKey:
		c.keyBad = true
		if !c.toldKey {
			c.toldKey = true
			c.toast("Your Cherry app key stopped working. Make a new one on the settings page.")
			c.sound(notify.Error)
		}
	case api.KindBanned:
		c.banned = e.Message
		c.q.Clear()
		c.lines = slices.DeleteFunc(c.lines, func(l *line) bool { return l.status == stPending || l.status == stHeld })
		c.stopWatching()
	case api.KindUpdate:
		c.update = e.MinVersion
		c.updateNeeded()
	case api.KindRate:
		c.rateUntil = c.o.Now().Add(e.RetryAfter)
	case api.KindBench:
		c.benchMsg = e.Message
	case api.KindOffline:
		c.goOffline()
	case api.KindBug:
		c.o.Log.Error("the server rejected the app's request, which is a bug in the app: %v", e)
	}
}

func (c *Core) updateNeeded() {
	if !c.toldUpdate {
		c.toldUpdate = true
		c.toast("This version of the Cherry app is too old. Download the new one from Cherry's settings page.")
		c.sound(notify.Error)
	}
}

// sendFailed applies the answer table of spec section 7.8 to a run post.
func (c *Core) sendFailed(body api.RunBody, e *api.Error) {
	now := c.o.Now()
	id := body.ExtID
	refused := func(note string, retry int) {
		c.offline, c.wrongAddress = false, false
		c.q.Remove(id)
		l := c.lineFor(body)
		l.status, l.note, l.retry, l.body = stBad, note, retry, body
		c.endOutage()
	}
	announce := func() {
		l := c.lineFor(body)
		c.toast(l.scenario + " " + formatScore(l.score) + " wasn't sent. " + e.Message)
		c.sound(notify.Error)
	}
	c.o.Log.Info("run %s not accepted: %d %s", id, e.Status, e.Code)

	switch e.Kind {
	case api.KindBug:
		c.o.Log.Error("bug: the server rejected this request: %+v: %v", body, e)
		refused("Not sent: "+e.Message, retryNone)
	case api.KindNotViscose:
		refused("Not in Viscose", retryNone)
		c.lineFor(body).status = stQuiet
		c.stateDue = now
	case api.KindOtherBench:
		_, mine, _ := c.scenarios()
		refused(fmt.Sprintf("Not sent: this scenario is from Viscose %s and you are training on %s.", title(e.Bench), mine), retrySame)
		announce()
		c.stateDue = now
	case api.KindRefused:
		retry := retryNone
		switch e.Code {
		case "bad_day":
			retry = retryNoOverride
			if c.manualDay != "" {
				c.manualDay = ""
				c.tell("Back to Auto")
			}
		case "bad_task":
			retry = retryNoOverride
		case "future":
			retry = retrySame
		}
		refused("Not sent: "+e.Message, retry)
		announce()
	case api.KindBusy:
		if entry := c.q.Get(id); entry != nil && !entry.BusyRetried {
			entry.BusyRetried = true
			c.q.Defer(id, "", now.Add(time.Second))
			c.lastPost = now.Add(time.Second - c.o.Gap) // the one quick retry is not held back by pacing
		} else {
			c.q.Failed(id, "Cherry was busy", now)
		}
	case api.KindBench:
		c.requestFailed(e)
		c.q.Failed(id, e.Message, now)
	case api.KindNotFound:
		c.wrongAddress = true
		c.q.Failed(id, "Can't reach Cherry at this address", now)
	case api.KindOffline:
		c.requestFailed(e)
		c.q.Failed(id, "Offline", now)
	case api.KindRate:
		c.requestFailed(e)
		c.q.Defer(id, "Sending too fast", c.rateUntil)
	default: // key, banned, update: the run stays queued (banned clears everything)
		c.requestFailed(e)
	}
}

func (c *Core) expireQueue() {
	for _, e := range c.q.Expire(c.o.Now()) {
		l := c.lineFor(e.Body)
		l.status, l.note, l.retry = stBad, "Not sent: too old to send from the app. Add it on the site.", retryNone
		c.o.Log.Info("run %s is too old to send", e.ExtID)
	}
}
