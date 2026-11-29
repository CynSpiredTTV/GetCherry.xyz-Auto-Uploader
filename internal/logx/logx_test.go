package logx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const key = "ck_ABCDefgh1234567890abcdefghijKLMN"

func TestKeyNeverReachesTheFile(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l.Info("saved %s", key)
	l.Error("request failed: %v", errors.New("header Authorization: Bearer "+key+" rejected"))
	l.Info("prefix %s", key[:7])
	l.Close()
	data, _ := os.ReadFile(filepath.Join(dir, "cherry.log"))
	s := string(data)
	if strings.Contains(s, key) || strings.Contains(s, key[:10]) {
		t.Fatal("key in log:", s)
	}
	if !strings.Contains(s, "prefix ck_ABCD\n") {
		t.Error("the 7 character prefix may be logged:", s)
	}
}

func TestRotates(t *testing.T) {
	dir := t.TempDir()
	l, _ := Open(dir)
	defer l.Close()
	line := strings.Repeat("x", 1000)
	for range 2500 {
		l.Info("%s", line)
	}
	for _, name := range []string{"cherry.log", "cherry.log.1"} {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || st.Size() > maxSize {
			t.Fatal(name, err)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Error("only one old file is kept")
	}
}
