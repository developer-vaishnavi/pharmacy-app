package web

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

var words = map[string]map[string]string{
	"en": {"other": "हिन्दी", "code": "hi", "address": "Licensed premises", "licence": "Drug licence", "holder": "Licence holder",
		"pharmacist": "Pharmacist", "reg": "Registration number", "stock": "Medicine stock", "updated": "Last updated",
		"search": "Search medicine", "go": "Search", "medicine": "Medicine", "company": "Company", "qty": "Quantity",
		"status": "Availability", "prices": "Price list", "brand": "Brand", "generic": "Generic name", "in": "In stock", "out": "Out of stock", "none": "No medicines found.", "next": "Next", "prev": "Previous"},
	"hi": {"other": "English", "code": "en", "address": "लाइसेंस प्राप्त परिसर", "licence": "औषधि लाइसेंस", "holder": "लाइसेंस धारक",
		"pharmacist": "फार्मासिस्ट", "reg": "पंजीकरण संख्या", "stock": "दवा स्टॉक", "updated": "अंतिम अपडेट",
		"search": "दवा खोजें", "go": "खोजें", "medicine": "दवा", "company": "कंपनी", "qty": "मात्रा",
		"status": "उपलब्धता", "prices": "मूल्य सूची", "brand": "ब्रांड", "generic": "जेनेरिक नाम", "in": "उपलब्ध", "out": "उपलब्ध नहीं", "none": "कोई दवा नहीं मिली।", "next": "अगला", "prev": "पिछला"},
}

type pubLicence struct{ Form, Number string }
type pubPharmacist struct {
	Name, Number string
	Photo        *string
}
type pubPrice struct{ Company, Brand, Generic, PTR, PTC string }
type medicine struct {
	Name, Company string
	Available     bool
	Quantity      *int
}

const publicCSS = `body{margin:0 auto;max-width:44rem;padding:16px;font:16px/1.5 system-ui,sans-serif;color:#14231f}
h1,h2{color:#0f5c4a}table{width:100%;border-collapse:collapse}td,th{text-align:left;padding:8px 4px;border-bottom:1px solid #b9ccc4;overflow-wrap:anywhere}
input,button{font:inherit;padding:8px}img{width:96px}`

var page = template.Must(template.New("p").Parse(`<!doctype html><html lang="{{.Lang}}"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Name}}</title><link rel="stylesheet" href="/public.css">
<a href="?lang={{.T.code}}">{{.T.other}}</a><h1>{{.Name}}</h1>
<p><b>{{.T.address}}:</b> {{.Address}}</p>
<p><b>{{.T.holder}}:</b> {{.Holder}}, {{.HolderAddress}}</p>
{{range .Licences}}<p><b>{{$.T.licence}} ({{.Form}}):</b> {{.Number}}</p>{{end}}
<h2>{{.T.pharmacist}}</h2>
{{range .Pharmacists}}<p>{{with .Photo}}<img src="/photo/{{.}}" alt=""><br>{{end}}{{.Name}}<br>{{$.T.reg}}: {{.Number}}</p>{{end}}
<h2>{{.T.stock}}</h2>{{with .Updated}}<p>{{$.T.updated}}: {{.}}</p>{{end}}
<form><input type="hidden" name="lang" value="{{.Lang}}"><input type="search" name="q" value="{{.Q}}" aria-label="{{.T.search}}" placeholder="{{.T.search}}"> <button>{{.T.go}}</button></form>
<table><tr><th>{{.T.medicine}}<th>{{if .ShowQty}}{{.T.qty}}<th>{{end}}{{.T.company}}<th>{{.T.status}}</tr>
{{range .Stock}}<tr><td>{{.Name}}<td>{{if $.ShowQty}}{{with .Quantity}}{{.}}{{end}}<td>{{end}}{{.Company}}<td>{{if .Available}}{{$.T.in}}{{else}}{{$.T.out}}{{end}}</tr>{{end}}</table>
{{if not .Stock}}<p>{{.T.none}}</p>{{end}}
<p>{{if .Prev}}<a href="?lang={{.Lang}}&q={{.Q}}&page={{.Prev}}">{{.T.prev}}</a> {{end}}{{if .Next}}<a href="?lang={{.Lang}}&q={{.Q}}&page={{.Next}}">{{.T.next}}</a>{{end}}</p>
{{with .Prices}}<h2>{{$.T.prices}}</h2><table><tr><th>{{$.T.brand}}<th>{{$.T.generic}}<th>{{$.T.company}}<th>PTR ₹<th>PTC ₹</tr>
{{range .}}<tr><td>{{.Brand}}<td>{{.Generic}}<td>{{.Company}}<td>{{.PTR}}<td>{{.PTC}}</tr>{{end}}</table>{{end}}`))

