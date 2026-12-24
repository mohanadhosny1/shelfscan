package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"github.com/joho/godotenv"

	"shelfscan/internal"
)

const defaultURL = "https://www.amazon.eg/-/en/Bookcase-Shelving-Display-Furniture-Bookshelf/dp/B0FPFRNMQP/?"

// Usage: go run . [product URL]
func main() {
	url := defaultURL
	if len(os.Args) > 1 {
		url = os.Args[1]
	}

	_ = godotenv.Load() // optional; only PROXY_URL is used here
	client, err := internal.NewClient(internal.Options{ProxyURL: os.Getenv("PROXY_URL")})
	if err != nil {
		log.Fatal(err)
	}

	p, _, err := client.Fetch(context.Background(), url)
	if err != nil {
		log.Fatal(err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(p); err != nil {
		log.Fatal(err)
	}
}
