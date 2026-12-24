package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"

	"github.com/sboy99/logigo/platform/config"
)

const (
	// identityDatabaseURLVar holds a secret, so it has no default.
	identityDatabaseURLVar = "IDENTITY_DATABASE_URL"
	// identitySigningKeyVar holds a secret too.
	identitySigningKeyVar = "IDENTITY_SIGNING_KEY"
)

// settings is everything this program reads from the environment.
type settings struct {
	config.Config

	identityDatabaseURL string
	identitySigningKey  ed25519.PrivateKey
}

// loadSettings reads the shared settings and those of each service. A missing or
// invalid one is an error naming it.
func loadSettings() (settings, error) {
	shared, err := config.Load()
	if err != nil {
		return settings{}, err
	}
	databaseURL, err := config.Require(identityDatabaseURLVar, asText)
	if err != nil {
		return settings{}, err
	}
	signingKey, err := config.Require(identitySigningKeyVar, parseSigningKey)
	if err != nil {
		return settings{}, err
	}
	return settings{Config: shared, identityDatabaseURL: databaseURL, identitySigningKey: signingKey}, nil
}

// asText takes a value as it is, for one that is checked where it is used.
func asText(text string) (string, error) {
	return text, nil
}

// parseSigningKey returns the Ed25519 key made from a base64 seed. Its error
// does not quote the value.
func parseSigningKey(text string) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("not %d bytes in base64, see .env.example", ed25519.SeedSize)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
