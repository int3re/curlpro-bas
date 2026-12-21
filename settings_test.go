package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func testPEM(t *testing.T, dir, file, kind string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data}), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettingsMTLSAndKeepAlive(t *testing.T) {
	// Generate a fresh test client identity, trusted only by the loopback server.
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(41), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	clientCert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(clientCert)
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var connections atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || !r.TLS.VerifiedChains[0][0].Equal(clientCert) {
			w.WriteHeader(403)
			return
		}
		_, _ = io.WriteString(w, "verified")
	}))
	server.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	previous := server.Config.ConnState
	server.Config.ConnState = func(conn net.Conn, state http.ConnState) {
		if previous != nil {
			previous(conn, state)
		}
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.StartTLS()
	defer server.Close()
	opts := settingsFields{
		ClientCert: testPEM(t, dir, "identity.pem", "CERTIFICATE", der),
		ClientKey:  testPEM(t, dir, "identity.key", "PRIVATE KEY", private),
		CACert:     testPEM(t, dir, "server.pem", "CERTIFICATE", server.Certificate().Raw),
		IPVersion:  "4",
	}
	for _, keep := range []bool{false, true} {
		var th thread
		opts.UseKeepAlive = &keep
		start := connections.Load()
		if _, err := th.run(t.Context(), command{Op: "settings", Timeout: 5, settingsFields: opts}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			r, err := th.run(t.Context(), command{Op: "request", Method: "GET", URL: server.URL})
			if err != nil || r["body"] != "verified" {
				t.Fatalf("mTLS request: %v, %v", r["status"], err)
			}
		}
		th.close()
		want := int32(2)
		if keep {
			want = 1
		}
		if got := connections.Load() - start; got != want {
			t.Fatalf("keepalive=%v opened %d connections, want %d", keep, got, want)
		}
	}
}

func TestSettingsDNS(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Host, "curlpro-settings.test:") {
			t.Error("wrong hostname")
		}
		_, _ = io.WriteString(w, "resolved")
	}))
	defer origin.Close()
	_, port, err := net.SplitHostPort(origin.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"udp", "https"} {
		t.Run(mode, func(t *testing.T) {
			var hits atomic.Int32
			answer := func(data []byte) []byte {
				var q dnsmessage.Message
				if err := q.Unpack(data); err != nil || len(q.Questions) != 1 {
					return nil
				}
				r := dnsmessage.Message{Header: dnsmessage.Header{ID: q.ID, Response: true, RecursionAvailable: true}, Questions: q.Questions}
				name := q.Questions[0].Name
				if strings.EqualFold(name.String(), "curlpro-settings.test.") && q.Questions[0].Type == dnsmessage.TypeA {
					hits.Add(1)
					r.Answers = []dnsmessage.Resource{{
						Header: dnsmessage.ResourceHeader{Name: name, Class: dnsmessage.ClassINET, TTL: 10},
						Body:   &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}},
					}}
				}
				out, _ := r.Pack()
				return out
			}
			opts := settingsFields{IPVersion: "4"}
			if mode == "https" {
				srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != "POST" || r.URL.Path != "/dns-query" || r.TLS == nil {
						t.Error("invalid DoH request")
						w.WriteHeader(400)
						return
					}
					data, _ := io.ReadAll(r.Body)
					w.Header().Set("Content-Type", "application/dns-message")
					_, _ = w.Write(answer(data))
				}))
				defer srv.Close()
				opts.DNSOverHTTPS = srv.URL + "/dns-query"
				opts.CACert = testPEM(t, t.TempDir(), "resolver.pem", "CERTIFICATE", srv.Certificate().Raw)
			} else {
				conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				done := make(chan struct{})
				go func() {
					defer close(done)
					var pkt [4096]byte
					for {
						n, peer, err := conn.ReadFrom(pkt[:])
						if err != nil {
							return
						}
						_, _ = conn.WriteTo(answer(pkt[:n]), peer)
					}
				}()
				defer func() { conn.Close(); <-done }()
				opts.PreferredDNS = conn.LocalAddr().String()
			}
			var th thread
			defer th.close()
			if _, err := th.run(t.Context(), command{Op: "settings", Timeout: 5, settingsFields: opts}); err != nil {
				t.Fatal(err)
			}
			r, err := th.run(t.Context(), command{Op: "request", Method: "GET", URL: "http://curlpro-settings.test:" + port + "/"})
			if err != nil || r["body"] != "resolved" || hits.Load() == 0 {
				t.Fatalf("lookup count %d, status %v, err %v", hits.Load(), r["status"], err)
			}
		})
	}
}

