package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/google/uuid"
	"time"
)

type Auth struct {
	Users    repository.Users
	Sessions repository.Sessions
	TTL      time.Duration
}

func (a Auth) Login(ctx context.Context, email, password string) (domain.User, domain.Session, error) {
	u, e := a.Users.FindByEmail(ctx, email)
	if e != nil {
		return u, domain.Session{}, e
	}
	if !u.Active || !equal(password, u.PasswordHash) {
		return u, domain.Session{}, fmt.Errorf("%w: credentials", domain.ErrForbidden)
	}
	raw := uuid.NewString() + uuid.NewString()
	h := hash(raw)
	s := domain.Session{ID: uuid.NewString(), UserID: u.ID, TokenHash: h, ExpiresAt: ptr(time.Now().Add(a.TTL))}
	if e = a.Sessions.Save(ctx, s); e != nil {
		return u, domain.Session{}, e
	}
	s.TokenHash = raw
	return u, s, nil
}
// Logout synchronously revokes the session and returns only after the
// revocation has been committed to the store. A success means the token is no
// longer usable; any failure (context cancellation, store error, missing
// session) is surfaced so the caller never reports success without a real
// revocation. Revoke is idempotent, so a client may safely retry logout after
// a network interruption: a second attempt on an already-revoked session still
// succeeds because the credential is (and remains) invalid.
func (a Auth) Logout(ctx context.Context, s domain.Session) error {
	return a.Sessions.Revoke(ctx, s.ID)
}
func equal(input, stored string) bool {
	return subtle.ConstantTimeCompare([]byte(hash(input)), []byte(stored)) == 1
}
func hash(v string) string         { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func PasswordHash(v string) string { return hash(v) }
func ptr(t time.Time) *time.Time   { return &t }
