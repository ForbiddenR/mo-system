package repository

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestTranslatePostgresError(t *testing.T) {
	for _, tc := range []struct {
		code  string
		want  error
		retry bool
	}{
		{"23505", ErrAlreadyExists, false},
		{"23503", ErrForeignKeyViolation, false},
		{"23502", ErrConstraintViolation, false},
		{"23514", ErrConstraintViolation, false},
		{"40P01", ErrDeadlock, true},
		{"40001", ErrSerializationFailure, true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			cause := &pgconn.PgError{Code: tc.code, ConstraintName: "test_constraint"}
			input := fmt.Errorf("database operation: %w", cause)
			got := translateError(input)
			if !errors.Is(got, tc.want) || !errors.Is(got, input) {
				t.Fatalf("expected %v and original error, got %v", tc.want, got)
			}
			var pgErr *pgconn.PgError
			if !errors.As(got, &pgErr) || pgErr != cause {
				t.Fatal("lost original PostgreSQL error")
			}
			if translateError(got) != got {
				t.Fatal("translated the same error twice")
			}
			for _, err := range []error{cause, input, got, fmt.Errorf("service: %w", tc.want)} {
				if IsRetryable(err) != tc.retry {
					t.Errorf("IsRetryable(%v) want %v", err, tc.retry)
				}
			}
		})
	}
}

func TestTranslateNoRows(t *testing.T) {
	input := fmt.Errorf("get node: %w", pgx.ErrNoRows)
	got := translateError(input)
	if !errors.Is(got, ErrNotFound) || !errors.Is(got, pgx.ErrNoRows) || IsRetryable(got) {
		t.Fatalf("unexpected error: %v", got)
	}
}

func TestTranslateUnchanged(t *testing.T) {
	for _, err := range []error{
		nil, errors.New("unexpected error"), ErrConflict, ErrTransactionRequired,
		context.Canceled, fmt.Errorf("query: %w", context.DeadlineExceeded),
		&pgconn.PgError{Code: "08006"},
		errors.Join(context.DeadlineExceeded, ErrDeadlock),
		errors.Join(context.Canceled, &pgconn.PgError{Code: "40001"}),
	} {
		if translateError(err) != err || IsRetryable(err) {
			t.Errorf("expected unchanged non-retryable error: %v", err)
		}
	}
}
