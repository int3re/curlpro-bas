package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

// A unary call accepts an already serialised Protobuf message. Empty payloads
// are valid (for example grpc.health.v1.Health/Check with the default service).
type wireProto struct{}

func (wireProto) Name() string { return "proto" }
func (wireProto) Marshal(x any) ([]byte, error) {
	data, ok := x.([]byte)
	if !ok {
		return nil, errors.New("expected Protobuf bytes")
	}
	return data, nil
}
func (wireProto) Unmarshal(data []byte, x any) error {
	p, ok := x.(*[]byte)
	if !ok {
		return errors.New("expected Protobuf destination")
	}
	*p = append((*p)[:0], data...)
	return nil
}

var rpcName = regexp.MustCompile("^/[a-zA-Z_][a-zA-Z0-9_.]*/[a-zA-Z_][a-zA-Z0-9_]*$")

func (v *client) grpcCall(ctx context.Context, c command) (result, error) {
	u, e := url.Parse(c.URL)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" || !rpcName.MatchString(c.RPCMethod) {
		return nil, errors.New("expected https://host:port and /package.Service/Method")
	}
	if v.config.Proxy != "" || v.config.TrustEnv {
		return nil, errors.New("the gRPC action requires a direct connection")
	}
	var creds credentials.TransportCredentials
	port := u.Port()
	switch u.Scheme {
	case "https":
		creds = credentials.NewTLS(&tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12})
		if port == "" {
			port = "443"
		}
	case "http":
		if !net.ParseIP(u.Hostname()).IsLoopback() || port == "" {
			return nil, errors.New("plaintext gRPC is restricted to loopback with an explicit port")
		}
		creds = insecure.NewCredentials()
	default:
		return nil, errors.New("expected a gRPC HTTPS origin")
	}
	body, e := base64.StdEncoding.DecodeString(c.Message64)
	if e != nil {
		return nil, errors.New("invalid protobuf Base64")
	}
	conn, e := grpc.NewClient("passthrough:///"+net.JoinHostPort(u.Hostname(), port), grpc.WithTransportCredentials(creds), grpc.WithNoProxy())
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	child, cancel := context.WithTimeout(ctx, time.Duration(max(1, c.WaitSeconds))*time.Second)
	defer cancel()
	if e = v.gate.wait(child, v.config.defaults); e != nil {
		return nil, e
	}
	start := time.Now()
	var reply []byte
	e = conn.Invoke(child, c.RPCMethod, body, &reply, grpc.ForceCodec(wireProto{}), grpc.MaxCallRecvMsgSize(int(v.responseLimit(0))))
	code := status.Code(e)
	httpStatus := 200
	if e != nil {
		httpStatus = 0
	}
	v.meter.note(start, httpStatus, len(reply), e)
	v.reporter(c, panelSequence.Add(1))(panelRow{Method: "gRPC", URL: c.URL + c.RPCMethod, Status: httpStatus, SentHeaders: "Unary · application/grpc", ReceivedHeaders: fmt.Sprintf("gRPC %s · %v", code, time.Since(start)), SentBinary: true, ReceivedBinary: true, SentBytes: len(body), ReceivedBytes: len(reply), SentData: body, ReceivedData: reply})
	if e != nil {
		return nil, fmt.Errorf("gRPC %s", code)
	}
	return result{"value": result{"code": code.String(), "base64": base64.StdEncoding.EncodeToString(reply)}}, nil
}

type mockRoute struct {
	Path, Method, Body, Type string
	Status, DelayMS          int
}

func (v *client) mockAction(c command) (result, error) {
	switch c.ToolMode {
	case "stop":
		v.stopServices()
		return result{"value": true}, nil
	case "status":
		return result{"value": v.mockURL}, nil
	case "http", "grpc":
	default:
		return nil, errors.New("choose http, grpc, status or stop")
	}
	if v.mock != nil || v.stopRPC != nil {
		return nil, errors.New("stop the existing mock first")
	}
	var routes []mockRoute
	if c.ToolMode == "http" {
		if e := strictJSON(c.Items, &routes); e != nil || len(routes) == 0 {
			return nil, errors.New("expected a JSON array of routes")
		}
		for i, x := range routes {
			if x.Status == 0 {
				routes[i].Status = 200
			}
			if !strings.HasPrefix(x.Path, "/") || routes[i].Status < 200 || routes[i].Status > 599 || x.DelayMS < 0 || x.DelayMS > 60000 || !validHeader("Content-Type", x.Type) {
				return nil, errors.New("invalid mock route")
			}
		}
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	host := listener.Addr().String()
	if c.ToolMode == "grpc" {
		server := grpc.NewServer()
		healthpb.RegisterHealthServer(server, health.NewServer())
		v.stopRPC = server.Stop
		go server.Serve(listener)
	} else {
		v.mock = &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host {
				http.Error(w, "host", 400)
				return
			}
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			for _, x := range routes {
				if r.URL.Path != x.Path || x.Method != "" && x.Method != r.Method {
					continue
				}
				if waitRetry(r.Context(), x.DelayMS) != nil {
					return
				}
				if x.Type != "" {
					w.Header().Set("Content-Type", x.Type)
				}
				w.Header().Set("Content-Length", strconv.Itoa(len(x.Body)))
				w.WriteHeader(x.Status)
				if r.Method != "HEAD" {
					w.Write([]byte(x.Body))
				}
				return
			}
			http.NotFound(w, r)
		})}
		go v.mock.Serve(listener)
	}
	v.mockURL = "http://" + host
	return result{"value": v.mockURL}, nil
}
