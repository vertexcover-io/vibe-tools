// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestQuoteArg(t *testing.T) {
	cases := map[string]string{
		"stackup":             "stackup",
		"/a/b-c_d.yaml":       "/a/b-c_d.yaml",
		"/my dir/x.yaml":      "'/my dir/x.yaml'",
		"it's":                `'it'\''s'`,
		"":                    "''",
		"$HOME":               "'$HOME'",
		"STACKUP_TMUX_SOCK=x": "STACKUP_TMUX_SOCK=x",
	}
	for in, want := range cases {
		if got := quoteArg(in); got != want {
			t.Errorf("quoteArg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunCommand(t *testing.T) {
	got := runCommand("stackup", []string{"/p/stackup.yaml", "/p/my local.yaml"}, "db")
	want := "stackup _run -f /p/stackup.yaml -f '/p/my local.yaml' db"
	if got != want {
		t.Errorf("got %q", got)
	}
}

func TestStopCommand(t *testing.T) {
	if got := stopCommand("stackup", []string{"/p/s.yaml"}, ""); got != "stackup stop -f /p/s.yaml" {
		t.Errorf("got %q", got)
	}
	if got := stopCommand("stackup", []string{"/p/s.yaml"}, "sock"); got != "STACKUP_TMUX_SOCKET=sock stackup stop -f /p/s.yaml" {
		t.Errorf("got %q", got)
	}
}

func TestServiceEnv(t *testing.T) {
	got := serviceEnv([]string{"PATH=/bin"}, map[string]string{"B": "2", "A": "1", "FORCE_COLOR": "0"})
	want := []string{"PATH=/bin", "FORCE_COLOR=1", "PYTHONUNBUFFERED=1", "A=1", "B=2", "FORCE_COLOR=0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v", got)
	}
}

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args    []string
		cmd     string
		files   []string
		layout  string
		rest    []string
		wantErr bool
	}{
		{nil, "up", []string{"stackup.yaml"}, "grid", []string{}, false},
		{[]string{"-f", "a.yaml", "-f", "b.yaml", "-l", "tabs"}, "up", []string{"a.yaml", "b.yaml"}, "tabs", []string{}, false},
		{[]string{"logs", "-f", "x.yaml", "db", "web"}, "logs", []string{"x.yaml"}, "", []string{"db", "web"}, false},
		{[]string{"_run", "db"}, "_run", []string{"stackup.yaml"}, "", []string{"db"}, false},
		{[]string{"restart", "-f", "x.yaml", "db", "web"}, "restart", []string{"x.yaml"}, "", []string{"db", "web"}, false},
		{[]string{"restart"}, "", nil, "", nil, true},
		{[]string{"stop", "-l", "grid"}, "", nil, "", nil, true},
		{[]string{"-l", "diagonal"}, "", nil, "", nil, true},
		{[]string{"attach", "extra"}, "", nil, "", nil, true},
		{[]string{"_run"}, "", nil, "", nil, true},
	}
	for _, tc := range cases {
		got, err := parseArgs(tc.args, &bytes.Buffer{})
		if tc.wantErr {
			if err == nil {
				t.Errorf("%v: want error", tc.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v: %v", tc.args, err)
			continue
		}
		if got.cmd != tc.cmd || !reflect.DeepEqual(got.files, tc.files) || got.layout != tc.layout || !slices.Equal(got.rest, tc.rest) {
			t.Errorf("%v: got %+v", tc.args, got)
		}
	}
}

func TestPrepareLogs(t *testing.T) {
	cfg := Config{Root: t.TempDir()}
	if err := prepareLogs(cfg, false); err != nil {
		t.Fatal(err)
	}
	gi, err := os.ReadFile(filepath.Join(cfg.Root, ".stackup", ".gitignore"))
	if err != nil || string(gi) != "*\n" {
		t.Errorf("gitignore = %q, %v", gi, err)
	}
	old := filepath.Join(cfg.logDir(), "db.log")
	os.WriteFile(old, []byte("old\n"), 0o644)
	if err := prepareLogs(cfg, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(old); len(b) != 0 {
		t.Errorf("log not truncated: %q", b)
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestFollowLogFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "all.log")
	ts := time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	line := func(svc, msg string) string { return formatAllLine(ts, colorTag(svc, 0), msg) }
	os.WriteFile(path, []byte(line("db", "one")+line("web", "skip")), 0o644)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out syncBuffer
	done := make(chan error)
	go func() { done <- followLog(ctx, path, []string{"db"}, &out, 10*time.Millisecond) }()

	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(line("db", "two") + line("web", "skip2"))
	f.WriteString("10:00:00 [db] par")
	time.Sleep(50 * time.Millisecond)
	f.WriteString("tial\n")
	f.Close()

	want := line("db", "one") + line("db", "two") + "10:00:00 [db] partial\n"
	deadline := time.Now().Add(2 * time.Second)
	for out.String() != want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if out.String() != want {
		t.Errorf("out = %q\nwant %q", out.String(), want)
	}
	if strings.Contains(out.String(), "skip") {
		t.Error("web lines leaked")
	}
}

func TestIsTerminalRejectsDevNull(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Error("/dev/null is not a terminal")
	}
}
