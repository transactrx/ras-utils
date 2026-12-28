# rasauth

OAuth2 client credentials token acquisition and JWKS key fetching for JWT signature validation.

## Features

- OAuth2 token requests with credentials in a Basic Auth header or in the form body
- Configurable grant type, scopes, timeout, and extra form parameters
- Typed `AuthError` for non-200 responses
- `JWKSFetcher`: fetches and caches RSA signing keys from a JWKS endpoint (e.g. Keycloak `.../protocol/openid-connect/certs`)
- Lock-free key lookups; key rotation is picked up through rate-limited refetches
- Keeps the last good keys if the JWKS endpoint goes down
- Plugs straight into `golang-jwt/jwt/v5` via `KeyFunc`

## Installation

```go
import "github.com/transactrx/ras-utils/rasauth"
```

## Usage

### Acquiring a Token

```go
// Basic Auth (credentials in Authorization header)
token, err := rasauth.GetToken(rasauth.AuthConfig{
    ClientID:     "my-client",
    ClientSecret: "my-secret",
    TokenURL:     "https://auth.example.com/oauth/token",
    UseBasicAuth: true,
})

// Form body credentials with scopes
token, err := rasauth.GetToken(rasauth.AuthConfig{
    ClientID:     "my-client",
    ClientSecret: "my-secret",
    TokenURL:     "https://auth.example.com/oauth/token",
    Scopes:       []string{"openid", "profile"},
})

// Extra parameters (e.g. audience for Auth0)
token, err := rasauth.GetToken(rasauth.AuthConfig{
    ClientID:     "my-client",
    ClientSecret: "my-secret",
    TokenURL:     "https://auth.example.com/oauth/token",
    UseBasicAuth: true,
    ExtraParams:  map[string]string{"audience": "https://api.example.com"},
})

// Custom grant type and timeout
token, err := rasauth.GetToken(rasauth.AuthConfig{
    ClientID:     "my-client",
    ClientSecret: "my-secret",
    TokenURL:     "https://auth.example.com/oauth/token",
    GrantType:    "refresh_token",
    Timeout:      5 * time.Second,
    ExtraParams:  map[string]string{"refresh_token": "existing-refresh-token"},
})

fmt.Println(token.AccessToken, token.ExpiresIn, token.TokenType)
```

### Error Handling

```go
token, err := rasauth.GetToken(config)
var authErr *rasauth.AuthError
if errors.As(err, &authErr) {
    log.Printf("auth failed: %d %s", authErr.StatusCode, authErr.Message)
}
```

### Legacy Helpers

```go
token, err := rasauth.GetCISToken(clientID, clientSecret, tokenURL) // form body + openid scope
token, err := rasauth.GetJWTToken(clientID, clientSecret, tokenURL) // Basic Auth
```

### Validating JWTs with JWKS

**Explain it like I'm 5:** the login server stamps every token. The fetcher asks the login server what real stamps look like and remembers the answer for an hour. If it sees a stamp it doesn't know, it asks again right away, while still checking known stamps from memory. If the login server is briefly unreachable, it keeps using its last good answer.

```go
// At startup: one synchronous fetch; fail fast on error.
fetcher, err := rasauth.NewJWKSFetcher(
    "https://auth.example.com/realms/my-realm/protocol/openid-connect/certs",
    rasauth.WithTTL(time.Hour),               // default 1h
    rasauth.WithRefreshCooldown(time.Minute), // default 1m
    rasauth.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}), // default 10s timeout
)
if err != nil {
    return fmt.Errorf("initialize JWKS: %w", err)
}

// Per request: pass KeyFunc (the method value, not a call) to jwt.
token, err := jwt.ParseWithClaims(raw, &jwt.RegisteredClaims{}, fetcher.KeyFunc,
    jwt.WithValidMethods([]string{"RS256"}),
    jwt.WithAudience("my-audience"),
    jwt.WithExpirationRequired(),
)

// Direct lookup by kid
key, err := fetcher.GetKey("my-kid") // *rsa.PublicKey
```

## API Reference

### Token Functions

- `GetToken(config AuthConfig) (TokenResponse, error)`: Acquire a token (defaults: `client_credentials` grant, 10s timeout)
- `GetCISToken(clientID, clientSecret, tokenURL string) (TokenResponse, error)`: Form body credentials + `openid` scope
- `GetJWTToken(clientID, clientSecret, tokenURL string) (TokenResponse, error)`: Basic Auth credentials

### Token Types

- `AuthConfig`: `ClientID`, `ClientSecret`, `TokenURL`, `GrantType`, `Scopes`, `UseBasicAuth`, `Timeout`, `ExtraParams`
- `TokenResponse`: `AccessToken`, `ExpiresIn`, `RefreshExpiresIn`, `RefreshToken`, `TokenType`, `IDToken`, `NotBeforePolicy`, `SessionState`, `Scope`
- `AuthError`: `StatusCode`, `Status`, `Message`, `TokenURL`, `ClientID`

### JWKS

- `NewJWKSFetcher(jwksURL string, opts ...JWKSOption) (*JWKSFetcher, error)`: Create a fetcher; requires an absolute `https://` URL and performs the initial fetch synchronously
- `(*JWKSFetcher) GetKey(kid string) (*rsa.PublicKey, error)`: Look up a key by kid
- `(*JWKSFetcher) KeyFunc(token *jwt.Token) (any, error)`: `jwt.Keyfunc` implementation

### JWKS Options

- `WithTTL(d time.Duration)`: How long keys stay fresh before a background refetch (default 1h)
- `WithRefreshCooldown(d time.Duration)`: Minimum interval between refetch attempts (default 1m). `<= 0` disables rate limiting and is meant for tests only
- `WithHTTPClient(c *http.Client)`: HTTP client for the JWKS endpoint (default 10s timeout; `nil` is ignored)

## Notes

### JWKS Behavior

| Situation | Result |
|-----------|--------|
| Constructor URL not `https://` | Error |
| Initial fetch fails or returns no RSA `use=sig` keys | Error |
| JWK with empty modulus, exponent outside 2..2^31-1, no `kid`, or a repeated `kid` (first wins) | Skipped (logged) |
| Keys fresh (younger than TTL), kid known | Served from memory, no HTTP call |
| Keys older than TTL, kid known | Current key returned immediately; one background refetch (rate-limited to once per cooldown). On failure the last good keys are kept and the error is logged |
| Unknown kid (key rotation) | One refetch, rate-limited to once per cooldown |
| Concurrent callers during a refetch | Known kids never wait; unknown-kid callers share the single in-flight fetch |
| `KeyFunc` with alg other than RS256/384/512 (incl. PS*) or missing/non-string `kid` | Error |

### Claim Validation Is the Caller's Job

`JWKSFetcher` only supplies keys. Audience, issuer, expiry, and role checks belong to the caller. Always pass `jwt.WithValidMethods`, `jwt.WithAudience`, and `jwt.WithExpirationRequired` (or equivalents) to the parser.

### Rate Limiting and Rotation

An unknown kid can trigger at most one refetch per cooldown. Because of that, a token signed by a key that was rotated in *during* a cooldown window may be rejected until the cooldown elapses. This is deliberate: it stops a flood of forged-kid tokens from hammering the identity provider.
