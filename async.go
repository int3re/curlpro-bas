package main

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Thread.run serializes all access to the job map. Workers only publish a
// result by closing done, and never hold a BAS-owned cancellation pointer.
type requestJob struct {
	finished       time.Time
	cancel         context.CancelFunc
	done           chan struct{}
	out            result
	err            error
	raw            []byte
	encoded, parse bool
	charset        string
}

func (v *client) jobIDs() []int {
	ids := make([]int, 0, len(v.jobs))
	for id := range v.jobs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func (v *client) stopRequests() {
	for _, job := range v.jobs {
		job.cancel()
	}
	for _, job := range v.jobs {
		<-job.done
	}
	v.jobs = nil
}

func (v *client) startRequest(parent context.Context, c command) (result, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	if len(v.jobs) >= 8 {
		return nil, errors.New("collect a pending response before starting another request (maximum 8 per client)")
	}
	if v.jobs == nil {
		v.jobs = map[int]*requestJob{}
	}
	v.nextJob++
	id := v.nextJob
	c.panelJob = id
	ctx, cancel := context.WithCancel(context.Background())
	job := &requestJob{done: make(chan struct{}), cancel: cancel}
	v.jobs[id] = job
	// The core session supports concurrent requests. Keep result bytes,
	// errors and conversion state separate until the user collects the job.
	worker := &client{session: v.session, config: v.config}
	worker.meter, worker.gate = v.meter, v.gate
	worker.once, v.once = v.once, nil
	c.AsyncMode = false
	go func() {
		defer close(job.done)
		defer func() { job.finished = time.Now() }()
		defer cancel()
		defer func() {
			if recover() != nil {
				job.out = nil
				job.err = errors.New("internal background request error")
			}
		}()
		started := time.Now()
		job.out, job.err = worker.request(ctx, c)
		if line := worker.recordDebug(started, job.out, job.err, c); line != "" {
			if job.out == nil {
				job.out = result{}
			}
			job.out["debug"] = line
		}
		job.raw = worker.lastRaw
		job.encoded = c.responseAsBase64()
		job.parse = c.ContentAsJson
		job.charset = c.Charset
	}()
	return result{"pending": true, "job": id, "jobs": v.jobIDs()}, nil
}

// A wait block may be the first place the user asks for a decoded body.
// The default "auto" preserves an explicit encoding from the start block.
func (job *requestJob) collectBody(c command) error {
	body, _ := job.out["body"].(string)
	label := strings.TrimSpace(c.Charset)
	if c.responseAsBase64() {
		label = "base64"
	}
	convert := label != "" && !strings.EqualFold(label, job.charset) &&
		!(strings.EqualFold(label, "auto") && (job.charset != "" || job.encoded))
	if c.ContentLengthLimit < 0 {
		return errors.New("response byte limit cannot be negative")
	}
	if convert || c.ContentLengthLimit > 0 {
		raw, err := originalBody(job.out, job.raw, job.encoded)
		if err != nil {
			return err
		}
		if c.ContentLengthLimit > 0 && len(raw) > c.ContentLengthLimit {
			return errors.New("response exceeds the configured size limit")
		}
		if convert {
			headers, _ := job.out["headers"].(map[string][]string)
			body, err = decodeContent(raw, headers, label)
			if err != nil {
				return err
			}
			job.encoded = strings.EqualFold(label, "base64")
			if job.encoded {
				job.raw, job.parse = nil, false
			} else if job.raw == nil {
				job.raw = []byte(raw)
			}
			job.out["body"] = body
		}
	}
	if c.ContentNotEmpty && body == "" {
		return errors.New("response body is empty")
	}
	if c.ContentAsJson || (job.parse && convert) {
		job.parse = true
		return validateJSONBody(body, job.encoded)
	}
	return nil
}

func (v *client) waitRequest(ctx context.Context, c command) (result, error) {
	s := strings.TrimSpace(c.WaitID)
	id, _ := strconv.Atoi(s)
	if s == "" && len(v.jobs) > 0 {
		id = v.jobIDs()[0]
	}
	job := v.jobs[id]
	if job == nil {
		return nil, errors.New("unknown background request for this client")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
	}
	// Both channels can be closed. An interrupted wait must leave the job intact.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	delete(v.jobs, id)
	v.last, v.lastRaw, v.lastBase64 = nil, nil, false
	if job.out == nil {
		job.out = result{}
	}
	if job.err == nil {
		job.err = job.collectBody(c)
	}
	job.out["job"], job.out["jobs"], job.out["parsejson"] = id, v.jobIDs(), job.parse
	if job.err == nil {
		v.last, v.lastRaw, v.lastBase64 = job.out, job.raw, job.encoded
	}
	return job.out, job.err
}
