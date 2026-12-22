package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	cp "github.com/curlpro/curlpro"
)

// Resolve only regular local destinations. Reject UNC, device namespaces,
// drive-relative paths and NTFS alternate streams before any filesystem I/O.
func localDestination(path string) (string, error) {
	invalid := errors.New("expected a local file path without a device name or data stream")
	normalized := strings.ReplaceAll(path, "\\", "/")
	if strings.HasPrefix(normalized, "//") || strings.HasSuffix(normalized, "/") || strings.ContainsRune(path, 0) {
		return "", invalid
	}
	volume := filepath.VolumeName(path)
	if volume != "" && (len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(path)) {
		return "", invalid
	}
	if strings.Contains(path[len(volume):], ":") {
		return "", invalid
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", invalid
	}
	dir, name := filepath.Split(absolute)
	if name == "" || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || !filepath.IsLocal(name) {
		return "", invalid
	}
	local := func(p string) bool {
		if strings.HasPrefix(strings.ReplaceAll(p, "\\", "/"), "//") {
			return false
		}
		part := strings.TrimLeft(p[len(filepath.VolumeName(p)):], "/\\")
		if part != "" && !filepath.IsLocal(part) {
			return false
		}
		// IsLocal("CON.txt") depends on the Windows version. Check the
		// unadorned stem too, including for parent directory components.
		for _, component := range strings.Split(filepath.ToSlash(part), "/") {
			stem, _, _ := strings.Cut(component, ".")
			if stem = strings.TrimRight(stem, " "); stem != "" && !filepath.IsLocal(stem) {
				return false
			}
		}
		return true
	}
	if !local(absolute) {
		return "", invalid
	}
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil || !local(parent) {
		return "", invalid
	}
	return filepath.Join(parent, name), nil
}

func saveResponse(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return errors.New("response file already exists")
		}
		return errors.New("cannot create response file")
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.New("cannot write response file")
	}
	return nil
}

func (v *client) responseLimit(maxBytes int) int64 {
	limit := int64(v.config.Limit) << 20
	if maxBytes > 0 {
		limit = min(limit, int64(maxBytes))
	}
	return limit
}

// Every attempt gets a separate Request so it starts with a fresh cookie log.
func (v *client) attempt(r cp.Request, maxBytes int) (*cp.Response, error) {
	// Preserve received headers even when reading the body fails. Do() has
	// no response to report on that path; the streaming API retains it.
	if !r.TrackCookies && maxBytes == 0 && !r.CaptureRequestHeaders && r.OnExchange == nil {
		return v.session.Do(&r)
	}
	st, err := v.session.DoStream(&r)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	headersAt := time.Now()
	resp := &cp.Response{Status: st.Status, URL: st.URL, Headers: st.Headers, Proto: st.Proto, CookieChanges: st.CookieChanges,
		RawHeaders: st.RawHeaders, RequestHeaders: st.RequestHeaders, History: st.History, Preflights: st.Preflights, Cache: st.Cache, Interim: st.Interim, Conn: st.Conn}
	limit := v.responseLimit(maxBytes)
	resp.Body, err = io.ReadAll(io.LimitReader(st, limit+1))
	if st.Timing != nil {
		timing := *st.Timing
		ms := float64(time.Since(headersAt).Microseconds()) / 1000
		timing.BodyMS = &ms
		resp.Timing = &timing
	}
	resp.Trailers, resp.TrailersRaw = st.Trailers(), st.RawTrailers()
	if int64(len(resp.Body)) > limit {
		resp.Body = resp.Body[:limit]
		if err == nil {
			err = errors.New("response exceeds the configured size limit")
		}
	}
	return resp, err
}

func (v *client) sendRequest(r cp.Request, c command) (result, error) {
	var log []string
	out, err := v.doRequest(r, c, &log)
	if len(log) > 0 {
		if out == nil {
			out = result{}
		}
		out["retrylog"] = log
	}
	if name := strings.Join(strings.Fields(c.ActionName), " "); name != "" && err != nil {
		err = fmt.Errorf("%s: %w", name, err)
	}
	return out, err
}

