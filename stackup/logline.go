// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

var (
	palette  = []int{36, 32, 33, 35, 34, 31, 96, 92, 93, 95, 94, 91}
	escapeRe = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[78c=>]`)
	sgrRe    = regexp.MustCompile(`^\x1b\[[0-9;]*m$`)
)

func sanitizeLine(s string) (string, bool) {
	s = strings.TrimRight(s, "\r")
	if i := strings.LastIndex(s, "\r"); i >= 0 {
		s = s[i+1:]
	}
	s = escapeRe.ReplaceAllStringFunc(s, func(seq string) string {
		if sgrRe.MatchString(seq) {
			return seq
		}
		return ""
	})
	if strings.TrimSpace(stripANSI(s)) == "" {
		return "", false
	}
	return s, true
}

func stripANSI(s string) string {
	return escapeRe.ReplaceAllString(s, "")
}

func colorTag(name string, index int) string {
	return fmt.Sprintf("\x1b[%dm[%s]\x1b[0m", palette[index%len(palette)], name)
}

func formatAllLine(t time.Time, tag, line string) string {
	return t.Format("15:04:05") + " " + tag + " " + line + "\n"
}

func lineMatches(line string, services []string) bool {
	if len(services) == 0 {
		return true
	}
	plain := stripANSI(line)
	_, rest, ok := strings.Cut(plain, " ")
	if !ok {
		return false
	}
	for _, s := range services {
		if strings.HasPrefix(rest, "["+s+"]") {
			return true
		}
	}
	return false
}

func lnavFilter(services []string) string {
	quoted := make([]string, len(services))
	for i, s := range services {
		quoted[i] = regexp.QuoteMeta(s)
	}
	return `^\S+ (?:\x1b\[[0-9;]*m)?\[(?:` + strings.Join(quoted, "|") + `)\]`
}

type logSink struct {
	svc io.Writer
	all io.Writer
	tag string
	now func() time.Time
	buf []byte
}

func (s *logSink) Write(p []byte) (int, error) {
	s.buf = append(s.buf, p...)
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		s.emit(string(s.buf[:i]))
		s.buf = s.buf[i+1:]
	}
}

func (s *logSink) Flush() {
	if len(s.buf) > 0 {
		s.emit(string(s.buf))
	}
	s.buf = nil
}

func (s *logSink) emit(raw string) {
	line, keep := sanitizeLine(raw)
	if !keep {
		return
	}
	io.WriteString(s.svc, line+"\n")
	io.WriteString(s.all, formatAllLine(s.now(), s.tag, line))
}
