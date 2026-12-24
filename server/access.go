package main

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"time"
)

const accessClockSkew = time.Minute

// accessVerifier checks Cloudflare Access application tokens.
//
// Cloudflare removes CF-Access-Client-Id before the request reaches the origin.
// The service-token client id arrives as the common_name claim of
// Cf-Access-Jwt-Assertion. Signing keys are read from a local JWKS file so
// meta-home does not need Internet access to fetch them.
type accessVerifier struct {
	issuer string
	aud    string
	path   string

	mu      sync.Mutex
	modTime time.Time
	size    int64
	keys    map[string]*rsa.PublicKey
}

type accessClaims struct {
	Type       string
	CommonName string
	Email      string
}

// loadAccess returns nil when Access verification is not configured.
// A partial configuration refuses to start so protected routes cannot fall
// open onto the raw client-id header.
func loadAccess(teamDomain, aud, jwksPath string) (*accessVerifier, error) {
	teamDomain = strings.TrimSpace(teamDomain)
	aud = strings.TrimSpace(aud)
	jwksPath = strings.TrimSpace(jwksPath)
	if teamDomain == "" && aud == "" {
		return nil, nil
	}
	if teamDomain == "" || aud == "" || jwksPath == "" {
		return nil, errors.New("Cloudflare Access requires META_HOME_ACCESS_TEAM_DOMAIN, META_HOME_ACCESS_AUD, and META_HOME_ACCESS_JWKS_FILE")
	}
	issuer, err := normalizeTeamDomain(teamDomain)
	if err != nil {
		return nil, err
	}
	if !audPattern(aud) {
		return nil, errors.New("META_HOME_ACCESS_AUD is not a Cloudflare application audience tag")
	}
	v := &accessVerifier{issuer: issuer, aud: aud, path: jwksPath}
	if err := v.reload(); err != nil {
		return nil, err
	}
	return v, nil
}

func normalizeTeamDomain(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if !strings.HasPrefix(raw, "https://") {
		return "", errors.New("Cloudflare Access team domain must use https")
	}
	host := strings.TrimPrefix(raw, "https://")
	if host == "" || strings.ContainsAny(host, "/?#@") || !strings.HasSuffix(host, ".cloudflareaccess.com") {
		return "", errors.New("Cloudflare Access team domain must be a cloudflareaccess.com host")
	}
	return "https://" + host, nil
}

func audPattern(aud string) bool {
	if len(aud) < 16 || len(aud) > 128 {
		return false
	}
	for _, c := range aud {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func (v *accessVerifier) verify(token string, now time.Time) (accessClaims, error) {
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return accessClaims{}, errors.New("malformed token")
	}
	headerJSON, err := decodeB64(parts[0])
	if err != nil {
		return accessClaims{}, errors.New("malformed token")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return accessClaims{}, errors.New("malformed token")
	}
	if header.Alg != "RS256" || header.Kid == "" {
		return accessClaims{}, errors.New("unsupported token")
	}
	pub, err := v.key(header.Kid)
	if err != nil {
		return accessClaims{}, err
	}
	sig, err := decodeB64(parts[2])
	if err != nil {
		return accessClaims{}, errors.New("malformed token")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return accessClaims{}, errors.New("bad signature")
	}
	payload, err := decodeB64(parts[1])
	if err != nil {
		return accessClaims{}, errors.New("malformed token")
	}
	var claims struct {
		Type       string   `json:"type"`
		Aud        audience `json:"aud"`
		Exp        int64    `json:"exp"`
		Nbf        *int64   `json:"nbf"`
		Iss        string   `json:"iss"`
		CommonName string   `json:"common_name"`
		Email      string   `json:"email"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return accessClaims{}, errors.New("malformed token")
	}
	if claims.Iss != v.issuer || !claims.Aud.contains(v.aud) {
		return accessClaims{}, errors.New("token rejected")
	}
	nowUnix := now.Unix()
	if claims.Exp == 0 || nowUnix > claims.Exp+int64(accessClockSkew.Seconds()) {
		return accessClaims{}, errors.New("token expired")
	}
	if claims.Nbf != nil && nowUnix+int64(accessClockSkew.Seconds()) < *claims.Nbf {
		return accessClaims{}, errors.New("token rejected")
	}
	return accessClaims{Type: claims.Type, CommonName: claims.CommonName, Email: claims.Email}, nil
}

// clientID verifies the Access JWT and returns its service-token client id.
// type "app" is an application token for both browser users and service
// tokens. Only service tokens include common_name.
func (v *accessVerifier) clientID(token string, now time.Time) (string, error) {
	claims, err := v.verify(token, now)
	if err != nil {
		return "", err
	}
	if claims.Type != "app" || strings.TrimSpace(claims.CommonName) == "" {
		return "", errors.New("token rejected")
	}
	return claims.CommonName, nil
}

func (v *accessVerifier) key(kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.reloadIfChanged(); err != nil && len(v.keys) == 0 {
		return nil, err
	}
	pub := v.keys[kid]
	if pub == nil {
		if err := v.reload(); err != nil {
			return nil, err
		}
		pub = v.keys[kid]
	}
	if pub == nil {
		return nil, errors.New("unknown signing key")
	}
	return pub, nil
}

func (v *accessVerifier) reloadIfChanged() error {
	info, err := os.Stat(v.path)
	if err != nil {
		return fmt.Errorf("access signing keys are unavailable")
	}
	if info.ModTime().Equal(v.modTime) && info.Size() == v.size && len(v.keys) > 0 {
		return nil
	}
	return v.reload()
}

func (v *accessVerifier) reload() error {
	info, err := os.Stat(v.path)
	if err != nil {
		return errors.New("access signing keys are unavailable")
	}
	if info.Size() == 0 || info.Size() > 1<<20 {
		return errors.New("access signing keys file is an unexpected size")
	}
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return errors.New("access signing keys are unavailable")
	}
	keys, err := parseJWKS(raw)
	if err != nil {
		return err
	}
	v.keys = keys
	v.modTime = info.ModTime()
	v.size = info.Size()
	return nil
}

func parseJWKS(raw []byte) (map[string]*rsa.PublicKey, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Alg string `json:"alg"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, errors.New("access signing keys could not be read")
	}
	keys := make(map[string]*rsa.PublicKey)
	for _, k := range set.Keys {
		if k.Kty != "RSA" || k.Kid == "" || k.N == "" || k.E == "" {
			continue
		}
		if k.Alg != "" && k.Alg != "RS256" {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		nBytes, err := decodeB64(k.N)
		if err != nil {
			return nil, errors.New("access signing keys could not be read")
		}
		eBytes, err := decodeB64(k.E)
		if err != nil {
			return nil, errors.New("access signing keys could not be read")
		}
		e := new(big.Int).SetBytes(eBytes).Int64()
		if e < 3 || e > 1<<31-1 {
			return nil, errors.New("access signing keys could not be read")
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: int(e)}
		if pub.N.BitLen() < 2048 {
			return nil, errors.New("access signing key is too small")
		}
		keys[k.Kid] = pub
	}
	if len(keys) == 0 {
		return nil, errors.New("access signing keys file has no usable keys")
	}
	return keys, nil
}

func decodeB64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*a = []string{s}
		return nil
	}
	var values []string
	if err := json.Unmarshal(b, &values); err != nil {
		return err
	}
	*a = values
	return nil
}

func (a audience) contains(want string) bool {
	ok := false
	for _, got := range a {
		if subtleConstantTime(got, want) {
			ok = true
		}
	}
	return ok
}

func subtleConstantTime(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
