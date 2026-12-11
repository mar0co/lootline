package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func sessionFrom(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	t.Fatalf("no session cookie in %v", rec.Result().Header)
	return nil
}

func TestRegisterLoginLogout(t *testing.T) {
	f := newShopFixture(t)
	creds := map[string]string{"email": "Ana@Example.com", "password": "correct horse"}

	rec := f.do(t, "POST", "/api/auth/register", creds, nil)
	if rec.Code != 201 {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	c := sessionFrom(t, rec)
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
		t.Fatalf("session cookie must be HttpOnly and SameSite=Lax: %+v", c)
	}
	var hash string
	f.pool.QueryRow(t.Context(), `SELECT password_hash FROM users`).Scan(&hash)
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("password not hashed with argon2id: %q", hash)
	}
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE token_hash = $1`, []byte(c.Value)); n != 0 {
		t.Fatal("the raw session token must not be stored, only its hash")
	}

	if me := decode[User](t, f.do(t, "GET", "/api/auth/me", nil, c)); me.Email != "ana@example.com" {
		t.Fatalf("me: %+v", me)
	}
	if rec := f.do(t, "POST", "/api/auth/logout", nil, c); rec.Code != 204 {
		t.Fatalf("logout: %d", rec.Code)
	}
	// The old cookie is useless now: the session was deleted on the server.
	if rec := f.do(t, "GET", "/api/auth/me", nil, c); rec.Code != 401 {
		t.Fatalf("old session still works after logout: %d", rec.Code)
	}

	rec = f.do(t, "POST", "/api/auth/login", map[string]string{"email": " ANA@example.com ", "password": "correct horse"}, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(t, "GET", "/api/auth/me", nil, sessionFrom(t, rec)); rec.Code != 200 {
		t.Fatalf("me after login: %d", rec.Code)
	}
}

func TestRegisterValidation(t *testing.T) {
	f := newShopFixture(t)
	cases := []struct {
		email, password, code string
		status                int
	}{
		{"not-an-email", "long enough", "invalid_email", 400},
		{"a@b", "long enough", "invalid_email", 400},
		{"ana@example.com", "short", "weak_password", 400},
		{"ana@example.com", "long enough", "", 201},
		{"ANA@example.com", "another one", "email_taken", 409}, // case-insensitive
	}
	for _, c := range cases {
		rec := f.do(t, "POST", "/api/auth/register", map[string]string{"email": c.email, "password": c.password}, nil)
		if rec.Code != c.status || (c.code != "" && errorCode(t, rec) != c.code) {
			t.Errorf("%s/%s: got %d %s", c.email, c.password, rec.Code, rec.Body)
		}
	}
}

func TestLoginFailuresAreGenericAndRateLimited(t *testing.T) {
	f := newShopFixture(t)
	f.do(t, "POST", "/api/auth/register", map[string]string{"email": "ana@example.com", "password": "correct horse"}, nil)

	wrong := f.do(t, "POST", "/api/auth/login", map[string]string{"email": "ana@example.com", "password": "nope nope"}, nil)
	unknown := f.do(t, "POST", "/api/auth/login", map[string]string{"email": "who@example.com", "password": "nope nope"}, nil)
	if wrong.Code != 401 || unknown.Code != 401 || wrong.Body.String() != unknown.Body.String() {
		t.Fatalf("wrong password and unknown email must look identical: %s vs %s", wrong.Body, unknown.Body)
	}

	for range 9 { // 10 attempts in total on this account
		f.do(t, "POST", "/api/auth/login", map[string]string{"email": "ana@example.com", "password": "guess"}, nil)
	}
	rec := f.do(t, "POST", "/api/auth/login", map[string]string{"email": "ana@example.com", "password": "correct horse"}, nil)
	if rec.Code != 429 {
		t.Fatalf("11th attempt should be rate limited even with the right password, got %d", rec.Code)
	}
}

func TestLimiterWindowSlides(t *testing.T) {
	l := newLimiter(2, time.Minute)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	if !l.allow("k") || !l.allow("k") || l.allow("k") {
		t.Fatal("expected 2 allowed, then blocked")
	}
	now = now.Add(61 * time.Second)
	if !l.allow("k") {
		t.Fatal("should be allowed again after the window")
	}
}

func TestCrossSiteWritesAreBlocked(t *testing.T) {
	f := newShopFixture(t)
	req := httptest.NewRequest("POST", "/api/auth/logout", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	f.server.routes().ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}
