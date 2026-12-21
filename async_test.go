package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

func asyncCall(t *testing.T, th *thread, c command) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := th.run(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func asyncWait(id int) command {
	return command{Op: "request", WaitAsync: true, WaitID: strconv.Itoa(id)}
}

func TestCancelledWaitOnReadyJob(t *testing.T) {
	var th thread
	defer th.close()
	asyncCall(t, &th, command{Op: "configure"})
	v := th.clients[0]
	v.last = result{"body": "previous"}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 1; i <= 32; i++ {
		job := &requestJob{done: make(chan struct{}), cancel: cancel, out: result{"body": "ready"}}
		close(job.done)
		v.jobs = map[int]*requestJob{i: job}
		if _, err := th.run(stopped, asyncWait(i)); !errors.Is(err, context.Canceled) || v.jobs[i] != job {
			t.Fatal("cancellation lost an already completed job")
		}
	}
	if _, err := th.run(context.Background(), asyncWait(99)); err == nil {
		t.Fatal("unexpected success for a missing job")
	}
	if v.last["body"] != "previous" {
		t.Fatal("an unsuccessful wait erased the previous response")
	}
	if asyncCall(t, &th, asyncWait(32))["body"] != "ready" {
		t.Fatal("could not resume wait")
	}
}

func TestAsyncCollectBodyOptions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=windows-1251")
		if r.URL.Path != "/empty" {
			_, _ = w.Write([]byte{0xcf, 0xf0})
		}
	}))
	defer server.Close()
	var th thread
	defer th.close()
	start := func(path string) command {
		out := asyncCall(t, &th, command{Op: "request", Method: "GET", URL: server.URL + path, AsyncMode: true})
		return asyncWait(out["job"].(int))
	}
	wait := start("/")
	wait.Charset = "auto"
	if got := asyncCall(t, &th, wait)["body"]; got != "Пр" {
		t.Errorf("the wait form did not decode the original body: %q", got)
	}
	if got := asyncCall(t, &th, command{Op: "content", Charset: "base64"})["body"]; got != "z/A=" {
		t.Errorf("original bytes lost: %q", got)
	}
	wait = start("/")
	wait.Charset = "base64"
	if got := asyncCall(t, &th, wait)["body"]; got != "z/A=" {
		t.Errorf("wait did not return Base64: %q", got)
	}
	if got := asyncCall(t, &th, command{Op: "content", Charset: "auto"})["body"]; got != "Пр" {
		t.Errorf("Base64 could not be decoded after wait: %q", got)
	}
	for _, test := range []struct {
		path    string
		options requestFields
	}{
		{"/", requestFields{ContentAsJson: true}},
		{"/", requestFields{ContentLengthLimit: 1}},
		{"/empty", requestFields{ContentNotEmpty: true}},
	} {
		wait := start(test.path)
		wait.Charset, wait.requestFields = "auto", test.options
		out, err := th.run(context.Background(), wait)
		if err == nil || out["job"] == nil || len(out["jobs"].([]int)) != 0 {
			t.Errorf("wait ignored validation or lost job information: %+v, %v", test, err)
		}
	}
}

func TestAsyncIndependentResults(t *testing.T) {
	const raw = "{\"word\":\"\xcf\xf0\xe8\xe2\xe5\xf2\"}"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json; charset=windows-1251")
			_, _ = io.WriteString(w, raw)
		case "/echo":
			_, _ = io.Copy(w, r.Body)
		default:
			_, _ = io.WriteString(w, "initial")
		}
	}))
	defer server.Close()
	var th thread
	defer th.close()
	asyncCall(t, &th, command{Op: "request", Method: "GET", URL: server.URL})
	// Each BAS call ends as soon as the job starts. Finishing the caller's
	// context must not cancel an already accepted asynchronous job.
	c := command{Op: "request", Method: "GET", URL: server.URL + "/json", AsyncMode: true, Charset: "auto"}
	c.ContentAsJson = true
	first := asyncCall(t, &th, c)
	second := asyncCall(t, &th, command{Op: "request", Method: "POST", URL: server.URL + "/echo", Body: "abc", AsyncMode: true, Charset: " Base64 "})
	if first["pending"] != true || second["pending"] != true || !slices.Equal(second["jobs"].([]int), []int{1, 2}) {
		t.Fatal("incorrect job IDs")
	}
	for _, job := range th.clients[0].jobs {
		select {
		case <-job.done:
		case <-time.After(5 * time.Second):
			t.Fatal("background job stalled")
		}
	}
	if got := asyncCall(t, &th, command{Op: "content"})["body"]; got != "initial" {
		t.Fatal("uncollected job overwrote last response")
	}
	out := asyncCall(t, &th, asyncWait(2))
	if out["body"] != "YWJj" || out["parsejson"] != false || !slices.Equal(out["jobs"].([]int), []int{1}) {
		t.Fatal("wrong POST response or pending list")
	}
	if got := asyncCall(t, &th, command{Op: "content", Charset: "utf-8"})["body"]; got != "abc" {
		t.Fatal("base64 state was not transferred")
	}
	out = asyncCall(t, &th, command{Op: "request", WaitAsync: true})
	if out["job"] != 1 || out["body"] != `{"word":"Привет"}` || out["parsejson"] != true || len(out["jobs"].([]int)) != 0 {
		t.Fatal("wrong oldest pending response")
	}
	if got := asyncCall(t, &th, command{Op: "content", Charset: "base64"})["body"]; got != base64.StdEncoding.EncodeToString([]byte(raw)) {
		t.Fatal("original response bytes missing after wait")
	}
	if _, err := th.run(context.Background(), asyncWait(1)); err == nil {
		t.Fatal("collected job reused")
	}
}

