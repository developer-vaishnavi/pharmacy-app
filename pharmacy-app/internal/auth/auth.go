// Package auth handles signup, password login, OTP login and sessions.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	"pharmacy-app/internal/db"
)

type Handler struct {
	DB           *pgxpool.Pool
	LogOTP       bool // development only: print codes to the log
	SecureCookie bool // true when served over HTTPS

	mu   sync.Mutex
	hits map[string][]time.Time
}

var phoneRe = regexp.MustCompile(`^[6-9][0-9]{9}$`)

func (h *Handler) Register(mux *http.ServeMux, allowed func(*http.Request) bool) {
	for pattern, fn := range map[string]http.HandlerFunc{
		"POST /api/v1/auth/signup":      h.signup,
		"POST /api/v1/auth/login":       h.login,
		"POST /api/v1/auth/otp/request": h.otpRequest,
		"POST /api/v1/auth/otp/verify":  h.otpVerify,
		"POST /api/v1/auth/logout":      h.logout,
		"GET /api/v1/me":                h.me,
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			// Never serve the API on pharmacy subdomains.
			if !allowed(r) {
				http.NotFound(w, r)
				return
			}
			// Requiring JSON blocks cross-site form posts.
			if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
				fail(w, 415, "use Content-Type: application/json")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			fn(w, r)
		})
	}
}

type input struct {
	Slug          string `json:"slug"`
	Type          string `json:"type"`
	Name          string `json:"name"`
	Address       string `json:"address"`
	HolderName    string `json:"holder_name"`
	HolderAddress string `json:"holder_address"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Password      string `json:"password"`
	Code          string `json:"code"`
}

func read(w http.ResponseWriter, r *http.Request) (in input, ok bool) {
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, 400, "invalid JSON")
		return in, false
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	return in, true
}

func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	in, ok := read(w, r)
	if !ok {
		return
	}
	if msg := signupProblem(in); msg != "" {
		fail(w, 400, msg)
		return
	}
	var id string
	err := h.DB.QueryRow(r.Context(), "SELECT auth_signup($1,$2,$3,$4,$5,$6,$7,$8,$9)",
		in.Slug, in.Type, in.Name, in.Address, in.HolderName, in.HolderAddress,
		in.Email, in.Phone, hashPassword(in.Password)).Scan(&id)
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &pg) && pg.Code == "23505":
		msg := map[string]string{
			"pharmacies_slug_key": "This web address name is taken. Choose another.",
			"users_email_key":     "This email already has an account. Log in instead.",
			"users_phone_key":     "This mobile number already has an account. Log in instead.",
		}[pg.ConstraintName]
		fail(w, 409, msg)
	case err != nil:
		serverError(w, err)
	default:
		h.startSession(w, r, id)
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	in, ok := read(w, r)
	if !ok {
		return
	}
	if !h.allow("pw:"+in.Email, 10) {
		fail(w, 429, "too many attempts, try again later")
		return
	}
	var id, hash string
	err := h.DB.QueryRow(r.Context(), "SELECT id, hash FROM auth_by_email($1)", in.Email).Scan(&id, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, err)
		return
	}
	if !checkPassword(hash, in.Password) {
		fail(w, 401, "Email or password is wrong. Check both, or use Mobile OTP.")
		return
	}
	h.startSession(w, r, id)
}

func (h *Handler) otpRequest(w http.ResponseWriter, r *http.Request) {
	in, ok := read(w, r)
	if !ok {
		return
	}
	if !h.LogOTP {
		fail(w, 503, "SMS is not set up yet")
		return
	}
	if !phoneRe.MatchString(in.Phone) {
		fail(w, 400, "Mobile number must be 10 digits starting with 6, 7, 8 or 9, without +91 or spaces.")
		return
	}
	if !h.allow("otp:"+in.Phone, 5) {
		fail(w, 429, "Too many code requests for this number. Wait 15 minutes and try again.")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		serverError(w, err)
		return
	}
	code := fmt.Sprintf("%06d", n.Int64())
	if _, err := h.DB.Exec(r.Context(), "SELECT auth_save_otp($1,$2)", in.Phone, digest(code)); err != nil {
		serverError(w, err)
		return
	}
	log.Printf("DEV ONLY OTP for %s: %s", in.Phone, code)
	// Same reply whether or not the number is registered.
	reply(w, 200, map[string]string{"message": "if the number is registered, a code was sent"})
}

func (h *Handler) otpVerify(w http.ResponseWriter, r *http.Request) {
	in, ok := read(w, r)
	if !ok {
		return
	}
	var id *string
	err := h.DB.QueryRow(r.Context(), "SELECT auth_check_otp($1,$2)", in.Phone, digest(in.Code)).Scan(&id)
	if err != nil {
		serverError(w, err)
		return
	}
	if id == nil {
		fail(w, 401, "The code is wrong, used or expired. Request a new code.")
		return
	}
	h.startSession(w, r, *id)
}

func (h *Handler) startSession(w http.ResponseWriter, r *http.Request, userID string) {
	token := random(32)
	value := base64.RawURLEncoding.EncodeToString(token)
	if _, err := h.DB.Exec(r.Context(), "SELECT auth_new_session($1,$2)", digest(value), userID); err != nil {
		serverError(w, err)
		return
	}
	h.cookie(w, value, 12*60*60)
	reply(w, 200, map[string]string{"message": "logged in"})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("session"); err == nil {
		if _, err := h.DB.Exec(r.Context(), "SELECT auth_logout($1)", digest(c.Value)); err != nil {
			serverError(w, err)
			return
		}
	}
	h.cookie(w, "", -1)
	reply(w, 200, map[string]string{"message": "logged out"})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie("session")
	if err != nil {
		fail(w, 401, "not logged in")
		return
	}
	var pharmacy *string
	if err := h.DB.QueryRow(r.Context(), "SELECT auth_session($1)", digest(c.Value)).Scan(&pharmacy); err != nil {
		serverError(w, err)
		return
	}
	if pharmacy == nil {
		fail(w, 401, "not logged in")
		return
	}
	var slug, name, status, kind string
	err = db.WithPharmacy(r.Context(), h.DB, *pharmacy, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT slug, name, status, type FROM pharmacies").Scan(&slug, &name, &status, &kind)
	})
	if err != nil {
		serverError(w, err)
		return
	}
	reply(w, 200, map[string]string{"slug": slug, "name": name, "status": status, "type": kind})
}

func (h *Handler) cookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookie, SameSite: http.SameSiteStrictMode})
}

// allow permits max calls per key in 15 minutes. It is per server process.
func (h *Handler) allow(key string, max int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hits == nil {
		h.hits = map[string][]time.Time{}
	}
	var recent []time.Time
	for _, t := range h.hits[key] {
		if time.Since(t) < 15*time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= max {
		return false
	}
	h.hits[key] = append(recent, time.Now())
	return true
}

func hashPassword(pw string) string {
	salt := random(16)
	key := argon2.IDKey([]byte(pw), salt, 2, 19*1024, 1, 32)
	return base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func checkPassword(stored, pw string) bool {
	s, k, _ := strings.Cut(stored, "$")
	salt, _ := base64.RawStdEncoding.DecodeString(s)
	want, _ := base64.RawStdEncoding.DecodeString(k)
	got := argon2.IDKey([]byte(pw), salt, 2, 19*1024, 1, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func random(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func digest(s string) []byte { d := sha256.Sum256([]byte(s)); return d[:] }

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("auth: %v", err)
	fail(w, 500, "server error")
}
