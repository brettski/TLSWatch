// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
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
	h := newHandler()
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
