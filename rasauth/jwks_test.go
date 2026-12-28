package rasauth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// fakeJWKS is a JWKS endpoint whose key set and status can be swapped mid-test.
type fakeJWKS struct {
	mu     sync.Mutex
	keys   []jwk
	status int
	delay  time.Duration
	hits   atomic.Int32
}

func (s *fakeJWKS) set(status int, keys ...jwk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.keys = status, keys
}

func (s *fakeJWKS) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.hits.Add(1)
	s.mu.Lock()
	status, keys, delay := s.status, s.keys, s.delay
	s.mu.Unlock()
	time.Sleep(delay)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	_ = json.NewEncoder(w).Encode(jwksResponse{Keys: keys})
}

// newRSAKey returns a private key and its public half encoded as an RSA "sig" JWK.
func newRSAKey(t *testing.T, kid string) (*rsa.PrivateKey, jwk) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return priv, jwk{
		Kid: kid,
		Kty: "RSA",
		Use: "sig",
		N:   base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.E)).Bytes()),
	}
}

// startJWKS serves fake over TLS. srv.Client() has no Timeout, which also guards
// against fetches failing when the configured client has a zero Timeout.
func startJWKS(t *testing.T, fake *fakeJWKS) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(fake)
	t.Cleanup(srv.Close)
	return srv
}

func newTestFetcher(t *testing.T, srv *httptest.Server, opts ...JWKSOption) *JWKSFetcher {
	t.Helper()
	f, err := NewJWKSFetcher(srv.URL, append([]JWKSOption{WithHTTPClient(srv.Client())}, opts...)...)
	if err != nil {
		t.Fatalf("NewJWKSFetcher: %v", err)
	}
	return f
}

func assertHits(t *testing.T, fake *fakeJWKS, want int32) {
	t.Helper()
	if got := fake.hits.Load(); got != want {
		t.Errorf("JWKS hits = %d, want %d", got, want)
	}
}

// waitFor polls cond until it holds or 2s pass; background refreshes land asynchronously.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNewJWKSFetcher_RejectsNonHTTPS(t *testing.T) {
	for _, u := range []string{
		"http://example.com/certs",
		"https://",           // no host
		"https:/example.com", // no host
		"example.com/certs",  // relative
		"://bad",             // unparseable
	} {
		if _, err := NewJWKSFetcher(u); err == nil {
			t.Errorf("NewJWKSFetcher(%q): expected error", u)
		}
	}
}

func TestNewJWKSFetcher_SchemeCaseInsensitive(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)

	upper := strings.Replace(srv.URL, "https://", "HTTPS://", 1)
	if _, err := NewJWKSFetcher(upper, WithHTTPClient(srv.Client())); err != nil {
		t.Fatalf("NewJWKSFetcher(%q): %v", upper, err)
	}
}

func TestNewJWKSFetcher_NilHTTPClientIgnored(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)

	// Without the nil guard this panics on the initial fetch.
	f := newTestFetcher(t, srv, WithHTTPClient(nil))
	if _, err := f.GetKey("k1"); err != nil {
		t.Fatalf("GetKey: %v", err)
	}
}

func TestNewJWKSFetcher_OversizedResponse(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Valid JSON whose closing brace sits past the read cap.
		fmt.Fprintf(w, `{"keys":[{"kid":%q,"kty":"RSA","use":"sig","n":%q,"e":%q}],"pad":"%s"}`,
			k1.Kid, k1.N, k1.E, strings.Repeat("x", maxJWKSBytes))
	}))
	t.Cleanup(srv.Close)

	if _, err := NewJWKSFetcher(srv.URL, WithHTTPClient(srv.Client())); err == nil {
		t.Fatal("expected error for response larger than maxJWKSBytes")
	}
}

func TestNewJWKSFetcher_EndpointError(t *testing.T) {
	fake := &fakeJWKS{}
	fake.set(http.StatusInternalServerError)
	srv := startJWKS(t, fake)

	if _, err := NewJWKSFetcher(srv.URL, WithHTTPClient(srv.Client())); err == nil {
		t.Fatal("expected error when endpoint returns 500")
	}
}

func TestNewJWKSFetcher_NoUsableKeys(t *testing.T) {
	_, enc := newRSAKey(t, "enc")
	enc.Use = "enc"
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, enc, jwk{Kid: "ec", Kty: "EC", Use: "sig"})
	srv := startJWKS(t, fake)

	if _, err := NewJWKSFetcher(srv.URL, WithHTTPClient(srv.Client())); err == nil {
		t.Fatal("expected error when no RSA sig keys are present")
	}
}

