package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	tokenTTL      = 24 * time.Hour
	minSecretSize = 16
	minPassword   = 8
	maxPassword   = 72 // bcrypt only uses the first 72 bytes
)

// ---------------------------------------------------------------- JWT (HS256)

var (
	b64          = base64.RawURLEncoding
	jwtHeaderB64 = b64.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	errBadToken  = errors.New("invalid or expired token")
)

type tokenClaims struct {
	Sub int    `json:"sub"` // user id
	Jti string `json:"jti"` // unique token id, used to revoke the token on logout
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
}

func signToken(secret []byte, userID int, now time.Time) (string, time.Time, error) {
	expires := now.Add(tokenTTL)
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", time.Time{}, err
	}
	payload, err := json.Marshal(tokenClaims{Sub: userID, Jti: hex.EncodeToString(id), Iat: now.Unix(), Exp: expires.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	input := jwtHeaderB64 + "." + b64.EncodeToString(payload)
	return input + "." + b64.EncodeToString(hmacSHA256(secret, input)), expires, nil
}

// parseToken accepts only tokens signed with our secret and our header, so "alg": "none" is rejected.
func parseToken(secret []byte, token string, now time.Time) (tokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeaderB64 {
		return tokenClaims{}, errBadToken
	}
	sig, err := b64.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, hmacSHA256(secret, parts[0]+"."+parts[1])) {
		return tokenClaims{}, errBadToken
	}
	raw, err := b64.DecodeString(parts[1])
	if err != nil {
		return tokenClaims{}, errBadToken
	}
	var c tokenClaims
	if json.Unmarshal(raw, &c) != nil || c.Sub < 1 || c.Jti == "" || now.Unix() >= c.Exp {
		return tokenClaims{}, errBadToken
	}
	return c, nil
}

func hmacSHA256(secret []byte, msg string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// ---------------------------------------------------------------- passwords

func hashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func validatePassword(field, password string, errs fieldErrors) {
	switch n := utf8.RuneCountInString(password); {
	case password == "":
		errs[field] = "is required"
	case n < minPassword:
		errs[field] = "must be at least 8 characters"
	case len(password) > maxPassword:
		errs[field] = "must be at most 72 bytes"
	}
}

// rawStr returns the value without trimming (passwords may contain spaces).
func rawStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ---------------------------------------------------------------- middleware

type ctxKey struct{}

// session is what requireAuth stores in the request context for the handlers.
type session struct {
	UserID int
	JTI    string
	Exp    int64
}

// requireAuth lets a request through only with a valid, non-revoked
// "Authorization: Bearer <jwt>" header for an account that still exists.
func (a *app) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			unauthorized(w, "authentication required")
			return
		}
		claims, err := parseToken(a.jwtSecret, token, time.Now())
		if err != nil {
			unauthorized(w, errBadToken.Error())
			return
		}
		var exists, revoked bool
		if err := a.db.QueryRow(r.Context(),
			`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1), EXISTS (SELECT 1 FROM revoked_tokens WHERE jti = $2)`,
			claims.Sub, claims.Jti).Scan(&exists, &revoked); err != nil {
			fail(w, err)
			return
		}
		if !exists || revoked {
			unauthorized(w, errBadToken.Error())
			return
		}
		s := session{UserID: claims.Sub, JTI: claims.Jti, Exp: claims.Exp}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, s)))
	}
}

func currentSession(r *http.Request) session {
	s, _ := r.Context().Value(ctxKey{}).(session)
	return s
}

func currentUserID(r *http.Request) int { return currentSession(r).UserID }

func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="city-insights"`)
	writeError(w, http.StatusUnauthorized, msg)
}

// ---------------------------------------------------------------- handlers

type credentialsInput struct {
	Username *string `json:"username"`
	Password *string `json:"password"`
}

type authResponse struct {
	Token     string    `json:"token"`
	TokenType string    `json:"token_type"`
	ExpiresAt time.Time `json:"expires_at"`
	User      User      `json:"user"`
}

// POST /api/auth/signup
func (a *app) signup(w http.ResponseWriter, r *http.Request) {
	var in credentialsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	username, password := str(in.Username), rawStr(in.Password)
	errs := validateUsername(username)
	validatePassword("password", password, errs)
	if len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		fail(w, err)
		return
	}

	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback(ctx)

	var id int
	if err := tx.QueryRow(ctx, `INSERT INTO users (username, password_hash) VALUES ($1, $2) RETURNING id`, username, hash).Scan(&id); err != nil {
		fail(w, userWriteErr(err))
		return
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_profiles (user_id) VALUES ($1)`, id); err != nil {
		fail(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fail(w, err)
		return
	}
	a.issueToken(ctx, w, id, http.StatusCreated)
}

// POST /api/auth/login
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in credentialsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	username, password := str(in.Username), rawStr(in.Password)
	errs := fieldErrors{}
	if username == "" {
		errs["username"] = "is required"
	}
	if password == "" {
		errs["password"] = "is required"
	}
	if len(errs) > 0 {
		fail(w, unprocessable(errs))
		return
	}

	ctx := r.Context()
	var id int
	var hash string
	err := a.db.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE LOWER(username) = LOWER($1)`, username).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !checkPassword(hash, password)) {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	a.issueToken(ctx, w, id, http.StatusOK)
}

func (a *app) issueToken(ctx context.Context, w http.ResponseWriter, userID, status int) {
	user, err := a.getUser(ctx, userID)
	if err != nil {
		fail(w, err)
		return
	}
	token, expires, err := signToken(a.jwtSecret, userID, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, authResponse{Token: token, TokenType: "Bearer", ExpiresAt: expires, User: user})
}

// POST /api/auth/logout revokes the token that made the request, so it cannot be used again
// even though it has not expired yet.
func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	s := currentSession(r)
	ctx := r.Context()
	if _, err := a.db.Exec(ctx,
		`INSERT INTO revoked_tokens (jti, expires_at) VALUES ($1, to_timestamp($2)) ON CONFLICT (jti) DO NOTHING`,
		s.JTI, s.Exp); err != nil {
		fail(w, err)
		return
	}
	// Housekeeping: revoked tokens that have expired anyway no longer need a row.
	if _, err := a.db.Exec(ctx, `DELETE FROM revoked_tokens WHERE expires_at < NOW()`); err != nil {
		log.Printf("purge revoked tokens: %v", err)
	}
	w.WriteHeader(http.StatusNoContent)
}
