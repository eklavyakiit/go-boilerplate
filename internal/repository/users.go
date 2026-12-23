package repository

import (
	"context"
	"errors"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/jackc/pgx/v5"
)

func (s *Store) Register(ctx context.Context, email, passwordHash string) (models.User, error) {
	var u models.User
	err := s.pool.QueryRow(ctx, "INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id,email", email, passwordHash).Scan(&u.ID, &u.Email)
	return u, dbError("register user", err)
}
func (s *Store) UserByEmail(ctx context.Context, email string) (models.User, error) {
	var u models.User
	err := s.pool.QueryRow(ctx, "SELECT id,email,password_hash FROM users WHERE email=$1", email).Scan(&u.ID, &u.Email, &u.PasswordHash)
	return u, dbError("find user by email", err)
}
func (s *Store) User(ctx context.Context, id int64) (models.User, error) {
	var u models.User
	err := s.pool.QueryRow(ctx, "SELECT id,email FROM users WHERE id=$1", id).Scan(&u.ID, &u.Email)
	return u, dbError("find user", err)
}
func (s *Store) StartSession(ctx context.Context, token []byte, family string, user int64, expires time.Time) error {
	_, err := s.pool.Exec(ctx, "INSERT INTO refresh_sessions(token_hash,family_id,user_id,expires_at) VALUES($1,$2,$3,$4)", token, family, user, expires)
	return dbError("start session", err)
}

// Serialize rotation and revocation across the whole family, including its newest token.
func lockFamily(ctx context.Context, tx pgx.Tx, token []byte) (string, error) {
	var family string
	err := tx.QueryRow(ctx, "SELECT family_id FROM refresh_sessions WHERE token_hash=$1", token).Scan(&family)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", utils.ErrUnauthorized
	}
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", family)
	return family, err
}
func revokeFamily(ctx context.Context, tx pgx.Tx, family string) error {
	_, err := tx.Exec(ctx, "UPDATE refresh_sessions SET revoked_at=now() WHERE family_id=$1 AND revoked_at IS NULL", family)
	return err
}

func (s *Store) RotateSession(ctx context.Context, old, next []byte) (int64, error) {
	var user int64
	var rejected bool
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		family, err := lockFamily(ctx, tx, old)
		if err != nil {
			return err
		}
		var expires time.Time
		var used, revoked, expired bool
		err = tx.QueryRow(ctx, `SELECT user_id,expires_at,used_at IS NOT NULL,revoked_at IS NOT NULL,expires_at<=now()
   FROM refresh_sessions WHERE token_hash=$1`, old).Scan(&user, &expires, &used, &revoked, &expired)
		if err != nil {
			return err
		}
		rejected = used || revoked || expired
		if used {
			return revokeFamily(ctx, tx, family)
		}
		if rejected {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE refresh_sessions SET used_at=now() WHERE token_hash=$1", old)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO refresh_sessions(token_hash,family_id,user_id,expires_at) VALUES($1,$2,$3,$4)", next, family, user, expires)
		return err
	})
	if err == nil && rejected {
		return 0, utils.ErrUnauthorized
	}
	return user, dbError("rotate session", err)
}
func (s *Store) Logout(ctx context.Context, token []byte) error {
	return dbError("revoke session", s.transaction(ctx, func(tx pgx.Tx) error {
		family, err := lockFamily(ctx, tx, token)
		if errors.Is(err, utils.ErrUnauthorized) {
			return nil
		}
		if err != nil {
			return err
		}
		return revokeFamily(ctx, tx, family)
	}))
}
