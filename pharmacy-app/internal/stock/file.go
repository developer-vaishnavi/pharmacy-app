package stock

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

const maxRows = 20000

var errFile = errors.New("Could not read the file. Upload a .csv (UTF-8) or .xlsx file.")

// ReadTable returns the rows of a CSV file or of the first Excel sheet.
func ReadTable(data []byte) ([][]string, error) {
	var rows [][]string
	var err error
	if bytes.HasPrefix(data, []byte("PK")) {
		rows, err = readXLSX(data)
	} else if utf8.Valid(data) {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
		r.FieldsPerRecord = -1
		rows, err = r.ReadAll()
	} else {
		err = errFile
	}
	if err != nil || len(rows) < 2 {
		return nil, errFile
	}
	if len(rows) > maxRows+1 {
		return nil, errors.New("The file has more than 20000 rows. Split it into smaller files.")
	}
	return rows, nil
}

func readXLSX(data []byte) ([][]string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	// The size limit stops a small file that unpacks into a huge one.
	load := func(name string, v any) error {
		f, err := z.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return xml.NewDecoder(io.LimitReader(f, 30<<20)).Decode(v)
	}
	type text struct {
		T    string   `xml:"t"`
		Runs []string `xml:"r>t"`
	}
	var shared struct {
		Items []text `xml:"si"`
	}
	if err := load("xl/sharedStrings.xml", &shared); err != nil && !strings.Contains(err.Error(), "not exist") {
		return nil, err
	}
	var sheet struct {
		Rows []struct {
			Cells []struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				Value  string `xml:"v"`
				Inline text   `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := load("xl/worksheets/sheet1.xml", &sheet); err != nil {
		return nil, err
	}
	join := func(t text) string { return t.T + strings.Join(t.Runs, "") }
	var out [][]string
	for _, row := range sheet.Rows {
		var cells []string
		for _, c := range row.Cells {
			col := 0
			for _, ch := range c.Ref {
				if ch < 'A' || ch > 'Z' || col > 100 {
					break
				}
				col = col*26 + int(ch-'A') + 1
			}
			if col < 1 || col > 100 {
				continue
			}
			for len(cells) < col {
				cells = append(cells, "")
			}
			switch c.Type {
			case "s":
				i := 0
				for _, ch := range c.Value {
					if ch < '0' || ch > '9' || i > len(shared.Items) {
						return nil, errFile
					}
					i = i*10 + int(ch-'0')
				}
				if i >= len(shared.Items) {
					return nil, errFile
				}
				cells[col-1] = join(shared.Items[i])
			case "inlineStr":
				cells[col-1] = join(c.Inline)
			default:
				cells[col-1] = c.Value
			}
		}
		out = append(out, cells)
	}
	return out, nil
}
