package stock

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"pharmacy-app/internal/db"
)

type columns struct{ name, manufacturer, quantity, available int } // -1 means not used

// parseRows turns file rows (after the header) into items and row errors.
func parseRows(rows [][]string, c columns) (items []Item, problems []string) {
	seen := map[string]bool{}
	for n, row := range rows {
		get := func(i int) string {
			if i < 0 || i >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[i])
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		bad := func(msg string) { problems = append(problems, fmt.Sprintf("Row %d: %s", n+2, msg)) }
		it := Item{Name: get(c.name), Manufacturer: get(c.manufacturer), Available: true}
		if it.Name == "" || len(it.Name) > 200 || len(it.Manufacturer) > 200 {
			bad("medicine name is missing, or a value is longer than 200 characters")
			continue
		}
		if strings.Trim(it.Name, "0123456789. ") == "" {
			bad("medicine name is only a number; check the column you chose")
			continue
		}
		if q := get(c.quantity); q != "" {
			f, err := strconv.ParseFloat(q, 64)
			if err != nil || f != math.Trunc(f) || f < 0 || f > 1_000_000 {
				bad("quantity must be a whole number from 0 to 1000000")
				continue
			}
			v := int(f)
			it.Quantity, it.Available = &v, v > 0
		}
		switch strings.ToLower(get(c.available)) {
		case "":
		case "yes", "y", "in stock", "available", "true", "1":
			it.Available = it.Quantity == nil || *it.Quantity > 0
		case "no", "n", "out of stock", "unavailable", "false", "0":
			it.Available = false
		default:
			bad("availability must be yes or no")
			continue
		}
		key := strings.ToLower(it.Name + "\x00" + it.Manufacturer)
		if seen[key] {
			bad("same medicine and manufacturer appears earlier in the file")
			continue
		}
		seen[key] = true
		items = append(items, it)
	}
	return items, problems
}

func guess(headers []string, words ...string) int {
	for _, w := range words {
		if i := slices.IndexFunc(headers, func(h string) bool { return strings.Contains(strings.ToLower(h), w) }); i >= 0 {
			return i
		}
	}
	return -1
}

// importFile previews a file, and saves it only when commit=true. The file is not stored.
func (h *Handler) importFile(w http.ResponseWriter, r *http.Request, pharmacy string) {
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	f, _, err := r.FormFile("file")
	if err != nil {
		problem(w, 400, "Choose a file of up to 5 MB.")
		return
	}
	data, err := io.ReadAll(f)
	if err != nil {
		problem(w, 400, errFile.Error())
		return
	}
	rows, err := ReadTable(data)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	headers := rows[0]
	col := func(field string, words ...string) int {
		v := r.FormValue(field)
		if v == "" {
			return guess(headers, words...)
		}
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(headers) {
			return i
		}
		return -1
	}
	c := columns{
		name:         col("name", "medicine", "item", "product", "name"),
		manufacturer: col("manufacturer", "manufacturer", "company", "mfg name", "mfr"),
		quantity:     col("quantity", "qty", "quantity", "closing stock"),
		available:    col("available", "availab"),
	}
	used := map[int]bool{}
	for _, i := range []int{c.name, c.manufacturer, c.quantity, c.available} {
		if i >= 0 && used[i] {
			problem(w, 400, "One file column is chosen for two fields. Choose a different column for each.")
			return
		}
		used[i] = true
	}
	var items []Item
	var problems []string
	if c.name >= 0 {
		items, problems = parseRows(rows[1:], c)
	}
	replace := r.FormValue("replace") == "true"
	saved := false
	if r.FormValue("commit") == "true" {
		if len(items) == 0 || (replace && len(problems) > 0) {
			problem(w, 400, "Nothing was changed. Fix the row errors first, or turn off replace.")
			return
		}
		err := db.WithPharmacy(r.Context(), h.DB, pharmacy, func(tx pgx.Tx) error {
			batch := &pgx.Batch{}
			if replace {
				batch.Queue("DELETE FROM stock_items")
			}
			for _, it := range items {
				// An empty quantity keeps the quantity already saved.
				batch.Queue(`INSERT INTO stock_items (pharmacy_id, medicine_name, manufacturer, quantity, available)
					VALUES ($1,$2,$3,$4,$5)
					ON CONFLICT (pharmacy_id, lower(medicine_name), lower(manufacturer))
					DO UPDATE SET quantity = coalesce(excluded.quantity, stock_items.quantity), available = excluded.available`,
					pharmacy, it.Name, it.Manufacturer, it.Quantity, it.Available)
			}
			batch.Queue("UPDATE pharmacies SET stock_updated_at = now()")
			return tx.SendBatch(r.Context(), batch).Close()
		})
		if err != nil {
			finish(w, err)
			return
		}
		saved = true
	}
	reply(w, 200, map[string]any{
		"headers": headers, "columns": []int{c.name, c.manufacturer, c.quantity, c.available},
		"valid": len(items), "preview": items[:min(len(items), 5)],
		"error_count": len(problems), "errors": problems[:min(len(problems), 20)], "saved": saved,
	})
}
