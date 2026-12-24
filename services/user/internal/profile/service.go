package profile

import (
	"context"
	"fmt"
	"uuid"
)

// Service carries out what can be done with a profile.
type Service struct {
	repository Repository
}

// NewService returns a Service that keeps profiles in repository.
func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

// Create gives a registered user a profile, unless they have one already.
func (s *Service) Create(ctx context.Context, registration Registration) error {
	if err := s.repository.Create(ctx, registration); err != nil {
		return fmt.Errorf("create profile: %w", err)
	}
	return nil
}

// Find returns the user's profile, or ErrNotFound.
func (s *Service) Find(ctx context.Context, userID uuid.UUID) (Profile, error) {
	found, err := s.repository.Find(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("find profile: %w", err)
	}
	return found, nil
}
