package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	cp "github.com/curlpro/curlpro"
)

type progress struct{ Bytes, Total, BytesPerSecond, Percent, SecondsLeft int64 }
type counter struct {
	io.Reader
	n int64
}

func (r *counter) Read(p []byte) (int, error) { n, e := r.Reader.Read(p); r.n += int64(n); return n, e }

func (v *client) diagnose(ctx context.Context, c command) (result, error) {
	address, e := compose(v.config.defaults, c)
	if e != nil {
		return nil, e
	}
	c.URL = address
	r, e := v.prepareRequest(ctx, c)
	if e != nil {
		return nil, e
	}
	r.CacheMode = "no-store"
	if e = v.gate.wait(ctx, v.config.defaults); e != nil {
		return nil, e
	}
	id := panelSequence.Add(1)
	start := time.Now()
	resp, e := v.panelAttempt(c, *r, id, 1, v.reporter(c, id))
	if e != nil {
		v.meter.note(start, 0, 0, e)
		return nil, e
	}
	v.meter.note(start, resp.Status, 0, nil)
	data := result{"status": resp.Status, "protocol": resp.Proto, "elapsedMS": time.Since(start).Milliseconds()}
	if x := resp.Conn; x != nil {
		data["dnsMS"] = x.DNSMS
		data["connectMS"] = x.ConnectMS
		data["tlsMS"] = x.TLSMS
		data["reused"] = x.Reused
	}
	if resp.Timing != nil {
		data["waitMS"] = resp.Timing.WaitMS
	}
	return result{"value": data}, nil
}

// File bodies go straight to disk. The native sniffer receives headers, size
// and transfer state, without materialising a second copy of the file.
func (v *client) streamHTTP(ctx context.Context, c command) (out result, err error) {
	c.Method = "GET"
	c.URL, err = compose(v.config.defaults, c)
	if err != nil {
		return
	}
	r, err := v.prepareRequest(ctx, c)
	if err != nil {
		return
	}
	if r.Headers == nil {
		r.Headers = map[string]string{}
	}
	r.CacheMode = "no-store"
	var f *transfer
	if c.Op == "download" {
		f, err = beginTransfer(c)
		if err != nil {
			return
		}
		defer f.release()
		r.Headers["Accept-Encoding"] = "identity"
		if f.offset > 0 {
			r.Headers["Range"] = fmt.Sprintf("bytes=%d-", f.offset)
			r.Headers["If-Range"] = f.tag
		}
	} else {
		if c.EventCount < 1 || c.EventCount > 10000 {
			return nil, errors.New("expected 1..10000 events")
		}
		r.Headers["Accept"] = "text/event-stream"
	}
	if c.WaitSeconds > 0 {
		d := time.Duration(c.WaitSeconds) * time.Second
		r.Timeout = &d
	}
	if err = v.gate.wait(ctx, v.config.defaults); err != nil {
		return
	}
	id := panelSequence.Add(1)
	report := v.reporter(c, id)
	var final cp.Exchange
	if c.Panel || watching(v.meter) {
		r.CaptureRequestHeaders = true
		r.OnExchange = func(x cp.Exchange) {
			if x.Kind == "response" || x.Kind == "failure" {
				final = x
			} else {
				report(exchangeRow(x, "Streaming\n"))
			}
		}
	}
	start := time.Now()
	st, err := v.session.DoStream(r)
	if err != nil {
		v.meter.note(start, 0, 0, err)
		if final.Kind != "" {
			report(exchangeRow(final, "Streaming\n"))
		}
		return nil, err
	}
	defer st.Close()
	count := &counter{Reader: st}
	var events bytes.Buffer
	defer func() {
		v.meter.note(start, st.Status, int(count.n), err)
		if final.Kind != "" {
			final.Err = err
			final.BodyIncomplete = err != nil
			final.Body = events.Bytes()
			final.Elapsed = time.Since(start)
			row := exchangeRow(final, "Streaming\n")
			row.ReceivedBytes = int(count.n)
			if f != nil {
				row.ReceivedHeaders += "\nStreamed directly to disk\n"
			}
			report(row)
		}
	}()
	headers := http.Header{}
	for k, values := range st.Headers {
		for _, val := range values {
			headers.Add(k, val)
		}
	}
	if f != nil {
		return f.copy(v, count, headers, st.Status)
	}
	if st.Status != 200 || !strings.EqualFold(strings.TrimSpace(strings.Split(headers.Get("Content-Type"), ";")[0]), "text/event-stream") {
		return nil, errors.New("expected HTTP 200 text/event-stream")
	}
	reader := io.TeeReader(io.LimitReader(count, v.responseLimit(0)+1), &events)
	msgs, err := readEvents(reader, c.EventCount)
	if events.Len() > int(v.responseLimit(0)) {
		return nil, errors.New("event stream exceeded client limit")
	}
	return result{"value": msgs}, err
}

