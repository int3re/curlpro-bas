package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	cp "github.com/curlpro/curlpro"
)

func (v *client) disconnect() {
	if v.stream != nil {
		v.stream.shutdown()
		v.stream = nil
	}
	v.socketConfig = command{}
	if v.socket != nil {
		_ = v.socket.Close(1000, "")
		v.socket = nil
	}
}

func (v *client) websocket(ctx context.Context, c command) (result, error) {
	if c.Op == "wsclose" {
		v.disconnect()
		return result{}, nil
	}
	if c.Timeout < 0 || c.Timeout > 3600 {
		return nil, errors.New("WebSocket timeout out of range")
	}
	if c.Timeout == 0 {
		c.Timeout = 30
	}
	d := time.Duration(c.Timeout) * time.Second
	if c.Op == "wsopen" {
		proxy := v.config.Proxy
		if c.MaxMessageSize < 0 || c.MaxMessageSize > 64 || c.ConnectTimeout < 0 || c.ConnectTimeout > 3600 {
			return nil, errors.New("invalid WebSocket connection timeout or message size")
		}
		if c.MaxMessageSize == 0 {
			c.MaxMessageSize = 16
		}
		if c.WsDirect {
			proxy = ""
		} else if c.WsProxy != "" {
			proxy = c.WsProxy
		} else if proxy == "" && v.config.TrustEnv {
			u, err := url.Parse(c.URL)
			if err != nil {
				return nil, errors.New("invalid WebSocket URL")
			}
			if u.Scheme == "wss" {
				u.Scheme = "https"
			} else {
				u.Scheme = "http"
			}
			route, err := http.ProxyFromEnvironment(&http.Request{URL: u})
			if err != nil {
				return nil, errors.New("invalid proxy environment settings")
			}
			if route != nil {
				proxy = route.String()
			}
		}
		headers, suppress, err := headerEdits(c.WsHeaders)
		if err != nil || len(suppress) != 0 {
			return nil, errors.New("expected WebSocket headers with values")
		}
		options := cp.WebSocketOptions{Context: ctx, Timeout: d,
			ConnectTimeout: time.Duration(c.ConnectTimeout) * time.Second, MaxMessageSize: int64(c.MaxMessageSize) << 20,
			Headers: headers, Subprotocols: optionList(c.Subprotocols), Proxy: &proxy}
		if c.Panel || watching(v.meter) {
			options.OnTrace = socketPanel(c.URL, v.config.Profile, c.panelClient, v.reporter(c, panelSequence.Add(1)))
			options.TraceBodyLimit = v.responseLimit(0)
		}
		ws, err := v.session.DialWebSocket(c.URL, options)
		if err != nil {
			return nil, err
		}
		v.disconnect()
		v.socket = ws
		v.socketConfig = c
		return result{}, nil
	}
	ws := v.socket
	if v.stream != nil {
		if c.Op == "wsrecv" {
			return v.stream.receive(ctx, command{Timeout: c.Timeout})
		}
		ws = v.stream.current()
	}
	if ws == nil {
		return nil, errors.New("open a WebSocket first")
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	done := make(chan struct{})
	abort := context.AfterFunc(ctx, func() {
		_ = ws.Close(1001, "")
		close(done)
	})
	defer func() {
		if !abort() {
			<-done
			v.socket = nil
		}
	}()
	switch c.Op {
	case "wssend":
		data := []byte(c.Body)
		switch c.Encoding {
		case "utf8", "":
		case "base64":
			raw, err := base64.StdEncoding.DecodeString(c.Body)
			if err != nil {
				return nil, err
			}
			data = raw
		default:
			return nil, errors.New("invalid frame type")
		}
		if err := ws.Send(c.Encoding == "base64", data); err != nil {
			v.disconnect()
			return nil, err
		}
		return result{}, nil
	case "wsrecv":
		msg, err := ws.Recv()
		if err != nil {
			v.disconnect()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		value := string(msg.Data)
		if msg.Binary {
			value = base64.StdEncoding.EncodeToString(msg.Data)
		}
		return result{"binary": msg.Binary, "body": value}, nil
	}
	return nil, errors.New("unknown WebSocket action")
}
