package account

import (
	"context"
	"fmt"
	"uuid"
)

// Service carries out what a person can do with an account.
type Service struct {
	store Store
}

// NewService returns a Service that keeps accounts in store.
func NewService(store Store) *Service {
	return &Service{store: store}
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
	return created, nil
}
