package database

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTransactionContext(t *testing.T) {
	parent := t.Context()
	pool := new(pgxpool.Pool)
	tx := new(pgxpool.Tx)
	ctx, cancel := context.WithCancel(ContextWithTx(parent, tx))
	defer cancel()

	if _, ok := TxFromContext(parent); ok || Executor(parent, pool) != pool {
		t.Fatal("transaction leaked into parent context")
	}
	if got, ok := TxFromContext(ctx); !ok || got != tx || Executor(ctx, pool) != tx {
		t.Fatal("derived context lost transaction")
	}
	abort := errors.New("abort")
	err := WithTx(ctx, pool, func(inner context.Context) error {
		if Executor(inner, pool) != tx {
			t.Fatal("nested transaction was not reused")
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("nested error: %v", err)
	}
	err = WithTxOptions(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(context.Context) error {
		t.Fatal("nested options silently ignored")
		return nil
	})
	if err == nil {
		t.Fatal("expected nested transaction options error")
	}
}

// Exercise two independent data access paths with one shared pool.
func TestTransactionAcrossTables(t *testing.T) {
	ctx, pool, migrate, check := migrationChecks(t)
	migrate(4)
	node := uuid.NewV7().String()
	insertNode := func(ctx context.Context) error {
		_, err := Executor(ctx, pool).Exec(ctx, "INSERT INTO public.nodes(uid,name) VALUES ($1,'node')", node)
		return err
	}
	appendEvent := func(ctx context.Context) error {
		_, err := Executor(ctx, pool).Exec(ctx, `INSERT INTO public.events
 (uid,name,type,reason,message,event_time,source_component,
 regarding_api_version,regarding_kind,regarding_uid,regarding_name)
 VALUES ($1,'registered','Normal','NodeRegistered','registered',now(),'agent',
 'compute/v1','Node',$2,'node')`, uuid.NewV7().String(), node)
		return err
	}
	abort := errors.New("outer rollback")
	for _, wantErr := range []error{abort, nil} {
		err := WithTx(ctx, pool, func(ctx context.Context) error {
			if err := insertNode(ctx); err != nil {
				return err
			}
			if err := WithTx(ctx, pool, appendEvent); err != nil {
				return err
			}
			return wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Fatalf("got %v, want %v", err, wantErr)
		}
		check(`SELECT EXISTS(SELECT FROM public.nodes WHERE uid=$1)=$2
 AND EXISTS(SELECT FROM public.events WHERE regarding_uid=$1)=$2`, node, wantErr == nil)
	}
}
