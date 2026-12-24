package account

import (
	"context"
	"fmt"
	"uuid"
)

// Service carries out what a person can do with an account.
type Service struct {
	store     Store
	announcer Announcer
}

// NewService returns a Service that keeps accounts in store and reports new ones
// to announcer.
func NewService(store Store, announcer Announcer) *Service {
	return &Service{store: store, announcer: announcer}
}

// Register creates an account. It returns ErrInvalidEmail, ErrInvalidPassword or
// ErrEmailTaken when the person has something to fix.
func (s *Service) Register(ctx context.Context, email, password string) (Account, error) {
	email = normaliseEmail(email)
	if err := checkEmail(email); err != nil {
		return Account{}, err
	}
	if err := checkPassword(password); err != nil {
		return Account{}, err
	}
	created := Account{
		ID:           uuid.NewV7(),
		Email:        email,
		PasswordHash: hashPassword(password),
	}
	if err := s.store.Create(ctx, created); err != nil {
		return Account{}, fmt.Errorf("create account: %w", err)
	}
	s.announcer.Registered(ctx, created)
	return created, nil
}
