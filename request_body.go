package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"slices"
	"strings"

	cp "github.com/curlpro/curlpro"
)

// A file part is supplied entirely in memory. Filename is only the display
// name sent in Content-Disposition. There is deliberately no local path field.
type postField struct {
	Name        string
	Value       *string
	Filename    string
	Base64      *string
	ContentType string
}

func postFields(mode, text string) ([]postField, error) {
	var fields []postField
	if mode == "pairs" {
		for line := range strings.SplitSeq(text, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			name, value, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
			if !ok || strings.TrimSpace(name) == "" {
				return nil, errors.New("expected one name=value pair per line")
			}
			fields = append(fields, postField{Name: strings.TrimSpace(name), Value: &value})
		}
		return fields, nil
	}
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "{") {
		var obj map[string]json.RawMessage
		if json.Unmarshal([]byte(text), &obj) != nil {
			return nil, errors.New("expected a JSON object of form values")
		}
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			v := string(obj[k])
			if strings.HasPrefix(v, "\"") {
				if err := json.Unmarshal(obj[k], &v); err != nil {
					return nil, err
				}
			}
			fields = append(fields, postField{Name: k, Value: &v})
		}
		return fields, nil
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if !strings.HasPrefix(text, "[") || !json.Valid([]byte(text)) || decoder.Decode(&fields) != nil {
		return nil, errors.New("expected a JSON object or array of form fields")
	}
	return fields, nil
}

func validatePostField(f postField, media string) error {
	if strings.TrimSpace(f.Name) == "" || !validHeader("x", f.Name) {
		return errors.New("invalid form field name")
	}
	if f.Base64 == nil {
		if f.Value == nil || f.Filename != "" || f.ContentType != "" {
			return errors.New("expected a text value or a file with filename and base64")
		}
		return nil
	}
	if media != "multipart/form-data" || f.Value != nil {
		return errors.New("file parts require multipart/form-data and no text value")
	}
	if strings.TrimSpace(f.Filename) == "" || f.Filename == "." || f.Filename == ".." || strings.ContainsAny(f.Filename, "/\\:") || !validHeader("x", f.Filename) {
		return errors.New("expected a filename without a path")
	}
	if f.ContentType != "" {
		t, _, err := mime.ParseMediaType(f.ContentType)
		if err != nil || !strings.Contains(t, "/") || !validHeader("Content-Type", f.ContentType) {
			return errors.New("invalid file Content-Type")
		}
	}
	return nil
}

func multipartBody(fields []postField) ([]byte, string, error) {
	var data bytes.Buffer
	w := multipart.NewWriter(&data)
	for _, f := range fields {
		if f.Base64 == nil {
			if err := w.WriteField(f.Name, *f.Value); err != nil {
				return nil, "", err
			}
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(*f.Base64)
		if err != nil {
			return nil, "", errors.New("invalid Base64 in file part")
		}
		typ := f.ContentType
		if typ == "" {
			typ = "application/octet-stream"
		}
		disposition := mime.FormatMediaType("form-data", map[string]string{"name": f.Name, "filename": f.Filename})
		part, err := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {disposition}, "Content-Type": {typ}})
		if err != nil {
			return nil, "", err
		}
		if _, err = part.Write(decoded); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return data.Bytes(), w.FormDataContentType(), nil
}

func makeBody(r *cp.Request, c command) error {
	if c.Encoding != "" && c.Encoding != "utf8" && c.Encoding != "base64" {
		return errors.New("expected utf8 or base64")
	}
	switch c.PostMode {
	case "", "raw":
		if c.Body == "" {
			return nil
		}
		data := []byte(c.Body)
		if c.Encoding == "base64" {
			var err error
			data, err = base64.StdEncoding.DecodeString(c.Body)
			if err != nil {
				return err
			}
		}
		if len(data) > 0 {
			r.Body = data
		}
		return nil
	case "pairs", "advanced":
	default:
		return errors.New("expected raw, pairs or advanced POST mode")
	}
	if r.Headers == nil {
		r.Headers = make(map[string]string)
	}
	if r.Headers["Content-Type"] == "" {
		r.Headers["Content-Type"] = "application/x-www-form-urlencoded"
	}
	media, _, err := mime.ParseMediaType(r.Headers["Content-Type"])
	if err != nil {
		return errors.New("invalid form Content-Type")
	}
	if media == "application/json" && c.PostMode == "advanced" && strings.HasPrefix(strings.TrimSpace(c.Body), "{") {
		if !json.Valid([]byte(c.Body)) {
			return errors.New("invalid JSON object")
		}
		r.Body = []byte(c.Body)
		return nil
	}
	fields, err := postFields(c.PostMode, c.Body)
	if err != nil {
		return err
	}
	for i, f := range fields {
		if err := validatePostField(f, media); err != nil {
			return fmt.Errorf("form field %d: %w", i+1, err)
		}
	}
	switch media {
	case "multipart/form-data":
		r.Body, r.Headers["Content-Type"], err = multipartBody(fields)
		return err
	case "application/x-www-form-urlencoded":
		// Preserve the supplied order, including repeated names.
		var body strings.Builder
		for i, f := range fields {
			if i != 0 {
				body.WriteByte('&')
			}
			body.WriteString(url.QueryEscape(f.Name))
			body.WriteByte('=')
			body.WriteString(url.QueryEscape(*f.Value))
		}
		r.Body = []byte(body.String())
		return nil
	case "application/json":
		data := make(map[string]any)
		for _, f := range fields {
			switch old := data[f.Name].(type) {
			case string:
				data[f.Name] = []string{old, *f.Value}
			case []string:
				data[f.Name] = append(old, *f.Value)
			default:
				data[f.Name] = *f.Value
			}
		}
		r.Body, err = json.Marshal(data)
		return err
	default:
		return errors.New("forms require application/x-www-form-urlencoded, multipart/form-data or application/json")
	}
}
