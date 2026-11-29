// Package kovaak reads KovaaK's stats files: the name gives the time, the body gives the scenario and score.
package kovaak

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const stampLayout = "2006.01.02-15.04.05"

// Scenario names can contain " - " themselves, so the first group is greedy and the rest is anchored on the right.
var nameRe = regexp.MustCompile(`^(.+) - Challenge - (\d{4}\.\d{2}\.\d{2}-\d{2}\.\d{2}\.\d{2}) Stats\.csv$`)

// ErrIncomplete means the file has no finished Score line yet, usually because it is still being written.
var ErrIncomplete = errors.New("no score line yet")

// ErrTooLong means the run's id would be longer than the server accepts.
var ErrTooLong = errors.New("scenario name is too long to send")

// Name is what the filename says.
type Name struct {
	Scenario string
	Stamp    string
}

// ParseName matches "<Scenario> - Challenge - YYYY.MM.DD-HH.MM.SS Stats.csv".
func ParseName(filename string) (Name, bool) {
	m := nameRe.FindStringSubmatch(filename)
	if m == nil {
		return Name{}, false
	}
	return Name{Scenario: m[1], Stamp: m[2]}, true
}

// Time is the filename stamp, read as local time in loc.
func (n Name) Time(loc *time.Location) (time.Time, error) {
	return time.ParseInLocation(stampLayout, n.Stamp, loc)
}

// Run is one parsed stats file.
type Run struct {
	File     string
	Scenario string
	Score    float64 // 0 when the file's score is missing a usable number
	ExtID    string
	PlayedAt string // RFC 3339 with the offset in force when the run ended
	Time     time.Time
}

// Parse builds a run from a filename and the file's bytes.
func Parse(filename string, data []byte, loc *time.Location) (Run, error) {
	n, ok := ParseName(filename)
	if !ok {
		return Run{}, fmt.Errorf("not a challenge stats file: %s", filename)
	}
	t, err := n.Time(loc)
	if err != nil {
		return Run{}, fmt.Errorf("bad time in filename: %w", err)
	}

	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	lines := strings.Split(string(data), "\n")
	var score, scenario string
	haveScore := false
	for i, line := range lines {
		// The last element has no newline after it, so a "Score:" or "Scenario:" there may be half written.
		finished := i < len(lines)-1
		line = strings.TrimRight(line, "\r")
		key, rest, found := strings.Cut(line, ",")
		if !found {
			continue
		}
		switch key {
		case "Score:":
			if !finished {
				return Run{}, ErrIncomplete
			}
			score, _, _ = strings.Cut(rest, ",")
			haveScore = true
		case "Scenario:":
			if !finished {
				return Run{}, ErrIncomplete
			}
			scenario = cleanName(rest)
		}
	}
	if !haveScore {
		return Run{}, ErrIncomplete
	}
	if scenario == "" {
		scenario = n.Scenario
	}

	v, err := strconv.ParseFloat(strings.TrimSpace(score), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}

	run := Run{
		File:     filename,
		Scenario: scenario,
		Score:    v,
		ExtID:    scenario + "|" + n.Stamp,
		PlayedAt: t.Format(time.RFC3339),
		Time:     t,
	}
	// The server counts like JavaScript does, in UTF-16 units.
	if len(utf16.Encode([]rune(run.ExtID))) > 200 {
		return run, ErrTooLong
	}
	return run, nil
}

func cleanName(s string) string {
	s = strings.TrimSpace(s)
	for strings.HasSuffix(s, ",") {
		s = strings.TrimSpace(strings.TrimSuffix(s, ","))
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
	}
	return s
}

// Read parses the file at path. KovaaK's may still be writing it, so an empty, locked or unfinished file is
// tried again after wait, up to retries more times. A partial result is never returned.
func Read(path string, loc *time.Location, retries int, wait time.Duration) (Run, error) {
	var err error
	for attempt := 0; ; attempt++ {
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			var run Run
			run, err = Parse(filepath.Base(path), data, loc)
			if err == nil || errors.Is(err, ErrTooLong) {
				return run, err
			}
		}
		if attempt >= retries {
			return Run{}, err
		}
		time.Sleep(wait)
	}
}