func readEvents(reader io.Reader, limit int) ([]result, error) {
	scan := bufio.NewScanner(reader)
	scan.Buffer(make([]byte, 4096), 64<<20)
	scan.Split(func(data []byte, eof bool) (int, []byte, error) {
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			n := i + 1
			if data[i] == '\r' {
				if n == len(data) && !eof {
					return 0, nil, nil
				}
				if n < len(data) && data[n] == '\n' {
					n++
				}
			}
			return n, data[:i], nil
		}
		if eof && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	msgs := []result{}
	event, id := "message", ""
	var lines []string
	first := true
	retry := 0
	for scan.Scan() {
		s := scan.Text()
		if first {
			s = strings.TrimPrefix(s, "\ufeff")
			first = false
		}
		if s == "" {
			if lines != nil {
				msgs = append(msgs, result{"event": event, "id": id, "data": strings.Join(lines, "\n"), "retry": retry})
				if len(msgs) >= limit {
					break
				}
			}
			event = "message"
			lines = nil
			continue
		}
		k, val, _ := strings.Cut(s, ":")
		val = strings.TrimPrefix(val, " ")
		switch k {
		case "id":
			if !strings.ContainsRune(val, 0) {
				id = val
			}
		case "event":
			if val != "" {
				event = val
			}
		case "data":
			lines = append(lines, val)
		case "retry":
			if n, e := strconv.Atoi(val); e == nil && n >= 0 {
				retry = n
			}
		}
	}
	return msgs, scan.Err()
}

var transfers sync.Map

type transfer struct {
	path, part, meta, key, tag string
	offset                     int64
}

func (t *transfer) release() { transfers.Delete(strings.ToLower(t.path)) }
func beginTransfer(c command) (*transfer, error) {
	path, e := localDestination(c.FilePath)
	if e != nil {
		return nil, e
	}
	t := &transfer{path: path, part: path + ".part", meta: path + ".part.json", key: fmt.Sprintf("%x", sha256.Sum256([]byte(c.URL)))}
	if _, busy := transfers.LoadOrStore(strings.ToLower(path), true); busy {
		return nil, errors.New("a transfer to this file is running")
	}
	ok := false
	defer func() {
		if !ok {
			t.release()
		}
	}()
	if _, e = os.Lstat(path); !os.IsNotExist(e) {
		return nil, errors.New("destination already exists")
	}
	part, e := os.Lstat(t.part)
	if !os.IsNotExist(e) {
		if e != nil || !part.Mode().IsRegular() || !c.ResumeDownload {
			return nil, errors.New("partial file exists, enable resume or choose another path")
		}
		m, e := os.Lstat(t.meta)
		if e != nil || !m.Mode().IsRegular() || m.Size() > 4096 {
			return nil, errors.New("missing or invalid resume metadata")
		}
		data, e := os.ReadFile(t.meta)
		var info struct{ Key, Tag string }
		if e != nil || json.Unmarshal(data, &info) != nil || info.Key != t.key || !strongTag(info.Tag) {
			return nil, errors.New("URL or ETag mismatch, choose a new destination")
		}
		t.tag = info.Tag
		t.offset = part.Size()
	} else if _, err := os.Lstat(t.meta); !os.IsNotExist(err) {
		return nil, errors.New("resume metadata exists without a partial file")
	}
	ok = true
	return t, nil
}
func strongTag(s string) bool {
	return len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' && !strings.ContainsAny(s, "\r\n")
}
func (t *transfer) copy(v *client, src io.Reader, h http.Header, status int) (result, error) {
	tag := h.Get("ETag")
	size, _ := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	if enc := h.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return nil, errors.New("download requires identity encoding")
	}
	if t.offset > 0 {
		var start, end, total int64
		n, err := fmt.Sscanf(h.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total)
		if status != 206 || tag != t.tag || err != nil || n != 3 || start != t.offset || end < start || end != total-1 || size > 0 && size != total-start {
			return nil, errors.New("refused resume: expected matching ETag and Content-Range")
		}
		size = total
	} else if status != 200 {
		return nil, fmt.Errorf("download expected HTTP 200, got %d", status)
	}
	mode := os.O_CREATE | os.O_EXCL | os.O_WRONLY
	if t.tag != "" {
		mode = os.O_APPEND | os.O_WRONLY
		if tag != t.tag {
			return nil, errors.New("source changed")
		}
	}
	file, e := os.OpenFile(t.part, mode, 0600)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	if st, e := file.Stat(); e != nil || !st.Mode().IsRegular() || st.Size() != t.offset {
		return nil, errors.New("partial file changed")
	}
	if t.tag == "" {
		raw, _ := json.Marshal(result{"key": t.key, "tag": tag})
		if err := saveResponse(t.meta, raw); err != nil {
			file.Close()
			os.Remove(t.part)
			return nil, err
		}
	}
	since := time.Now()
	buf := make([]byte, 128<<10)
	p := progress{Bytes: t.offset, Total: size, Percent: -1, SecondsLeft: -1}
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if size > 0 && int64(n) > size-p.Bytes {
				return nil, errors.New("data exceeds announced size")
			}
			if _, e = file.Write(buf[:n]); e != nil {
				return nil, e
			}
			p.Bytes += int64(n)
			p.BytesPerSecond = int64(float64(p.Bytes-t.offset) / max(time.Since(since).Seconds(), 0.001))
			if size > 0 {
				p.Percent = int64(float64(p.Bytes) / float64(size) * 100)
				p.SecondsLeft = (size - p.Bytes) / max(p.BytesPerSecond, 1)
			}
			if v.meter != nil {
				copy := p
				v.meter.progress.Store(&copy)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if size > 0 && p.Bytes != size {
		return nil, io.ErrUnexpectedEOF
	}
	if e = file.Close(); e != nil {
		return nil, e
	}
	if _, e = os.Lstat(t.path); !os.IsNotExist(e) {
		return nil, errors.New("destination already exists")
	}
	if e = os.Rename(t.part, t.path); e != nil {
		return nil, e
	}
	os.Remove(t.meta)
	p.Percent = 100
	p.SecondsLeft = 0
	if v.meter != nil {
		v.meter.progress.Store(&p)
	}
	return result{"value": p}, nil
}