func TestNewJWKSFetcher_SkipsUnusableKeys(t *testing.T) {
	_, good := newRSAKey(t, "good")
	_, noUse := newRSAKey(t, "no-use")
	noUse.Use = "" // RFC 7517 §4.2: "use" is optional
	_, enc := newRSAKey(t, "enc")
	enc.Use = "enc"
	_, noKid := newRSAKey(t, "")
	dupFirst, dup1 := newRSAKey(t, "dup")
	_, dup2 := newRSAKey(t, "dup")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, good, noUse, enc, jwk{Kid: "ec", Kty: "EC", Use: "sig"}, noKid, dup1, dup2)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithRefreshCooldown(time.Hour))

	if _, err := f.GetKey(""); err == nil {
		t.Error(`GetKey(""): expected kid-less JWK to be skipped`)
	}
	if key, err := f.GetKey("dup"); err != nil || key.N.Cmp(dupFirst.N) != 0 {
		t.Errorf("GetKey(dup): want first duplicate, got err=%v", err)
	}

	for _, kid := range []string{"good", "no-use"} {
		if _, err := f.GetKey(kid); err != nil {
			t.Errorf("GetKey(%s): %v", kid, err)
		}
	}
	for _, kid := range []string{"enc", "ec"} {
		if _, err := f.GetKey(kid); err == nil {
			t.Errorf("GetKey(%s): expected unknown kid error", kid)
		}
	}
}

func TestGetKey_FreshKeysNoRefetch(t *testing.T) {
	priv, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv)

	for range 5 {
		key, err := f.GetKey("k1")
		if err != nil {
			t.Fatalf("GetKey: %v", err)
		}
		if key.N.Cmp(priv.N) != 0 {
			t.Fatal("returned key does not match served key")
		}
	}
	assertHits(t, fake, 1)
}

func TestGetKey_TTLExpiryRefetches(t *testing.T) {
	oldPriv, oldJWK := newRSAKey(t, "k1")
	newPriv, newJWK := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, oldJWK)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithTTL(20*time.Millisecond), WithRefreshCooldown(time.Hour))

	// Same kid, new key material: only a TTL refetch can surface it.
	fake.set(http.StatusOK, newJWK)
	time.Sleep(40 * time.Millisecond)

	// Stale-while-revalidate: the expired key is served immediately.
	key, err := f.GetKey("k1")
	if err != nil {
		t.Fatalf("GetKey: %v", err)
	}
	if key.N.Cmp(oldPriv.N) != 0 {
		t.Error("expected stale key while refresh runs in background")
	}

	waitFor(t, "refreshed key", func() bool {
		key, err := f.GetKey("k1")
		return err == nil && key.N.Cmp(newPriv.N) == 0
	})
	assertHits(t, fake, 2)
}

func TestGetKey_UnknownKidRefetches(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	_, k2 := newRSAKey(t, "k2")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv)

	fake.set(http.StatusOK, k1, k2)

	if _, err := f.GetKey("k2"); err != nil {
		t.Fatalf("GetKey(k2) after rotation: %v", err)
	}
	assertHits(t, fake, 2)
}

func TestGetKey_UnknownKidWithinCooldown(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithRefreshCooldown(time.Hour))

	for range 3 {
		if _, err := f.GetKey("missing"); err == nil {
			t.Fatal("expected unknown kid error")
		}
	}
	assertHits(t, fake, 2)
}

func TestGetKey_StaleKeysOnOutage(t *testing.T) {
	priv, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithTTL(20*time.Millisecond), WithRefreshCooldown(time.Hour))

	fake.set(http.StatusInternalServerError)
	time.Sleep(40 * time.Millisecond)

	if _, err := f.GetKey("k1"); err != nil {
		t.Fatalf("GetKey during outage: %v", err)
	}
	waitFor(t, "failed refresh attempt", func() bool { return !f.keys.Load().attemptedAt.IsZero() })

	key, err := f.GetKey("k1")
	if err != nil {
		t.Fatalf("GetKey after failed refresh: %v", err)
	}
	if key.N.Cmp(priv.N) != 0 {
		t.Error("expected last good key")
	}
	assertHits(t, fake, 2)
}

func TestGetKey_OutageRetryHonorsCooldown(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithTTL(20*time.Millisecond), WithRefreshCooldown(time.Hour))

	fake.set(http.StatusInternalServerError)
	time.Sleep(40 * time.Millisecond)

	if _, err := f.GetKey("k1"); err != nil {
		t.Fatalf("GetKey: %v", err)
	}
	waitFor(t, "failed refresh attempt", func() bool { return !f.keys.Load().attemptedAt.IsZero() })

	for range 3 {
		if _, err := f.GetKey("k1"); err != nil {
			t.Fatalf("GetKey: %v", err)
		}
	}
	time.Sleep(20 * time.Millisecond) // give any wrongly started refresh time to hit the server
	assertHits(t, fake, 2)
}

func TestGetKey_ConcurrentExpiredSingleFetch(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithTTL(200*time.Millisecond), WithRefreshCooldown(0))

	fake.mu.Lock()
	fake.delay = 50 * time.Millisecond
	fake.mu.Unlock()
	// TTL must exceed the fetch delay or the refreshed set is already stale.
	time.Sleep(250 * time.Millisecond)

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := f.GetKey("k1"); err != nil {
				t.Errorf("GetKey: %v", err)
			}
		})
	}
	wg.Wait()
	waitFor(t, "background refresh", func() bool { return !f.keys.Load().attemptedAt.IsZero() })
	time.Sleep(20 * time.Millisecond) // a duplicate fetch would show up as a third hit
	assertHits(t, fake, 2)
}

