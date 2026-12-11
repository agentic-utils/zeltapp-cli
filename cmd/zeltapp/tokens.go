package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// authError is a login problem the user fixes by running `zeltapp auth login`.
// It maps to exit code 3 like a 401/403 apiError, so scripts can tell "log in
// again" apart from other failures.
type authError struct{ msg string }

func (e *authError) Error() string { return e.msg }
func (e *authError) ExitCode() int { return 3 }

var (
	errNotLoggedIn   = &authError{"not logged in; run `zeltapp auth login`"}
	errLoginExpired  = &authError{"login expired; run `zeltapp auth login`"}
	errUnauthorized  = &authError{"unauthorized and the session could not be refreshed; run `zeltapp auth login`"}
	errNoTokenExpiry = errors.New("token has no exp claim")
)

// tokenExpiry reads the exp claim of a JWT without verifying its signature.
// It only answers "has this token run out?" locally; the server stays the
// authority on whether a token is still accepted.
func tokenExpiry(token string) (time.Time, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, errors.New("token is not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, err
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, err
	}
	if claims.Exp == 0 {
		return time.Time{}, errNoTokenExpiry
	}
	return time.Unix(claims.Exp, 0), nil
}

// tokenExpired reports whether token runs out within margin of now. A token
// whose expiry can't be read counts as not expired, so a format change on
// Zelt's side falls back to asking the server instead of locking users out.
func tokenExpired(token string, now time.Time, margin time.Duration) bool {
	if token == "" {
		return true
	}
	exp, err := tokenExpiry(token)
	if err != nil {
		return false
	}
	return !now.Add(margin).Before(exp)
}
