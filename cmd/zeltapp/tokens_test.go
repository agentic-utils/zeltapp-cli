package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// testJWT builds an unsigned JWT with the given exp; only the claims matter
// to tokenExpiry.
func testJWT(exp time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	payload := fmt.Sprintf(`{"type":"access","exp":%d}`, exp.Unix())
	return enc([]byte(`{"alg":"HS256"}`)) + "." + enc([]byte(payload)) + ".sig"
}

func TestTokenExpiry(t *testing.T) {
	want := time.Unix(1799566028, 0)
	got, err := tokenExpiry(testJWT(want))
	if err != nil || !got.Equal(want) {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
	if _, err := tokenExpiry("not-a-jwt"); err == nil {
		t.Error("expected error for non-JWT")
	}
}

func TestTokenExpired(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		token  string
		margin time.Duration
		want   bool
	}{
		{"empty", "", 0, true},
		{"past", testJWT(now.Add(-time.Second)), 0, true},
		{"future", testJWT(now.Add(time.Hour)), 0, false},
		{"inside margin", testJWT(now.Add(5 * time.Minute)), 10 * time.Minute, true},
		{"unreadable counts as live", "FAKE.ACCESS.TOKEN", 0, false},
	}
	for _, tc := range cases {
		if got := tokenExpired(tc.token, now, tc.margin); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestReportStatus(t *testing.T) {
	now := time.Now()
	prevOut, prevFmt := outWriter, flagOutput
	defer func() { outWriter, flagOutput = prevOut, prevFmt }()
	flagOutput = outputJSON

	cases := []struct {
		name      string
		sess      *session
		wantErr   error
		wantState string
	}{
		{"valid", &session{Email: fakeEmail, Token: testJWT(now.Add(-time.Minute)), RefreshToken: testJWT(now.Add(24 * time.Hour))}, nil, "valid"},
		{"refresh expired", &session{Email: fakeEmail, Token: testJWT(now.Add(-time.Hour)), RefreshToken: testJWT(now.Add(-time.Minute))}, errLoginExpired, "expired"},
		{"refresh inside margin", &session{Email: fakeEmail, RefreshToken: testJWT(now.Add(time.Minute))}, errLoginExpired, "expired"},
		{"tokens cleared", &session{Email: fakeEmail}, errNotLoggedIn, "logged out"},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		outWriter = &buf
		err := reportStatus(tc.sess, now, 10*time.Minute)
		if !errors.Is(err, tc.wantErr) {
			t.Errorf("%s: err %v, want %v", tc.name, err, tc.wantErr)
		}
		if tc.wantErr != nil && exitCodeFor(err) != 3 {
			t.Errorf("%s: exit code %d, want 3", tc.name, exitCodeFor(err))
		}
		var row map[string]any
		if err := json.Unmarshal(buf.Bytes(), &row); err != nil {
			t.Fatalf("%s: output not JSON: %q", tc.name, buf.String())
		}
		if row["state"] != tc.wantState {
			t.Errorf("%s: state %v, want %s", tc.name, row["state"], tc.wantState)
		}
		if strings.Contains(buf.String(), "sig") {
			t.Errorf("%s: status output leaks a token", tc.name)
		}
	}
}
