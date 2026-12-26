// Package db opens connection pools and scopes work to one pharmacy.
package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// WithPharmacy runs fn in a transaction limited to one pharmacy's rows.
// All dashboard queries must go through it.
func WithPharmacy(ctx context.Context, pool *pgxpool.Pool, id string, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// "true" makes the setting end with the transaction.
		if _, err := tx.Exec(ctx, "SELECT set_config('app.pharmacy_id', $1, true)", id); err != nil {
			return err
		}
		return fn(tx)
	})
}
