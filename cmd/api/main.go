// Command api serves the scraper over HTTP: GET /fetch?url=<product URL>, with
// the key from API_KEY in an X-API-Key header.
package main

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"

	"shelfscan/internal"
)

func main() {
	// Real environment variables win over .env, which is optional.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("read .env: %v", err)
	}
	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		log.Fatal("API_KEY is not set; the API won't start without one")
	}
	client, err := internal.NewClient(internal.Options{
		CacheTTL:      envDuration("CACHE_TTL", 10*time.Minute),
		BlockCooldown: envDuration("BLOCK_COOLDOWN", 10*time.Minute),
		ProxyURL:      os.Getenv("PROXY_URL"),
	})
	if err != nil {
		log.Fatal(err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newHandler(client, apiKey),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second, // longer than the client's 30s fetch timeout
	}

	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

// envDuration reads a duration such as "10m". A bad value stops the program
// rather than silently running with the default.
func envDuration(name string, fallback time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		log.Fatalf("%s: %q is not a valid duration (examples: 30s, 10m, 0)", name, v)
	}
	return d
}
