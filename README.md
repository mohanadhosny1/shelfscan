# Shelfscan

Give it a product link, get back one clean JSON record. The format is the same for every store.

| Store | Status |
|---|---|
| newegg.com | Supported |
| amazon.com | Supported |
| amazon.eg | Supported (always fetched in English) |
| eBay | Not yet |

## Quick start

Needs Go 1.27 or newer.

1. Copy `.env.example` to `.env`.
2. Set `API_KEY` in it to a long random value, for example from `openssl rand -hex 32`.
3. Start the API:

```sh
go run ./cmd/api
```

4. Fetch a product:

```sh
curl -G localhost:8080/fetch \
  -H "X-API-Key: YOUR_KEY" \
  --data-urlencode "url=https://www.newegg.com/abs-cyclone-aqua-gaming-desktop-pc-geforce-rtx-5060-ti-intel-core-ultra-7-260k-32gb-ddr5-1tb-nvme-ssd-c1a57n56t1-black/p/N82E16883362067"
```

### Docker

```sh
docker build -t shelfscan .
docker run --env-file .env -p 8080:8080 shelfscan
```

If you change `PORT`, change the right-hand side of `-p` to match.

### Command line

Prints one product as JSON. It needs no API key and doesn't cache.

```sh
go run . "https://www.amazon.com/dp/B0BHJJ9Y77"
```

## Settings

Set these in `.env` or as environment variables. Environment variables win.

| Name | Default | Meaning |
|---|---|---|
| `API_KEY` | none, required | Key that clients must send. The API won't start without it. |
| `PORT` | `8080` | Port to listen on |
| `CACHE_TTL` | `10m` | How long a product is reused before it's downloaded again. `0` turns caching off. |
| `PROXY_URL` | none, optional | Proxy for all store traffic, as `http://user:pass@host:port`. Also accepts `https` and `socks5`. |
| `BLOCK_COOLDOWN` | `10m` | How long to leave a store alone after it blocks us. `0` turns this off. |

## API

### `GET /fetch?url=<product link>`

Send the key in an `X-API-Key` header. URL-encode the link, or anything after an `&` in it is lost.

```json
{
  "data": {
    "store": "newegg",
    "id": "N82E16883362067",
    "title": "ABS Cyclone Aqua Prebuilt Gaming PC - ...",
    "upc": "810196631380",
    "condition": "new",
    "price": { "currency": "USD", "current": 1899.99, "original": 2199.99, "discount": 300 },
    "fetched_at": "2026-12-24T12:45:59Z"
  },
  "success": true,
  "cached": false,
  "error_code": ""
}
```

This example is shortened. Products also include images, highlights, description, specs, variants, categories, availability, seller, returns, warranty, best-seller rank and reviews. See [`internal/product.go`](internal/product.go) for every field.

- `cached` is `true` when the product was reused instead of downloaded.
- `data` is `null` when `success` is `false`.

### Error codes

| `error_code` | HTTP status | Meaning |
|---|---|---|
| `unauthorized` | 401 | Missing or wrong API key |
| `missing_url` | 400 | No `url` parameter |
| `invalid_url` | 400 | Not a usable link |
| `unsupported_store` | 400 | Store isn't in the table above |
| `not_found` | 404 | The store has no such page |
| `no_product` | 404 | The page loaded but has no product data |
| `blocked` | 503 | The store wants proof that we're human. Wait before trying again. |
| `timeout` | 504 | The store took too long |
| `store_error` | 502 | Anything else that went wrong at the store |

## Reading the data

- **Empty means unknown.** Fields the store doesn't provide are left out or set to `0`, `false` or empty. For example, `returns.refundable: false` only means something if `returns.policy_text` is filled in.
- **Check that `price.current` isn't `0`.** Most Amazon data is read from the page's HTML, so a redesign can leave fields blank without causing an error.
- **Reviews are partial.** You get the ones included in the product page, which on Amazon is often none. Stores also pool reviews across similar products, so check each review's `product_id`.
- **Amazon pages can hold several offers.** Price, seller, condition and stock describe the one Amazon preselects.
- **Location matters.** Amazon picks a delivery area from the server's IP address (or the proxy's, if you use one), which can change prices and shipping.

## Limits

- Stores block automated traffic, sometimes after only a couple of requests. Shelfscan backs off when that happens, for `BLOCK_COOLDOWN`. An optional `PROXY_URL` changes which IP address the stores see.
- Automated access may be against a store's terms. Check them, and consider the store's official API if you need a lot of products.
- The cache is in memory: it's lost on restart and not shared between containers.
- The API speaks plain HTTP and has no rate limit. Put it behind an HTTPS proxy if it's reachable from the internet.

## Development

```
cmd/api/     HTTP API
internal/    Product struct, store parsers, cache and block handling
main.go      Command-line version
```

```sh
go test ./...
```

The tests use small sample pages and never contact a store.

Benchmarks for the API and the cache, also without contacting a store:

```sh
go test -run xxx -bench . -benchmem ./...
```

To add a store, write a parser that returns a `*Product`, then add its hostname to `parseTarget` in `internal/client.go`.
