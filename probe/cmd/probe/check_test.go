// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/brettski/tlswatch/probe/internal/check"
)

func postCheck(run checkFunc, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	newHandler("test", run).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/check", strings.NewReader(body)))
	return rec
}

func TestCheckReturnsResult(t *testing.T) {
	var got check.Request
	result := &check.Result{RequestID: "r-1", DNS: check.DNS{Status: check.DNSNameNotFound}}
	rec := postCheck(func(_ context.Context, req check.Request) (*check.Result, error) {
		got = req
		return result, nil
	}, `{"hostname":"www.tlswatch-test.com","port":443,"protocol":"tls","request_id":"r-1","from_a_newer_web":1}`)

	if want := (check.Request{Hostname: "www.tlswatch-test.com", Port: 443, Protocol: "tls", RequestID: "r-1"}); got != want {
		t.Errorf("request = %+v, want %+v", got, want)
	}
	// A failed lookup is a result.
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("status, type = %d, %q, want 200, application/json", rec.Code, rec.Header().Get("Content-Type"))
	}
	want, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Body.String() != string(want) {
		t.Errorf("body = %s, want %s", rec.Body, want)
	}
}

// The real Checker decides, so that a change of its errors cannot turn a
// rejection into a failure. None of these requests reaches the network.
func TestCheckRejects(t *testing.T) {
	checker, err := check.New("test", "test")
	if err != nil {
		t.Fatal(err)
	}
	longID := strings.Repeat("r", 129)
	tests := []struct {
		name, body, want string
	}{
		{"not JSON", `hostname=a.com`, `{"error":"invalid_request","request_id":""}`},
		{"empty", ``, `{"error":"invalid_request","request_id":""}`},
		{"two requests", `{"request_id":"r-1"}{"request_id":"r-2"}`, `{"error":"invalid_request","request_id":""}`},
		{"port is text", `{"hostname":"a.com","port":"443","protocol":"tls","request_id":"r-1"}`, `{"error":"invalid_request","request_id":"r-1"}`},
		{"port out of range", `{"hostname":"a.com","port":65979,"protocol":"tls","request_id":"r-1"}`, `{"error":"invalid_request","request_id":"r-1"}`},
		{"unknown protocol", `{"hostname":"a.com","port":443,"protocol":"smtp","request_id":"r-1"}`, `{"error":"invalid_request","request_id":"r-1"}`},
		{"long request ID", `{"hostname":"a.com","port":443,"protocol":"tls","request_id":"` + longID + `"}`, `{"error":"invalid_request","request_id":""}`},
		{"too large", `{"hostname":"nas.local","port":443,"protocol":"tls","request_id":"r-1"}` + strings.Repeat(" ", 4096), `{"error":"invalid_request","request_id":""}`},
		{"IP address", `{"hostname":"8.8.8.8","port":443,"protocol":"tls","request_id":"r-1"}`, `{"error":"invalid_hostname","request_id":"r-1"}`},
		{"reserved name", `{"hostname":"nas.local","port":443,"protocol":"tls","request_id":"r-1"}`, `{"error":"reserved_hostname","request_id":"r-1"}`},
		{"other port", `{"hostname":"a.com","port":22,"protocol":"tls","request_id":"r-1"}`, `{"error":"port_not_allowed","request_id":"r-1"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCheck(checker.Check, tt.body)
			if rec.Code != http.StatusBadRequest || rec.Body.String() != tt.want {
				t.Errorf("got %d %s, want 400 %s", rec.Code, rec.Body, tt.want)
			}
		})
	}
}

// Any valid request fits, even with every character escaped.
func TestCheckAcceptsLongestRequest(t *testing.T) {
	escaped := func(n int) string { return strings.Repeat(`\u0061`, n) }
	body := `{"hostname":"` + escaped(254) + `","port":443,"protocol":"tls","request_id":"` + escaped(128) + `"}`
	rec := postCheck(func(context.Context, check.Request) (*check.Result, error) { return &check.Result{}, nil }, body)
	if rec.Code != http.StatusOK {
		t.Errorf("request of %d bytes: got %d %s, want 200", len(body), rec.Code, rec.Body)
	}
}

func TestCheckHidesFailure(t *testing.T) {
	tests := []struct {
		name string
		run  checkFunc
	}{
		{"failed check", func(context.Context, check.Request) (*check.Result, error) {
			return nil, errors.New("evaluating the findings for www.tlswatch-test.com")
		}},
		// JSON cannot hold this year. The status must not say 200.
		{"result that cannot be encoded", func(context.Context, check.Request) (*check.Result, error) {
			return &check.Result{StartedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCheck(tt.run, `{"request_id":"r-1"}`)
			if want := `{"error":"internal_error","request_id":"r-1"}`; rec.Code != http.StatusInternalServerError || rec.Body.String() != want {
				t.Errorf("got %d %s, want 500 %s", rec.Code, rec.Body, want)
			}
		})
	}
}

// The logs link a check to its request by ID. The hostname is what a visitor
// entered, and stays out of them.
func TestCheckLogsRequestIDOnly(t *testing.T) {
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	defer slog.SetDefault(before)

	for name, run := range map[string]checkFunc{
		"completed": func(_ context.Context, req check.Request) (*check.Result, error) {
			return &check.Result{Target: check.Target{Hostname: req.Hostname}}, nil
		},
		"rejected": func(_ context.Context, req check.Request) (*check.Result, error) {
			return nil, fmt.Errorf("%w: %q", check.ErrReservedHostname, req.Hostname)
		},
	} {
		log.Reset()
		postCheck(run, `{"hostname":"nas.local","request_id":"r-1"}`)
		if got := log.String(); !strings.Contains(got, `"request_id":"r-1"`) || strings.Contains(got, "nas.local") {
			t.Errorf("log of a %s check = %s, want the request ID and no hostname", name, got)
		}
	}
}

// A check that nobody waits for must not keep connecting to hosts.
func TestCheckStopsWhenCallerLeaves(t *testing.T) {
	started, ended := make(chan struct{}), make(chan error, 1)
	srv := httptest.NewServer(newHandler("test", func(ctx context.Context, _ check.Request) (*check.Result, error) {
		close(started)
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
		ended <- ctx.Err()
		return nil, errors.New("ended by the test")
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		<-started
		cancel()
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/check", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := http.DefaultClient.Do(req); err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		t.Fatalf("got status %d, want the request canceled", resp.StatusCode)
	}
	if err := <-ended; err == nil {
		t.Error("the check still ran 5 seconds after its caller left")
	}
}
