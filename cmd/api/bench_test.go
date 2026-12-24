package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shelfscan/internal"
)

// bigFetcher returns a product about as large as a real one (20 KB of JSON),
// without contacting a store.
type bigFetcher struct{ product *internal.Product }

func (f bigFetcher) Fetch(context.Context, string) (*internal.Product, bool, error) {
	return f.product, true, nil
}

func newBigFetcher() bigFetcher {
	p := &internal.Product{ID: "X1", Title: "Gaming PC", Description: strings.Repeat("Fast & quiet. ", 300)}
	for range 60 {
		p.Specs = append(p.Specs, internal.SpecGroup{Name: "Memory", Specs: []internal.Spec{{Name: "Type", Value: "32GB DDR5 6000"}}})
	}
	for range 8 {
		p.Images = append(p.Images, internal.Image{URL: "https://example.com/image.jpg", OriginalURL: "https://example.com/original.jpg"})
		p.Reviews.Items = append(p.Reviews.Items, internal.Review{Title: "Good", Body: strings.Repeat("Works well. ", 90)})
	}
	return bigFetcher{p}
}

// BenchmarkFetch measures the API itself over HTTP: key check, JSON and network
// stack. Store downloads aren't included.
func BenchmarkFetch(b *testing.B) {
	srv := httptest.NewServer(newHandler(newBigFetcher(), testKey))
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 1000}} // reuse connections

	request := func(b *testing.B, key string, want int) {
		req, _ := http.NewRequest("GET", srv.URL+"/fetch?url=x", nil)
		req.Header.Set("X-API-Key", key)
		resp, err := client.Do(req)
		if err != nil {
			b.Error(err)
			return
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want {
			b.Errorf("status %d, want %d", resp.StatusCode, want)
		}
	}

	b.Run("one_client", func(b *testing.B) {
		for b.Loop() {
			request(b, testKey, 200)
		}
	})
	b.Run("many_clients", func(b *testing.B) {
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				request(b, testKey, 200)
			}
		})
		b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
	})
	b.Run("wrong_key", func(b *testing.B) {
		for b.Loop() {
			request(b, "wrong", 401)
		}
	})
}
