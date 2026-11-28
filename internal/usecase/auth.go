package usecase

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	sessionDuration = 8 * time.Hour
	passwordRounds  = 600_000
)

var ErrUnauthenticated = errors.New("authentication required")

type User struct {
	Username string
	Role     Role
}

type Account struct {
	User
	PasswordSalt []byte
	PasswordHash []byte
}

type Session struct {
	User      User
	Token     string
	ExpiresAt time.Time
}

type AuthStore interface {
	CreateAccounts(ctx context.Context, accounts []Account) error
	AccountByUsername(ctx context.Context, username string) (Account, error)
	SaveSession(ctx context.Context, tokenHash []byte, username string, expiresAt time.Time) error
	SessionUser(ctx context.Context, tokenHash []byte) (User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
}

type Auth struct {
	store AuthStore
}

func NewAuth(store AuthStore) Auth {
	return Auth{store: store}
}

func (a Auth) InitAccounts(ctx context.Context, editorPassword, moderatorPassword string) error {
	users := []struct {
		role     Role
		password string
	}{
		{RoleEditor, editorPassword},
		{RoleModerator, moderatorPassword},
	}
	accounts := make([]Account, 0, len(users))
	for _, user := range users {
		if len(user.password) < 12 || len(user.password) > 1024 {
			return fmt.Errorf("%w: password for %s must be 12–1024 bytes", ErrInvalidInput, user.role)
		}
		salt := make([]byte, 16)
		rand.Read(salt)
		hash, err := passwordHash(user.password, salt)
		if err != nil {
			return err
		}
		accounts = append(accounts, Account{User: User{Username: string(user.role), Role: user.role}, PasswordSalt: salt, PasswordHash: hash})
	}
	return a.store.CreateAccounts(ctx, accounts)
}

func (a Auth) Login(ctx context.Context, username, password string) (Session, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" || len(username) > 64 || password == "" || len(password) > 1024 {
		return Session{}, ErrUnauthenticated
	}
	account, err := a.store.AccountByUsername(ctx, username)
	missing := errors.Is(err, ErrNotFound)
	if err != nil && !missing {
		return Session{}, err
	}
	if missing {
		account.PasswordSalt = make([]byte, 16)
		account.PasswordHash = make([]byte, sha256.Size)
	}
	hash, err := passwordHash(password, account.PasswordSalt)
	if err != nil {
		return Session{}, err
	}
	if subtle.ConstantTimeCompare(hash, account.PasswordHash) != 1 || missing {
		return Session{}, ErrUnauthenticated
	}

	token := make([]byte, 32)
	rand.Read(token)
	hashToken := sha256.Sum256(token)
	expires := time.Now().UTC().Add(sessionDuration)
	if err := a.store.SaveSession(ctx, hashToken[:], account.Username, expires); err != nil {
		return Session{}, err
	}
	return Session{User: account.User, Token: base64.RawURLEncoding.EncodeToString(token), ExpiresAt: expires}, nil
}

func (a Auth) CurrentUser(ctx context.Context, token string) (User, error) {
	hash, err := sessionHash(token)
	if err != nil {
		return User{}, err
	}
	user, err := a.store.SessionUser(ctx, hash[:])
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrUnauthenticated
	}
	return user, err
}

func (a Auth) Logout(ctx context.Context, token string) error {
	hash, err := sessionHash(token)
	if err != nil {
		return nil
	}
	return a.store.DeleteSession(ctx, hash[:])
}

func passwordHash(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, passwordRounds, sha256.Size)
}

func sessionHash(token string) ([sha256.Size]byte, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return [sha256.Size]byte{}, ErrUnauthenticated
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return [sha256.Size]byte{}, ErrUnauthenticated
	}
	return sha256.Sum256(raw), nil
}
