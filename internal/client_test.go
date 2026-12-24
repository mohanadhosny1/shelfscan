package internal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const neweggURLForTest = "https://www.newegg.com/abs/p/N82E16883362067"

// testClient counts downloads and answers each with the given page or error.
func testClient(opts Options, page string, err error) (*Client, *atomic.Int32) {
	var calls atomic.Int32
	return newClient(opts, func(context.Context, string) ([]byte, error) {
		calls.Add(1)
		return []byte(page), err
	}), &calls
}

func TestFetchCaches(t *testing.T) {
	c, calls := testClient(Options{CacheTTL: 100 * time.Millisecond}, neweggPage, nil)
	fetch := func(url string, wantCached bool) {
		t.Helper()
		_, cached, err := c.Fetch(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		check(t, "cached", cached, wantCached)
	}
	fetch(neweggURLForTest, false)
	fetch("http://newegg.com/other-words/p/N82E16883362067?utm_source=mail#reviews", true)
	check(t, "downloads for the same product", calls.Load(), 1)
	fetch(neweggURLForTest+"?Item=9SIC545KWJ7010", false)
	check(t, "downloads after picking another seller", calls.Load(), 2)
	time.Sleep(120 * time.Millisecond)
	fetch(neweggURLForTest, false)
	check(t, "downloads after expiry", calls.Load(), 3)
}

func TestFetchCacheDisabled(t *testing.T) {
	c, calls := testClient(Options{}, neweggPage, nil)
	c.Fetch(context.Background(), neweggURLForTest)
	c.Fetch(context.Background(), neweggURLForTest)
	check(t, "downloads", calls.Load(), 2)
}

func TestFetchBlocked(t *testing.T) {
	for name, tc := range map[string]struct {
		page string
		err  error
	}{
		"amazon checkpoint": {"", &StatusError{302, "https://www.amazon.com/checkpoint/continue?token=x"}},
		"amazon captcha":    {`<form action="/errors/validateCaptcha">`, nil},
		"newegg":            {"", &StatusError{302, "http://www.newegg.com/areyouahuman?referer=x"}},
		"rate limit":        {"", &StatusError{Code: 429}},
	} {
		c, calls := testClient(Options{BlockCooldown: time.Minute}, tc.page, tc.err)
		for range 2 {
			if _, _, err := c.Fetch(context.Background(), "https://www.amazon.com/dp/B0BHJJ9Y77"); !errors.Is(err, ErrBlocked) {
				t.Errorf("%s: error = %v, want ErrBlocked", name, err)
			}
		}
		check(t, name+": downloads", calls.Load(), 1)
		c.Fetch(context.Background(), neweggURLForTest)
		check(t, name+": other stores still tried", calls.Load(), 2)
	}
}

func TestFetchOtherErrorsAreNotBlocks(t *testing.T) {
	c, calls := testClient(Options{BlockCooldown: time.Minute}, "", &StatusError{Code: 404})
	for range 2 {
		if _, _, err := c.Fetch(context.Background(), neweggURLForTest); err == nil || errors.Is(err, ErrBlocked) {
			t.Errorf("error = %v, want a plain 404", err)
		}
	}
	check(t, "downloads", calls.Load(), 2)
}

func TestParseTarget(t *testing.T) {
	for _, raw := range []string{"", "nope", "ftp://www.amazon.com/dp/B0BHJJ9Y77", "https://www.amazon.com:22/dp/B0BHJJ9Y77", "https://user@www.amazon.com/dp/B0BHJJ9Y77"} {
		if _, err := parseTarget(raw); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("parseTarget(%q) error = %v, want ErrInvalidURL", raw, err)
		}
	}
	for _, raw := range []string{"https://www.ebay.com/itm/1", "http://localhost/", "https://amazon.com.evil.com/dp/B0BHJJ9Y77"} {
		if _, err := parseTarget(raw); !errors.Is(err, ErrUnsupportedStore) {
			t.Errorf("parseTarget(%q) error = %v, want ErrUnsupportedStore", raw, err)
		}
	}
	for _, raw := range []string{"http://amazon.eg/dp/B0FPFRNMQP", "https://www.amazon.eg/-/ar/dp/B0FPFRNMQP", "https://www.amazon.eg/-/en/dp/B0FPFRNMQP"} {
		got, err := parseTarget(raw)
		if err != nil {
			t.Fatal(err)
		}
		check(t, raw+" key", got.key, "amazon.eg/B0FPFRNMQP?")
		check(t, raw+" path is English", got.url[len(got.url)-len("/-/en/dp/B0FPFRNMQP"):], "/-/en/dp/B0FPFRNMQP")
	}
}

func TestProxy(t *testing.T) {
	seen := make(chan string, 10)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Method + " " + r.Host + " " + r.Header.Get("Proxy-Authorization")
		w.WriteHeader(http.StatusBadGateway) // go no further: tests never contact a store
	}))
	defer proxy.Close()

	c, err := NewClient(Options{ProxyURL: strings.Replace(proxy.URL, "http://", "http://user:pass@", 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Fetch(context.Background(), neweggURLForTest); err == nil {
		t.Error("fetch succeeded although the proxy refused it")
	}
	select {
	case got := <-seen:
		check(t, "proxy request", got, "CONNECT www.newegg.com:443 Basic dXNlcjpwYXNz")
	default:
		t.Error("the proxy was not used")
	}
}

func TestInvalidProxy(t *testing.T) {
	for _, raw := range []string{"host:1337", "ftp://user:hunter2@host:1", "http://", "http://user:hunter2@ho st:1"} {
		_, err := NewClient(Options{ProxyURL: raw})
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("NewClient with proxy %q: error = %v, want one without the password", raw, err)
		}
	}
}

func BenchmarkFetchCached(b *testing.B) {
	c, _ := testClient(Options{CacheTTL: time.Hour}, neweggPage, nil)
	for b.Loop() {
		if _, _, err := c.Fetch(context.Background(), neweggURLForTest); err != nil {
			b.Fatal(err)
		}
	}
}
