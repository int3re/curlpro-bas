package main

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"
)

// Thread.run serializes all access to the job map. Workers only publish a
// result by closing done, and never hold a BAS-owned cancellation pointer.
type requestJob struct {
	cancel         context.CancelFunc
	done           chan struct{}
	out            result
	err            error
	raw            []byte
	encoded, parse bool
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
	ctx, cancel := context.WithCancel(context.Background())
	job := &requestJob{done: make(chan struct{}), cancel: cancel}
	v.jobs[id] = job
	// The core session supports concurrent requests. Keep result bytes,
	// errors and conversion state separate until the user collects the job.
	worker := &client{session: v.session, config: v.config}
	c.AsyncMode = false
	go func() {
		defer close(job.done)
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
	}()
	return result{"pending": true, "job": id, "jobs": v.jobIDs()}, nil
}

func (v *client) waitRequest(ctx context.Context, s string) (result, error) {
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
	delete(v.jobs, id)
	if job.out == nil {
		job.out = result{}
	}
	job.out["job"], job.out["jobs"], job.out["parsejson"] = id, v.jobIDs(), job.parse
	if job.err == nil {
		v.last, v.lastRaw, v.lastBase64 = job.out, job.raw, job.encoded
	}
	return job.out, job.err
}