func TestGetKey_ConcurrentUnknownKidSingleFetch(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	_, k2 := newRSAKey(t, "k2")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithRefreshCooldown(0))

	fake.mu.Lock()
	fake.keys, fake.delay = []jwk{k1, k2}, 50*time.Millisecond
	fake.mu.Unlock()

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := f.GetKey("k2"); err != nil {
				t.Errorf("GetKey(k2): %v", err)
			}
		})
	}
	wg.Wait()
	assertHits(t, fake, 2)
}

func TestGetKey_KnownKidNotBlockedByFetch(t *testing.T) {
	_, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv)

	fake.mu.Lock()
	fake.delay = time.Second
	fake.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = f.GetKey("unknown") // holds the slow fetch in flight
	}()
	waitFor(t, "unknown-kid fetch in flight", func() bool { return fake.hits.Load() == 2 })

	start := time.Now()
	if _, err := f.GetKey("k1"); err != nil {
		t.Fatalf("GetKey(k1): %v", err)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("known-kid lookup blocked for %v behind an in-flight fetch", elapsed)
	}
	<-done
}

func TestJWKToRSAPublicKey(t *testing.T) {
	priv, valid := newRSAKey(t, "k1")
	b64 := base64.RawURLEncoding.EncodeToString

	with := func(n, e string) jwk { j := valid; j.N, j.E = n, e; return j }
	tests := []struct {
		name    string
		jwk     jwk
		wantErr bool
	}{
		{"valid", valid, false},
		{"bad modulus encoding", with("!!", valid.E), true},
		{"empty modulus", with("", valid.E), true},
		{"bad exponent encoding", with(valid.N, "!!"), true},
		{"empty exponent", with(valid.N, ""), true},
		{"exponent 1", with(valid.N, b64([]byte{1})), true},
		{"exponent above int32", with(valid.N, b64([]byte{1, 0, 0, 0, 0})), true},
		{"exponent beyond int64", with(valid.N, b64([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0})), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := jwkToRSAPublicKey(tt.jwk)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && (key.N.Cmp(priv.N) != 0 || key.E != priv.E) {
				t.Error("decoded key does not match source key")
			}
		})
	}
}

func TestKeyFunc(t *testing.T) {
	priv, k1 := newRSAKey(t, "k1")
	impostor, _ := newRSAKey(t, "impostor")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithRefreshCooldown(time.Hour))

	sign := func(method jwt.SigningMethod, key any, kid any) string {
		t.Helper()
		tok := jwt.NewWithClaims(method, jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute))})
		if kid != nil {
			tok.Header["kid"] = kid
		}
		s, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	tests := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"valid RS256", sign(jwt.SigningMethodRS256, priv, "k1"), false},
		{"known kid, signed by different key", sign(jwt.SigningMethodRS256, impostor, "k1"), true},
		{"PS256 rejected", sign(jwt.SigningMethodPS256, priv, "k1"), true},
		{"HS256 rejected", sign(jwt.SigningMethodHS256, []byte("secret"), "k1"), true},
		{"missing kid", sign(jwt.SigningMethodRS256, priv, nil), true},
		{"non-string kid", sign(jwt.SigningMethodRS256, priv, 42), true},
		{"unknown kid", sign(jwt.SigningMethodRS256, priv, "nope"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := jwt.Parse(tt.token, f.KeyFunc)
			if (err != nil) != tt.wantErr {
				t.Errorf("jwt.Parse err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TestJWKSFetcher_ParseWithClaimsEndToEnd mirrors the README usage: the fetcher
// supplies the key and jwt enforces method, audience, and expiry.
func TestJWKSFetcher_ParseWithClaimsEndToEnd(t *testing.T) {
	priv, k1 := newRSAKey(t, "k1")
	fake := &fakeJWKS{}
	fake.set(http.StatusOK, k1)
	srv := startJWKS(t, fake)
	f := newTestFetcher(t, srv, WithRefreshCooldown(time.Hour))

	sign := func(claims jwt.RegisteredClaims) string {
		t.Helper()
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tok.Header["kid"] = "k1"
		s, err := tok.SignedString(priv)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	future := jwt.NewNumericDate(time.Now().Add(time.Minute))
	past := jwt.NewNumericDate(time.Now().Add(-time.Minute))

	tests := []struct {
		name    string
		claims  jwt.RegisteredClaims
		wantErr bool
	}{
		{"valid", jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"my-audience"}, ExpiresAt: future}, false},
		{"wrong audience", jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"other"}, ExpiresAt: future}, true},
		{"expired", jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"my-audience"}, ExpiresAt: past}, true},
		{"missing exp", jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"my-audience"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := jwt.ParseWithClaims(sign(tt.claims), &jwt.RegisteredClaims{}, f.KeyFunc,
				jwt.WithValidMethods([]string{"RS256"}),
				jwt.WithAudience("my-audience"),
				jwt.WithExpirationRequired(),
			)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseWithClaims err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
