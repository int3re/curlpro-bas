package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	cp "github.com/curlpro/curlpro"
)

func prepareDebug(c *command) error {
	if !c.DebugMode {
		c.DebugFilePath = ""
		return nil
	}
	if c.DebugCharLimit == 0 {
		c.DebugCharLimit = 10000
	}
	if c.DebugCharLimit < 64 || c.DebugCharLimit > 10000 {
		return errors.New("debug limit must be 64..10000 characters")
	}
	if c.DebugFilePath != "" {
		path, _, err := settingsPath(c.DebugFilePath, true, 0)
		ext := strings.ToLower(filepath.Ext(path))
		if err != nil || (ext != ".log" && ext != ".jsonl") {
			return errors.New("expected a local .log or .jsonl debug file")
		}
		c.DebugFilePath = path
	}
	return nil
}

func connectionError(code cp.ErrorCode) bool {
	switch code {
	case cp.CodeTimeout, cp.CodeProxy, cp.CodeProxyAuth, cp.CodeProxyClosed,
		"dns", "connect_refused", "connect_unreachable", "tls_alert", "tls_verify", "eof_before_headers":
		return true
	}
	return false
}

func appendDebug(path, line string) error {
	p, _, err := settingsPath(path, true, 0)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(line + "\n")
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// Keep a fixed schema. Never serialize the raw request, response or error,
// which can contain paths, addresses, headers, credentials and response data.
func (v *client) recordDebug(started time.Time, out result, err error, request command) string {
	cfg := v.config
	if !cfg.DebugMode {
		return ""
	}
	status, _ := out["status"].(int)
	failed := err != nil || status >= 400
	if cfg.DebugOnlyErrors && !failed {
		return ""
	}
	var code cp.ErrorCode
	if err != nil {
		code = cp.Code(err)
		if cfg.DebugIgnoreConnectionErrors && connectionError(code) {
			return ""
		}
		if code == "" {
			code = "request_failed"
		}
	}
	row := map[string]any{"ok": !failed, "duration_ms": time.Since(started).Milliseconds()}
	compact, _ := json.Marshal(row)
	row["time"] = started.UTC().Format(time.RFC3339)
	if cfg.DebugModeInput == nil || *cfg.DebugModeInput {
		switch method := strings.ToUpper(strings.TrimSpace(request.Method)); method {
		case "GET", "HEAD", "PUT", "PATCH", "POST", "OPTIONS", "DELETE":
			row["method"] = method
		}
		row["input_bytes"] = len(request.Body)
	}
	if cfg.DebugModeResult == nil || *cfg.DebugModeResult {
		row["status"] = status
		if code != "" {
			row["error"] = code
		}
		if body, ok := out["body"].(string); ok {
			row["output_bytes"] = len(body)
		}
		if protocol, ok := out["protocol"].(string); ok {
			switch strings.ToLower(protocol) {
			case "http1", "http/1.1", "h2", "http/2", "h3", "http/3":
				row["protocol"] = protocol
			}
		}
	}
	line, _ := json.Marshal(row)
	// Keep every line valid JSON, including at the smallest allowed limit.
	if len(line) > cfg.DebugCharLimit {
		line = compact
	}
	if cfg.DebugFilePath != "" {
		if err := appendDebug(cfg.DebugFilePath, string(line)); err != nil {
			return "{\"event\":\"debug_write_failed\"}"
		}
	}
	if !cfg.DebugToLog {
		return ""
	}
	return string(line)
}
