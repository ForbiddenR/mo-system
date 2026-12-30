package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txKey struct{}

// ContextWithTx attaches tx without transferring ownership of its lifecycle.
func ContextWithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// TxFromContext reports whether ctx carries a transaction.
func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}

// Executor selects the transaction for this call, falling back to db outside a transaction.
func Executor(ctx context.Context, db DBTX) DBTX {
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}
	return db
}

// WithTx joins the current transaction or starts one for fn. Only the outer
// callback controls commit or rollback, so callers must propagate nested errors.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(context.Context) error) error {
	return WithTxOptions(ctx, pool, pgx.TxOptions{}, fn)
}

// WithTxOptions accepts explicit transaction options only at the outer boundary.
func WithTxOptions(ctx context.Context, pool *pgxpool.Pool, opts pgx.TxOptions, fn func(context.Context) error) error {
	if _, ok := TxFromContext(ctx); ok {
		if opts != (pgx.TxOptions{}) {
			return errors.New("database: transaction options must be set on the outermost transaction")
		}
		return fn(ctx)
	}
	return pgx.BeginTxFunc(ctx, pool, opts, func(tx pgx.Tx) error {
		return fn(ContextWithTx(ctx, tx))
	})
}
