package rasauth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/transactrx/ras-utils/rashttp"
	"golang.org/x/sync/singleflight"
)

// JWKSFetcher fetches and caches RSA signing keys from a JWKS endpoint.
// It is safe for concurrent use. It returns keys only; claim validation
// (audience, expiry, roles) is the caller's responsibility.
//
// Reads are lock-free: the current key set lives behind an atomic pointer and
// is replaced wholesale on every refresh attempt. Fetches run through a
// singleflight group, so at most one HTTP request is in flight and lookups of
// known kids never wait on the network.
type JWKSFetcher struct {
	jwksURL  string
	ttl      time.Duration
	cooldown time.Duration
	client   *http.Client

	keys atomic.Pointer[keySet]
	sf   singleflight.Group
}

// keySet is an immutable snapshot of fetched keys plus refresh bookkeeping.
// Only the singleflight refresh function stores new snapshots.
type keySet struct {
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time // last successful fetch
	attemptedAt time.Time // last fetch attempt; zero until the first refresh
}

// jwksResponse matches the JWKS JSON structure.
type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

// jwk represents a single JSON Web Key (RSA only).
type jwk struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// JWKSOption configures a JWKSFetcher.
type JWKSOption func(*JWKSFetcher)

// NewJWKSFetcher creates a fetcher for the given JWKS URL.
// Performs initial fetch synchronously; returns error if unreachable.
func NewJWKSFetcher(jwksURL string, opts ...JWKSOption) (*JWKSFetcher, error) {
	// Keys fetched over plain HTTP could be swapped in transit, letting an
	// attacker mint tokens we would accept.
	u, err := url.Parse(jwksURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("JWKS URL must be an absolute https:// URL: %s", jwksURL)
	}

	f := &JWKSFetcher{
		jwksURL:  jwksURL,
		ttl:      1 * time.Hour,
		cooldown: 1 * time.Minute,
		client:   rashttp.NewHttpClient(10 * time.Second),
	}

	for _, opt := range opts {
		opt(f)
	}

	// Perform initial fetch synchronously — fail fast if unreachable
	keys, err := f.fetchKeys()
	if err != nil {
		return nil, fmt.Errorf("initial JWKS fetch failed: %w", err)
	}

	// Prime the cache. attemptedAt stays zero so an unknown kid right after
	// startup can refetch immediately.
	f.keys.Store(&keySet{keys: keys, fetchedAt: time.Now()})

	return f, nil
}

// refreshKey is the single singleflight key; there is only one JWKS document.
const refreshKey = "jwks"

// maxJWKSBytes caps the JWKS response read; real key sets are a few KB.
const maxJWKSBytes = 1 << 20

// GetKey returns the RSA public key for the given kid.
//
// A known kid is always served from memory without waiting. If the key set is
// older than the TTL, a background refetch is started (rate-limited to one
// attempt per refresh cooldown) and the current key is returned meanwhile.
// An unknown kid waits on a refetch, also rate-limited by the cooldown, so key
// rotation is picked up promptly. If a refetch fails, the last good keys are
// kept so tokens signed by already-known keys still validate during a JWKS
// endpoint outage.
func (f *JWKSFetcher) GetKey(kid string) (*rsa.PublicKey, error) {
	ks := f.keys.Load()
	if key, found := ks.keys[kid]; found {
		now := time.Now()
		if now.Sub(ks.fetchedAt) >= f.ttl && now.Sub(ks.attemptedAt) >= f.cooldown {
			// DoChan joins an in-flight refresh or starts one in its own
			// goroutine; the buffered result channel is safe to drop.
			f.sf.DoChan(refreshKey, f.refresher(ks))
		}
		return key, nil
	}

	f.sf.Do(refreshKey, f.refresher(ks))
	if key, found := f.keys.Load().keys[kid]; found {
		return key, nil
	}
	return nil, fmt.Errorf("unknown kid: %s", kid)
}

// refresher returns the singleflight function that refetches the key set.
// seen is the snapshot the caller based its decision on; if another attempt has
// already replaced it, or the cooldown has not elapsed, the function is a no-op.
// Singleflight runs these functions one at a time, so the load-check-store
// sequence below never races with itself.
//
// Every attempt stores a new snapshot recording attemptedAt; only a successful
// fetch replaces the keys and fetchedAt. Failures are logged, not returned.
func (f *JWKSFetcher) refresher(seen *keySet) func() (any, error) {
	return func() (any, error) {
		cur := f.keys.Load()
		now := time.Now()
		if cur != seen || now.Sub(cur.attemptedAt) < f.cooldown {
			return nil, nil
		}

		next := &keySet{keys: cur.keys, fetchedAt: cur.fetchedAt, attemptedAt: now}
		if keys, err := f.fetchKeys(); err != nil {
			slog.Error("JWKS refresh failed; using last good keys", "url", f.jwksURL, "error", err)
		} else {
			next.keys, next.fetchedAt = keys, now
		}
		f.keys.Store(next)
		return nil, nil
	}
}

