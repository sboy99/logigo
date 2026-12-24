// Package postgres keeps User's profiles in Postgres.
package postgres

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/services/user/internal/postgres/sqlcgen"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// Repository implements profile.Repository.
type Repository struct {
	db      *pgxpool.Pool
	queries *sqlcgen.Queries
}

var _ profile.Repository = (*Repository)(nil)

// NewRepository returns a Repository that queries db.
func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db, queries: sqlcgen.New(db)}
}

// Create saves a profile, unless the user has one.
func (r *Repository) Create(ctx context.Context, registration profile.Registration) error {
	return r.queries.CreateProfile(ctx, sqlcgen.CreateProfileParams{
		UserID: registration.UserID,
		Email:  registration.Email,
	})
}

// Find returns the user's profile.
func (r *Repository) Find(ctx context.Context, userID uuid.UUID) (profile.Profile, error) {
	row, err := r.queries.FindProfile(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return profile.Profile{}, profile.ErrNotFound
	}
	if err != nil {
		return profile.Profile{}, err
	}
	return profile.Profile{UserID: row.UserID, Email: row.Email, CreatedAt: row.CreatedAt}, nil
}
