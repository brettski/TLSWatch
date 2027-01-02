// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRoutes(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
	}{
		{"health", http.MethodGet, "/health", http.StatusOK},
		{"check rejects GET", http.MethodGet, "/v1/check", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/other", http.StatusNotFound},
	}
	h := newHandler("test", nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestHealthReportsVersion(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler("4f2a9c1", nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	var got struct{ Status, Version string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET /health body %q: %v", rec.Body, err)
	}
	if got.Status != "ok" || got.Version != "4f2a9c1" {
		t.Errorf("GET /health = %+v, want status ok, version 4f2a9c1", got)
	}
}

// The time to answer starts before the request is read.
func TestServerWaitsForLongestCheck(t *testing.T) {
	srv := newServer("", nil)
	if limit := srv.ReadTimeout + 15*time.Second; srv.WriteTimeout <= limit {
		t.Errorf("WriteTimeout = %v, want more than %v: the time to read a request and a full check", srv.WriteTimeout, limit)
	}
}

// Each result says where and by which version it was made.
func TestCheckerNamesVersionAndRegion(t *testing.T) {
	before := version
	version = "4f2a9c1"
	defer func() { version = before }()
	for region, want := range map[string]string{"us-central1": "us-central1", "": "local"} {
		checker, err := newChecker(region)
		if err != nil {
			t.Fatal(err)
		}
		if got := checker.Vantage(); got.ProbeVersion != "4f2a9c1" || got.Region != want {
			t.Errorf("region %q: vantage = %+v, want version 4f2a9c1 and region %s", region, got, want)
		}
	}
}
