// Package pharmacist manages pharmacists, their consent and photos.
package pharmacist

import (
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/db"
)

// ConsentVersion must change whenever the consent wording on screen changes.
const ConsentVersion = "v1"

type Handler struct {
	DB  *pgxpool.Pool
	Dir string // where photos are stored
}

type Pharmacist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Number   string `json:"registration_number"`
	Consent  bool   `json:"consent"`
	HasPhoto bool   `json:"has_photo"`
}

type fn = func(http.ResponseWriter, *http.Request, string)

func (h *Handler) Register(mux *http.ServeMux, guard func(fn) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/pharmacists", guard(h.list))
	mux.HandleFunc("POST /api/v1/pharmacists", guard(h.add))
	mux.HandleFunc("DELETE /api/v1/pharmacists/{id}", guard(h.remove))
	mux.HandleFunc("POST /api/v1/pharmacists/{id}/consent", guard(h.consent))
	mux.HandleFunc("PUT /api/v1/pharmacists/{id}/photo", guard(h.upload))
	mux.HandleFunc("GET /api/v1/pharmacists/{id}/photo", guard(h.photo))
}

func (h *Handler) tx(r *http.Request, pharmacy string, f func(pgx.Tx) error) error {
	return db.WithPharmacy(r.Context(), h.DB, pharmacy, f)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, pharmacy string) {
	out := []Pharmacist{}
	err := h.tx(r, pharmacy, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT id, name, registration_number,
			consent_at IS NOT NULL AND consent_withdrawn_at IS NULL, photo_key IS NOT NULL
			FROM pharmacists ORDER BY created_at`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Pharmacist])
		return err
	})
	if err != nil {
		failed(w, err)
		return
	}
	reply(w, 200, out)
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var in Pharmacist
	if json.NewDecoder(r.Body).Decode(&in) != nil ||
		strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Number) == "" {
		problem(w, 400, "Enter both the pharmacist's name and registration number.")
		return
	}
	var id string
	err := h.tx(r, pharmacy, func(tx pgx.Tx) error {
		// Row security limits the duplicate check to this pharmacy.
		return tx.QueryRow(r.Context(), `INSERT INTO pharmacists (pharmacy_id, name, registration_number)
			SELECT $1::uuid, $2::text, $3::text WHERE NOT EXISTS
			(SELECT 1 FROM pharmacists WHERE lower(registration_number) = lower($3::text))
			RETURNING id`,
			pharmacy, strings.TrimSpace(in.Name), strings.TrimSpace(in.Number)).Scan(&id)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		problem(w, 409, "A pharmacist with this registration number is already added.")
	case err != nil:
		failed(w, err)
	default:
		reply(w, 201, map[string]string{"id": id})
	}
}

func (h *Handler) consent(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var in struct {
		Given bool `json:"given"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		problem(w, 400, "Invalid request.")
		return
	}
	sql, args := "UPDATE pharmacists SET consent_withdrawn_at = now() WHERE id::text = $1", []any{r.PathValue("id")}
	if in.Given {
		sql = `UPDATE pharmacists SET consent_at = now(), consent_withdrawn_at = NULL,
			consent_version = $2 WHERE id::text = $1`
		args = append(args, ConsentVersion)
	}
	done(w, h.tx(r, pharmacy, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), sql, args...)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		return err
	}))
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request, pharmacy string) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		problem(w, 413, "Photo must be 2 MB or smaller.")
		return
	}
	cfg, kind, err := image.DecodeConfig(strings.NewReader(string(data)))
	if err != nil || (kind != "jpeg" && kind != "png") || cfg.Width > 4000 || cfg.Height > 4000 {
		problem(w, 400, "Photo must be a JPG or PNG, at most 4000 x 4000 pixels.")
		return
	}
	img, _, err := image.Decode(strings.NewReader(string(data)))
	if err != nil {
		problem(w, 400, "This photo file is damaged. Choose another.")
		return
	}
	// The row lookup is limited to this pharmacy, so others get "not found".
	var key string
	err = h.tx(r, pharmacy, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT id FROM pharmacists WHERE id::text = $1",
			r.PathValue("id")).Scan(&key)
	})
	if err != nil {
		done(w, err)
		return
	}
	// Re-encoding drops metadata such as GPS location.
	f, err := os.Create(filepath.Join(h.Dir, key+".jpg"))
	if err != nil {
		failed(w, err)
		return
	}
	err = errors.Join(jpeg.Encode(f, img, &jpeg.Options{Quality: 85}), f.Close())
	if err != nil {
		failed(w, err)
		return
	}
	done(w, h.tx(r, pharmacy, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), "UPDATE pharmacists SET photo_key = $1 WHERE id::text = $2", key+".jpg", key)
		return err
	}))
}

func (h *Handler) photo(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var key string
	err := h.tx(r, pharmacy, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT photo_key FROM pharmacists WHERE id::text = $1 AND photo_key IS NOT NULL",
			r.PathValue("id")).Scan(&key)
	})
	if err != nil {
		done(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(h.Dir, key))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var key *string
	err := h.tx(r, pharmacy, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "DELETE FROM pharmacists WHERE id::text = $1 RETURNING photo_key",
			r.PathValue("id")).Scan(&key)
	})
	if err == nil && key != nil {
		if e := os.Remove(filepath.Join(h.Dir, *key)); e != nil {
			log.Printf("remove photo: %v", e)
		}
	}
	done(w, err)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}
func failed(w http.ResponseWriter, err error) {
	log.Printf("pharmacist: %v", err)
	problem(w, 500, "Server error. Try again.")
}
func done(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		problem(w, 404, "Pharmacist not found.")
	case err != nil:
		failed(w, err)
	default:
		reply(w, 200, map[string]string{"message": "saved"})
	}
}