// KeyFunc implements jwt.Keyfunc. It accepts RS256/RS384/RS512 only (RSA-PSS
// PS* tokens are rejected) and requires a non-empty string kid header, then
// resolves the key via GetKey.
func (f *JWKSFetcher) KeyFunc(token *jwt.Token) (any, error) {
	if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
		return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
	}
	kid, ok := token.Header["kid"].(string)
	if !ok || kid == "" {
		return nil, errors.New("token missing kid header")
	}
	return f.GetKey(kid)
}

// WithTTL sets how long fetched keys are considered fresh before a refetch
// is attempted (default 1h).
func WithTTL(d time.Duration) JWKSOption {
	return func(f *JWKSFetcher) {
		f.ttl = d
	}
}

// WithHTTPClient sets the HTTP client used to call the JWKS endpoint
// (default: 10s timeout). The client's Timeout bounds each fetch. A nil client
// is ignored and the default is kept.
func WithHTTPClient(c *http.Client) JWKSOption {
	return func(f *JWKSFetcher) {
		if c != nil {
			f.client = c
		}
	}
}

// WithRefreshCooldown sets the minimum interval between JWKS refetch attempts
// triggered by an unknown kid or an expired key set (default 1m). It limits how
// often tokens with unknown kids, or a down endpoint, can make the fetcher call
// the JWKS endpoint. A value <= 0 disables rate limiting: every unknown-kid
// token triggers a fetch (only concurrent fetches are merged). Not for production.
func WithRefreshCooldown(d time.Duration) JWKSOption {
	return func(f *JWKSFetcher) {
		f.cooldown = d
	}
}

// fetchKeys retrieves the JWKS document and returns its valid RSA signing
// keys by kid. Entries that are not RSA "sig" keys, lack a kid, repeat an
// earlier kid, or fail to decode are skipped. It errors if the request fails or no usable keys remain.
func (f *JWKSFetcher) fetchKeys() (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequest(http.MethodGet, f.jwksURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS endpoint returned %d", resp.StatusCode)
	}

	var jwksResp jwksResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBytes)).Decode(&jwksResp); err != nil {
		return nil, fmt.Errorf("decode JWKS response: %w", err)
	}

	keys := make(map[string]*rsa.PublicKey, len(jwksResp.Keys))
	for _, k := range jwksResp.Keys {
		// Only process RSA signing keys
		if k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") {
			continue
		}
		if k.Kid == "" {
			slog.Warn("skipping JWK without kid")
			continue
		}
		// First wins so the key a token resolves to doesn't hinge on later entries.
		if _, dup := keys[k.Kid]; dup {
			slog.Warn("skipping duplicate JWK kid", "kid", k.Kid)
			continue
		}

		pubKey, err := jwkToRSAPublicKey(k)
		if err != nil {
			slog.Warn("skipping invalid JWK", "kid", k.Kid, "error", err)
			continue
		}
		keys[k.Kid] = pubKey
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("no valid RSA signing keys in JWKS response")
	}

	slog.Info("fetched JWKS keys", "count", len(keys), "kids", slices.Collect(maps.Keys(keys)))
	return keys, nil
}

// jwkToRSAPublicKey converts an RSA JWK's base64url modulus (n) and exponent
// (e) into an *rsa.PublicKey. It rejects an empty modulus and exponents outside
// the range crypto/rsa accepts (2..2^31-1), so bad keys are skipped at load
// time rather than failing later during signature verification.
func jwkToRSAPublicKey(k jwk) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, fmt.Errorf("invalid modulus encoding: %w", err)
	}
	if len(nBytes) == 0 {
		return nil, errors.New("missing modulus")
	}

	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, fmt.Errorf("invalid exponent encoding: %w", err)
	}
	e := new(big.Int).SetBytes(eBytes)
	if !e.IsInt64() || e.Int64() < 2 || e.Int64() > math.MaxInt32 {
		return nil, fmt.Errorf("invalid exponent: %s", e)
	}

	return &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(e.Int64())}, nil
}
