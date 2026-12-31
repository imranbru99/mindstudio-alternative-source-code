// Package calc works out the exact parts of an app: numbers without rounding surprises,
// dates, choices and tables. It has no loops, no files and no network.
package calc

import (
	"fmt"
	"math/big"
	"strings"
	"time"
)

// Kind is the type of a value.
type Kind int

// The kinds of values. None is an answer that was not given.
const (
	None Kind = iota
	Num
	Text
	Yes
	Date
	List
	Rows
	Any
)

func (k Kind) String() string {
	return [...]string{"nothing", "a number", "a text", "a yes or no", "a date", "a list", "rows of a table", "a value"}[k]
}

// Value is an answer or a result.
type Value struct {
	K    Kind
	N    *big.Rat
	S    string // Text, and Date as 2006-01-02
	B    bool
	L    []string
	Head []string
	Rows [][]string
}

// Problem is a mistake that can be shown to people.
type Problem string

func (p Problem) Error() string { return string(p) }

func problem(f string, a ...any) error { return Problem(fmt.Sprintf(f, a...)) }

// T makes a text.
func T(s string) Value { return Value{K: Text, S: s} }

// N makes a number.
func N(r *big.Rat) Value { return Value{K: Num, N: r} }

// I makes a whole number.
func I(n int64) Value { return N(big.NewRat(n, 1)) }

// B makes a yes or no.
func B(b bool) Value { return Value{K: Yes, B: b} }

// D makes a date.
func D(s string) Value { return Value{K: Date, S: s} }

// L makes a list.
func L(s []string) Value { return Value{K: List, L: s} }

// ReadNumber reads digits as a person of the given language writes them.
// comma says that a comma separates the decimals. Doubtful forms are refused, never guessed.
func ReadNumber(s string, comma bool) (*big.Rat, error) {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r >= '٠' && r <= '٩':
			return r - '٠' + '0'
		case r >= '০' && r <= '৯':
			return r - '০' + '0'
		case r == '٫':
			return '.'
		case r == '−':
			return '-'
		case r == '\u00a0' || r == '\u202f' || r == '\u2009':
			return ' '
		}
		return r
	}, s))
	group, dec, example := ",", ".", "1234.50"
	if comma {
		group, dec, example = ".", ",", "1234,50"
	}
	bad := problem("Write the number like %s.", example)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, hasFrac := strings.Cut(s, dec)
	for _, g := range []string{group, " ", "'"} {
		if strings.Contains(whole, g) {
			ps := strings.Split(whole, g)
			for i, p := range ps {
				if i == 0 && (len(p) == 0 || len(p) > 3) || i > 0 && len(p) != 3 {
					return nil, bad
				}
			}
			whole = strings.Join(ps, "")
			break
		}
	}
	if whole == "" && frac != "" {
		whole = "0"
	}
	if whole == "" || hasFrac && frac == "" || len(whole)+len(frac) > 30 || strings.Trim(whole+frac, "0123456789") != "" {
		return nil, bad
	}
	r, ok := new(big.Rat).SetString(whole + "." + frac + "0")
	if !ok {
		return nil, bad
	}
	if neg {
		r.Neg(r)
	}
	return r, nil
}

// ShowNumber writes a number. Without a fixed number of decimals it keeps up to six and drops zeros at the end.
func ShowNumber(r *big.Rat, decimals int, comma bool) string {
	d := decimals
	if d < 0 {
		d = 6
	}
	s := roundTo(r, d).FloatString(d)
	if decimals < 0 && strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, has := strings.Cut(s, ".")
	if decimals >= 0 {
		for i := len(whole) - 3; i > 0; i -= 3 {
			whole = whole[:i] + "," + whole[i:]
		}
	}
	if has {
		s = whole + "." + frac
	} else {
		s = whole
	}
	if strings.Trim(s, "0.,") == "" {
		sign = ""
	}
	if comma {
		s = strings.NewReplacer(".", ",", ",", ".").Replace(s)
	}
	return sign + s
}

// roundTo rounds half away from zero.
func roundTo(r *big.Rat, d int) *big.Rat {
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d)), nil))
	x := new(big.Rat).Mul(r, p)
	neg := x.Sign() < 0
	x.Abs(x).Add(x, big.NewRat(1, 2))
	q := new(big.Int).Quo(x.Num(), x.Denom())
	if neg {
		q.Neg(q)
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(q), p)
}

// toward rounds to a multiple of one unit, up or down.
func toward(r, unit *big.Rat, up bool) *big.Rat {
	x := new(big.Rat).Quo(r, unit)
	q, m := new(big.Int).DivMod(x.Num(), x.Denom(), new(big.Int)) // the denominator is positive, so this is the floor
	if up && m.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return new(big.Rat).Mul(new(big.Rat).SetInt(q), unit)
}

// ReadDate accepts a real day of the calendar.
func ReadDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() < 1800 || t.Year() > 2200 {
		return t, problem("Choose a day between the years 1800 and 2200.")
	}
	return t, nil
}

// Plain writes a value for storage and for comparing.
func (v Value) Plain() string {
	switch v.K {
	case Num:
		return ShowNumber(v.N, -1, false)
	case Yes:
		if v.B {
			return "yes"
		}
		return "no"
	case List:
		return strings.Join(v.L, ", ")
	case Rows:
		out := []string{}
		for _, r := range v.Rows {
			out = append(out, strings.Join(r, " · "))
		}
		return strings.Join(out, "\n")
	}
	return v.S
}
