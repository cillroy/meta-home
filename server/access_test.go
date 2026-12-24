package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadAccessDisabledWhenUnset(t *testing.T) {
	v, err := loadAccess("", "", "")
	if err != nil || v != nil {
		t.Fatalf("got %#v %v", v, err)
	}
}

func TestLoadAccessRejectsPartialConfig(t *testing.T) {
	if _, err := loadAccess("team.cloudflareaccess.com", "", "/tmp/keys.json"); err == nil {
		t.Fatal("expected partial config to fail")
	}
}

func TestAccessJWTAuthorizesCommonName(t *testing.T) {
	key := testKey(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "certs.json")
	writeJWKS(t, path, "kid-1", &key.PublicKey)
	v := mustAccess(t, path)
	now := time.Unix(1_700_000_000, 0)
	token := signAccessJWT(t, key, "kid-1", map[string]any{
		"type":        "app",
		"aud":         []string{v.aud},
		"iss":         v.issuer,
		"exp":         now.Add(time.Hour).Unix(),
		"common_name": "client-1",
	})

	h := accessServer(t, v)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
	r.Header.Set("Cf-Access-Jwt-Assertion", token)
	r.Header.Set("CF-Access-Client-Id", "someone-else")
	h.ServeHTTP(rec, r)
	if rec.Code != 200 || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestAccessRejectsSpoofedClientHeader(t *testing.T) {
	key := testKey(t)
	path := filepath.Join(t.TempDir(), "certs.json")
	writeJWKS(t, path, "kid-1", &key.PublicKey)
	h := accessServer(t, mustAccess(t, path))
	rec := httptest.NewRecorder()
	r := execReq(id1, "porch_lights_on")
	r.Header.Set("CF-Access-Client-Id", "client-1")
	h.ServeHTTP(rec, r)
	if rec.Code != 401 {
		t.Fatalf("want 401, got %d %s", rec.Code, rec.Body)
	}
}

func TestAccessRejectsWrongAudienceSignatureAndName(t *testing.T) {
	key := testKey(t)
	other := testKey(t)
	path := filepath.Join(t.TempDir(), "certs.json")
	writeJWKS(t, path, "kid-1", &key.PublicKey)
	v := mustAccess(t, path)
	now := time.Unix(1_700_000_000, 0)
	h := accessServer(t, v)
	cases := []string{
		signAccessJWT(t, key, "kid-1", map[string]any{
			"type": "app", "aud": []string{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			"iss": v.issuer, "exp": now.Add(time.Hour).Unix(), "common_name": "client-1",
		}),
		signAccessJWT(t, other, "kid-1", map[string]any{
			"type": "app", "aud": []string{v.aud},
			"iss": v.issuer, "exp": now.Add(time.Hour).Unix(), "common_name": "client-1",
		}),
		signAccessJWT(t, key, "kid-1", map[string]any{
			"type": "app", "aud": []string{v.aud},
			"iss": v.issuer, "exp": now.Add(time.Hour).Unix(), "common_name": "other-client",
		}),
		signAccessJWT(t, key, "kid-1", map[string]any{
			"type": "app", "aud": []string{v.aud},
			"iss": "https://evil.cloudflareaccess.com", "exp": now.Add(time.Hour).Unix(), "common_name": "client-1",
		}),
		signAccessJWT(t, key, "kid-1", map[string]any{
			"type": "app", "aud": []string{v.aud},
			"iss": v.issuer, "exp": now.Add(-2 * time.Hour).Unix(), "common_name": "client-1",
		}),
	}
	for i, token := range cases {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
		r.Header.Set("Cf-Access-Jwt-Assertion", token)
		h.ServeHTTP(rec, r)
		if rec.Code != 401 {
			t.Fatalf("case %d: want 401, got %d %s", i, rec.Code, rec.Body)
		}
	}
}

func TestAccessReloadsNewSigningKey(t *testing.T) {
	first := testKey(t)
	second := testKey(t)
	path := filepath.Join(t.TempDir(), "certs.json")
	writeJWKS(t, path, "kid-1", &first.PublicKey)
	v := mustAccess(t, path)
	writeJWKS(t, path, "kid-2", &second.PublicKey)
	now := time.Now()
	token := signAccessJWT(t, second, "kid-2", map[string]any{
		"type": "app", "aud": v.aud, "iss": v.issuer,
		"exp": now.Add(time.Hour).Unix(), "common_name": "client-1",
	})
	id, err := v.clientID(token, now)
	if err != nil || id != "client-1" {
		t.Fatalf("got %q %v", id, err)
	}
}

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func mustAccess(t *testing.T, path string) *accessVerifier {
	t.Helper()
	v, err := loadAccess("team.cloudflareaccess.com", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", path)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func accessServer(t *testing.T, v *accessVerifier) http.Handler {
	t.Helper()
	cat, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(ServerConfig{
		Catalog: cat, Adapter: &fakeAdapter{}, Version: "test",
		AllowedClientIDs: []string{"client-1"},
		Access:           v,
		IdempotencyTTL:   time.Minute,
	})
	srv.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	return srv.Routes()
}

func writeJWKS(t *testing.T, path, kid string, pub *rsa.PublicKey) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"keys": []map[string]string{{
			"kty": "RSA",
			"kid": kid,
			"alg": "RS256",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func signAccessJWT(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	body := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return body + "." + base64.RawURLEncoding.EncodeToString(sig)
}
