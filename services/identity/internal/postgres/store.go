// Package postgres keeps Identity's accounts in Postgres.
package postgres

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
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

// FindByEmail returns the account with the email.
func (s *Store) FindByEmail(ctx context.Context, email string) (account.Account, error) {
	return found(s.queries.FindAccountByEmail(ctx, email))
}

// FindByID returns the account with the id.
func (s *Store) FindByID(ctx context.Context, id uuid.UUID) (account.Account, error) {
	row, err := s.queries.FindAccountByID(ctx, id)
	return found(sqlcgen.FindAccountByEmailRow(row), err)
}

// found turns the outcome of a query for one account into the Store's terms.
// The queries select the same columns, so their rows convert to one another.
func found(row sqlcgen.FindAccountByEmailRow, err error) (account.Account, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return account.Account{}, account.ErrNotFound
	}
	if err != nil {
		return account.Account{}, err
	}
	return account.Account{ID: row.ID, Email: row.Email, PasswordHash: row.PasswordHash}, nil
}
