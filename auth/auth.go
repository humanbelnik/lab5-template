// Package auth validates Auth0 access tokens using keys loaded at startup.
package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Validator struct {
	issuer   string
	audience string
	keys     map[string]*rsa.PublicKey
}

type identity struct {
	subject string
	token   string
}
type contextKey struct{}

func Subject(ctx context.Context) string {
	value, _ := ctx.Value(contextKey{}).(identity)
	return value.subject
}

// Forward copies the original bearer token to a request to another service.
func Forward(req *http.Request) {
	value, _ := req.Context().Value(contextKey{}).(identity)
	if value.token != "" {
		req.Header.Set("Authorization", "Bearer "+value.token)
	}
}

func FromEnv() (*Validator, error) {
	issuer := os.Getenv("AUTH0_ISSUER")
	audience := os.Getenv("AUTH0_AUDIENCE")
	if !strings.HasPrefix(issuer, "https://") || !strings.HasSuffix(issuer, "/") || audience == "" {
		return nil, fmt.Errorf("AUTH0_ISSUER must be an https URL ending in /; AUTH0_AUDIENCE is required")
	}
	return Load(issuer, audience)
}

// Load discovers the JWKS endpoint once. Request validation does not use the network.
func Load(issuer, audience string) (*Validator, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	getJSON := func(url string, target any) error {
		resp, err := client.Get(url)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("OIDC endpoint returned %d", resp.StatusCode)
		}
		return json.NewDecoder(resp.Body).Decode(target)
	}
	var metadata struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := getJSON(issuer+".well-known/openid-configuration", &metadata); err != nil {
		return nil, fmt.Errorf("load OIDC metadata: %w", err)
	}
	if metadata.Issuer != issuer || metadata.JWKSURI == "" {
		return nil, fmt.Errorf("invalid OIDC metadata")
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := getJSON(metadata.JWKSURI, &jwks); err != nil {
		return nil, fmt.Errorf("load JWKS: %w", err)
	}
	v := &Validator{issuer: issuer, audience: audience, keys: make(map[string]*rsa.PublicKey)}
	for _, key := range jwks.Keys {
		if key.Kty != "RSA" || key.Kid == "" || (key.Use != "" && key.Use != "sig") || (key.Alg != "" && key.Alg != "RS256") {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(key.N)
		e, errE := base64.RawURLEncoding.DecodeString(key.E)
		if errN != nil || errE != nil || len(n) < 256 || len(e) == 0 || len(e) > 4 {
			continue
		}
		exponent := new(big.Int).SetBytes(e).Int64()
		if exponent < 3 || exponent > 2147483647 || exponent%2 == 0 {
			continue
		}
		v.keys[key.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent)}
	}
	if len(v.keys) == 0 {
		return nil, fmt.Errorf("JWKS contains no usable RS256 keys")
	}
	return v, nil
}

func (v *Validator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/v1/authorize" || r.URL.Path == "/api/v1/callback" {
			next.ServeHTTP(w, r)
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			unauthorized(w)
			return
		}
		claims := &jwt.RegisteredClaims{}
		_, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (any, error) {
			kid, _ := token.Header["kid"].(string)
			key, ok := v.keys[kid]
			if !ok {
				return nil, fmt.Errorf("unknown signing key")
			}
			return key, nil
		}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(v.issuer), jwt.WithAudience(v.audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
		if err != nil || claims.Subject == "" {
			unauthorized(w)
			return
		}
		ctx := context.WithValue(r.Context(), contextKey{}, identity{subject: claims.Subject, token: parts[1]})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": "unauthorized"})
}
