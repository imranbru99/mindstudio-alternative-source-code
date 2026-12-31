package calc

import (
	"math/big"
	"strings"
	"testing"
)

func run(t *testing.T, src string, vars map[string]Value) (Value, error) {
	t.Helper()
	e, err := Parse(src)
	if err != nil {
		return Value{}, err
	}
	return e.Eval(Scope{Vars: vars, Today: "2026-03-29"})
}

func TestFormulas(t *testing.T) {
	r := func(s string) Value { x, _ := new(big.Rat).SetString(s); return N(x) }
	vars := map[string]Value{"a": r("0.1"), "b": r("0.2"), "kind": T("Van"), "ex": L([]string{"piano", "boxes"}), "from": D("2024-02-29"), "to": D("2026-03-01"), "long": T("İstanbul ẞ")}
	for src, want := range map[string]string{
		"a + b": "0.3", "a + b = 0.3": "yes", "1 / 3 * 3": "1", "round(2.675, 2)": "2.68", "round(-2.5)": "-3", "up(7 / 3)": "3", "up(-1.5)": "-1", "down(7.9, 0.5)": "7.5",
		"2 + 3 * 4": "14", "-(2 - 5)": "3", "10 - 4 - 3": "3", "if(a > b, 1, 2)": "2", "either(none, 7)": "7", "empty(none)": "yes", "empty(kind)": "no",
		`has(ex, "Piano")`: "yes", `kind = "van" and not has(ex, "sofa")`: "yes", "count(ex)": "2", `join(kind, " ", a)`: "Van 0.1",
		"days(from, to)": "731", "years(from, to)": "2", "addmonths(from, 12)": "2025-02-28", "adddays(today(), 1)": "2026-03-30", "weekday(today())": "7",
		`workdays(adddays(today(), 1), adddays(today(), 7))`: "5", `workdays(today(), today())`: "0", "none = 1": "no", "none < 1": "no", `contains(long, "ISTANBUL")`: "yes", `contains(long, "stanbul")`: "yes",
		"min(3, 1, 2) + max(1, 5)": "6", "1 < 2 or 1 / 0 = 1": "yes", "2 ≥ 2": "yes", "3 × 2": "6",
	} {
		v, err := run(t, src, vars)
		if err != nil || v.Plain() != want {
			t.Errorf("%s = %q %v, want %s", src, v.Plain(), err, want)
		}
	}
	for _, src := range []string{"", "1 +", "1 / 0", "a b", "(1", `"x`, "foo(1)", "round()", "1 < 2 < 3", "none + 1", "kind + 1", "adddays(from, 0.5)", "addmonths(from, 99999)", "a; b", "and", strings.Repeat("(", 400) + "1", strings.Repeat("-", 900) + "1", "1.2.3", "adddays(from, 40000) = from or adddays(adddays(from, 40000), 40000) = from"} {
		if v, err := run(t, src, vars); err == nil {
			t.Errorf("%q gave %q", src, v.Plain())
		}
	}
	big := r("9999999999")
	vars["x"] = big
	for i := 0; ; i++ {
		v, err := run(t, "x * x", vars)
		if err != nil {
			break
		}
		if vars["x"] = v; i > 20 {
			t.Fatal("numbers grow without a limit")
		}
	}
}

