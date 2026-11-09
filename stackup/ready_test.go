// AI-generated. See PROMPT.md for the prompts and model used.

package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

func TestCheckReadyTCP(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !checkReady(context.Background(), "tcp://"+l.Addr().String()) {
		t.Error("open port should be ready")
	}
	if checkReady(context.Background(), "tcp://"+freePort(t)) {
		t.Error("closed port should not be ready")
	}
}

func TestCheckReadyHTTP(t *testing.T) {
	status := http.StatusOK
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
	plain := httptest.NewServer(h)
	defer plain.Close()
	tls := httptest.NewTLSServer(h)
	defer tls.Close()

	for _, u := range []string{plain.URL, tls.URL} {
		status = http.StatusNoContent
		if !checkReady(context.Background(), u) {
			t.Errorf("%s 204 should be ready", u)
		}
		status = http.StatusServiceUnavailable
		if checkReady(context.Background(), u) {
			t.Errorf("%s 503 should not be ready", u)
		}
	}
	if checkReady(context.Background(), "http://"+freePort(t)) {
		t.Error("nothing listening should not be ready")
	}
}

func TestWaitReadyWaitsForListener(t *testing.T) {
	addr := freePort(t)
	go func() {
		time.Sleep(150 * time.Millisecond)
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return
		}
		t.Cleanup(func() { l.Close() })
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := waitReady(ctx, "tcp://"+addr, 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Error("returned before the listener existed")
	}
}

func TestWaitReadyStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := waitReady(ctx, "tcp://"+freePort(t), 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Errorf("err = %v", err)
	}
}
