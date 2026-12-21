package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestTransform(t *testing.T) {
	apply := func(c command) string {
		t.Helper()
		data, err := transform(c)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	const body = "Привет BAS!"
	if apply(command{Action: "sha256", Body: "abc"}) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal("SHA-256 mismatch")
	}
	if len(apply(command{Action: "sha512", Body: body})) != 128 {
		t.Fatal("SHA-512 length")
	}
	msg := apply(command{Action: "base64-encode", Body: body})
	if apply(command{Action: "base64-decode", Body: msg}) != body {
		t.Fatal("base64 round trip")
	}
	key := apply(command{Action: "random-32"})
	k, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(k) != 32 {
		t.Fatal("key format")
	}
	if len(apply(command{Action: "hmac-sha256", Key: key, Body: body})) != 64 {
		t.Fatal("HMAC length")
	}
	sub := apply(command{Action: "hkdf-sha256", Key: key, Salt: "test", Info: "BAS"})
	sealed := apply(command{Action: "aes-gcm-encrypt", Key: sub, Body: body, Info: "context"})
	if apply(command{Action: "aes-gcm-decrypt", Key: sub, Body: sealed, Info: "context"}) != body {
		t.Fatal("AES round trip")
	}
	if _, err := transform(command{Action: "aes-gcm-decrypt", Key: sub, Body: sealed, Info: "other"}); err == nil {
		t.Fatal("mismatched context accepted")
	}
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	encrypt := command{Action: "rsa-oaep-encrypt", Key: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})), Body: body}
	decrypt := command{Action: "rsa-oaep-decrypt", Key: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})), Body: apply(encrypt)}
	if apply(decrypt) != body {
		t.Fatal("RSA round trip")
	}
}

func TestWebSocket(t *testing.T) {
	server := httptest.NewServer(websocket.Server{Handler: func(ws *websocket.Conn) {
		defer ws.Close()
		var text string
		if err := websocket.Message.Receive(ws, &text); err != nil {
			return
		}
		if err := websocket.Message.Send(ws, text); err != nil {
			return
		}
		var data []byte
		if err := websocket.Message.Receive(ws, &data); err != nil {
			return
		}
		if err := websocket.Message.Send(ws, data); err != nil {
			return
		}
		_ = websocket.Message.Receive(ws, &data)
	}})
	defer server.Close()
	var thread thread
	defer thread.close()
	call := func(c command) result {
		t.Helper()
		r, err := thread.run(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	open := command{Op: "wsopen", URL: "ws" + strings.TrimPrefix(server.URL, "http") + "/", Timeout: 5}
	call(open)
	for _, pair := range [][2]string{{"utf8", "Текст"}, {"base64", "AQID/w=="}} {
		call(command{Op: "wssend", Encoding: pair[0], Body: pair[1]})
		r := call(command{Op: "wsrecv", Timeout: 2})
		if r["body"] != pair[1] || r["binary"] != (pair[0] == "base64") {
			t.Fatalf("frame: %v", r)
		}
	}
	call(command{Op: "wsclose"})
	call(open)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := thread.run(ctx, command{Op: "wsrecv"}); err == nil || thread.clients[0].socket != nil {
		t.Fatal("receive was not cancelled")
	}
}
