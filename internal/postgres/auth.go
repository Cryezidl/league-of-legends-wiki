package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"runeterra-wiki/internal/usecase"
)

var _ usecase.AuthStore = (*Store)(nil)

func (s *Store) CreateAccounts(ctx context.Context, accounts []usecase.Account) error {
	const query = `
		INSERT INTO wiki_users (username, role, password_salt, password_hash)
		VALUES ($1, $2, $3, $4) ON CONFLICT (username) DO NOTHING`
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, account := range accounts {
			if _, err := tx.Exec(ctx, query, account.Username, account.Role, account.PasswordSalt, account.PasswordHash); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("create initial accounts: %w", err)
	}
	return nil
}

func (s *Store) AccountByUsername(ctx context.Context, username string) (usecase.Account, error) {
	const query = "SELECT username, role, password_salt, password_hash FROM wiki_users WHERE username = $1"
	var account usecase.Account
	err := s.pool.QueryRow(ctx, query, username).Scan(&account.Username, &account.Role, &account.PasswordSalt, &account.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.Account{}, usecase.ErrNotFound
	}
	if err != nil {
		return usecase.Account{}, fmt.Errorf("find account: %w", err)
	}
	return account, nil
}

func (s *Store) SaveSession(ctx context.Context, tokenHash []byte, username string, expiresAt time.Time) error {
	const query = `
		WITH expired AS (DELETE FROM wiki_sessions WHERE expires_at <= CURRENT_TIMESTAMP)
		INSERT INTO wiki_sessions (token_hash, username, expires_at) VALUES ($1, $2, $3)`
	if _, err := s.pool.Exec(ctx, query, tokenHash, username, expiresAt); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *Store) SessionUser(ctx context.Context, tokenHash []byte) (usecase.User, error) {
	const query = `
		SELECT u.username, u.role
		FROM wiki_sessions s JOIN wiki_users u ON u.username = s.username
		WHERE s.token_hash = $1 AND s.expires_at > CURRENT_TIMESTAMP`
	var user usecase.User
	err := s.pool.QueryRow(ctx, query, tokenHash).Scan(&user.Username, &user.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.User{}, usecase.ErrNotFound
	}
	if err != nil {
		return usecase.User{}, fmt.Errorf("get session: %w", err)
	}
	return user, nil
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, "DELETE FROM wiki_sessions WHERE token_hash = $1", tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