func (v *client) doRequest(r cp.Request, c command, log *[]string) (result, error) {
	if c.Attempts < 0 || c.Attempts > 10 || c.RetryDelay < 0 || c.RetryDelay > 60000 {
		return nil, errors.New("expected 1..10 attempts and a delay of 0..60000 ms")
	}
	if c.ContentLengthLimit < 0 {
		return nil, errors.New("response byte limit cannot be negative")
	}
	if c.ContentAsJson && c.responseAsBase64() {
		return nil, errors.New("choose a text response encoding to parse JSON")
	}
	codes, err := parseStatusList(c.InputValidCodes)
	if err != nil {
		return nil, err
	}
	if c.Charset != "" {
		if _, err := decodeContent("", nil, c.Charset); err != nil {
			return nil, err
		}
	}
	if err := makeBody(&r, c); err != nil {
		return nil, err
	}
	rule, err := c.compileRule()
	if err != nil {
		return nil, err
	}
	if c.PathQuery != "" && c.responseAsBase64() {
		return nil, errors.New("JSONPath requires a text response")
	}
	attempts := max(c.Attempts, 1)
	delay := c.RetryDelay
	var destination string
	if c.FilePath != "" {
		path, err := localDestination(c.FilePath)
		if err != nil {
			return nil, err
		}
		destination = path
	}
	r.TrackCookies = c.Rollback
	var requestID uint64
	if c.Panel || watching(v.meter) {
		requestID = panelSequence.Add(1)
	}
	for attempt := 1; ; attempt++ {
		if err := r.Ctx.Err(); err != nil {
			return nil, err
		}
		if err := v.gate.wait(r.Ctx, v.config.defaults); err != nil {
			return nil, err
		}
		started := time.Now()
		var response *cp.Response
		var err error
		if c.Panel || watching(v.meter) {
			response, err = v.panelAttempt(c, r, requestID, attempt, v.reporter(c, requestID))
		} else {
			response, err = v.attempt(r, c.ContentLengthLimit)
		}
		var out result
		var reason string
		if err == nil {
			out, err = responseResult(response, c, codes)
			if err == nil {
				err = rule.check(out, c, started)
			}
			reason = fmt.Sprintf("response validation (HTTP %d)", response.Status)
		} else {
			// Only log the core's fixed error classification. Network errors
			// themselves may include URLs, headers or private proxy details.
			reason = "request failed"
			if code := cp.Code(err); code != "" {
				reason += " (" + string(code) + ")"
			}
		}
		status, size := 0, 0
		if response != nil {
			status, size = response.Status, len(response.Body)
		}
		v.meter.note(started, status, size, err)
		retry := err != nil && !cp.Permanent(err)
		if err == nil {
			err = r.Ctx.Err()
		}
		if err == nil && destination != "" {
			err = saveResponse(destination, response.Body)
		}
		if err == nil {
			if c.Charset != "" && !c.responseAsBase64() && c.PathQuery == "" {
				v.lastRaw = response.Body
			}
			return out, nil
		}
		if c.Rollback && response != nil {
			if undoErr := v.session.UndoCookies(response.CookieChanges); undoErr != nil {
				return nil, errors.New("cannot undo cookie changes")
			}
		}
		if attempt >= attempts || !retry {
			return nil, err
		}
		if c.LogRetryErrors {
			*log = append(*log, fmt.Sprintf("Attempt %d/%d: %s. Retry in %d ms", attempt, attempts, reason, delay))
		}
		if err := waitRetry(r.Ctx, delay); err != nil {
			return nil, err
		}
		if c.DelayPow {
			delay = min(60000, delay*2)
		}
	}
}

func waitRetry(ctx context.Context, delay int) error {
	if delay == 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Duration(delay) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
