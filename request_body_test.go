package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	cp "github.com/curlpro/curlpro"
)

func TestRequestBuilders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Error("wrong request method")
		}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(4096); err != nil {
				t.Error(err)
				return
			}
			defer r.MultipartForm.RemoveAll()
			if r.FormValue("label") != "a=b" {
				t.Error("wrong multipart text value")
			}
			if r.URL.Path == "/file" {
				file, header, err := r.FormFile("upload")
				if err != nil {
					t.Error(err)
					return
				}
				defer file.Close()
				if header.Filename != "abc.bin" || header.Header.Get("Content-Type") != "image/png" {
					t.Error("wrong file metadata")
				}
				data, err := io.ReadAll(file)
				if err != nil || !bytes.Equal(data, []byte{0, 1, 255}) {
					t.Error("wrong uploaded bytes")
				}
			}
			_, _ = w.Write([]byte("multipart-ok"))
			return
		}
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()
	var th thread
	defer th.close()
	for _, test := range []struct{ mode, typ, path, text, want string }{
		{"raw", "text/plain", "", "a=b\nb=c", "a=b\nb=c"},
		{"pairs", "", "", "z=a=b\r\na=hello world\nz=+&", "z=a%3Db&a=hello+world&z=%2B%26"},
		{"pairs", "application/json", "", "foo=bar\nfoo=baz\nname=Иван", `{"foo":["bar","baz"],"name":"Иван"}`},
		{"pairs", "multipart/form-data", "", "label=a=b", "multipart-ok"},
		{"advanced", "application/json; charset=utf-8", "", `{"a":[1,2],"b":true}`, `{"a":[1,2],"b":true}`},
		{"advanced", "application/json", "", `[{"name":"color","value":"red"}]`, `{"color":"red"}`},
		{"advanced", "application/x-www-form-urlencoded", "", `{"k":"1+2","j":true}`, "j=true&k=1%2B2"},
		{"advanced", "", "", `[{"name":"k","value":"a b"},{"name":"k","value":""}]`, "k=a+b&k="},
		{"advanced", "multipart/form-data; boundary=unused", "/file", `[{"name":"label","value":"a=b"},{"name":"upload","filename":"abc.bin","base64":"AAH/","contentType":"image/png"}]`, "multipart-ok"},
	} {
		c := command{Op: "request", Method: "POST", URL: server.URL + test.path, ContentType: test.typ, Body: test.text}
		c.PostMode = test.mode
		out, err := th.run(context.Background(), c)
		if err != nil || out["body"] != test.want {
			t.Errorf("%s %s: %v, got %v", test.mode, test.typ, err, out["body"])
		}
	}
}

func TestRequestBuildersRejectInvalidParts(t *testing.T) {
	for _, bad := range []string{
		`[{"name":"upload","path":"local.file"}]`,
		`[{"name":"upload","filename":"../abc.bin","base64":"AA=="}]`,
		`[{"name":"upload","filename":"..\\abc.bin","base64":"AA=="}]`,
		`[{"name":"upload","filename":"abc.bin","base64":"bad*"}]`,
		`[{"name":"upload","filename":"abc.bin","base64":"AA==","value":"both"}]`,
		`[{"name":"upload","filename":"abc.bin","base64":"AA==","contentType":"text/plain\r\nBad: yes"}]`,
		`[{"name":"x\ny","value":"text"}]`,
		`[{"name":"x"}]`,
		`[] {}`,
	} {
		var c command
		c.PostMode, c.Body = "advanced", bad
		r := cp.Request{Headers: map[string]string{"Content-Type": "multipart/form-data"}}
		if err := makeBody(&r, c); err == nil {
			t.Errorf("accepted invalid multipart %s", bad)
		}
	}
	var c command
	c.PostMode, c.Body = "pairs", "missing equals sign"
	if err := makeBody(&cp.Request{}, c); err == nil {
		t.Fatal("accepted invalid pair")
	}
	c.PostMode, c.Body = "advanced", `[{"name":"a","filename":"abc.bin","base64":"AA=="}]`
	if err := makeBody(&cp.Request{}, c); err == nil {
		t.Fatal("file without multipart")
	}
}
