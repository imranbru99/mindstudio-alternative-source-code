package calc

import (
	"encoding/csv"
	"strings"
	"unicode"
)

// Table is a small sheet that apps look values up in. The first line names the columns.
type Table struct {
	Name  string
	Cols  []Col
	Cells [][]Value
	Raw   [][]string
}

// Col is a column. Its key is used in formulas.
type Col struct {
	Key, Title string
	K          Kind
}

// Key makes a short name of a title: "Price per hour" becomes price_per_hour.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	k := strings.Trim(b.String(), "_")
	if len(k) > 30 {
		k = strings.Trim(k[:30], "_")
	}
	return k
}

// GoodKey reports whether k can be used as a name in formulas.
func GoodKey(k string) error {
	if k == "" || len(k) > 30 || k[0] >= '0' && k[0] <= '9' || k[0] == '_' || strings.Trim(k, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
		return problem("A short name has up to 30 small letters a to z, digits and _, and begins with a letter.")
	}
	if k == "yes" || k == "no" || k == "and" || k == "or" || k == "not" || k == "row" {
		return problem("“%s” has a meaning in formulas. Choose another short name.", k)
	}
	return nil
}

// ReadTable reads CSV with commas, semicolons or tabs.
func ReadTable(name, src string) (*Table, error) {
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), "\ufeff")
	first, _, _ := strings.Cut(src, "\n")
	sep, most := ',', 0
	for _, c := range ",;\t" {
		if n := strings.Count(first, string(c)); n > most {
			sep, most = c, n
		}
	}
	r := csv.NewReader(strings.NewReader(src))
	r.Comma, r.FieldsPerRecord = sep, -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, problem("The rows cannot be read: %s.", strings.TrimPrefix(err.Error(), "parse error on "))
	}
	if len(rows) < 2 {
		return nil, problem("Add a line with the names of the columns and at least one row.")
	}
	if len(rows) > 5001 || len(rows[0]) > 30 {
		return nil, problem("A table can have 5,000 rows and 30 columns.")
	}
	t := &Table{Name: name}
	seen := map[string]bool{}
	for i, h := range rows[0] {
		h = strings.TrimSpace(h)
		k := Key(h)
		if k != "" && k[0] >= '0' && k[0] <= '9' {
			k = "c" + k
		}
		if k == "" {
			return nil, problem("Column %d needs a name with letters from a to z.", i+1)
		}
		if seen[k] {
			return nil, problem("Two columns are called “%s”.", k)
		}
		seen[k] = true
		t.Cols = append(t.Cols, Col{Key: k, Title: h, K: Num})
	}
	for i, row := range rows[1:] {
		if len(row) != len(t.Cols) {
			return nil, problem("Line %d has %d cells, but there are %d columns.", i+2, len(row), len(t.Cols))
		}
		for j := range row {
			row[j] = strings.TrimSpace(row[j])
			if len(row[j]) > 1000 {
				return nil, problem("A cell in line %d is too long.", i+2)
			}
			if t.Cols[j].K == Num && row[j] != "" {
				if _, err := ReadNumber(row[j], false); err != nil {
					t.Cols[j].K = Date
				}
			}
			if t.Cols[j].K == Date && row[j] != "" {
				if _, err := ReadDate(row[j]); err != nil {
					t.Cols[j].K = Text
				}
			}
		}
		t.Raw = append(t.Raw, row)
	}
	// a column turned into dates because of one cell must consist of dates only, and an empty column is text
	for j := range t.Cols {
		some := false
		for _, row := range t.Raw {
			if row[j] == "" {
				continue
			}
			some = true
			if t.Cols[j].K == Date {
				if _, err := ReadDate(row[j]); err != nil {
					t.Cols[j].K = Text
				}
			}
		}
		if !some {
			t.Cols[j].K = Text
		}
	}
	for _, row := range t.Raw {
		cells := make([]Value, len(row))
		for j, s := range row {
			switch {
			case s == "":
			case t.Cols[j].K == Num:
				n, _ := ReadNumber(s, false)
				cells[j] = N(n)
			case t.Cols[j].K == Date:
				cells[j] = D(s)
			default:
				cells[j] = T(s)
			}
		}
		t.Cells = append(t.Cells, cells)
	}
	return t, nil
}

// Col finds a column.
func (t *Table) Col(key string) (int, bool) {
	for i, c := range t.Cols {
		if c.Key == key {
			return i, true
		}
	}
	return 0, false
}

// Keys lists the short names of the columns.
func (t *Table) Keys() string {
	out := []string{}
	for _, c := range t.Cols {
		out = append(out, c.Key)
	}
	return strings.Join(out, ", ")
}

// Lookup finds the first row whose cell equals v, or, with nearest, the row with the largest value that is not above v.
func (t *Table) Lookup(col int, v Value, nearest bool, take int) (Value, bool, error) {
	if v.K == None {
		return Value{}, false, nil
	}
	if k := t.Cols[col].K; v.K != k {
		if k == Text {
			v = T(v.Plain())
		} else {
			return Value{}, false, problem("The column “%s” holds %s, but %s is looked up.", t.Cols[col].Title, k, v.K)
		}
	}
	best := -1
	for i, r := range t.Cells {
		c := r[col]
		if c.K == None {
			continue
		}
		if !nearest {
			if c.K == Num && c.N.Cmp(v.N) == 0 || c.K != Num && strings.EqualFold(c.S, strings.TrimFunc(v.S, unicode.IsSpace)) {
				return r[take], true, nil
			}
			continue
		}
		if above(c, v) || best >= 0 && above(t.Cells[best][col], c) {
			continue
		}
		best = i
	}
	if best < 0 {
		return Value{}, false, nil
	}
	return t.Cells[best][take], true, nil
}

func above(a, b Value) bool {
	if a.K == Num {
		return a.N.Cmp(b.N) > 0
	}
	return a.S > b.S
}
