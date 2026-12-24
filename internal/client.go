package internal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

var (
	ErrInvalidURL       = errors.New("invalid URL")
	ErrUnsupportedStore = errors.New("unsupported store")
	// ErrBlocked means the store wants proof that we're human. Retrying right
	// away won't help and tends to make it last longer.
	ErrBlocked = errors.New("blocked by store")
)

// StatusError is returned when the store answers with anything but 200.
type StatusError struct {
	Code     int
	Location string // redirect target, if any
}

func (e *StatusError) Error() string {
	if e.Location != "" {
		return fmt.Sprintf("unexpected status %d (redirect to %s)", e.Code, e.Location)
	}
	return fmt.Sprintf("unexpected status %d", e.Code)
}

type Options struct {
	CacheTTL      time.Duration // how long a product is reused; 0 disables caching
	BlockCooldown time.Duration // how long to leave a store alone after it blocks us; 0 disables
	ProxyURL      string        // optional, e.g. http://user:pass@host:port; used for every request
}

// Client fetches products. Create one and share it: it is safe for concurrent
// use, and connections, cached products and block cooldowns are kept per Client.
type Client struct {
	opts Options
	get  func(ctx context.Context, url string) ([]byte, error)

	mu           sync.Mutex
	cache        map[string]cacheEntry
	blockedUntil map[string]time.Time // by host
}

type cacheEntry struct {
	product *Product
	expires time.Time
}

func NewClient(opts Options) (*Client, error) {
	options := []tls_client.HttpClientOption{
		tls_client.WithTimeoutSeconds(30),
		tls_client.WithClientProfile(profiles.Chrome_154), // keep in step with chromeHeaders
		tls_client.WithNotFollowRedirects(),
		tls_client.WithCookieJar(tls_client.NewCookieJar()),
	}
	if opts.ProxyURL != "" {
		if !validProxy(opts.ProxyURL) {
			// Leave the value out: it usually contains a password.
			return nil, errors.New("invalid proxy URL: want http://user:pass@host:port (or https, socks5)")
		}
		options = append(options, tls_client.WithProxyUrl(opts.ProxyURL))
	}
	c, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), options...)
	if err != nil {
		return nil, err
	}
	return newClient(opts, func(ctx context.Context, url string) ([]byte, error) { return download(ctx, c, url) }), nil
}

func validProxy(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Hostname() != "" && slices.Contains([]string{"http", "https", "socks5", "socks5h"}, u.Scheme)
}

func newClient(opts Options, get func(context.Context, string) ([]byte, error)) *Client {
	return &Client{opts: opts, get: get, cache: map[string]cacheEntry{}, blockedUntil: map[string]time.Time{}}
}

// Fetch returns the product at a store URL, from the cache if it is recent
// enough; cached reports whether it was. The product is shared, so don't modify it.
func (c *Client) Fetch(ctx context.Context, rawURL string) (p *Product, cached bool, err error) {
	t, err := parseTarget(rawURL)
	if err != nil {
		return nil, false, err
	}

	now := time.Now()
	c.mu.Lock()
	entry, blockedUntil := c.cache[t.key], c.blockedUntil[t.host]
	c.mu.Unlock()
	if now.Before(entry.expires) {
		return entry.product, true, nil
	}
	if now.Before(blockedUntil) {
		return nil, false, fmt.Errorf("%s: %w: not retrying for another %s", t.host, ErrBlocked, blockedUntil.Sub(now).Round(time.Second))
	}

	page, err := c.get(ctx, t.url)
	if err == nil {
		p, err = t.parse(page)
	}
	if isBlock(err, page) {
		c.mu.Lock()
		c.blockedUntil[t.host] = time.Now().Add(c.opts.BlockCooldown)
		c.mu.Unlock()
		return nil, false, fmt.Errorf("%s: %w", t.host, ErrBlocked)
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", t.host, err)
	}

	p.FetchedAt = time.Now().UTC()
	if c.opts.CacheTTL > 0 {
		c.mu.Lock()
		for key, e := range c.cache {
			if now.After(e.expires) {
				delete(c.cache, key)
			}
		}
		c.cache[t.key] = cacheEntry{p, p.FetchedAt.Add(c.opts.CacheTTL)}
		c.mu.Unlock()
	}
	return p, false, nil
}

