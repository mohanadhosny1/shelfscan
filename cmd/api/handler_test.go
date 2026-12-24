package main

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"shelfscan/internal"
)

type fakeFetcher struct {
	cached bool
	err    error
}

func (f fakeFetcher) Fetch(context.Context, string) (*internal.Product, bool, error) {
	if f.err != nil {
		return nil, false, fmt.Errorf("amazon.com: %w", f.err)
	}
	return &internal.Product{ID: "X1"}, f.cached, nil
}

const testKey = "secret"

func get(f fetcher, path, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if key != "" {
		r.Header.Set("X-API-Key", key)
	}
	w := httptest.NewRecorder()
	newHandler(f, testKey).ServeHTTP(w, r)
	return w
}

func TestAPIKey(t *testing.T) {
	for _, key := range []string{"", "wrong", "secret2", "SECRET"} {
		w := get(fakeFetcher{}, "/fetch?url=x", key)
		want := `{"data":null,"success":false,"cached":false,"error_code":"unauthorized"}`
		if got := strings.TrimSpace(w.Body.String()); w.Code != 401 || got != want {
			t.Errorf("key %q = %d %s, want 401 %s", key, w.Code, got, want)
		}
	}
	if w := get(fakeFetcher{}, "/fetch?url=x", testKey); w.Code != 200 {
		t.Errorf("right key = %d, want 200", w.Code)
	}
}

func TestFetch(t *testing.T) {
	for _, tc := range []struct {
		path   string
		err    error
		status int
		code   string
	}{
		{"/fetch", nil, 400, "missing_url"},
		{"/fetch?url=x", internal.ErrInvalidURL, 400, "invalid_url"},
		{"/fetch?url=x", internal.ErrUnsupportedStore, 400, "unsupported_store"},
		{"/fetch?url=x", internal.ErrBlocked, 503, "blocked"},
		{"/fetch?url=x", internal.ErrNoProduct, 404, "no_product"},
		{"/fetch?url=x", &internal.StatusError{Code: 404}, 404, "not_found"},
		{"/fetch?url=x", &internal.StatusError{Code: 500}, 502, "store_error"},
		{"/fetch?url=x", context.DeadlineExceeded, 504, "timeout"},
		{"/fetch?url=x", errors.New("boom"), 502, "store_error"},
	} {
		w := get(fakeFetcher{err: tc.err}, tc.path, testKey)
		want := `{"data":null,"success":false,"cached":false,"error_code":"` + tc.code + `"}`
		if got := strings.TrimSpace(w.Body.String()); w.Code != tc.status || got != want {
			t.Errorf("%s with %v = %d %s, want %d %s", tc.path, tc.err, w.Code, got, tc.status, want)
		}
	}

	for _, cached := range []bool{false, true} {
		w := get(fakeFetcher{cached: cached}, "/fetch?url=x", testKey)
		want := fmt.Sprintf(`"success":true,"cached":%t,"error_code":""`, cached)
		if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, `"id":"X1"`) || !strings.Contains(b, want) {
			t.Errorf("success = %d %s, want it to contain %s", w.Code, b, want)
		}
	}
}
