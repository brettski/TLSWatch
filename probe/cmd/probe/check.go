// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/brettski/tlswatch/probe/internal/check"
)

// maxRequestBytes leaves room for the longest hostname and request ID with
// every character escaped.
const maxRequestBytes = 4 << 10

type checkFunc func(context.Context, check.Request) (*check.Result, error)

// rejection is the whole answer to a request without a result. The text of an
// error stays in the log, because it can hold the hostname.
type rejection struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id"`
}

func handleCheck(run checkFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		req, err := decodeRequest(w, r)
		var result *check.Result
		if err == nil {
			result, err = run(r.Context(), req)
		}
		var body []byte
		if err == nil {
			body, err = json.Marshal(result)
		}

		log := slog.With("request_id", req.RequestID, "duration_ms", time.Since(start).Milliseconds())
		if err != nil {
			status, code := errorStatus(err)
			switch {
			case status == http.StatusBadRequest:
				log.Info("check rejected", "code", code)
			case r.Context().Err() != nil:
				log.Info("check canceled by the caller")
			default:
				log.Error("check failed", "error", err)
			}
			writeJSON(w, status, rejection{Error: code, RequestID: req.RequestID})
			return
		}
		log.Info("check completed", "dns_status", result.DNS.Status, "endpoints", len(result.Endpoints), "findings", len(result.Findings))
		writeBody(w, http.StatusOK, body)
	}
}

// decodeRequest returns what it could read together with an error, so that the
// answer can name the request. A request ID that is too long is left out.
func decodeRequest(w http.ResponseWriter, r *http.Request) (check.Request, error) {
	var req check.Request
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err == nil {
		err = json.Unmarshal(data, &req)
	}
	if len(req.RequestID) > check.MaxRequestIDBytes {
		req.RequestID = ""
		err = errors.Join(err, fmt.Errorf("request ID longer than %d bytes", check.MaxRequestIDBytes))
	}
	if err != nil {
		return req, fmt.Errorf("%w: %w", check.ErrInvalidRequest, err)
	}
	return req, nil
}

func errorStatus(err error) (status int, code string) {
	switch {
	case errors.Is(err, check.ErrInvalidRequest):
		return http.StatusBadRequest, "invalid_request"
	case errors.Is(err, check.ErrInvalidHostname):
		return http.StatusBadRequest, "invalid_hostname"
	case errors.Is(err, check.ErrReservedHostname):
		return http.StatusBadRequest, "reserved_hostname"
	case errors.Is(err, check.ErrPortNotAllowed):
		return http.StatusBadRequest, "port_not_allowed"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}
