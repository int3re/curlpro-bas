package main

import (
	"bytes"
	"context"
	"errors"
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

// Go's core rolls back failed handshakes and redirects. For failures during a
// body read, Do would discard the change log. Retain the stream in that case.
// Every attempt gets a separate Request so it starts with a fresh change log.
func (v *client) attempt(r cp.Request) (*cp.Response, error) {
	if !r.TrackCookies {
		return v.session.Do(&r)
	}
	st, err := v.session.DoStream(&r)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	resp := &cp.Response{Status: st.Status, URL: st.URL, Headers: st.Headers, Proto: st.Proto, CookieChanges: st.CookieChanges}
	limit := int64(v.config.Limit) << 20
	resp.Body, err = io.ReadAll(io.LimitReader(st, limit+1))
	if err == nil && int64(len(resp.Body)) > limit {
		err = errors.New("response exceeds the configured size limit")
	}
	return resp, err
}

func (v *client) doRequest(r cp.Request, c command) (*cp.Response, error) {
	if c.Attempts < 0 || c.Attempts > 10 || c.RetryDelay < 0 || c.RetryDelay > 60000 {
		return nil, errors.New("expected 1..10 attempts and a delay of 0..60000 ms")
	}
	attempts := max(c.Attempts, 1)
	var destination string
	if c.FilePath != "" {
		path, err := localDestination(c.FilePath)
		if err != nil {
			return nil, err
		}
		destination = path
	}
	r.TrackCookies = c.Rollback
	for attempt := 1; ; attempt++ {
		if err := r.Ctx.Err(); err != nil {
			return nil, err
		}
		response, err := v.attempt(r)
		if err == nil && c.Match != "" && !bytes.Contains(response.Body, []byte(c.Match)) {
			err = errors.New("response body does not contain the expected text")
		}
		retry := err != nil && !cp.Permanent(err)
		if err == nil {
			err = r.Ctx.Err()
		}
		if err == nil && destination != "" {
			err = saveResponse(destination, response.Body)
		}
		if err == nil {
			return response, nil
		}
		if c.Rollback && response != nil {
			if undoErr := v.session.UndoCookies(response.CookieChanges); undoErr != nil {
				return nil, errors.New("cannot undo cookie changes")
			}
		}
		if attempt >= attempts || !retry {
			return nil, err
		}
		if err := waitRetry(r.Ctx, c.RetryDelay); err != nil {
			return nil, err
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
