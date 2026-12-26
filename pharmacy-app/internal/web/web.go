// Package web routes requests by host name.
package web

import (
	"errors"
	"html/template"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/auth"
)

type Server struct {
	BaseDomain  string
	App, Public *pgxpool.Pool
	Auth        *auth.Handler
}

var page = template.Must(template.New("p").Parse(`<!doctype html>
<meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>{{.Name}}</title><h1>{{.Name}}</h1><p>{{.Address}}</p>`))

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
	s.Auth.Register(mux, func(r *http.Request) bool { return Slug(r.Host, s.BaseDomain) == "" })
	return mux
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
		w.Write([]byte("Login API is ready; screens come next\n"))
		return
	}
	var d struct{ Name, Address string }
	err := s.Public.QueryRow(r.Context(),
		"SELECT name, licensed_address FROM public_pharmacies WHERE slug = $1", slug).
		Scan(&d.Name, &d.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("public page: %v", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, d); err != nil {
		log.Printf("render: %v", err)
	}
}
