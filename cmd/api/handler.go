package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"

	"shelfscan/internal"
)

type response struct {
	Data      *internal.Product `json:"data"` // null on failure
	Success   bool              `json:"success"`
	Cached    bool              `json:"cached"`     // data was reused, not downloaded for this request
	ErrorCode string            `json:"error_code"` // empty on success
}

type fetcher interface {
	Fetch(ctx context.Context, url string) (p *internal.Product, cached bool, err error)
}

func newHandler(f fetcher, apiKey string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /fetch", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != apiKey {
			write(w, http.StatusUnauthorized, response{ErrorCode: "unauthorized"})
			return
		}
		url := r.URL.Query().Get("url")
		if url == "" {
			write(w, http.StatusBadRequest, response{ErrorCode: "missing_url"})
			return
		}
		p, cached, err := f.Fetch(r.Context(), url)
		if err != nil {
			status, code := classify(err)
			log.Printf("fetch %q: %s: %v", url, code, err)
			write(w, status, response{ErrorCode: code})
			return
		}
		write(w, http.StatusOK, response{Data: p, Success: true, Cached: cached})
	})
	return mux
}

// classify maps a Fetch error to an HTTP status and a stable error code.
func classify(err error) (int, string) {
	var status *internal.StatusError
	var netErr net.Error
	switch {
	case errors.Is(err, internal.ErrInvalidURL):
		return http.StatusBadRequest, "invalid_url"
	case errors.Is(err, internal.ErrUnsupportedStore):
		return http.StatusBadRequest, "unsupported_store"
	case errors.Is(err, internal.ErrBlocked):
		return http.StatusServiceUnavailable, "blocked"
	case errors.Is(err, internal.ErrNoProduct):
		return http.StatusNotFound, "no_product"
	case errors.As(err, &status) && status.Code == http.StatusNotFound:
		return http.StatusNotFound, "not_found"
	case errors.As(err, &netErr) && netErr.Timeout():
		return http.StatusGatewayTimeout, "timeout"
	default:
		return http.StatusBadGateway, "store_error"
	}
}

func write(w http.ResponseWriter, status int, body response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}
