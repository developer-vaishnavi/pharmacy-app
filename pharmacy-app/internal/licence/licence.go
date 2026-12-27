// Package licence manages a pharmacy's drug licence numbers.
package licence

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/db"
)

type Handler struct{ DB *pgxpool.Pool }

type Licence struct {
	ID     string `json:"id"`
	Form   string `json:"form_type"`
	Number string `json:"licence_number"`
}

type fn = func(http.ResponseWriter, *http.Request, string)

func (h *Handler) Register(mux *http.ServeMux, guard func(fn) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/licences", guard(h.serve))
	mux.HandleFunc("POST /api/v1/licences", guard(h.serve))
	mux.HandleFunc("DELETE /api/v1/licences/{id}", guard(h.serve))
}

// serve applies any change, then returns the current list.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var in Licence
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if json.NewDecoder(r.Body).Decode(&in) != nil || strings.TrimSpace(in.Form) == "" || strings.TrimSpace(in.Number) == "" {
			http.Error(w, `{"error":"Enter both the form type and licence number."}`, http.StatusBadRequest)
			return
		}
	}
	list := []Licence{}
	err := db.WithPharmacy(r.Context(), h.DB, pharmacy, func(tx pgx.Tx) (err error) {
		switch r.Method {
		case http.MethodPost:
			_, err = tx.Exec(r.Context(), `INSERT INTO licences (pharmacy_id, form_type, licence_number)
				SELECT $1::uuid, $2::text, $3::text WHERE NOT EXISTS
				(SELECT 1 FROM licences WHERE form_type = $2::text AND licence_number = $3::text)`,
				pharmacy, strings.TrimSpace(in.Form), strings.TrimSpace(in.Number))
		case http.MethodDelete:
			_, err = tx.Exec(r.Context(), "DELETE FROM licences WHERE id::text = $1", r.PathValue("id"))
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), "SELECT id, form_type, licence_number FROM licences ORDER BY created_at")
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Licence])
		return err
	})
	if err != nil {
		log.Printf("licence: %v", err)
		http.Error(w, `{"error":"Server error. Try again."}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}
