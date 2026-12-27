// Package stock manages a pharmacy's medicine list.
package stock

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/db"
)

type Handler struct {
	DB             *pgxpool.Pool
	ShowQuantities bool
}

type Item struct {
	ID           string `json:"id"`
	Name         string `json:"medicine_name"`
	Manufacturer string `json:"manufacturer"`
	Quantity     *int   `json:"quantity"`
	Available    bool   `json:"available"`
}

type fn = func(http.ResponseWriter, *http.Request, string)

func (h *Handler) Register(mux *http.ServeMux, guard func(fn) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/stock", guard(h.list))
	mux.HandleFunc("POST /api/v1/stock", guard(h.save))
	mux.HandleFunc("PUT /api/v1/stock/import", guard(h.importFile))
	mux.HandleFunc("PUT /api/v1/stock/{id}", guard(h.save))
	mux.HandleFunc("DELETE /api/v1/stock/{id}", guard(h.remove))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var out struct {
		ShowQuantities bool       `json:"show_quantities"`
		UpdatedAt      *time.Time `json:"updated_at"`
		Total          int        `json:"total"`
		Items          []Item     `json:"items"`
	}
	out.ShowQuantities = h.ShowQuantities
	q := r.URL.Query().Get("q")
	// strpos treats the search as plain text, so % and _ have no special meaning.
	const match = ` FROM stock_items WHERE strpos(lower(medicine_name || ' ' || manufacturer), lower($1)) > 0`
	err := db.WithPharmacy(r.Context(), h.DB, pharmacy, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), "SELECT stock_updated_at FROM pharmacies").Scan(&out.UpdatedAt); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), "SELECT count(*)"+match, q).Scan(&out.Total); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), "SELECT id, medicine_name, manufacturer, quantity, available"+
			match+" ORDER BY lower(medicine_name), id LIMIT 100", q)
		if err != nil {
			return err
		}
		out.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
		return err
	})
	if err != nil {
		finish(w, err)
		return
	}
	reply(w, 200, out)
}

// save adds an item, or edits it when the path has an id.
func (h *Handler) save(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var in Item
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		problem(w, 400, "Quantity must be a whole number.")
		return
	}
	in.Name, in.Manufacturer = strings.TrimSpace(in.Name), strings.TrimSpace(in.Manufacturer)
	switch {
	case in.Name == "" || len(in.Name) > 200:
		problem(w, 400, "Enter a medicine name of up to 200 characters.")
		return
	case len(in.Manufacturer) > 200:
		problem(w, 400, "Manufacturer must be up to 200 characters.")
		return
	case in.Quantity != nil && (*in.Quantity < 0 || *in.Quantity > 1_000_000):
		problem(w, 400, "Quantity must be between 0 and 1000000.")
		return
	}
	if in.Quantity != nil && *in.Quantity == 0 {
		in.Available = false
	}
	id := r.PathValue("id")
	finish(w, h.change(r, pharmacy, func(tx pgx.Tx) (pgconn.CommandTag, error) {
		if id == "" {
			return tx.Exec(r.Context(), `INSERT INTO stock_items (pharmacy_id, medicine_name, manufacturer, quantity, available)
				VALUES ($1,$2,$3,$4,$5)`, pharmacy, in.Name, in.Manufacturer, in.Quantity, in.Available)
		}
		return tx.Exec(r.Context(), `UPDATE stock_items SET medicine_name=$2, manufacturer=$3, quantity=$4, available=$5
			WHERE id::text=$1`, id, in.Name, in.Manufacturer, in.Quantity, in.Available)
	}))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request, pharmacy string) {
	finish(w, h.change(r, pharmacy, func(tx pgx.Tx) (pgconn.CommandTag, error) {
		return tx.Exec(r.Context(), "DELETE FROM stock_items WHERE id::text=$1", r.PathValue("id"))
	}))
}

// change runs one edit and records when stock was last updated.
func (h *Handler) change(r *http.Request, pharmacy string, f func(pgx.Tx) (pgconn.CommandTag, error)) error {
	return db.WithPharmacy(r.Context(), h.DB, pharmacy, func(tx pgx.Tx) error {
		tag, err := f(tx)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(r.Context(), "UPDATE pharmacies SET stock_updated_at = now()")
		return err
	})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}
func finish(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		problem(w, 404, "Medicine not found.")
	case errors.As(err, &pg) && pg.Code == "23505":
		problem(w, 409, "This medicine from this manufacturer is already in your list.")
	case err != nil:
		log.Printf("stock: %v", err)
		problem(w, 500, "Server error. Try again.")
	default:
		reply(w, 200, map[string]string{"message": "saved"})
	}
}
