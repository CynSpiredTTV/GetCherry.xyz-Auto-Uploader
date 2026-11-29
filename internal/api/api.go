// Package api is the client half of Cherry's app API (app-api.js on the site).
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Kind says what the app should do about a failed request.
type Kind int

const (
	KindOffline    Kind = iota // no usable answer: keep the run and try again
	KindBug                    // the app built a bad request
	KindKey                    // the key is not accepted
	KindBanned                 // the account is suspended
	KindNotFound               // wrong address, or on DELETE a run that is already gone
	KindBusy                   // two runs raced for one slot
	KindBench                  // the user's difficulty is unavailable
	KindNotViscose             // not a Viscose scenario
	KindOtherBench             // Viscose, but another difficulty
	KindRefused                // the run was refused and must not be resent by itself
	KindUpdate                 // the app is too old
	KindRate                   // too many requests
)

// Error is a failed request.
type Error struct {
	Kind       Kind
	Status     int
	Code       string
	Message    string // the server's sentence, written for the user
	RetryAfter time.Duration
	MinVersion string
	Bench      string
}

func (e *Error) Error() string {
	return fmt.Sprintf("status %d %s: %s", e.Status, e.Code, e.Message)
}

// RunBody is the exact body of POST /run. Task is left out when not overriding.
type RunBody struct {
	Scenario string  `json:"scenario"`
	Score    float64 `json:"score"`
	PlayedAt string  `json:"played_at"`
	ExtID    string  `json:"ext_id"`
	Day      string  `json:"day"`
	Task     string  `json:"task,omitempty"`
}

// RunResult is what POST /run answers.
type RunResult struct {
	OK       bool    `json:"ok"`
	Dup      bool    `json:"dup"`
	Date     string  `json:"date"`
	Block    string  `json:"block"`
	Scenario string  `json:"scenario"`
	Score    float64 `json:"score"`
	RunNo    int     `json:"run_no"`
	Label    string  `json:"label"`
	Practice bool    `json:"practice"`
	Done     int     `json:"done"`
	Total    int     `json:"total"`
	ExtID    string  `json:"ext_id"`
}

// Next is the next planned run of a day.
type Next struct {
	Scenario string `json:"scenario"`
	Block    string `json:"block"`
	RunNo    int    `json:"run_no"`
	Of       int    `json:"of"`
	Key      string `json:"key"`
}

// Task is a task with free runs.
type Task struct {
	Key      string `json:"key"`
	Scenario string `json:"scenario"`
	Block    string `json:"block"`
	Runs     int    `json:"runs"`
	Logged   int    `json:"logged"`
	Optional bool   `json:"optional"`
}

// Day is one day's view of the plan.
type Day struct {
	Date  string `json:"date"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Next  *Next  `json:"next"`
	Open  []Task `json:"open"`
}

// Sent is a run the app already sent.
type Sent struct {
	ExtID    string  `json:"ext_id"`
	Block    string  `json:"block"`
	RunNo    int     `json:"run_no"`
	Score    float64 `json:"score"`
	Scenario string  `json:"scenario"`
}

// State is what GET /state answers.
type State struct {
	User struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
	} `json:"user"`
	Bench struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"bench"`
	Scenarios []string `json:"scenarios"`
	Days      struct {
		Real    string `json:"real"`
		Active  string `json:"active"`
		Late    bool   `json:"late"`
		Options []Day  `json:"options"`
	} `json:"days"`
	Sent       []Sent `json:"sent"`
	MinVersion string `json:"min_version"`
}

// Client talks to one server with one key.
type Client struct {
	server  string
	key     string
	version string
	http    *http.Client
	// Logf records method, path, status, code and duration. It is never given the key.
	Logf func(format string, args ...any)
}