func TestSettingsProfiles(t *testing.T) {
	var th thread
	defer th.close()
	path := filepath.Join(t.TempDir(), "тест.json")
	opts := settingsFields{ProfileFilePath: path, CustomPreset: "{\"timeout\":10,\"usekeepalive\":false,\"limit\":3}"}
	config := command{Op: "settings", Proxy: "http://127.0.0.1:9090", Timeout: 4, settingsFields: opts}
	if _, err := th.run(t.Context(), config); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil || !json.Valid(contents) || bytes.Contains(contents, []byte("127.0.0.1")) || bytes.Contains(contents, []byte("Proxy")) {
		t.Fatal("saved preset should only contain allowed fields")
	}
	opts.CustomPreset = "{\"limit\":7}"
	if _, err := th.run(t.Context(), command{Op: "settings", settingsFields: opts}); err != nil {
		t.Fatal(err)
	}
	c := th.clients[0].config
	if c.Profile != defaultProfile || c.Timeout != 10 || c.Limit != 7 || c.UseKeepAlive == nil || *c.UseKeepAlive || c.Proxy != "" {
		t.Fatal("wrong settings precedence")
	}
	curr, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(curr, contents) {
		t.Fatal("overwrote preset")
	}
	for _, bad := range []settingsFields{
		{IPVersion: "3"}, {ClientKey: "private.key"}, {ClientCert: "missing.pem", ClientKey: "private.key"},
		{DNSOverHTTPS: "http://localhost"}, {DNSOverHTTPS: "https://username@localhost"},
		{PreferredDNS: "1.1.1.1", DNSOverHTTPS: "https://localhost/dns-query"},
		{CustomPreset: "{}{}"}, {CustomPreset: "{\"proxy\":\"ignored\"}"}, {CustomPreset: "{\"limit\":200}"},
		{ProfileFilePath: "\\\\host\\share\\demo.json"}, {ProfileFilePath: path + ".exe"},
		{DebugMode: true, DebugCharLimit: 42}, {DebugMode: true, DebugFilePath: path},
	} {
		if _, err := th.run(t.Context(), command{Op: "settings", settingsFields: bad}); err == nil {
			t.Fatalf("bad settings accepted: %+v", bad)
		}
		if th.clients[0].config.Limit != 7 {
			t.Fatal("bad settings replaced the session")
		}
	}
}

func TestSettingsDebug(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.jsonl")
	cfg := settingsFields{DebugMode: true, DebugToLog: true, DebugFilePath: path}
	c := command{settingsFields: cfg}
	if err := prepareSettings(&c); err != nil {
		t.Fatal(err)
	}
	v := client{config: c}
	input := command{Method: "GET", URL: "http://private.invalid", Headers: "X-Private: private", Body: "private"}
	reply := result{"status": 201, "body": "private", "url": input.URL, "protocol": "PRIVATE"}
	line := v.recordDebug(time.Now(), reply, nil, input)
	if !json.Valid([]byte(line)) || strings.Contains(strings.ToLower(line), "private") || !strings.Contains(line, "201") {
		t.Fatalf("invalid debug record %q", line)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != line+"\n" {
		t.Fatal("file and BAS log differ")
	}
	v.config.DebugOnlyErrors = true
	if v.recordDebug(time.Now(), reply, nil, input) != "" {
		t.Fatal("logged success")
	}
	line = v.recordDebug(time.Now(), nil, errors.New("private"), input)
	if line == "" || strings.Contains(line, "private") {
		t.Fatal("raw error in debug log")
	}
	v.config.DebugIgnoreConnectionErrors = true
	if v.recordDebug(time.Now(), nil, context.DeadlineExceeded, input) != "" {
		t.Fatal("logged timeout")
	}
	v.config.DebugCharLimit = 64
	line = v.recordDebug(time.Now(), result{"status": 404}, nil, input)
	if len(line) > 64 || !json.Valid([]byte(line)) {
		t.Fatal("invalid limited debug record")
	}
}
