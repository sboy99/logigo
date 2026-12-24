// Package migrate brings a service's database up to date with the migrations
// the service embeds.
package migrate

import (
	"context"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// folder is where every service keeps its migrations.
const folder = "migrations"

// Up applies the migrations in files' migrations folder that the database does
// not have yet. Copies of the program starting together take turns. The pool is
// left open.
func Up(ctx context.Context, pool *pgxpool.Pool, files fs.FS, logger *slog.Logger) error {
	migrations, err := fs.Sub(files, folder)
	if err != nil {
		return err
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	// Closing db leaves the pool open.
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations,
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSlog(logger))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}
