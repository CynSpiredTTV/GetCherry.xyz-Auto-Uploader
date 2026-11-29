package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const key = "ck_ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"

func server(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return New(s.URL, key, "0.1.0")
}

func TestHeadersAndBody(t *testing.T) {
	var got *http.Request
	var body string
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.WriteHeader(201)
		w.Write([]byte(`{"ok":true,"label":"Warm-up 1/2"}`))
	})
	res, err := c.PostRun(context.Background(), RunBody{Scenario: "A", Score: 1.5, PlayedAt: "p", ExtID: "e", Day: "auto"})
	if err != nil || res.Label != "Warm-up 1/2" {
		t.Fatal(res, err)
	}
	for h, want := range map[string]string{
		"Authorization": "Bearer " + key,
		"X-Cherry-App":  "0.1.0",
		"Content-Type":  "application/json",
		"User-Agent":    "CherryApp/0.1.0 (Windows)",
	} {
		if v := got.Header.Get(h); v != want {
			t.Errorf("%s = %q", h, v)
		}
	}
	if _, ok := got.Header["Origin"]; ok {
		t.Error("Origin must not be sent")
	}
	if got.URL.Path != "/api/app/v1/run" || got.URL.RawQuery != "" {
		t.Error("url", got.URL)
	}
	if body != `{"scenario":"A","score":1.5,"played_at":"p","ext_id":"e","day":"auto"}` {
		t.Error("body", body)
	}
}

func TestStateSendsTimeZone(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("tz") != "-300" || r.Header.Get("Content-Type") != "" {
			t.Error("bad request", r.URL, r.Header)
		}
		w.Write([]byte(`{"user":{"username":"x"},"bench":{"label":"Medium"}}`))
	})
	s, err := c.State(context.Background(), -300)
	if err != nil || s.Bench.Label != "Medium" {
		t.Fatal(s, err)
	}
}

func TestAnswerTable(t *testing.T) {
	cases := []struct {
		status int
		body   string
		kind   Kind
	}{
		{400, `{"code":"bad_request"}`, KindBug},
		{400, `{"code":"bad_ext_id"}`, KindBug},
		{400, `{"code":"bad_time"}`, KindBug},
		{400, `{"code":"bad_tz"}`, KindBug},
		{401, `{"code":"key"}`, KindKey},
		{403, `{"code":"banned"}`, KindBanned},
		{403, `{"code":"browser"}`, KindBug},
		{404, `{"code":"not_found"}`, KindNotFound},
		{404, `<html>nope</html>`, KindNotFound},
		{409, `{"code":"busy"}`, KindBusy},
		{409, `{"code":"bench"}`, KindBench},
		{413, `{"code":"too_large"}`, KindBug},
		{415, `{"code":"bad_request"}`, KindBug},
		{422, `{"code":"not_viscose"}`, KindNotViscose},
		{422, `{"code":"other_bench","bench":"hard"}`, KindOtherBench},
		{422, `{"code":"bad_score"}`, KindRefused},
		{422, `{"code":"future"}`, KindRefused},
		{422, `{"code":"too_old"}`, KindRefused},
		{422, `{"code":"too_fast"}`, KindRefused},
		{422, `{"code":"bad_day"}`, KindRefused},
		{422, `{"code":"bad_task"}`, KindRefused},
		{422, `{"code":"full"}`, KindRefused},
		{426, `{"code":"update","min_version":"0.2.0"}`, KindUpdate},
		{429, `{"code":"rate","retry_after":12}`, KindRate},
		{500, `{"error":"x"}`, KindOffline},
		{502, `bad gateway`, KindOffline},
		{302, ``, KindOffline},
		{200, `not json`, KindOffline},
	}
	for _, tc := range cases {
		c := server(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			w.Write([]byte(tc.body))
		})
		_, err := c.PostRun(context.Background(), RunBody{})
		if err == nil || AsError(err).Kind != tc.kind {
			t.Errorf("%d %s: got %v", tc.status, tc.body, err)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	cases := []struct {
		header, body string
		want         time.Duration
	}{
		{"30", `{"code":"rate","retry_after":12}`, 12 * time.Second},
		{"30", `{"code":"rate"}`, 30 * time.Second},
		{"", `{"error":"Slow down."}`, 60 * time.Second},
	}
	for _, tc := range cases {
		c := server(t, func(w http.ResponseWriter, r *http.Request) {
			if tc.header != "" {
				w.Header().Set("Retry-After", tc.header)
			}
			w.WriteHeader(429)
			w.Write([]byte(tc.body))
		})
		_, err := c.State(context.Background(), 0)
		if got := AsError(err).RetryAfter; got != tc.want {
			t.Errorf("%v: %v", tc, got)
		}
	}
}

func TestNetworkErrorHidesKey(t *testing.T) {
	var log strings.Builder
	c := New("http://127.0.0.1:1", key, "0.1.0")
	c.Logf = func(f string, a ...any) { log.WriteString(f) }
	_, err := c.State(context.Background(), 0)
	if AsError(err).Kind != KindOffline || strings.Contains(err.Error()+log.String(), key) {
		t.Fatal(err)
	}
}
