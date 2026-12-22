package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed dashboard.html
var dashboardHTML string

type traceItem struct {
	ID, Thread, Group                                     uint64
	At                                                    int64
	Client, Status, Sent, Received                        int
	Method, Origin, URL, Request, Response, Mime, Out, In string
	Times                                                 [5]float64
	BinaryIn, BinaryOut, MetadataOnly                     bool
	cost                                                  int
}
type dashboard struct {
	owner                *metrics
	server               *http.Server
	link                 string
	maxRows, limit, used int
	bodies               bool
	mu                   sync.Mutex
	seq                  uint64
	rows                 []traceItem
}

var dashboardMu sync.Mutex
var dashboardPtr atomic.Pointer[dashboard]

func watching(m *metrics) bool { return m != nil && dashboardPtr.Load() != nil }
func stopDashboard(m *metrics) {
	dashboardMu.Lock()
	defer dashboardMu.Unlock()
	d := dashboardPtr.Load()
	if d != nil && d.owner == m {
		dashboardPtr.Store(nil)
		d.server.Close()
	}
}
func (v *client) monitor(c command) (result, error) {
	if c.ToolMode == "stats" {
		list := []result{}
		live.Range(func(k, val any) bool { list = append(list, k.(*metrics).view()); return true })
		return result{"value": list}, nil
	}
	if c.ToolMode == "stop" {
		stopDashboard(v.meter)
		return result{"value": !watching(v.meter)}, nil
	}
	dashboardMu.Lock()
	defer dashboardMu.Unlock()
	if d := dashboardPtr.Load(); d != nil {
		if d.owner != v.meter {
			return nil, errors.New("monitor already owned by another HTTP client")
		}
		if c.ToolMode == "clear" {
			d.mu.Lock()
			d.rows = nil
			d.used = 0
			d.mu.Unlock()
			return result{"value": true}, nil
		}
		return result{"value": d.link}, nil
	}
	if c.ToolMode != "start" {
		return nil, errors.New("start the monitor first")
	}
	if c.MaxRows < 1 || c.MaxRows > 5000 || c.MemoryMiB < 1 || c.MemoryMiB > 256 {
		return nil, errors.New("expected 1..5000 rows and 1..256 MiB")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	host := l.Addr().String()
	key := make([]byte, 32)
	if _, e = rand.Read(key); e != nil {
		l.Close()
		return nil, e
	}
	secret := base64.RawURLEncoding.EncodeToString(key)
	d := &dashboard{owner: v.meter, maxRows: c.MaxRows, limit: c.MemoryMiB << 20, bodies: c.CaptureBodies, link: "http://" + host + "/#" + secret}
	d.server = &http.Server{ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != host || r.Method != "GET" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host {
			http.Error(w, "forbidden", 403)
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, strings.ReplaceAll(dashboardHTML, "__BAS_VERSION__", version))
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/rows" {
			http.NotFound(w, r)
			return
		}
		d.mu.Lock()
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		rows := []traceItem{}
		var first uint64
		if len(d.rows) > 0 {
			first = d.rows[0].ID
		}
		for _, row := range d.rows {
			if row.ID > after {
				rows = append(rows, row)
			}
		}
		used := d.used
		d.mu.Unlock()
		stats := []result{}
		live.Range(func(k, val any) bool { stats = append(stats, k.(*metrics).view()); return true })
		json.NewEncoder(w).Encode(result{"first": first, "rows": rows, "stats": stats, "used": used, "limit": d.limit, "max": d.maxRows, "bodies": d.bodies})
	})}
	dashboardPtr.Store(d)
	go d.server.Serve(l)
	return result{"value": d.link}, nil
}
func filterPanel(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(line, "--- Cookies") {
			break
		}
		if k, _, ok := strings.Cut(line, ":"); ok && privateName.MatchString(k) {
			line = k + ": [hidden]"
		}
		if strings.Contains(line, "://") {
			line = "[address omitted]"
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}
func (v *client) reporter(c command, id uint64) func(panelRow) {
	m := v.meter
	return func(row panelRow) {
		d := dashboardPtr.Load()
		if m != nil {
			label := fmt.Sprintf("Thread %d · client %d · group %d\n", m.Thread, m.Client, id)
			row.SentHeaders += label
			row.ReceivedHeaders += label
			if d != nil {
				d.add(m, id, row)
				if d.owner == m {
					row.Dashboard = d.link
				}
			}
		}
		if c.Panel {
			studioReport(row)
		}
	}
}
func (d *dashboard) add(m *metrics, group uint64, r panelRow) {
	x := traceItem{Thread: m.Thread, Client: m.Client, At: time.Now().UnixMilli(), Group: group, Method: r.Method, Origin: safeAddress(r.URL), URL: panelURL(r.URL), Mime: r.Mime, Status: r.Status,
		Sent: r.SentBytes, Received: r.ReceivedBytes, Request: filterPanel(r.SentHeaders), Response: filterPanel(r.ReceivedHeaders), Times: r.Times}
	// Recreate the request line with the filtered address, not the original query.
	if strings.HasPrefix(x.Request, "[address omitted]\n") {
		x.Request = x.Method + " " + x.URL + "\n" + strings.TrimPrefix(x.Request, "[address omitted]\n")
	}
	x.cost = 512 + len(x.Method) + len(x.URL) + len(x.Mime) + len(x.Request) + len(x.Response) + len(x.Origin)
	if x.cost > d.limit {
		return
	}
	if d.bodies && x.cost+base64.StdEncoding.EncodedLen(len(r.SentData))+base64.StdEncoding.EncodedLen(len(r.ReceivedData)) <= d.limit {
		x.BinaryIn = r.ReceivedBinary || binaryBody(r.ReceivedData)
		x.BinaryOut = r.SentBinary || binaryBody(r.SentData)
		x.In = base64.StdEncoding.EncodeToString(r.ReceivedData)
		x.Out = base64.StdEncoding.EncodeToString(r.SentData)
		x.cost += len(x.In) + len(x.Out)
	} else {
		x.MetadataOnly = true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seq++
	x.ID = d.seq
	for len(d.rows) > 0 && (len(d.rows) >= d.maxRows || d.used+x.cost > d.limit) {
		d.used -= d.rows[0].cost
		d.rows[0] = traceItem{}
		d.rows = d.rows[1:]
	}
	d.rows = append(d.rows, x)
	d.used += x.cost
}
