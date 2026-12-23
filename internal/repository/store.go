package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

type queryError struct {
	operation string
	cause     error
}

func (e *queryError) Error() string { return fmt.Sprintf("%s: %v", e.operation, e.cause) }
func (e *queryError) Unwrap() error { return e.cause }
func (e *queryError) SafeDetails() string {
	var failure *pgconn.PgError
	if errors.As(e.cause, &failure) {
		return e.operation + " (SQLSTATE " + failure.Code + ")"
	}
	return fmt.Sprintf("%s (%T)", e.operation, e.cause)
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func dbError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return utils.ErrConflict
	}
	return &queryError{operation: operation, cause: err}
}

func (s *Store) transaction(ctx context.Context, work func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, work)
}
