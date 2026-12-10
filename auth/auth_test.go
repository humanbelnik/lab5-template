package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWTValidationAndForwarding(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var issuer string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/.well-known/openid-configuration" {
			_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "jwks_uri": issuer + "jwks"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	issuer = provider.URL + "/"
	validator, err := Load(issuer, "rental-api")
	if err != nil {
		t.Fatal(err)
	}
	// Prove that even valid requests do not contact the provider.
	provider.Close()
	if calls.Load() != 2 {
		t.Fatalf("discovery and JWKS: got %d requests", calls.Load())
	}
	downstream := validator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Subject(r.Context()) != "auth0|user-1" {
			t.Error("downstream subject lost")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	handler := validator.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/rental" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if Subject(r.Context()) != "auth0|user-1" {
			t.Error("subject must come from JWT")
		}
		// Deferred work in Lab 4 must also retain the token after request cancellation.
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		req := httptest.NewRequest("GET", "/api/v1/rentals", nil).WithContext(context.WithoutCancel(ctx))
		Forward(req)
		if req.Header.Get("Authorization") != r.Header.Get("Authorization") {
			t.Error("original token not forwarded")
		}
		downstream.ServeHTTP(w, req)
	}))
	base := func() jwt.RegisteredClaims {
		return jwt.RegisteredClaims{
			Issuer: issuer, Subject: "auth0|user-1", Audience: jwt.ClaimStrings{"rental-api", issuer + "userinfo"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}
	}
	tests := []struct {
		name   string
		change func(*jwt.RegisteredClaims)
		kid    string
		method jwt.SigningMethod
		key    any
		want   int
	}{
		{name: "valid", want: 204},
		{name: "expired", change: func(c *jwt.RegisteredClaims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }, want: 401},
		{name: "missing exp", change: func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil }, want: 401},
		{name: "wrong issuer", change: func(c *jwt.RegisteredClaims) { c.Issuer = "https://other/" }, want: 401},
		{name: "wrong audience", change: func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other"} }, want: 401},
		{name: "missing subject", change: func(c *jwt.RegisteredClaims) { c.Subject = "" }, want: 401},
		{name: "not yet valid", change: func(c *jwt.RegisteredClaims) { c.NotBefore = jwt.NewNumericDate(time.Now().Add(time.Hour)) }, want: 401},
		{name: "unknown key", kid: "unknown", want: 401},
		{name: "bad signature", key: otherKey, want: 401},
		{name: "wrong algorithm", method: jwt.SigningMethodHS256, key: []byte("secret"), want: 401},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			claims := base()
			if tc.change != nil {
				tc.change(&claims)
			}
			method := tc.method
			if method == nil {
				method = jwt.SigningMethodRS256
			}
			signingKey := tc.key
			if signingKey == nil {
				signingKey = key
			}
			token := jwt.NewWithClaims(method, claims)
			token.Header["kid"] = "test-key"
			if tc.kid != "" {
				token.Header["kid"] = tc.kid
			}
			signed, err := token.SignedString(signingKey)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/api/v1/rental", nil)
			req.Header.Set("Authorization", "Bearer "+signed)
			req.Header.Set("X-User-Name", "attacker")
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("got %d, want %d", rr.Code, tc.want)
			}
		})
	}
	for _, header := range []string{"", "Bearer broken", "Basic abc", "Bearer a b"} {
		req := httptest.NewRequest("GET", "/api/v1/rental", nil)
		req.Header.Set("Authorization", header)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != 401 {
			t.Errorf("%q: got %d", header, rr.Code)
		}
	}
	for _, path := range []string{"/manage/health", "/api/v1/authorize", "/api/v1/callback"} {
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code != 204 {
			t.Errorf("exception %s: got %d", path, rr.Code)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("token validation contacted identity provider")
	}
}
