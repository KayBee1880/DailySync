package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sessionTTL        = 30 * 24 * time.Hour
	minPasswordRunes  = 8
	maxPasswordRunes  = 128
	maxEmailBytes     = 254
	timingEqualizerPw = "dailysync-timing-equalizer"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid email or password")
	ErrUnauthenticated    = errors.New("auth: unauthenticated")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Service struct {
	store     *store
	now       func() time.Time
	dummyHash string
}

func NewService(pool *pgxpool.Pool) (*Service, error) {
	dummyHash, err := hashPassword(timingEqualizerPw)
	if err != nil {
		return nil, err
	}

	return &Service{
		store:     &store{pool: pool},
		now:       time.Now,
		dummyHash: dummyHash,
	}, nil
}

func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	normalized, err := normalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if err := validatePassword(password); err != nil {
		return User{}, err
	}

	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}

	return s.store.createUser(ctx, normalized, hash)
}

func (s *Service) Login(ctx context.Context, email, password string) (string, time.Time, error) {
	normalized, err := normalizeEmail(email)
	if err != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}

	userID, hash, err := s.store.credentialsByEmail(ctx, normalized)
	if errors.Is(err, ErrNotFound) {
		verifyPassword(password, s.dummyHash)
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, err
	}

	ok, err := verifyPassword(password, hash)
	if err != nil {
		return "", time.Time{}, err
	}
	if !ok {
		return "", time.Time{}, ErrInvalidCredentials
	}

	token, tokenHash, err := newSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}

	expiresAt := s.now().Add(sessionTTL).UTC()
	if err := s.store.createSession(ctx, userID, tokenHash, expiresAt); err != nil {
		return "", time.Time{}, err
	}

	return token, expiresAt, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrUnauthenticated
	}

	sess, err := s.store.activeSessionByTokenHash(ctx, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, err
	}

	return sess, nil
}

func (s *Service) Logout(ctx context.Context, sess Session) error {
	return s.store.deleteSession(ctx, sess.UserID, sess.ID)
}

func (s *Service) CurrentUser(ctx context.Context, userID string) (User, error) {
	return s.store.userByID(ctx, userID)
}

func normalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxEmailBytes {
		return "", &ValidationError{Message: "email is not a valid address"}
	}

	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return "", &ValidationError{Message: "email is not a valid address"}
	}

	return strings.ToLower(trimmed), nil
}

func validatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < minPasswordRunes {
		return &ValidationError{Message: "password must be at least 8 characters"}
	}
	if n > maxPasswordRunes {
		return &ValidationError{Message: "password must be at most 128 characters"}
	}

	return nil
}