func (s *Server) publicPage(w http.ResponseWriter, r *http.Request, slug string) {
	ctx := r.Context()
	d := struct {
		Lang, Q, Name, Address, Holder, HolderAddress, Updated string
		T                                                      map[string]string
		ShowQty                                                bool
		Prev, Next                                             int
		Licences                                               []pubLicence
		Pharmacists                                            []pubPharmacist
		Stock                                                  []medicine
		Prices                                                 []pubPrice
	}{Lang: "en", Q: r.URL.Query().Get("q"), ShowQty: s.ShowQuantities}
	if r.URL.Query().Get("lang") == "hi" {
		d.Lang = "hi"
	}
	d.T = words[d.Lang]
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	n = min(max(n, 1), 10000)

	err := s.Public.QueryRow(ctx, "SELECT name, licensed_address, holder_name, holder_address FROM public_pharmacies WHERE slug=$1", slug).
		Scan(&d.Name, &d.Address, &d.Holder, &d.HolderAddress)
	if err == pgx.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	// query collects the rows of one public view; the first error wins.
	query := func(f func(pgx.Rows) error, sql string, args ...any) {
		if err != nil {
			return
		}
		var rows pgx.Rows
		if rows, err = s.Public.Query(ctx, sql, args...); err == nil {
			err = f(rows)
		}
	}
	query(func(rows pgx.Rows) (e error) {
		d.Licences, e = pgx.CollectRows(rows, pgx.RowToStructByPos[pubLicence])
		return
	}, "SELECT form_type, licence_number FROM public_licences WHERE slug=$1", slug)
	query(func(rows pgx.Rows) (e error) {
		d.Pharmacists, e = pgx.CollectRows(rows, pgx.RowToStructByPos[pubPharmacist])
		return
	}, "SELECT name, registration_number, photo_key FROM public_pharmacists WHERE slug=$1", slug)
	query(func(rows pgx.Rows) (e error) {
		d.Stock, e = pgx.CollectRows(rows, pgx.RowToStructByPos[medicine])
		return
	}, `SELECT medicine_name, manufacturer, available, quantity FROM public_stock
		WHERE slug=$1 AND strpos(lower(medicine_name || ' ' || manufacturer), lower($2)) > 0
		ORDER BY lower(medicine_name), manufacturer LIMIT 101 OFFSET $3`, slug, d.Q, (n-1)*100)
	query(func(rows pgx.Rows) (e error) {
		d.Prices, e = pgx.CollectRows(rows, pgx.RowToStructByPos[pubPrice])
		return
	}, `SELECT manufacturer, brand_name, generic_name, ptr::text, ptc::text FROM public_prices
		WHERE slug=$1 AND strpos(lower(brand_name || ' ' || generic_name || ' ' || manufacturer), lower($2)) > 0
		ORDER BY lower(brand_name)`, slug, d.Q)
	var updated *time.Time
	if err == nil {
		err = s.Public.QueryRow(ctx, "SELECT max(stock_updated_at) FROM public_stock WHERE slug=$1", slug).Scan(&updated)
	}
	if err != nil {
		log.Printf("public page: %v", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if updated != nil {
		d.Updated = updated.In(time.FixedZone("IST", 19800)).Format("02-01-2006, 15:04 IST")
	}
	d.Prev = n - 1
	if len(d.Stock) > 100 {
		d.Stock, d.Next = d.Stock[:100], n+1
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, d); err != nil {
		log.Printf("render: %v", err)
	}
}

// photo serves a picture only if it is on this pharmacy's public page.
func (s *Server) photo(w http.ResponseWriter, r *http.Request) {
	var key string
	err := s.Public.QueryRow(r.Context(), "SELECT photo_key FROM public_pharmacists WHERE slug=$1 AND photo_key=$2",
		Slug(r.Host, s.BaseDomain), r.PathValue("key")).Scan(&key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(s.PhotoDir, key))
}
