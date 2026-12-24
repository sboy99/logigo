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

// Repository implements account.Repository.
type Repository struct {
	queries *sqlcgen.Queries
}

var _ account.Repository = (*Repository)(nil)

// NewRepository returns a Repository that queries db.
func NewRepository(db sqlcgen.DBTX) *Repository {
	return &Repository{queries: sqlcgen.New(db)}
}

// Create saves a new account.
func (r *Repository) Create(ctx context.Context, created account.Account) error {
	err := r.queries.CreateAccount(ctx, sqlcgen.CreateAccountParams{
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
func (r *Repository) FindByEmail(ctx context.Context, email string) (account.Account, error) {
	return found(r.queries.FindAccountByEmail(ctx, email))
}

// FindByID returns the account with the id.
func (r *Repository) FindByID(ctx context.Context, id uuid.UUID) (account.Account, error) {
	row, err := r.queries.FindAccountByID(ctx, id)
	return found(sqlcgen.FindAccountByEmailRow(row), err)
}

// found turns the outcome of a query for one account into the Repository's terms.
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
