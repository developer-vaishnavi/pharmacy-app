// Package price manages the price list of hospital pharmacies.
package price

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pharmacy-app/internal/db"
	"pharmacy-app/internal/stock"
)

type Handler struct{ DB *pgxpool.Pool }

type Price struct {
	ID           string `json:"id"`
	Manufacturer string `json:"manufacturer"`
	Brand        string `json:"brand_name"`
	Generic      string `json:"generic_name"`
	PTR          string `json:"ptr"`
	PTC          string `json:"ptc"`
}

var money = regexp.MustCompile(`^\d{1,9}(\.\d{1,2})?$`)

func (p *Price) check() bool {
	for _, v := range []*string{&p.Manufacturer, &p.Brand, &p.Generic, &p.PTR, &p.PTC} {
		*v = strings.TrimSpace(*v)
		if *v == "" || len(*v) > 200 {
			return false
		}
	}
	return money.MatchString(p.PTR) && money.MatchString(p.PTC)
}

const rules = "needs manufacturer, brand, generic name, and PTR and PTC as amounts like 12 or 12.50"

type fn = func(http.ResponseWriter, *http.Request, string)

func (h *Handler) Register(mux *http.ServeMux, guard func(fn) http.HandlerFunc) {
	mux.HandleFunc("GET /api/v1/prices", guard(h.serve))
	mux.HandleFunc("POST /api/v1/prices", guard(h.serve))
	mux.HandleFunc("PUT /api/v1/prices/import", guard(h.serve))
	mux.HandleFunc("DELETE /api/v1/prices/{id}", guard(h.serve))
}

// parseFile needs the headings Manufacturer, Brand, Generic, PTR and PTC.
func parseFile(rows [][]string) ([]Price, error) {
	var col [5]int
	for i, word := range []string{"manufacturer", "brand", "generic", "ptr", "ptc"} {
		col[i] = slices.IndexFunc(rows[0], func(h string) bool { return strings.Contains(strings.ToLower(h), word) })
		if col[i] < 0 {
			return nil, errors.New("The first row needs the headings Manufacturer, Brand, Generic, PTR and PTC.")
		}
	}
	var out []Price
	for n, row := range rows[1:] {
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		get := func(i int) string {
			if col[i] < len(row) {
				return row[col[i]]
			}
			return ""
		}
		p := Price{Manufacturer: get(0), Brand: get(1), Generic: get(2), PTR: get(3), PTC: get(4)}
		if !p.check() {
			return nil, fmt.Errorf("Nothing was saved. Row %d %s.", n+2, rules)
		}
		out = append(out, p)
	}
	return out, nil
}

// serve applies any change for a hospital pharmacy, then returns the list.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, pharmacy string) {
	var add []Price
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	switch r.Method {
	case http.MethodPost:
		var p Price
		if json.NewDecoder(r.Body).Decode(&p) != nil || !p.check() {
			problem(w, 400, "Each entry "+rules+".")
			return
		}
		add = []Price{p}
	case http.MethodPut:
		var data []byte
		f, _, err := r.FormFile("file")
		if err == nil {
			data, err = io.ReadAll(f)
		}
		if err != nil {
			problem(w, 400, "Choose a file of up to 5 MB.")
			return
		}
		rows, err := stock.ReadTable(data)
		if err == nil {
			add, err = parseFile(rows)
		}
		if err != nil {
			problem(w, 400, err.Error())
			return
		}
	}
	list := []Price{}
	hospital := false
	err := db.WithPharmacy(r.Context(), h.DB, pharmacy, func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := tx.QueryRow(ctx, "SELECT type = 'hospital' FROM pharmacies").Scan(&hospital); err != nil || !hospital {
			return err
		}
		// Adding the same manufacturer and brand again updates it.
		for _, p := range add {
			if _, err := tx.Exec(ctx, `INSERT INTO hospital_prices (pharmacy_id, manufacturer, brand_name, generic_name, ptr, ptc)
				VALUES ($1,$2,$3,$4,$5::text::numeric,$6::text::numeric)
				ON CONFLICT (pharmacy_id, lower(manufacturer), lower(brand_name))
				DO UPDATE SET generic_name = excluded.generic_name, ptr = excluded.ptr, ptc = excluded.ptc`,
				pharmacy, p.Manufacturer, p.Brand, p.Generic, p.PTR, p.PTC); err != nil {
				return err
			}
		}
		if r.Method == http.MethodDelete {
			if _, err := tx.Exec(ctx, "DELETE FROM hospital_prices WHERE id::text = $1", r.PathValue("id")); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT id, manufacturer, brand_name, generic_name, ptr::text, ptc::text
			FROM hospital_prices ORDER BY lower(brand_name)`)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Price])
		return err
	})
	switch {
	case err != nil:
		log.Printf("price: %v", err)
		problem(w, 500, "Server error. Try again.")
	case !hospital:
		problem(w, 403, "Price lists are only for hospital pharmacies.")
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)
	}
}

func problem(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
