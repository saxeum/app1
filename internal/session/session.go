// Package session is the server-side session store: a random token in a
// HttpOnly cookie, and the hash of it here. The token itself is never stored, so
// a database read cannot be replayed as a cookie.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNoSession is returned for a missing, expired or revoked token. The
// transport turns it into 401; nothing above needs to know which.
var ErrNoSession = errors.New("no session")

// CookieName is the cookie the token travels in. It is the only name the
// browser and the server both have to agree on.
const CookieName = "session"

// User is who the session belongs to.
type User struct {
	ID    int64
	Email string
}

type Store struct {
	db  *pgxpool.Pool
	ttl time.Duration
}

func NewStore(db *pgxpool.Pool, ttl time.Duration) *Store {
	return &Store{db: db, ttl: ttl}
}

// TTL is how long a session lasts from creation.
func (s *Store) TTL() time.Duration { return s.ttl }

// Create records a user (upserting by subject) and a fresh session, and returns
// the token for the cookie. Only the hash is stored.
func (s *Store) Create(ctx context.Context, sub, email string) (string, User, error) {
	var user User
	err := s.db.QueryRow(ctx, `
		INSERT INTO users (subject, email) VALUES ($1, $2)
		ON CONFLICT (subject) DO UPDATE SET email = EXCLUDED.email
		RETURNING id, email`, sub, email).Scan(&user.ID, &user.Email)
	if err != nil {
		return "", User{}, fmt.Errorf("upsert user: %w", err)
	}

	token := newToken()
	if _, err := s.db.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires)
		VALUES ($1, $2, now() + make_interval(secs => $3))`,
		hash(token), user.ID, int64(s.ttl.Seconds())); err != nil {
		return "", User{}, fmt.Errorf("insert session: %w", err)
	}
	return token, user, nil
}

// Lookup resolves a token to its user, or ErrNoSession.
func (s *Store) Lookup(ctx context.Context, token string) (User, error) {
	var user User
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.email
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires > now()`, hash(token)).Scan(&user.ID, &user.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("lookup session: %w", err)
	}
	return user, nil
}

// Revoke deletes one session. Deleting one that is gone is not an error: sign
// out is idempotent.
func (s *Store) Revoke(ctx context.Context, token string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hash(token)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand failing is not a recoverable condition for a login.
		panic("session: no randomness: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
