package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryMatchRollbackAndFile(t *testing.T) {
	var calls atomic.Int32
	var unexpected atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			unexpected.Store(true)
		}
		if calls.Add(1) == 1 {
			http.SetCookie(w, &http.Cookie{Name: "theme", Value: "temporary", Path: "/"})
			_, _ = w.Write([]byte("retry"))
			return
		}
		_, _ = w.Write([]byte("done\x00\xff"))
	}))
	defer server.Close()
	var th thread
	defer th.close()
	dst := filepath.Join(t.TempDir(), "ответ.bin")
	c := command{Op: "request", Method: "GET", URL: server.URL, Attempts: 2, Match: "done", RetryDelay: 1, Rollback: true, FilePath: dst, Encoding: "base64"}
	if _, err := th.run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || unexpected.Load() {
		t.Fatal("request isolation or attempts incorrect")
	}
	data, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(data, []byte("done\x00\xff")) {
		t.Fatal("file did not preserve raw bytes")
	}
	if _, err := th.run(context.Background(), c); err == nil {
		t.Fatal("existing destination accepted")
	}
	if calls.Load() > 3 {
		t.Fatal("file error retried the request")
	}
	if err := saveResponse(dst, []byte("different")); err == nil {
		t.Fatal("file overwritten")
	}
	if kept, err := os.ReadFile(dst); err != nil || !bytes.Equal(data, kept) {
		t.Fatal("existing file changed")
	}
	if err := os.Remove(dst); err != nil {
		t.Fatal(err)
	}
}
func TestRollbackAndMatchDefaults(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/short" {
			w.Header().Set("Content-Length", "100")
		}
		http.SetCookie(w, &http.Cookie{Name: "theme", Value: "uncommitted", Path: "/"})
		_, _ = w.Write([]byte("body"))
	}))
	defer server.Close()
	var th thread
	defer th.close()
	dst := filepath.Join(t.TempDir(), "missing.bin")
	for _, suffix := range []string{"/wrong", "/short"} {
		c := command{Op: "request", Method: "GET", URL: server.URL + suffix, Match: "absent", Rollback: true, FilePath: dst}
		if _, err := th.run(context.Background(), c); err == nil {
			t.Fatalf("%s succeeded", suffix)
		}
		if len(th.clients[0].session.Cookies()) != 0 {
			t.Fatal("cookie changes remained after failure")
		}
	}
	if calls.Load() != 2 {
		t.Fatal("unexpected automatic retry")
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed requests created output file")
	}
}
func TestCancelRetryDelay(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("body"))
	}))
	defer server.Close()
	var th thread
	defer th.close()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	c := command{Op: "request", Method: "GET", URL: server.URL, Match: "absent", Attempts: 10, RetryDelay: 60000}
	start := time.Now()
	if _, err := th.run(ctx, c); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("deadline not returned")
	}
	if calls.Load() != 1 || time.Since(start) > 2*time.Second {
		t.Fatal("retry delay not interrupted")
	}
}
func TestDestinationAndRetryLimits(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"con.txt", "NUL.json", "AuX .log", "COM9.data.bin", "LPT2.txt"} {
		if _, err := localDestination(filepath.Join(dir, name)); err == nil {
			t.Errorf("reserved destination accepted: %q", name)
		}
	}
	for _, name := range []string{".response", "content.txt", "COM10.bin", "result.json"} {
		if _, err := localDestination(filepath.Join(dir, name)); err != nil {
			t.Errorf("ordinary file %q rejected: %v", name, err)
		}
	}
	for _, name := range []string{"\\\\host\\share\\demo", "//host/share/file", "\\\\?\\C:\\demo", "\\\\.\\pipe\\demo", "C:relative", "demo.txt:stream", "demo:stream:$DATA", "NUL", "CON.txt", "PRN", "COM1", "LPT1.txt", "BAD\x00PATH", "demo/"} {
		if _, err := localDestination(name); err == nil {
			t.Errorf("path unexpectedly accepted: %q", name)
		}
	}
	var th thread
	defer th.close()
	for _, c := range []command{{Attempts: -1}, {Attempts: 11}, {RetryDelay: -1}, {RetryDelay: 60001}} {
		c.Op, c.Method = "request", "GET"
		if _, err := th.run(context.Background(), c); err == nil {
			t.Fatal("invalid limits accepted")
		}
	}
}
