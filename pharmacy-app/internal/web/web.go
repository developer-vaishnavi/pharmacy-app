// Package web routes requests by host name.
package web

import (
	"net"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/auth"
	"pharmacy-app/internal/licence"
	"pharmacy-app/internal/pharmacist"
	"pharmacy-app/internal/price"
	"pharmacy-app/internal/stock"
)

type Server struct {
	BaseDomain  string
	App, Public *pgxpool.Pool
	Auth        *auth.Handler
	StaticDir   string // built React app
	Pharmacist  *pharmacist.Handler
	Stock       *stock.Handler
	Licence     *licence.Handler
	PhotoDir    string
	Price       *price.Handler

	ShowQuantities bool
}

// Slug returns the pharmacy slug in host, or "" if there is none.
func Slug(host, base string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	s, ok := strings.CutSuffix(strings.ToLower(host), "."+base)
	if !ok || s == "app" || s == "www" || strings.Contains(s, ".") {
		return ""
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /{$}", s.home)
	mux.Handle("GET /assets/", http.FileServer(http.Dir(s.StaticDir)))
	s.Auth.Register(mux, func(r *http.Request) bool { return Slug(r.Host, s.BaseDomain) == "" })
	guard := func(fn func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		next := s.Auth.Require(fn)
		return func(w http.ResponseWriter, r *http.Request) {
			if Slug(r.Host, s.BaseDomain) != "" {
				http.NotFound(w, r)
				return
			}
			if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "use JSON", http.StatusUnsupportedMediaType)
				return
			}
			next(w, r)
		}
	}
	s.Pharmacist.Register(mux, guard)
	s.Licence.Register(mux, guard)
	s.Price.Register(mux, guard)
	mux.HandleFunc("GET /photo/{key}", s.photo)
	mux.HandleFunc("GET /public.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write([]byte(publicCSS))
	})
	s.Stock.Register(mux, guard)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	for _, p := range []*pgxpool.Pool{s.App, s.Public} {
		if err := p.Ping(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	w.Write([]byte("ok\n"))
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	slug := Slug(r.Host, s.BaseDomain)
	if slug == "" {
		http.ServeFile(w, r, filepath.Join(s.StaticDir, "index.html"))
		return
	}
	s.publicPage(w, r, slug)
}
