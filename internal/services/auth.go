package services

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"golang.org/x/crypto/bcrypt"
)

type userStore interface {
	Register(context.Context, string, string) (models.User, error)
	UserByEmail(context.Context, string) (models.User, error)
	User(context.Context, int64) (models.User, error)
	StartSession(context.Context, []byte, string, int64, time.Time) error
	RotateSession(context.Context, []byte, []byte) (int64, error)
	Logout(context.Context, []byte) error
}

type Auth struct {
	store      userStore
	tokens     *auth.Tokens
	refreshTTL time.Duration
	dummyHash  []byte
}
type Session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

func NewAuth(store userStore, tokens *auth.Tokens, refreshTTL time.Duration) (*Auth, error) {
	password, err := auth.RandomToken()
	if err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Auth{store, tokens, refreshTTL, dummy}, nil
}
func emailAddress(raw string) (string, bool) {
	value := strings.ToLower(strings.TrimSpace(raw))
	parsed, err := mail.ParseAddress(value)
	return value, err == nil && parsed.Address == value && len(value) <= 254
}
func (a *Auth) Register(ctx context.Context, input models.Credentials) (models.User, error) {
	email, ok := emailAddress(input.Email)
	if !ok {
		return models.User{}, utils.Invalid("email", "enter a valid email address")
	}
	if len(input.Password) < 12 || len(input.Password) > 72 {
		return models.User{}, utils.Invalid("password", "use 12 to 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return models.User{}, err
	}
	return a.store.Register(ctx, email, string(hash))
}
func (a *Auth) Login(ctx context.Context, input models.Credentials) (Session, error) {
	email, ok := emailAddress(input.Email)
	if !ok || len(input.Password) > 72 || input.Password == "" {
		return Session{}, utils.ErrUnauthorized
	}
	user, err := a.store.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, utils.ErrNotFound) {
		return Session{}, err
	}
	hash := a.dummyHash
	if err == nil {
		hash = []byte(user.PasswordHash)
	}
	if compareErr := bcrypt.CompareHashAndPassword(hash, []byte(input.Password)); compareErr != nil || err != nil {
		return Session{}, utils.ErrUnauthorized
	}
	raw, err := auth.RandomToken()
	if err != nil {
		return Session{}, err
	}
	family, err := auth.RandomToken()
	if err != nil {
		return Session{}, err
	}
	access, err := a.tokens.Issue(user.ID)
	if err != nil {
		return Session{}, err
	}
	digest, _ := auth.RefreshHash(raw)
	if err = a.store.StartSession(ctx, digest, family, user.ID, time.Now().Add(a.refreshTTL)); err != nil {
		return Session{}, err
	}
	return Session{access, raw, "Bearer"}, nil
}
func (a *Auth) Refresh(ctx context.Context, old string) (Session, error) {
	digest, ok := auth.RefreshHash(old)
	if !ok {
		return Session{}, utils.ErrUnauthorized
	}
	next, err := auth.RandomToken()
	if err != nil {
		return Session{}, err
	}
	nextHash, _ := auth.RefreshHash(next)
	user, err := a.store.RotateSession(ctx, digest, nextHash)
	if err != nil {
		return Session{}, err
	}
	access, err := a.tokens.Issue(user)
	if err != nil {
		return Session{}, err
	}
	return Session{access, next, "Bearer"}, nil
}
func (a *Auth) Logout(ctx context.Context, raw string) error {
	digest, ok := auth.RefreshHash(raw)
	if !ok {
		return utils.ErrUnauthorized
	}
	return a.store.Logout(ctx, digest)
}
func (a *Auth) Profile(ctx context.Context, id int64) (models.User, error) {
	return a.store.User(ctx, id)
}
