// Package auth lets a service accept requests from a logged-in caller. It checks
// tokens with a public key alone and cannot make them.
package auth

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"strings"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/sboy99/logigo/platform/httpserver"
)

type userIDKey struct{}

// Require returns middleware that passes on only requests carrying a bearer
// token signed by the private half of key and not yet expired. It answers 401 to
// the rest. UserID reads who the token names.
func Require(key ed25519.PublicKey) func(http.Handler) http.Handler {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithExpirationRequired(),
		// Otherwise some altered signatures decode to the same bytes.
		jwt.WithStrictDecoding(),
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := verify(parser, key, r.Header.Get("Authorization"))
			if !ok {
				Refuse(w)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey{}, id)))
		})
	}
}

// Refuse answers 401 as Require does, for a handler whose verified caller turns
// out not to be acceptable.
func Refuse(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpserver.WriteError(w, http.StatusUnauthorized, "missing or invalid token")
}

// UserID returns the caller's id. It reports false unless the request passed
// through Require.
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	return id, ok
}

// verify returns the user id in an Authorization header holding a valid token.
func verify(parser *jwt.Parser, key ed25519.PublicKey, header string) (uuid.UUID, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return uuid.UUID{}, false
	}
	var claims jwt.RegisteredClaims
	_, err := parser.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) { return key, nil })
	if err != nil {
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(claims.Subject)
	return id, err == nil
}
