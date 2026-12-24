package account

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"
	"uuid"
)

// saveTimeout bounds saving and announcing a new account, which no longer stops
// when its caller does.
const saveTimeout = 10 * time.Second

// Service carries out what a person can do with an account.
type Service struct {
	repository Repository
	producer   Producer
	// decoyHash is checked when no account has the email, so that the answer
	// takes the same work and its timing gives nothing away.
	decoyHash string
}

// NewService returns a Service that keeps accounts in repository and reports
// new ones to producer.
func NewService(repository Repository, producer Producer) *Service {
	return &Service{repository: repository, producer: producer, decoyHash: hashPassword(rand.Text())}
}

// Register creates an account. It returns ErrInvalidEmail, ErrInvalidPassword or
// ErrEmailTaken when the person has something to fix.
func (s *Service) Register(ctx context.Context, given Credentials) (Account, error) {
	credentials, err := given.checked()
	if err != nil {
		return Account{}, err
	}
	created := Account{
		ID:           uuid.NewV7(),
		Email:        credentials.Email,
		PasswordHash: hashPassword(credentials.Password),
	}
	// From here a caller who gives up must not leave a saved account that was
	// neither announced nor reported.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	if err := s.repository.Create(ctx, created); err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	s.producer.Registered(ctx, created)
	return created, nil
}

// Login returns the account the credentials belong to. It returns
// ErrInvalidEmail or ErrInvalidPassword for input no account could have, and
// ErrWrongCredentials otherwise.
func (s *Service) Login(ctx context.Context, given Credentials) (Account, error) {
	credentials, err := given.checked()
	if err != nil {
		return Account{}, err
	}
	found, err := s.repository.FindByEmail(ctx, credentials.Email)
	unknown := errors.Is(err, ErrNotFound)
	if err != nil && !unknown {
		return Account{}, fmt.Errorf("find account: %w", err)
	}
	hash := found.PasswordHash
	if unknown {
		hash = s.decoyHash
	}
	matches, err := verifyPassword(credentials.Password, hash)
	if err != nil {
		return Account{}, fmt.Errorf("check password of account %s: %w", found.ID, err)
	}
	if unknown || !matches {
		return Account{}, ErrWrongCredentials
	}
	return found, nil
}

// Find returns the account with the id, or ErrNotFound.
func (s *Service) Find(ctx context.Context, id uuid.UUID) (Account, error) {
	found, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return Account{}, fmt.Errorf("find account: %w", err)
	}
	return found, nil
}