// isBlock recognises the stores' bot checks, given the outcome of a fetch.
func isBlock(err error, page []byte) bool {
	var status *StatusError
	if errors.As(err, &status) {
		return status.Code == http.StatusForbidden || status.Code == http.StatusTooManyRequests ||
			strings.Contains(status.Location, "/checkpoint/") || // Amazon
			strings.Contains(status.Location, "/errors/validateCaptcha") || // Amazon
			strings.Contains(status.Location, "/areyouahuman") // Newegg
	}
	return errors.Is(err, ErrNoProduct) && bytes.Contains(page, []byte("/errors/validateCaptcha"))
}

// target is a product URL resolved to a store.
type target struct {
	host  string // without "www."
	url   string
	key   string // identifies the product in the cache
	parse func([]byte) (*Product, error)
}

var (
	amazonPath = regexp.MustCompile(`/(?:dp|gp/product|gp/aw/d)/([A-Z0-9]{10})(?:/|$)`)
	neweggPath = regexp.MustCompile(`/p/([A-Za-z0-9-]+)/?$`)
)

func parseTarget(rawURL string) (target, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Port() != "" || u.User != nil {
		return target{}, ErrInvalidURL
	}
	u.Scheme, u.Fragment = "https", ""

	t := target{host: strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")}
	path, sellerParam := amazonPath, "smid"
	switch t.host {
	case "newegg.com":
		t.parse = ParseNewegg
		path, sellerParam = neweggPath, "Item"
	case "amazon.com":
		t.parse = ParseAmazon
	case "amazon.eg":
		t.parse = ParseAmazonEG
		// The parser reads English labels, and the site can also be in Arabic.
		u.Path = "/-/en" + strings.TrimPrefix(strings.TrimPrefix(u.Path, "/-/ar"), "/-/en")
		u.RawPath = ""
	default:
		return target{}, fmt.Errorf("%w: %q", ErrUnsupportedStore, u.Hostname())
	}

	// Links to one product differ in title text and tracking parameters, so key
	// on its ID, plus the parameter that picks a seller.
	t.url = u.String()
	t.key = t.url
	if m := path.FindStringSubmatch(u.Path); m != nil {
		t.key = t.host + "/" + m[1] + "?" + u.Query().Get(sellerParam)
	}
	return t, nil
}

func download(ctx context.Context, client tls_client.HttpClient, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header = chromeHeaders()

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: resp.StatusCode, Location: resp.Header.Get("Location")}
	}
	return io.ReadAll(resp.Body)
}

func chromeHeaders() http.Header {
	return http.Header{
		"accept":                      {"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"},
		"accept-language":             {"en-US,en;q=0.9"},
		"sec-ch-ua":                   {`"Chromium";v="154", "Google Chrome";v="154", "Not A(Brand";v="99"`},
		"sec-ch-ua-arch":              {`"x86"`},
		"sec-ch-ua-bitness":           {`"64"`},
		"sec-ch-ua-full-version":      {`"154.0.8037.98"`},
		"sec-ch-ua-full-version-list": {`"Chromium";v="154.0.8037.98", "Google Chrome";v="154.0.8037.98", "Not A(Brand";v="99.0.0.0"`},
		"sec-ch-ua-mobile":            {"?0"},
		"sec-ch-ua-model":             {`""`},
		"sec-ch-ua-platform":          {`"Windows"`},
		"sec-ch-ua-platform-version":  {`"19.0.0"`},
		"sec-fetch-dest":              {"document"},
		"sec-fetch-mode":              {"navigate"},
		"sec-fetch-site":              {"none"},
		"sec-fetch-user":              {"?1"},
		"upgrade-insecure-requests":   {"1"},
		"user-agent":                  {"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"},
		http.HeaderOrderKey: {
			"accept",
			"accept-language",
			"sec-ch-ua",
			"sec-ch-ua-arch",
			"sec-ch-ua-bitness",
			"sec-ch-ua-full-version",
			"sec-ch-ua-full-version-list",
			"sec-ch-ua-mobile",
			"sec-ch-ua-model",
			"sec-ch-ua-platform",
			"sec-ch-ua-platform-version",
			"sec-fetch-dest",
			"sec-fetch-mode",
			"sec-fetch-site",
			"sec-fetch-user",
			"upgrade-insecure-requests",
			"user-agent",
		},
	}
}
