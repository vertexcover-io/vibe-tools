// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"bytes"
	"regexp"
	"testing"
	"time"
)

func TestSanitizeLine(t *testing.T) {
	cases := []struct {
		in, want string
		keep     bool
	}{
		{"hello", "hello", true},
		{"hello\r", "hello", true},
		{"50%\r75%\r100%", "100%", true},
		{"\x1b[2J\x1b[Hhello", "hello", true},
		{"\x1b[31mred\x1b[0m", "\x1b[31mred\x1b[0m", true},
		{"\x1b[1;38;5;208morange\x1b[0m", "\x1b[1;38;5;208morange\x1b[0m", true},
		{"\x1b[2K\rdone", "done", true},
		{"a\x1b[1Ab\x1b[?25l", "ab", true},
		{"\x1bcreset", "reset", true},
		{"\x1b]0;title\x07text", "text", true},
		{"", "", false},
		{"   \t", "", false},
		{"\x1b[31m  \x1b[0m", "", false},
		{"\x1b[2J", "", false},
	}
	for _, tc := range cases {
		got, keep := sanitizeLine(tc.in)
		if got != tc.want || keep != tc.keep {
			t.Errorf("sanitizeLine(%q) = %q, %v; want %q, %v", tc.in, got, keep, tc.want, tc.keep)
		}
	}
}

func TestFormatAllLine(t *testing.T) {
	ts := time.Date(2026, 1, 2, 9, 5, 7, 0, time.Local)
	got := formatAllLine(ts, colorTag("db", 1), "ready")
	want := "09:05:07 \x1b[32m[db]\x1b[0m ready\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestColorTagCyclesPalette(t *testing.T) {
	if colorTag("a", 0) == colorTag("a", 1) {
		t.Error("neighbours should differ")
	}
	if colorTag("a", 0) != colorTag("a", len(palette)) {
		t.Error("palette should wrap")
	}
}

func TestLogSinkSplitsAndSanitizes(t *testing.T) {
	var svc, all bytes.Buffer
	ts := time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	sink := &logSink{svc: &svc, all: &all, tag: "[x]", now: func() time.Time { return ts }}
	sink.Write([]byte("one\r\n\ntw"))
	sink.Write([]byte("o\n\x1b[2Jthree"))
	if svc.String() != "one\ntwo\n" {
		t.Errorf("svc before flush = %q", svc.String())
	}
	sink.Flush()
	if svc.String() != "one\ntwo\nthree\n" {
		t.Errorf("svc = %q", svc.String())
	}
	wantAll := "10:00:00 [x] one\n10:00:00 [x] two\n10:00:00 [x] three\n"
	if all.String() != wantAll {
		t.Errorf("all = %q", all.String())
	}
}

func TestLineMatches(t *testing.T) {
	ts := time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	db := formatAllLine(ts, colorTag("db", 0), "hello [client] x")
	client := formatAllLine(ts, colorTag("client", 1), "hi")
	if !lineMatches(db, nil) || !lineMatches(client, nil) {
		t.Error("no filter should match everything")
	}
	if !lineMatches(db, []string{"db"}) || lineMatches(client, []string{"db"}) {
		t.Error("db filter wrong")
	}
	if lineMatches(db, []string{"client"}) {
		t.Error("tag must be matched at the tag position only")
	}
	if !lineMatches(client, []string{"db", "client"}) {
		t.Error("multi filter wrong")
	}
	if lineMatches(formatAllLine(ts, colorTag("dbx", 0), "x"), []string{"db"}) {
		t.Error("prefix of a name must not match")
	}
}

func TestLnavFilter(t *testing.T) {
	ts := time.Date(2026, 1, 2, 10, 0, 0, 0, time.Local)
	re := regexp.MustCompile(lnavFilter([]string{"db", "a.b"}))
	cases := map[string]bool{
		formatAllLine(ts, colorTag("db", 0), "x"):        true,
		formatAllLine(ts, colorTag("a.b", 0), "x"):       true,
		formatAllLine(ts, colorTag("axb", 0), "x"):       false,
		formatAllLine(ts, colorTag("web", 0), "[db] up"): false,
	}
	for line, want := range cases {
		for _, l := range []string{line, stripANSI(line)} {
			if re.MatchString(l) != want {
				t.Errorf("match(%q) = %v, want %v", l, !want, want)
			}
		}
	}
}