var shared = &http.Client{
	Timeout: 10 * time.Second,
	// a redirect is never followed: the key goes to the configured server and nowhere else
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// New makes a client for a server address such as https://getcherry.xyz.
func New(server, key, version string) *Client {
	return &Client{server: server, key: key, version: version, http: shared, Logf: func(string, ...any) {}}
}

func (c *Client) do(ctx context.Context, method, path, query string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return &Error{Kind: KindBug, Message: err.Error()}
		}
		rd = bytes.NewReader(b)
	}
	u := c.server + "/api/app/v1" + path
	if query != "" {
		u += "?" + query
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return &Error{Kind: KindOffline, Message: "The server address is not valid."}
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("X-Cherry-App", c.version)
	req.Header.Set("User-Agent", "CherryApp/"+c.version+" (Windows)")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	started := time.Now()
	res, err := c.http.Do(req)
	if err != nil {
		c.Logf("%s %s failed after %v: %v", method, path, time.Since(started).Round(time.Millisecond), err)
		return &Error{Kind: KindOffline, Message: "Can't reach Cherry."}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	took := time.Since(started).Round(time.Millisecond)
	if err != nil {
		c.Logf("%s %s %d, answer cut off after %v", method, path, res.StatusCode, took)
		return &Error{Kind: KindOffline, Status: res.StatusCode, Message: "Can't reach Cherry."}
	}

	if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusCreated {
		if err := json.Unmarshal(data, out); err != nil {
			c.Logf("%s %s %d, answer is not JSON (%v)", method, path, res.StatusCode, took)
			return &Error{Kind: KindOffline, Status: res.StatusCode, Message: "Cherry sent an answer the app can't read."}
		}
		c.Logf("%s %s %d %v", method, path, res.StatusCode, took)
		return nil
	}

	e := failure(res.StatusCode, res.Header, data)
	c.Logf("%s %s %d %s %v", method, path, e.Status, e.Code, took)
	return e
}

// failure maps one error answer to what the app does about it (spec section 7.8).
func failure(status int, h http.Header, data []byte) *Error {
	var b struct {
		Error      string  `json:"error"`
		Code       string  `json:"code"`
		RetryAfter float64 `json:"retry_after"`
		MinVersion string  `json:"min_version"`
		Bench      string  `json:"bench"`
	}
	_ = json.Unmarshal(data, &b) // some errors are not JSON; the status still says enough
	e := &Error{Status: status, Code: b.Code, Message: b.Error, MinVersion: b.MinVersion, Bench: b.Bench}
	if e.Message == "" {
		e.Message = fmt.Sprintf("Cherry answered with error %d.", status)
	}

	switch {
	case status == 401:
		e.Kind = KindKey
	case status == 403 && b.Code == "banned":
		e.Kind = KindBanned
	case status == 403 && b.Code == "browser":
		e.Kind = KindBug
	case status == 404:
		e.Kind = KindNotFound
	case status == 409 && b.Code == "busy":
		e.Kind = KindBusy
	case status == 409:
		e.Kind = KindBench
	case status == 400 || status == 413 || status == 415:
		e.Kind = KindBug
	case status == 422 && b.Code == "not_viscose":
		e.Kind = KindNotViscose
	case status == 422 && b.Code == "other_bench":
		e.Kind = KindOtherBench
	case status == 422:
		e.Kind = KindRefused
	case status == 426:
		e.Kind = KindUpdate
	case status == 429:
		e.Kind = KindRate
		secs := b.RetryAfter
		if secs <= 0 {
			secs, _ = strconv.ParseFloat(h.Get("Retry-After"), 64)
		}
		if secs <= 0 {
			secs = 60 // the site-wide limit says nothing about how long
		}
		e.RetryAfter = time.Duration(secs * float64(time.Second))
	default:
		e.Kind = KindOffline
	}
	return e
}

// AsError unwraps a failed request.
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Kind: KindOffline, Message: "Can't reach Cherry."}
}

// State is GET /state. tz is minutes east of UTC.
func (c *Client) State(ctx context.Context, tz int) (*State, error) {
	var s State
	if err := c.do(ctx, http.MethodGet, "/state", url.Values{"tz": {strconv.Itoa(tz)}}.Encode(), nil, &s); err != nil {
		return nil, err
	}
	if s.User.Username == "" {
		return nil, &Error{Kind: KindOffline, Status: 200, Message: "Cherry sent an answer the app can't read."}
	}
	return &s, nil
}

// PostRun is POST /run.
func (c *Client) PostRun(ctx context.Context, b RunBody) (*RunResult, error) {
	var r RunResult
	if err := c.do(ctx, http.MethodPost, "/run", "", b, &r); err != nil {
		return nil, err
	}
	if !r.OK {
		return nil, &Error{Kind: KindOffline, Status: 200, Message: "Cherry sent an answer the app can't read."}
	}
	return &r, nil
}

// DeleteRun is DELETE /run: take back a run the app sent.
func (c *Client) DeleteRun(ctx context.Context, extID string, tz int) error {
	var r struct {
		OK bool `json:"ok"`
	}
	body := map[string]any{"ext_id": extID, "tz": tz}
	if err := c.do(ctx, http.MethodDelete, "/run", "", body, &r); err != nil {
		return err
	}
	return nil
}

// NewDay is POST /newday.
func (c *Client) NewDay(ctx context.Context, tz int) error {
	var r struct {
		OK bool `json:"ok"`
	}
	return c.do(ctx, http.MethodPost, "/newday", "", map[string]any{"tz": tz}, &r)
}
