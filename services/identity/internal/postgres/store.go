// Package postgres keeps Identity's accounts in Postgres.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sboy99/logigo/services/identity/internal/account"
	"github.com/sboy99/logigo/services/identity/internal/postgres/sqlcgen"
)

const (
	uniqueViolation = "23505"
	// emailConstraint is the name the migrations give the unique email.
	emailConstraint = "accounts_email_key"
)

// Store implements account.Store.
type Store struct {
	queries *sqlcgen.Queries
}

var _ account.Store = (*Store)(nil)

// NewStore returns a Store that queries db.
func NewStore(db sqlcgen.DBTX) *Store {
	return &Store{queries: sqlcgen.New(db)}
}

// Create saves a new account.
func (s *Store) Create(ctx context.Context, created account.Account) error {
	err := s.queries.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		ID:           created.ID,
		Email:        created.Email,
		PasswordHash: created.PasswordHash,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == emailConstraint {
		return account.ErrEmailTaken
	}
	return err
}
