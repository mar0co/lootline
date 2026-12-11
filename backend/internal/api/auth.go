package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"lootline/internal/platform/httpx"
	"lootline/internal/platform/password"
)

// How login works:
//
//  1. The password is checked against an argon2id hash (never stored as is).
//  2. We create a random 256-bit session token, store its SHA-256 in the
//     sessions table, and give the browser the token in a cookie that is
//     HttpOnly (JavaScript cannot read it, so XSS cannot steal it) and
//     SameSite=Lax (other sites cannot make the browser send it with a POST).
//  3. Every request looks the token's hash up. Logging out deletes the row, so
//     the session is really gone, unlike a JWT that stays valid until expiry.

const (
	sessionCookie = "lootline_session"
	sessionTTL    = 30 * 24 * time.Hour
	minPassword   = 8
	maxPassword   = 128
)

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// A hash of a random password, checked when the email is unknown so a failed
// login takes the same time whether or not the account exists.
var dummyHash = password.Hash("not-a-real-password")

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.registerLimit.allow("ip:" + clientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many sign-ups from your network. Try again later.")
		return
	}
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	email, err := normalizeEmail(c.Email)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	}
	if n := utf8.RuneCountInString(c.Password); n < minPassword || n > maxPassword {
		httpx.WriteError(w, http.StatusBadRequest, "weak_password", "Use a password of 8 to 128 characters.")
		return
	}

	var u User
	err = s.db.QueryRow(r.Context(),
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email`,
		email, password.Hash(c.Password)).Scan(&u.ID, &u.Email)
	if isUniqueViolation(err) {
		httpx.WriteError(w, http.StatusConflict, "email_taken", "An account with this email already exists. Log in instead.")
		return
	}
	if err != nil {
		s.serverError(w, "register", err)
		return
	}
	if err := s.startSession(r.Context(), w, r, u.ID); err != nil {
		s.serverError(w, "register: session", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, u)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.DecodeJSON(w, r, &c); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(c.Email))
	// Two limits: per account (stops guessing one person's password from many
	// IPs) and per IP (stops one machine trying many accounts).
	emailKey, ipKey := "email:"+email, "ip:"+clientIP(r)
	if !s.loginLimit.allow(emailKey) || !s.loginIPLimit.allow(ipKey) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many login attempts. Wait a few minutes and try again.")
		return
	}

	var u User
	var hash string
	err := s.db.QueryRow(r.Context(),
		`SELECT id, email, password_hash FROM users WHERE lower(email) = $1`, email).Scan(&u.ID, &u.Email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		password.Verify(c.Password, dummyHash) // same work as a real check
		hash = ""
	} else if err != nil {
		s.serverError(w, "login", err)
		return
	}
	if ok, _ := password.Verify(c.Password, hash); hash == "" || !ok {
		// Same message whether the email exists or not: no account probing.
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	s.loginLimit.reset(emailKey)
	if err := s.startSession(r.Context(), w, r, u.ID); err != nil {
		s.serverError(w, "login: session", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if _, err := s.db.Exec(r.Context(), `DELETE FROM sessions WHERE token_hash = $1`, hashToken(c.Value)); err != nil {
			s.serverError(w, "logout", err)
			return
		}
	}
	http.SetCookie(w, s.cookie(r, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u User) {
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (s *Server) startSession(ctx context.Context, w http.ResponseWriter, r *http.Request, userID int64) error {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := s.db.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))`,
		hashToken(token), userID, sessionTTL.Seconds()); err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(r, token, int(sessionTTL.Seconds())))
	return nil
}

func (s *Server) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Secure when the visitor is on HTTPS (Cloudflare -> Caddy tells us via
		// X-Forwarded-Proto); plain http://localhost keeps working in development.
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// currentUser returns the logged-in user, or ok=false.
func (s *Server) currentUser(r *http.Request) (u User, ok bool, err error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return User{}, false, nil
	}
	err = s.db.QueryRow(r.Context(), `
		SELECT u.id, u.email FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hashToken(c.Value)).Scan(&u.ID, &u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false, nil
	}
	return u, err == nil, err
}

// authed wraps handlers that need a logged-in user.
func (s *Server) authed(h func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok, err := s.currentUser(r)
		if err != nil {
			s.serverError(w, "session lookup", err)
			return
		}
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Log in to continue.")
			return
		}
		h(w, r, u)
	}
}

// sameOrigin blocks state-changing requests sent from other websites (CSRF).
// SameSite=Lax already keeps our cookie off cross-site POSTs; this is a second,
// independent check: browsers always send Origin on cross-site POSTs.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host {
					httpx.WriteError(w, http.StatusForbidden, "cross_origin", "cross-site request blocked")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP is the visitor's address. Caddy sets X-Real-IP from the real client
// (it trusts Cloudflare's header only from the tunnel); the API port itself is
// never exposed to the internet, so the header cannot be forged from outside.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func normalizeEmail(raw string) (string, error) {
	e := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(e)
	if err != nil || addr.Address != e || len(e) > 254 || !strings.Contains(e[strings.LastIndex(e, "@"):], ".") {
		return "", errors.New("invalid email")
	}
	return strings.ToLower(e), nil
}

func (s *Server) serverError(w http.ResponseWriter, where string, err error) {
	s.log.Error(where, "err", err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Please try again.")
}
