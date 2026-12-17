package main

import (
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	secret := []byte("test-secret-long-enough-1234")
	now := time.Now()
	tok, _, err := signToken(secret, 7, now)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := parseToken(secret, tok, now); err != nil || c.Sub != 7 {
		t.Fatalf("valid token rejected: %v %+v", err, c)
	}
	if _, err := parseToken([]byte("another-secret-value-here"), tok, now); err == nil {
		t.Error("token signed with another secret must be rejected")
	}
	if _, err := parseToken(secret, tok, now.Add(tokenTTL+time.Minute)); err == nil {
		t.Error("expired token must be rejected")
	}
	if _, err := parseToken(secret, "garbage", now); err == nil {
		t.Error("malformed token must be rejected")
	}
}

func TestEveryTokenHasItsOwnID(t *testing.T) {
	secret := []byte("test-secret-long-enough-1234")
	now := time.Now()
	a, _, _ := signToken(secret, 7, now)
	b, _, _ := signToken(secret, 7, now)
	ca, _ := parseToken(secret, a, now)
	cb, _ := parseToken(secret, b, now)
	if ca.Jti == "" || ca.Jti == cb.Jti {
		t.Errorf("jti must be set and unique per token (needed to revoke on logout): %q %q", ca.Jti, cb.Jti)
	}
}

func TestTokenTamperingRejected(t *testing.T) {
	secret := []byte("test-secret-long-enough-1234")
	now := time.Now()
	tok, _, _ := signToken(secret, 7, now)
	parts := strings.Split(tok, ".")

	forged, _, _ := signToken(secret, 8, now) // a payload for another user...
	forgedParts := strings.Split(forged, ".")
	swapped := parts[0] + "." + forgedParts[1] + "." + parts[2] // ...with the original signature
	if _, err := parseToken(secret, swapped, now); err == nil {
		t.Error("payload change must invalidate the signature")
	}

	noneAlg := strings.Replace(tok, parts[0], "eyJhbGciOiJub25lIn0", 1) // {"alg":"none"}
	if _, err := parseToken(secret, noneAlg, now); err == nil {
		t.Error("alg none must be rejected")
	}
}

func TestPasswordAndUsernameValidation(t *testing.T) {
	errs := fieldErrors{}
	validatePassword("password", "short", errs)
	if errs["password"] == "" {
		t.Error("password shorter than 8 characters must be rejected")
	}
	errs = fieldErrors{}
	validatePassword("password", "good-password", errs)
	if len(errs) != 0 {
		t.Errorf("valid password rejected: %v", errs)
	}
	errs = fieldErrors{}
	validatePassword("password", strings.Repeat("a", 73), errs)
	if errs["password"] == "" {
		t.Error("password longer than 72 bytes must be rejected")
	}
	for _, bad := range []string{"", "ab", "has space", "way_too_long_" + strings.Repeat("x", 30)} {
		if len(validateUsername(bad)) == 0 {
			t.Errorf("username %q must be rejected", bad)
		}
	}
	if len(validateUsername("alex_01")) != 0 {
		t.Error("valid username rejected")
	}
}

func TestPasswordHashing(t *testing.T) {
	h, err := hashPassword("Passw0rd-test")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword(h, "Passw0rd-test") || checkPassword(h, "password123") {
		t.Error("bcrypt check failed")
	}
}
