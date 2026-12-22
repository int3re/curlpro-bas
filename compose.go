package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	js "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/theory/jsonpath"
)

func safeAddress(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func queryLines(input string, c command) ([]string, error) {
	var pairs []string
	add := func(key, value string) error {
		if c.DropEmpty && value == "" {
			return nil
		}
		if key == "" {
			return errors.New("empty query key")
		}
		if c.RawQuery {
			if strings.ContainsAny(key, "&=#\r\n") || strings.ContainsAny(value, "&#\r\n") {
				return errors.New("encode query delimiters in raw mode")
			}
		} else {
			key = url.QueryEscape(key)
			value = url.QueryEscape(value)
		}
		pairs = append(pairs, key+"="+value)
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(input), "{") {
		var fields map[string]any
		d := json.NewDecoder(strings.NewReader(input))
		d.UseNumber()
		if !json.Valid([]byte(input)) || d.Decode(&fields) != nil {
			return nil, errors.New("invalid parameters object")
		}
		keys := []string{}
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			values, ok := fields[k].([]any)
			if !ok {
				values = []any{fields[k]}
			}
			for _, v := range values {
				s := ""
				if v != nil {
					switch v.(type) {
					case string, bool, json.Number:
						s = fmt.Sprint(v)
					default:
						return nil, errors.New("query values must be scalars or lists of scalars")
					}
				}
				if err := add(k, s); err != nil {
					return nil, err
				}
			}
		}
	} else {
		for _, line := range strings.Split(input, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}
			k, value, ok := strings.Cut(line, "=")
			if !ok {
				return nil, errors.New("use one name=value pair per line")
			}
			if err := add(strings.TrimSpace(k), value); err != nil {
				return nil, err
			}
		}
	}
	return pairs, nil
}
func compose(d defaults, c command) (string, error) {
	if strings.TrimSpace(c.URL) == "" {
		return "", errors.New("missing URL")
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", errors.New("invalid URL")
	}
	var base *url.URL
	if d.BaseAddress != "" {
		base, err = url.Parse(d.BaseAddress)
		if err != nil || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || (base.Scheme != "http" && base.Scheme != "https") {
			return "", errors.New("expected an absolute HTTP(S) base URL without query or fragment")
		}
		if !u.IsAbs() {
			if u.Host != "" {
				return "", errors.New("use an explicit scheme for a new host")
			}
			u = base.ResolveReference(u)
		}
	}
	if u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("expected HTTP(S) URL, or set a base URL")
	}
	if base != nil && (!strings.EqualFold(base.Host, u.Host) || base.Scheme != u.Scheme) {
		d.CommonQuery = ""
	}
	if d.CommonQuery == "" && c.QueryPairs == "" && !c.SortQuery {
		if base == nil {
			return c.URL, nil
		}
		return u.String(), nil
	}
	common, e := queryLines(d.CommonQuery, c)
	if e != nil {
		return "", e
	}
	params, e := queryLines(c.QueryPairs, c)
	if e != nil {
		return "", e
	}
	var all []string
	if u.RawQuery != "" {
		all = strings.Split(u.RawQuery, "&")
	}
	all = append(append(all, common...), params...)
	if c.SortQuery {
		sort.SliceStable(all, func(i, j int) bool {
			a, _, _ := strings.Cut(all[i], "=")
			b, _, _ := strings.Cut(all[j], "=")
			return a < b
		})
	}
	u.RawQuery = strings.Join(all, "&")
	return u.String(), nil
}
func (v *client) preview(ctx context.Context, c command) (result, error) {
	r, e := v.prepareRequest(ctx, c)
	if e != nil {
		return nil, e
	}
	if e = makeBody(r, c); e != nil {
		return nil, e
	}
	_, h, e := v.session.PreviewHeaders(r)
	if e != nil {
		return nil, e
	}
	for i := range h {
		if privateName.MatchString(h[i].Name) {
			h[i].Value = "[hidden]"
		}
	}
	raw, e := json.MarshalIndent(result{"method": r.Method, "url": panelURL(r.URL), "headers": h, "bodyBytes": len(r.Body), "body": c.Body, "protocol": r.Protocol}, "", "  ")
	if e != nil {
		return nil, e
	}
	return result{"url": r.URL, "status": 0, "body": string(raw), "preview": true, "headers": map[string][]string{}}, nil
}

type noRemote struct{}

func (noRemote) Load(string) (any, error) {
	return nil, errors.New("only in-document schema references are allowed")
}

type rule struct {
	path   *jsonpath.Path
	schema *js.Schema
}

func (c command) compileRule() (rule, error) {
	var r rule
	var err error
	if c.PathQuery != "" {
		r.path, err = jsonpath.Parse(c.PathQuery)
		if err != nil {
			return r, fmt.Errorf("JSONPath: %w", err)
		}
	}
	if c.Schema != "" {
		var doc any
		if len(c.Schema) > 1<<20 || json.Unmarshal([]byte(c.Schema), &doc) != nil {
			return r, errors.New("expected a local JSON schema up to 1 MiB")
		}
		compiler := js.NewCompiler()
		compiler.UseLoader(noRemote{})
		const loc = "https://schema.invalid/input.json"
		if err = compiler.AddResource(loc, doc); err != nil {
			return r, err
		}
		r.schema, err = compiler.Compile(loc)
	}
	return r, err
}
func (r rule) selectJSON(raw string) (any, error) {
	var x any
	if err := json.Unmarshal([]byte(raw), &x); err != nil {
		return nil, errors.New("expected a JSON document")
	}
	if r.schema != nil {
		if err := r.schema.Validate(x); err != nil {
			return nil, errors.New("response failed JSON Schema validation")
		}
	}
	if r.path != nil {
		return []any(r.path.Select(x)), nil
	}
	return x, nil
}
func (v *client) document(c command) (result, error) {
	raw := c.Document
	if raw == "" {
		raw, _ = v.last["body"].(string)
	}
	r, e := c.compileRule()
	if e != nil {
		return nil, e
	}
	val, e := r.selectJSON(raw)
	if e != nil {
		return nil, e
	}
	switch c.ToolMode {
	case "pretty", "compact":
		var s []byte
		if c.ToolMode == "pretty" {
			s, e = json.MarshalIndent(val, "", "  ")
		} else {
			s, e = json.Marshal(val)
		}
		val = string(s)
	case "validate":
		val = true
	case "select", "":
	default:
		return nil, errors.New("unknown JSON operation")
	}
	return result{"value": val}, e
}
func (r rule) check(out result, c command, start time.Time) error {
	if c.MaxElapsed > 0 && time.Since(start) > time.Duration(c.MaxElapsed)*time.Millisecond {
		return errors.New("response took too long")
	}
	if r.path == nil && r.schema == nil {
		return nil
	}
	body, _ := out["body"].(string)
	value, e := r.selectJSON(body)
	if e != nil {
		return e
	}
	if r.path == nil {
		return nil
	}
	list := value.([]any)
	if c.Expected != "" {
		found := false
		for _, it := range list {
			if fmt.Sprint(it) == c.Expected {
				found = true
				break
			}
		}
		if !found {
			return errors.New("JSONPath value did not match")
		}
	}
	b, e := json.Marshal(list)
	if e != nil {
		return e
	}
	out["body"] = string(b)
	return nil
}
