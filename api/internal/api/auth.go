// Login check
package api

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

type Auth struct {
	verifier *oidc.IDTokenVerifier
	auds     []string
}

// NewAuth accepts tokens from one issuer, for a list of audiences (one per Access app)
func NewAuth(issuer string, auds []string, keys oidc.KeySet) *Auth {
	// The audience is checked in Email
	cfg := &oidc.Config{SkipClientIDCheck: true, SupportedSigningAlgs: []string{oidc.RS256}}
	return &Auth{verifier: oidc.NewVerifier(issuer, keys, cfg), auds: auds}
}

// NewCloudflareAuth downloads Cloudflare's public keys when they are needed.
func NewCloudflareAuth(ctx context.Context, team string, auds []string) *Auth {
	issuer := "https://" + team + ".cloudflareaccess.com"
	return NewAuth(issuer, auds, oidc.NewRemoteKeySet(ctx, issuer+"/cdn-cgi/access/certs"))
}

// Email returns the caller's email, but only from a valid token
// Verify checks the signature, the issuer, and the expiry time
func (a *Auth) Email(ctx context.Context, raw string) (string, error) {
	if raw == "" {
		return "", errors.New("no token")
	}
	tok, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(tok.Audience, func(aud string) bool { return slices.Contains(a.auds, aud) }) {
		return "", errors.New("token is for another app")
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := tok.Claims(&claims); err != nil {
		return "", err
	}
	if claims.Email == "" {
		return "", errors.New("token has no email")
	}
	return strings.ToLower(claims.Email), nil
}
