package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (v *client) jobsAction(ctx context.Context, c command) (result, error) {
	ids := v.jobIDs()
	if c.ToolMode == "list" {
		return result{"value": ids}, nil
	}
	if c.JobList != "" {
		ids = nil
		seen := map[int]bool{}
		for _, w := range optionList(c.JobList) {
			i, e := strconv.Atoi(w)
			if e != nil || v.jobs[i] == nil || seen[i] {
				return nil, errors.New("invalid or duplicate job id")
			}
			seen[i] = true
			ids = append(ids, i)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("no jobs selected")
	}
	if c.ToolMode == "cancel" {
		if c.JobList == "" {
			return nil, errors.New("specify jobs to cancel")
		}
		for _, i := range ids {
			v.jobs[i].cancel()
		}
		for _, i := range ids {
			<-v.jobs[i].done
			delete(v.jobs, i)
		}
		return result{"value": ids}, nil
	}
	if c.ToolMode != "all" && c.ToolMode != "first" && c.ToolMode != "success" {
		return nil, errors.New("expected all, first or success")
	}
	if c.WaitSeconds > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(c.WaitSeconds)*time.Second)
		defer cancel()
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		ready := 0
		winner := 0
		for _, i := range ids {
			j := v.jobs[i]
			select {
			case <-j.done:
				ready++
				status, _ := j.out["status"].(int)
				if c.ToolMode == "first" || c.ToolMode == "success" && j.err == nil && status >= 200 && status < 400 {
					if winner == 0 || j.finished.Before(v.jobs[winner].finished) {
						winner = i
					}
				}
			default:
			}
		}
		if winner != 0 {
			ids = []int{winner}
			break
		}
		if ready == len(ids) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	replies := make([]result, 0, len(ids))
	for _, i := range ids {
		x, e := v.waitRequest(context.Background(), command{WaitID: strconv.Itoa(i)})
		if e != nil {
			x = result{"job": i, "error": e.Error()}
		}
		status, _ := x["status"].(int)
		replies = append(replies, result{"job": i, "status": status, "body": x["body"], "error": x["error"], "success": e == nil && status >= 200 && status < 400})
	}
	return result{"value": replies, "jobs": v.jobIDs()}, nil
}

type batchItem struct{ Method, URL, Headers, Body, ContentType string }

func (v *client) batch(ctx context.Context, c command) (result, error) {
	var items []batchItem
	if strings.HasPrefix(strings.TrimSpace(c.Items), "[") {
		if e := strictJSON(c.Items, &items); e != nil {
			return nil, e
		}
	} else {
		for _, line := range strings.Split(c.Items, "\n") {
			if s := strings.TrimSpace(line); s != "" {
				items = append(items, batchItem{URL: s})
			}
		}
	}
	if len(items) == 0 || len(items)+len(v.jobs) > 8 {
		return nil, errors.New("select 1 to 8 requests within the available job slots")
	}
	switch c.ToolMode {
	case "all", "first", "success", "start":
	default:
		return nil, errors.New("invalid batch mode")
	}
	requests := make([]command, 0, len(items))
	for _, item := range items {
		if item.Method == "" {
			item.Method = "GET"
		}
		q := command{Op: "request", Method: item.Method, URL: item.URL, Body: item.Body, Headers: item.Headers, ContentType: item.ContentType, Panel: c.Panel, panelClient: c.panelClient}
		q.threadID = c.threadID
		sample := q
		address, e := compose(v.config.defaults, q)
		if e != nil {
			return nil, e
		}
		sample.URL = address
		if _, e = v.prepareRequest(ctx, sample); e != nil {
			return nil, e
		}
		requests = append(requests, q)
	}
	var ids []int
	for _, q := range requests {
		out, e := v.startRequest(ctx, q)
		if e != nil {
			for _, id := range ids {
				v.jobs[id].cancel()
				<-v.jobs[id].done
				delete(v.jobs, id)
			}
			return nil, e
		}
		ids = append(ids, out["job"].(int))
	}
	if c.ToolMode == "start" {
		return result{"value": ids}, nil
	}
	for _, i := range ids {
		c.JobList += " " + strconv.Itoa(i)
	}
	return v.jobsAction(ctx, c)
}
func (v *client) pages(ctx context.Context, c command) (result, error) {
	if c.PageCount < 1 || c.PageCount > 1000 || c.FirstPage < 0 || strings.TrimSpace(c.PageKey) == "" {
		return nil, errors.New("expected a page parameter and a count from 1 to 1000")
	}
	address, err := compose(defaults{BaseAddress: v.config.BaseAddress}, c)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(address)
	c.QueryPairs = ""
	c.Method = "GET"
	var rows []any
	total := 0
	for n := 0; n < c.PageCount; n++ {
		p := u.Query()
		p.Set(c.PageKey, strconv.Itoa(n+c.FirstPage))
		u.RawQuery = p.Encode()
		c.URL = u.String()
		out, e := v.request(ctx, c)
		if e != nil {
			return nil, e
		}
		status := out["status"].(int)
		if status == 204 {
			break
		}
		if status < 200 || status >= 300 {
			return nil, fmt.Errorf("page %d: HTTP %d", n+c.FirstPage, status)
		}
		raw := out["body"].(string)
		total += len(raw)
		if total > 64<<20 {
			return nil, errors.New("page collection exceeds 64 MiB")
		}
		if raw == "" {
			break
		}
		var x any
		if json.Unmarshal([]byte(raw), &x) != nil {
			x = raw
		}
		if a, ok := x.([]any); ok {
			if len(a) == 0 {
				break
			}
			if c.PathQuery != "" {
				rows = append(rows, a...)
				continue
			}
		}
		rows = append(rows, x)
	}
	if rows == nil {
		rows = []any{}
	}
	return result{"value": rows}, nil
}
func (v *client) extended(ctx context.Context, c command) (result, error) {
	switch c.Op {
	case "batch":
		return v.batch(ctx, c)
	case "pages":
		return v.pages(ctx, c)
	case "graphql":
		var variables map[string]any
		if c.Variables != "" && json.Unmarshal([]byte(c.Variables), &variables) != nil {
			return nil, errors.New("GraphQL variables must be a JSON object")
		}
		if strings.TrimSpace(c.QueryText) == "" {
			return nil, errors.New("missing GraphQL query")
		}
		params := result{"query": c.QueryText, "variables": variables}
		if c.OperationName != "" {
			params["operationName"] = c.OperationName
		}
		payload, _ := json.Marshal(params)
		c.Method = "POST"
		c.Body = string(payload)
		c.ContentType = "application/json"
		c.ContentAsJson = true
		out, e := v.request(ctx, c)
		if e != nil {
			return nil, e
		}
		var doc any
		if e = json.Unmarshal([]byte(out["body"].(string)), &doc); e != nil {
			return nil, e
		}
		v.last = out
		v.lastBase64 = false
		v.lastRaw = nil
		return result{"value": doc}, nil
	case "events", "download":
		return v.streamHTTP(ctx, c)
	case "diagnose":
		c.Method = "HEAD"
		c.NewConnection = true
		return v.diagnose(ctx, c)
	case "grpc":
		return v.grpcCall(ctx, c)
	case "listen":
		return v.listen(ctx, c)
	}
	return nil, errors.New("unsupported operation")
}
