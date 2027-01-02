// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
	}{
		{"health", http.MethodGet, "/health", http.StatusOK},
		{"check is not implemented", http.MethodPost, "/v1/check", http.StatusNotImplemented},
		{"check rejects GET", http.MethodGet, "/v1/check", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/other", http.StatusNotFound},
	}
	h := newHandler("test")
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
	newHandler("4f2a9c1").ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	var got struct{ Status, Version string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET /health body %q: %v", rec.Body, err)
	}
	if got.Status != "ok" || got.Version != "4f2a9c1" {
		t.Errorf("GET /health = %+v, want status ok, version 4f2a9c1", got)
	}
}
