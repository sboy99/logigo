package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"strconv"

	"github.com/sboy99/logigo/platform/config"
)

const (
	// identityDatabaseURLVar holds a secret, so it has no default.
	identityDatabaseURLVar = "IDENTITY_DATABASE_URL"
	// identitySigningKeyVar holds a secret too.
	identitySigningKeyVar = "IDENTITY_SIGNING_KEY"
	// userDatabaseURLVar holds a secret, as identityDatabaseURLVar does.
	userDatabaseURLVar = "USER_DATABASE_URL"

	// ordersDatabaseURLVar holds a secret too.
	ordersDatabaseURLVar = "ORDERS_DATABASE_URL"

	// duplicateEveryVar is how often the bus delivers an event twice.
	duplicateEveryVar = "EVENT_DUPLICATE_EVERY"
	// defaultDuplicateEvery is above 0 so that duplicates happen during normal
	// development.
	defaultDuplicateEvery = 2
)

// settings is everything this program reads from the environment.
type settings struct {
	config.Config

	identityDatabaseURL string
	identitySigningKey  ed25519.PrivateKey
	userDatabaseURL     string
	ordersDatabaseURL   string
	duplicateEvery      int
}

// loadSettings reads the shared settings and those of each service. A missing or
// invalid one is an error naming it.
func loadSettings() (settings, error) {
	shared, err := config.Load()
	if err != nil {
		return settings{}, err
	}
	identityURL, err := config.Require(identityDatabaseURLVar, asText)
	if err != nil {
		return settings{}, err
	}
	signingKey, err := config.Require(identitySigningKeyVar, parseSigningKey)
	if err != nil {
		return settings{}, err
	}
	userURL, err := config.Require(userDatabaseURLVar, asText)
	if err != nil {
		return settings{}, err
	}
	ordersURL, err := config.Require(ordersDatabaseURLVar, asText)
	if err != nil {
		return settings{}, err
	}
	duplicateEvery, err := config.Optional(duplicateEveryVar, defaultDuplicateEvery, parseDuplicateEvery)
	if err != nil {
		return settings{}, err
	}
	return settings{
		Config:              shared,
		identityDatabaseURL: identityURL,
		identitySigningKey:  signingKey,
		userDatabaseURL:     userURL,
		ordersDatabaseURL:   ordersURL,
		duplicateEvery:      duplicateEvery,
	}, nil
}

// parseDuplicateEvery returns how often to duplicate an event, 0 for never.
func parseDuplicateEvery(text string) (int, error) {
	every, err := strconv.Atoi(text)
	if err != nil || every < 0 {
		return 0, fmt.Errorf("%q is not a whole number of 0 or more", text)
	}
	return every, nil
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