func TestCheck(t *testing.T) {
	env := Env{"n": {K: Num}, "m": {K: Num, Maybe: true}, "c": {K: Text, Options: []string{"a", "b"}}, "l": {K: List, Options: []string{"x"}}, "d": {K: Date}}
	for src, want := range map[string]Kind{"n + 1": Num, "either(m, 0) * 2": Num, `c = "A"`: Yes, `has(l, "x")`: Yes, "adddays(d, 3)": Date, `if(n > 1, "p", "q")`: Text, "m > 3": Yes, "either(m, n) + 1": Num} {
		e, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if k, err := e.Check(env); err != nil || k != want {
			t.Errorf("%s: %v %v", src, k, err)
		}
	}
	for src, part := range map[string]string{"m + 1": "either(m", `c = "z"`: "The answers are", `has(l, "q")`: "The answers are", "n + d": "a date", "n = d": "compared", `if(n > 1, 1, "q")`: "same kind", "zz": "not known", "l = l": "list", `c < "b"`: "order", "if(n > 1, m, 1) + 1": "without an answer", "not n": "conditions", "round(m)": "without an answer"} {
		e, err := Parse(src)
		if err == nil {
			_, err = e.Check(env)
		}
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestNumbers(t *testing.T) {
	for _, c := range []struct {
		in    string
		comma bool
		want  string
	}{{"1,234.50", false, "1234.5"}, {"1.234,50", true, "1234.5"}, {"1 234,5", true, "1234.5"}, {"-3", false, "-3"}, {"১২.৫", false, "12.5"}, {"٣", false, "3"}, {".5", false, "0.5"}, {"1'000", false, "1000"}} {
		r, err := ReadNumber(c.in, c.comma)
		if err != nil || ShowNumber(r, -1, false) != c.want {
			t.Errorf("%q: %v %v", c.in, r, err)
		}
	}
	for _, s := range []string{"1,5", "1.", "1e9", "0x1", "1,23,456", "", "-", "1/3", "Inf", "NaN", strings.Repeat("9", 31), "1.2.3", "12,34"} {
		if r, err := ReadNumber(s, false); err == nil {
			t.Errorf("%q was read as %v", s, r)
		}
	}
	if _, err := ReadNumber("1.5", true); err == nil {
		t.Error("1.5 is doubtful with a decimal comma")
	}
	x := big.NewRat(-1234567, 1000)
	if a, b := ShowNumber(x, 2, false), ShowNumber(x, 2, true); a != "-1,234.57" || b != "-1.234,57" {
		t.Error(a, b)
	}
	if s := ShowNumber(big.NewRat(-1, 1000), 2, false); s != "0.00" {
		t.Error(s)
	}
}

func TestTable(t *testing.T) {
	tb, err := ReadTable("t", "\ufeffFrom km;Price (EUR);Valid from;Note\n0;10.50;2026-01-01;near\n50;20;2026-01-01;\n100;35.25;2026-02-01;=SUM(1)\n")
	if err != nil {
		t.Fatal(err)
	}
	if tb.Keys() != "from_km, price_eur, valid_from, note" || tb.Cols[1].K != Num || tb.Cols[2].K != Date || tb.Cols[3].K != Text {
		t.Fatal(tb.Cols)
	}
	for in, want := range map[int64]string{0: "10.5", 49: "10.5", 50: "20", 99: "20", 5000: "35.25"} {
		v, ok, err := tb.Lookup(0, I(in), true, 1)
		if err != nil || !ok || v.Plain() != want {
			t.Error(in, v.Plain(), ok, err)
		}
	}
	if _, ok, _ := tb.Lookup(0, I(-1), true, 1); ok {
		t.Error("below the first row")
	}
	if _, ok, _ := tb.Lookup(0, I(49), false, 1); ok {
		t.Error("not equal")
	}
	if v, ok, _ := tb.Lookup(3, T("NEAR"), false, 0); !ok || v.Plain() != "0" {
		t.Error("text")
	}
	if _, _, err := tb.Lookup(0, T("x"), false, 1); err == nil {
		t.Error("kinds")
	}
	for _, s := range []string{"", "a,b", "a,a\n1,2", "a,b\n1", "a,\n1,2", "a,b\n\"1,2"} {
		if _, err := ReadTable("t", s); err == nil {
			t.Errorf("%q", s)
		}
	}
	mixed, err := ReadTable("t", "code\n1\n2026-01-01\n")
	if err != nil || mixed.Cols[0].K != Text {
		t.Error("a mixed column is text", err)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"a + 1", `if(a = "x", 1, 2)`, "((", "days(today(), today())"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if e, err := Parse(s); err == nil {
			_, _ = e.Check(Env{"a": {K: Num}})
			_, _ = e.Eval(Scope{Vars: map[string]Value{"a": I(1)}, Today: "2026-01-01"})
		}
	})
}
