package main

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	cp "github.com/curlpro/curlpro"
)

type wsPump struct {
	mu      sync.Mutex
	socket  *cp.WebSocket
	cancel  context.CancelFunc
	done    chan struct{}
	queue   chan result
	dropped atomic.Int64
	retries atomic.Int64
	err     error
}

func (p *wsPump) current() *cp.WebSocket { p.mu.Lock(); defer p.mu.Unlock(); return p.socket }
func (p *wsPump) shutdown() {
	p.cancel()
	if s := p.current(); s != nil {
		s.Close(1000, "")
	}
	<-p.done
}
func (p *wsPump) receive(ctx context.Context, c command) (result, error) {
	var pattern *regexp.Regexp
	var e error
	if c.Pattern != "" {
		pattern, e = regexp.Compile(c.Pattern)
		if e != nil {
			return nil, e
		}
	}
	d := max(c.WaitSeconds, c.Timeout)
	if d == 0 {
		d = 5
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(d)*time.Second)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case item, ok := <-p.queue:
			if !ok {
				if p.err != nil {
					return nil, p.err
				}
				return nil, errors.New("WebSocket listener stopped")
			}
			if pattern == nil || pattern.MatchString(item["body"].(string)) {
				return item, nil
			}
		}
	}
}
func (p *wsPump) run(ctx context.Context, w *client, open, options command) {
	defer close(p.done)
	defer close(p.queue)
	for {
		s := p.current()
		if s == nil {
			if !options.AutoReconnect || p.retries.Load() >= int64(options.Reconnects) || ctx.Err() != nil {
				return
			}
			p.retries.Add(1)
			if waitRetry(ctx, min(5000, 250*int(p.retries.Load()))) != nil {
				return
			}
			if _, e := w.websocket(ctx, open); e != nil {
				p.err = e
				continue
			}
			s = w.socket
			w.socket = nil
			p.mu.Lock()
			p.socket = s
			p.mu.Unlock()
			if ctx.Err() != nil {
				s.Close(1000, "")
				return
			}
		}
		msg, e := s.Recv()
		if e != nil {
			s.Close(1000, "")
			p.mu.Lock()
			p.socket = nil
			p.mu.Unlock()
			p.err = e
			continue
		}
		text := string(msg.Data)
		if msg.Binary {
			text = base64.StdEncoding.EncodeToString(msg.Data)
		}
		select {
		case p.queue <- result{"body": text, "binary": msg.Binary}:
		default:
			p.dropped.Add(1)
		}
	}
}
func (v *client) listen(ctx context.Context, c command) (result, error) {
	switch c.ToolMode {
	case "start":
		if v.socket == nil || v.stream != nil {
			return nil, errors.New("first open a WebSocket without an active listener")
		}
		if c.Reconnects < 0 || c.Reconnects > 100 {
			return nil, errors.New("expected 0..100 reconnects")
		}
		child, cancel := context.WithCancel(context.Background())
		// Bound queue memory by both frame count and negotiated maximum.
		frame := v.socketConfig.MaxMessageSize
		if frame <= 0 {
			frame = 16
		}
		p := &wsPump{cancel: cancel, socket: v.socket, done: make(chan struct{}), queue: make(chan result, max(1, min(128, 64/frame)))}
		w := &client{session: v.session, config: v.config}
		w.meter = v.meter
		v.socket = nil
		v.stream = p
		go p.run(child, w, v.socketConfig, c)
	case "stop":
		v.disconnect()
		return result{"value": true}, nil
	case "wait", "status":
	default:
		return nil, errors.New("unknown listener operation")
	}
	p := v.stream
	if p == nil {
		return nil, errors.New("listener is not running")
	}
	if c.ToolMode == "wait" {
		c.Pattern = strings.TrimSpace(c.Pattern)
		item, e := p.receive(ctx, c)
		return result{"value": item}, e
	}
	return result{"value": result{"connected": p.current() != nil, "pending": len(p.queue), "dropped": p.dropped.Load(), "reconnects": p.retries.Load()}}, nil
}
