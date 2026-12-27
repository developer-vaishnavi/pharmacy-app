package stock

import "testing"

func TestParseRows(t *testing.T) {
	rows, err := ReadTable([]byte("\ufeffName,Qty\nA,0\nB,5\nA,1\n,2\nC,x\n"))
	if err != nil {
		t.Fatal(err)
	}
	items, problems := parseRows(rows[1:], columns{0, -1, 1, -1})
	if len(items) != 2 || items[0].Available || !items[1].Available || len(problems) != 3 {
		t.Fatal(items, problems)
	}
}