func TestAsyncWaitCancellationAndErrors(t *testing.T) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-gate:
			_, _ = io.WriteString(w, "ready")
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	var th thread
	defer th.close()
	defer release()
	c := command{Op: "request", Method: "GET", URL: server.URL, AsyncMode: true}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := th.run(stopped, c); !errors.Is(err, context.Canceled) || len(th.clients[0].jobs) != 0 {
		t.Fatal("cancelled start accepted")
	}
	c.WaitAsync = true
	if _, err := th.run(context.Background(), c); err == nil {
		t.Fatal("mixed start and wait")
	}
	c.WaitAsync = false
	job := asyncCall(t, &th, c)["job"].(int)
	if _, err := th.run(stopped, asyncWait(job)); !errors.Is(err, context.Canceled) || len(th.clients[0].jobs) != 1 {
		t.Fatal("interrupted wait consumed the job")
	}
	release()
	if out := asyncCall(t, &th, asyncWait(job)); out["body"] != "ready" {
		t.Fatal("lost job after interrupted wait")
	}
	c.Attempts, c.Match, c.LogRetryErrors = 2, "missing", true
	job = asyncCall(t, &th, c)["job"].(int)
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	failed, err := th.run(ctx, asyncWait(job))
	if err == nil || failed["job"] != job || len(failed["retrylog"].([]string)) != 1 || len(th.clients[0].jobs) != 0 {
		t.Fatal("failed job did not return retry report")
	}
	if asyncCall(t, &th, command{Op: "waserror"})["failed"] != true {
		t.Fatal("job error not reported")
	}
}

func TestAsyncLimitClientIsolationAndReset(t *testing.T) {
	started := make(chan struct{}, 8)
	gate := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			started <- struct{}{}
			select {
			case <-gate:
			case <-r.Context().Done():
			}
			return
		}
		_, _ = io.WriteString(w, "free")
	}))
	defer server.Close()
	var th thread
	defer th.close()
	defer close(gate)
	c := command{Op: "request", AsyncMode: true, URL: server.URL + "/hold", Method: "GET"}
	for i := 1; i <= 8; i++ {
		if out := asyncCall(t, &th, c); out["job"] != i || len(out["jobs"].([]int)) != i {
			t.Fatal("unexpected job count")
		}
	}
	if _, err := th.run(context.Background(), c); err == nil {
		t.Fatal("accepted ninth job")
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no request started")
	}
	asyncCall(t, &th, command{Op: "client", Index: "1"})
	if _, err := th.run(context.Background(), asyncWait(1)); err == nil {
		t.Fatal("read job from a different client")
	}
	c.URL = server.URL + "/free"
	other := asyncCall(t, &th, c)
	if out := asyncCall(t, &th, asyncWait(other["job"].(int))); out["body"] != "free" {
		t.Fatal("second client blocked")
	}
	asyncCall(t, &th, command{Op: "client", Index: "0"})
	previous := th.clients[0].jobs
	asyncCall(t, &th, command{Op: "reset"})
	if len(th.clients[0].jobs) != 0 || th.clients[0].session != nil {
		t.Fatal("reset retained pending jobs")
	}
	for _, job := range previous {
		select {
		case <-job.done:
			if job.err == nil {
				t.Fatal("cancelled job unexpectedly succeeded")
			}
		default:
			t.Fatal("reset did not wait for worker shutdown")
		}
	}
	id := asyncCall(t, &th, c)["job"].(int)
	if id <= 8 {
		t.Fatal("old ID recycled after reset")
	}
	if out := asyncCall(t, &th, asyncWait(id)); out["body"] != "free" {
		t.Fatal("request after reset")
	}
}
