// Package repository handles persistence and maps database errors to resource errors.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound             = errors.New("resource not found")
	ErrAlreadyExists        = errors.New("resource already exists")
	ErrConflict             = errors.New("resource version conflict")
	ErrForeignKeyViolation  = errors.New("foreign key violation")
	ErrConstraintViolation  = errors.New("constraint violation")
	ErrTransactionRequired  = errors.New("transaction required")
	ErrDeadlock             = errors.New("transaction deadlock")
	ErrSerializationFailure = errors.New("serialization failure")
)

func contextDone(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// translateError preserves the original error for errors.Is and errors.As.
// For conditional writes, resolve version conflicts and no-ops before mapping ErrNoRows.
func translateError(err error) error {
	if err == nil || contextDone(err) {
		return err
	}
	var kind error
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		kind = ErrNotFound
	case errors.As(err, &pgErr):
		switch pgErr.Code {
		case pgerrcode.UniqueViolation:
			kind = ErrAlreadyExists
		case pgerrcode.ForeignKeyViolation:
			kind = ErrForeignKeyViolation
		case pgerrcode.NotNullViolation, pgerrcode.CheckViolation:
			kind = ErrConstraintViolation
		case pgerrcode.DeadlockDetected:
			kind = ErrDeadlock
		case pgerrcode.SerializationFailure:
			kind = ErrSerializationFailure
		}
	}
	if kind == nil || errors.Is(err, kind) {
		return err
	}
	return fmt.Errorf("%w: %w", kind, err)
}

// IsRetryable identifies deadlocks and serialization failures, including raw
// commit errors. The caller decides whether to retry the entire transaction.
func IsRetryable(err error) bool {
	if contextDone(err) {
		return false
	}
	err = translateError(err)
	return errors.Is(err, ErrDeadlock) || errors.Is(err, ErrSerializationFailure)
}
