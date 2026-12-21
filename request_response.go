package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	cp "github.com/curlpro/curlpro"
)

// A list of status codes or inclusive ranges. Parse it before making a
// request, so invalid options cannot cause a POST with side effects.
type statusRange struct{ first, last int }

var rangeSep = regexp.MustCompile("[ \t]*[-–—][ \t]*")

func parseStatusList(text string) ([]statusRange, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	invalid := errors.New("expected HTTP codes or ranges such as 200, 202-204")
	words := strings.FieldsFunc(rangeSep.ReplaceAllString(text, "-"), func(r rune) bool {
		return strings.ContainsRune(",; \t\r\n", r)
	})
	if len(words) == 0 {
		return nil, invalid
	}
	bounds := make([]statusRange, 0, len(words))
	for _, word := range words {
		start, end, ok := strings.Cut(word, "-")
		if !ok {
			end = start
		}
		first, err1 := strconv.Atoi(start)
		last, err2 := strconv.Atoi(end)
		if err1 != nil || err2 != nil || len(start) != 3 || len(end) != 3 || first < 100 || last > 599 || first > last {
			return nil, invalid
		}
		bounds = append(bounds, statusRange{first, last})
	}
	return bounds, nil
}

// Each nonempty line is an alternative. In particular commas, quotes
// and semicolons in JSON fragments and header values remain literal.
func checkText(input string, exclude bool, contains func(string) bool) bool {
	if strings.TrimSpace(input) == "" {
		return true
	}
	for line := range strings.SplitSeq(input, "\n") {
		if term := strings.TrimSpace(line); term != "" && contains(term) {
			return !exclude
		}
	}
	return exclude
}

func checkHeaders(headers map[string][]string, input string, exclude bool) bool {
	return checkText(input, exclude, func(term string) bool {
		key, value, pair := strings.Cut(term, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		pair = pair && validHeader(key, "") && !strings.HasPrefix(value, "//")
		for name, values := range headers {
			if pair {
				if !strings.EqualFold(name, key) {
					continue
				}
				if value == "" {
					return true
				}
				for _, v := range values {
					if strings.Contains(v, value) {
						return true
					}
				}
				continue
			}
			if strings.Contains(strings.ToLower(name), strings.ToLower(term)) {
				return true
			}
			for _, v := range values {
				if strings.Contains(v, term) {
					return true
				}
			}
		}
		return false
	})
}

func validateJSONBody(body string, encoded bool) error {
	if encoded {
		return errors.New("choose a text response encoding to parse JSON")
	}
	if !utf8.ValidString(body) || !json.Valid([]byte(body)) {
		return errors.New("response body is not valid JSON")
	}
	return nil
}

func responseResult(resp *cp.Response, c command, codes []statusRange) (result, error) {
	if len(codes) > 0 {
		found := false
		for _, code := range codes {
			if resp.Status >= code.first && resp.Status <= code.last {
				found = true
				break
			}
		}
		if found == c.NotContainsCode {
			return nil, fmt.Errorf("HTTP status %d failed validation", resp.Status)
		}
	}
	if !checkHeaders(resp.Headers, c.InputValidHeaders, c.NotContainsHeadersText) {
		return nil, errors.New("response headers failed validation")
	}
	if c.Match != "" && !bytes.Contains(resp.Body, []byte(c.Match)) {
		return nil, errors.New("response body does not contain the expected text")
	}
	label := c.Charset
	asBase64 := c.responseAsBase64()
	if asBase64 {
		label = ""
	}
	body, err := decodeContent(string(resp.Body), resp.Headers, label)
	if err != nil {
		return nil, err
	}
	if c.ContentNotEmpty && len(body) == 0 {
		return nil, errors.New("response body is empty")
	}
	if !checkText(c.InputValidBody, c.NotContainsBodyText, func(term string) bool { return strings.Contains(body, term) }) {
		return nil, errors.New("response body failed validation")
	}
	if c.ContentAsJson {
		if err := validateJSONBody(body, asBase64); err != nil {
			return nil, err
		}
	}
	if asBase64 {
		body = base64.StdEncoding.EncodeToString(resp.Body)
	}
	out := result{"status": resp.Status, "url": resp.URL, "body": body, "headers": resp.Headers, "protocol": resp.Proto}
	if c.GetAllRedirectHeaders {
		// The core keeps exact wire order for the last response only.
		chain := make([]result, 0, len(resp.History)+1)
		for _, hop := range resp.History {
			chain = append(chain, result{"status": hop.Status, "url": hop.URL, "headers": hop.Headers})
		}
		last := result{"status": resp.Status, "url": resp.URL, "headers": resp.Headers}
		if len(resp.RawHeaders) > 0 {
			last["raw"] = resp.RawHeaders
		}
		out["allheaders"] = append(chain, last)
	}
	return out, nil
}
