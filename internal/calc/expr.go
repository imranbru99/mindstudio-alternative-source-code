package calc

import (
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Sym describes a name that a formula may use.
type Sym struct {
	K       Kind
	Options []string // the possible answers of a choice
	Maybe   bool     // it can be without an answer
}

// Env lists the names a formula may use.
type Env map[string]Sym

// Scope gives the values while a formula is worked out.
type Scope struct {
	Vars  map[string]Value
	Today string // the day the visitor began, so that a result does not change overnight
}

// Expr is a formula that was read.
type Expr struct {
	src  string
	root *node
}

type node struct {
	op   string // num, text, yes, ref, call, or an operator
	v    Value
	name string
	kids []*node
}

const (
	maxFormula = 1000
	maxText    = 20000
	maxBits    = 2000
)

type fn struct {
	args     []Kind
	more     bool // the last kind may repeat
	opt      int  // how many arguments at the end may be left out
	out      Kind
	Use, Say string
}

var fns = map[string]fn{
	"round":     {args: []Kind{Num, Num}, opt: 1, out: Num, Use: "round(price, 2)", Say: "Rounds to a number of decimals, half upwards"},
	"up":        {args: []Kind{Num, Num}, opt: 1, out: Num, Use: "up(boxes / 12)", Say: "Next higher whole number, or multiple: up(x, 5)"},
	"down":      {args: []Kind{Num, Num}, opt: 1, out: Num, Use: "down(hours, 0.5)", Say: "Next lower whole number, or multiple"},
	"min":       {args: []Kind{Num, Num}, more: true, out: Num, Use: "min(a, b)", Say: "The smallest number"},
	"max":       {args: []Kind{Num, Num}, more: true, out: Num, Use: "max(a, 0)", Say: "The largest number"},
	"if":        {args: []Kind{Yes, Any, Any}, out: Any, Use: "if(urgent, 25, 0)", Say: "One of two values"},
	"either":    {args: []Kind{Any, Any}, out: Any, Use: "either(floor, 0)", Say: "A replacement when there is no answer"},
	"empty":     {args: []Kind{Any}, out: Yes, Use: "empty(phone)", Say: "Whether there is no answer"},
	"has":       {args: []Kind{List, Text}, out: Yes, Use: `has(extras, "piano")`, Say: "Whether something was ticked"},
	"contains":  {args: []Kind{Text, Text}, out: Yes, Use: `contains(note, "urgent")`, Say: "Whether a text contains a word"},
	"count":     {args: []Kind{Any}, out: Num, Use: "count(extras)", Say: "How many were ticked, how many rows, or how many letters"},
	"join":      {args: []Kind{Any, Any}, more: true, out: Text, Use: `join(first, " ", last)`, Say: "Puts texts together"},
	"today":     {out: Date, Use: "today()", Say: "The day on which the visitor began"},
	"days":      {args: []Kind{Date, Date}, out: Num, Use: "days(start, end)", Say: "Days from the first to the second date"},
	"workdays":  {args: []Kind{Date, Date}, out: Num, Use: "workdays(start, end)", Say: "Monday to Friday, both days included"},
	"adddays":   {args: []Kind{Date, Num}, out: Date, Use: "adddays(start, 14)", Say: "A date some days later"},
	"addmonths": {args: []Kind{Date, Num}, out: Date, Use: "addmonths(start, 3)", Say: "Same day some months later, or the last day of a shorter month"},
	"years":     {args: []Kind{Date, Date}, out: Num, Use: "years(birth, today())", Say: "Full years between two dates"},
	"weekday":   {args: []Kind{Date}, out: Num, Use: "weekday(start)", Say: "1 for Monday to 7 for Sunday"},
}

// Help is one line of the list of functions.
type Help struct{ Use, Say string }

// Functions lists all functions for the editor.
func Functions() []Help {
	out := []Help{}
	for _, f := range fns {
		out = append(out, Help{f.Use, f.Say})
	}
	slices.SortFunc(out, func(a, b Help) int { return strings.Compare(a.Use, b.Use) })
	return out
}

type token struct{ kind, s string } // kind: num, text, name, op, end

func scan(src string) ([]token, error) {
	out, r := []token{}, []rune(src)
	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c >= '0' && c <= '9':
			j := i
			for j < len(r) && (r[j] >= '0' && r[j] <= '9' || r[j] == '.') {
				j++
			}
			out, i = append(out, token{"num", string(r[i:j])}), j
		case c == '"' || c == '“' || c == '”':
			j := i + 1
			for j < len(r) && r[j] != '"' && r[j] != '”' {
				j++
			}
			if j == len(r) {
				return nil, problem("A text has no closing quotation mark.")
			}
			out, i = append(out, token{"text", string(r[i+1 : j])}), j+1
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
			j := i
			for j < len(r) && (r[j] >= 'a' && r[j] <= 'z' || r[j] >= 'A' && r[j] <= 'Z' || r[j] >= '0' && r[j] <= '9' || r[j] == '_' || r[j] == '.') {
				j++
			}
			out, i = append(out, token{"name", strings.ToLower(string(r[i:j]))}), j
		default:
			two := ""
			if i+1 < len(r) {
				two = string(r[i : i+2])
			}
			if two == "<=" || two == ">=" || two == "<>" {
				out, i = append(out, token{"op", two}), i+2
				continue
			}
			s := map[rune]string{'≤': "<=", '≥': ">=", '≠': "<>", '×': "*", '÷': "/", '−': "-"}[c]
			if s == "" {
				s = string(c)
			}
			if !strings.Contains("+ - * / ( ) , = < > <= >= <>", s) {
				return nil, problem("“%s” cannot be used in a formula.", s)
			}
			out, i = append(out, token{"op", s}), i+1
		}
	}
	return append(out, token{"end", ""}), nil
}

type parser struct {
	ts    []token
	depth int
}

func (p *parser) peek() token { return p.ts[0] }
func (p *parser) next() token { t := p.ts[0]; p.ts = p.ts[1:]; return t }
func (p *parser) is(kind, s string) bool {
	return p.ts[0].kind == kind && p.ts[0].s == s
}

// Parse reads a formula.
func Parse(src string) (*Expr, error) {
	if strings.TrimSpace(src) == "" {
		return nil, problem("The formula is empty.")
	}
	if len(src) > maxFormula {
		return nil, problem("A formula can have %d characters. Divide it into two values.", maxFormula)
	}
	ts, err := scan(src)
	if err != nil {
		return nil, err
	}
	p := &parser{ts: ts}
	n, err := p.level(0)
	if err != nil {
		return nil, err
	}
	if p.peek().kind != "end" {
		return nil, problem("“%s” is not expected there.", p.peek().s)
	}
	return &Expr{src, n}, nil
}

var levels = [][]string{{"or"}, {"and"}, {"not"}, {"=", "<>", "<", ">", "<=", ">="}, {"+", "-"}, {"*", "/"}}

func (p *parser) level(l int) (*node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > 300 {
		return nil, problem("The formula has too many brackets.")
	}
	if l == len(levels) {
		return p.atom()
	}
	if l == 2 {
		if p.is("name", "not") {
			p.next()
			k, err := p.level(2)
			return &node{op: "not", kids: []*node{k}}, err
		}
		return p.level(3)
	}
	a, err := p.level(l + 1)
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		if !(t.kind == "op" || t.kind == "name") || !slices.Contains(levels[l], t.s) {
			return a, nil
		}
		p.next()
		b, err := p.level(l + 1)
		if err != nil {
			return nil, err
		}
		a = &node{op: t.s, kids: []*node{a, b}}
		if l == 3 {
			return a, nil
		}
	}
}

func (p *parser) atom() (*node, error) {
	t := p.next()
	switch {
	case t.kind == "op" && t.s == "-":
		p.depth++
		defer func() { p.depth-- }()
		if p.depth > 300 {
			return nil, problem("The formula has too many signs.")
		}
		k, err := p.atom()
		return &node{op: "neg", kids: []*node{k}}, err
	case t.kind == "op" && t.s == "(":
		n, err := p.level(0)
		if err != nil {
			return nil, err
		}
		if !p.is("op", ")") {
			return nil, problem("A closing bracket is missing.")
		}
		p.next()
		return n, nil
	case t.kind == "num":
		r, err := ReadNumber(t.s, false)
		if err != nil {
			return nil, problem("“%s” is not a number.", t.s)
		}
		return &node{op: "num", v: N(r)}, nil
	case t.kind == "text":
		return &node{op: "text", v: T(t.s)}, nil
	case t.kind == "name" && (t.s == "yes" || t.s == "no"):
		return &node{op: "yes", v: B(t.s == "yes")}, nil
	case t.kind == "name" && (t.s == "and" || t.s == "or" || t.s == "not"):
		return nil, problem("Something is missing before “%s”.", t.s)
	case t.kind == "name":
		if !p.is("op", "(") {
			return &node{op: "ref", name: t.s}, nil
		}
		f, ok := fns[t.s]
		if !ok {
			return nil, problem("There is no function “%s”.", t.s)
		}
		p.next()
		n := &node{op: "call", name: t.s}
		for !p.is("op", ")") {
			if len(n.kids) > 0 {
				if !p.is("op", ",") {
					return nil, problem("“%s” needs a comma or a closing bracket.", t.s)
				}
				p.next()
			}
			k, err := p.level(0)
			if err != nil {
				return nil, err
			}
			n.kids = append(n.kids, k)
		}
		p.next()
		if len(n.kids) < len(f.args)-f.opt || len(n.kids) > len(f.args) && !f.more || len(n.kids) > 40 {
			return nil, problem("“%s” is used like this: %s", t.s, f.Use)
		}
		return n, nil
	case t.kind == "end":
		return nil, problem("The formula ends too early.")
	}
	return nil, problem("“%s” is not expected there.", t.s)
}

// Names lists the names that a formula uses.
func (e *Expr) Names() []string {
	out := []string{}
	var walk func(*node)
	walk = func(n *node) {
		if n.op == "ref" && !slices.Contains(out, n.name) {
			out = append(out, n.name)
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(e.root)
	return out
}

func fits(have, want Kind) bool { return have == want || want == Any || have == Any }

// Check finds the kind of the result, and mistakes, before anybody uses the app.
func (e *Expr) Check(env Env) (Kind, error) {
	k, _, err := e.root.check(env)
	return k, err
}

func (n *node) check(env Env) (Kind, bool, error) {
	switch n.op {
	case "num", "text", "yes":
		return n.v.K, false, nil
	case "ref":
		s, ok := env[n.name]
		if !ok {
			return None, false, problem("“%s” is not known here. A formula can use only what comes before it.", n.name)
		}
		return s.K, s.Maybe, nil
	}
	ks, may := make([]Kind, len(n.kids)), make([]bool, len(n.kids))
	for i, k := range n.kids {
		var err error
		if ks[i], may[i], err = k.check(env); err != nil {
			return None, false, err
		}
	}
	sure := func(i int) error {
		if may[i] {
			return problem("“%s” can be without an answer. Write either(%s, 0) or another replacement.", n.kids[i].label(), n.kids[i].label())
		}
		return nil
	}
	switch n.op {
	case "+", "-", "*", "/", "neg":
		for i, k := range ks {
			if !fits(k, Num) {
				return None, false, problem("“%s” is %s. Only numbers can be calculated with.", n.kids[i].label(), k)
			}
			if err := sure(i); err != nil {
				return None, false, err
			}
		}
		return Num, false, nil
	case "and", "or", "not":
		for i, k := range ks {
			if !fits(k, Yes) {
				return None, false, problem("“%s” is %s, but “%s” joins conditions.", n.kids[i].label(), k, n.op)
			}
		}
		return Yes, false, nil
	case "=", "<>", "<", ">", "<=", ">=":
		if !fits(ks[0], ks[1]) {
			return None, false, problem("“%s” is %s and “%s” is %s. They cannot be compared.", n.kids[0].label(), ks[0], n.kids[1].label(), ks[1])
		}
		if ks[0] == List || ks[1] == List || ks[0] == Rows || ks[1] == Rows {
			return None, false, problem("A list cannot be compared. Use has(…) or count(…).")
		}
		if n.op != "=" && n.op != "<>" && (!slices.Contains([]Kind{Num, Date, Any}, ks[0]) || !slices.Contains([]Kind{Num, Date, Any}, ks[1])) {
			return None, false, problem("Only numbers and dates have an order.")
		}
		for i, k := range n.kids {
			if err := n.kids[1-i].option(k, env); err != nil {
				return None, false, err
			}
		}
		return Yes, false, nil
	}
	f := fns[n.name]
	for i, k := range ks {
		want := f.args[min(i, len(f.args)-1)]
		if !fits(k, want) {
			return None, false, problem("“%s” needs %s here, but “%s” is %s.", n.name, want, n.kids[i].label(), k)
		}
		if want != Any && want != List && !(n.name == "contains") {
			if err := sure(i); err != nil {
				return None, false, err
			}
		}
	}
	switch n.name {
	case "has":
		return Yes, false, n.kids[1].option(n.kids[0], env)
	case "if", "either":
		a, b := ks[len(ks)-2], ks[len(ks)-1]
		if !fits(a, b) {
			return None, false, problem("Both values of “%s” must be of the same kind, not %s and %s.", n.name, a, b)
		}
		m := may[len(may)-1]
		if n.name == "if" {
			m = m || may[1]
		}
		if a == Any {
			a = b
		}
		return a, m, nil
	}
	return f.out, false, nil
}

// option refuses a word that is not among the answers of a choice.
func (n *node) option(of *node, env Env) error {
	if n.op != "text" || of.op != "ref" {
		return nil
	}
	if o := env[of.name].Options; len(o) > 0 && !slices.ContainsFunc(o, func(s string) bool { return strings.EqualFold(s, n.v.S) }) {
		return problem("“%s” has no answer “%s”. The answers are: %s.", of.name, n.v.S, strings.Join(o, ", "))
	}
	return nil
}

func (n *node) label() string {
	switch n.op {
	case "ref":
		return n.name
	case "call":
		return n.name + "(…)"
	case "num", "text", "yes":
		return n.v.Plain()
	}
	return "… " + n.op + " …"
}

// Eval works the formula out.
func (e *Expr) Eval(sc Scope) (Value, error) { return e.root.eval(sc) }

// True works out a condition. Something without an answer is not fulfilled.
func (e *Expr) True(sc Scope) (bool, error) {
	v, err := e.root.eval(sc)
	if err != nil {
		return false, err
	}
	if v.K == None {
		return false, nil
	}
	if v.K != Yes {
		return false, problem("The condition does not give yes or no.")
	}
	return v.B, nil
}

func (n *node) eval(sc Scope) (Value, error) {
	switch n.op {
	case "num", "text", "yes":
		return n.v, nil
	case "ref":
		return sc.Vars[n.name], nil
	case "and", "or":
		a, err := n.kids[0].eval(sc)
		if err != nil {
			return a, err
		}
		if (a.K == Yes && a.B) == (n.op == "or") {
			return B(n.op == "or"), nil
		}
		b, err := n.kids[1].eval(sc)
		return B(b.K == Yes && b.B), err
	}
	if n.name == "if" {
		c, err := n.kids[0].eval(sc)
		if err != nil {
			return c, err
		}
		if c.K == Yes && c.B {
			return n.kids[1].eval(sc)
		}
		return n.kids[2].eval(sc)
	}
	vs := make([]Value, len(n.kids))
	for i, k := range n.kids {
		var err error
		if vs[i], err = k.eval(sc); err != nil {
			return Value{}, err
		}
	}
	v, err := n.apply(vs, sc)
	if err == nil && v.K == Num && v.N.Num().BitLen()+v.N.Denom().BitLen() > maxBits {
		return Value{}, problem("A number became too large.")
	}
	if err == nil && v.K == Text && len(v.S) > maxText {
		return Value{}, problem("A text became too long.")
	}
	return v, err
}

func (n *node) apply(v []Value, sc Scope) (Value, error) {
	need := func(k Kind, i int) error {
		if v[i].K == None {
			return problem("There is no answer for “%s”.", n.kids[i].label())
		}
		if v[i].K != k {
			return problem("“%s” is %s, not %s.", n.kids[i].label(), v[i].K, k)
		}
		return nil
	}
	all := func(k Kind) error {
		for i := range v {
			if err := need(k, i); err != nil {
				return err
			}
		}
		return nil
	}
	switch n.op {
	case "not":
		return B(!(v[0].K == Yes && v[0].B)), nil
	case "neg":
		if err := all(Num); err != nil {
			return Value{}, err
		}
		return N(new(big.Rat).Neg(v[0].N)), nil
	case "+", "-", "*", "/":
		if err := all(Num); err != nil {
			return Value{}, err
		}
		x := new(big.Rat)
		switch n.op {
		case "+":
			x.Add(v[0].N, v[1].N)
		case "-":
			x.Sub(v[0].N, v[1].N)
		case "*":
			x.Mul(v[0].N, v[1].N)
		default:
			if v[1].N.Sign() == 0 {
				return Value{}, problem("“%s” is 0, and nothing can be divided by 0.", n.kids[1].label())
			}
			x.Quo(v[0].N, v[1].N)
		}
		return N(x), nil
	case "=", "<>", "<", ">", "<=", ">=":
		if v[0].K == None || v[1].K == None {
			return B(false), nil
		}
		if v[0].K != v[1].K {
			return Value{}, problem("%s and %s cannot be compared.", v[0].K, v[1].K)
		}
		c := 0
		switch v[0].K {
		case Num:
			c = v[0].N.Cmp(v[1].N)
		case Date:
			c = strings.Compare(v[0].S, v[1].S)
		default:
			if !strings.EqualFold(strings.TrimSpace(v[0].Plain()), strings.TrimSpace(v[1].Plain())) {
				c = 2
			}
		}
		return B(map[string]bool{"=": c == 0, "<>": c != 0, "<": c == -1, ">": c == 1, "<=": c <= 0, ">=": c == 0 || c == 1}[n.op]), nil
	}
	day := func(i int) time.Time { t, _ := time.Parse("2006-01-02", v[i].S); return t }
	f := fns[n.name]
	if len(f.args) > 0 {
		for i := range v {
			if w := f.args[min(i, len(f.args)-1)]; w != Any && !(v[i].K == None && (w == List || n.name == "contains")) {
				if err := need(w, i); err != nil {
					return Value{}, err
				}
			}
		}
	}
	switch n.name {
	case "round":
		d := 0
		if len(v) == 2 {
			d = whole(v[1].N)
		}
		if d < 0 || d > 10 {
			return Value{}, problem("Round to 0 to 10 decimals.")
		}
		return N(roundTo(v[0].N, d)), nil
	case "up", "down":
		u := big.NewRat(1, 1)
		if len(v) == 2 {
			u = v[1].N
		}
		if u.Sign() <= 0 {
			return Value{}, problem("“%s” needs a step above 0.", n.name)
		}
		return N(toward(v[0].N, u, n.name == "up")), nil
	case "min", "max":
		b := v[0]
		for _, x := range v[1:] {
			if c := x.N.Cmp(b.N); n.name == "min" && c < 0 || n.name == "max" && c > 0 {
				b = x
			}
		}
		return b, nil
	case "either":
		if v[0].K == None {
			return v[1], nil
		}
		return v[0], nil
	case "empty":
		return B(v[0].K == None || v[0].K == Rows && len(v[0].Rows) == 0), nil
	case "has":
		return B(slices.ContainsFunc(v[0].L, func(s string) bool { return strings.EqualFold(s, v[1].S) })), nil
	case "contains":
		return B(strings.Contains(strings.ToLower(v[0].S), strings.ToLower(v[1].S)) && v[1].S != ""), nil
	case "count":
		switch v[0].K {
		case List:
			return I(int64(len(v[0].L))), nil
		case Rows:
			return I(int64(len(v[0].Rows))), nil
		}
		return I(int64(len([]rune(v[0].Plain())))), nil
	case "join":
		s := ""
		for _, x := range v {
			if s += x.Plain(); len(s) > maxText {
				return Value{}, problem("A text became too long.")
			}
		}
		return T(s), nil
	case "today":
		return D(sc.Today), nil
	case "days":
		return I(int64(day(1).Sub(day(0)).Hours() / 24)), nil
	case "workdays":
		return I(workdays(day(0), day(1))), nil
	case "adddays", "addmonths":
		k := whole(v[1].N)
		if !v[1].N.IsInt() || k > 40000 || k < -40000 {
			return Value{}, problem("“%s” needs a whole number.", n.name)
		}
		t := day(0).AddDate(0, 0, k)
		if n.name == "addmonths" {
			d := day(0)
			first := time.Date(d.Year(), d.Month()+time.Month(k), 1, 0, 0, 0, 0, time.UTC)
			t = first.AddDate(0, 0, min(d.Day(), first.AddDate(0, 1, -1).Day())-1)
		}
		if _, err := ReadDate(t.Format("2006-01-02")); err != nil || t.Year() < 0 {
			return Value{}, problem("The date is too far away.")
		}
		return D(t.Format("2006-01-02")), nil
	case "years":
		a, b := day(0), day(1)
		if b.Before(a) {
			return Value{}, problem("The second date is before the first one.")
		}
		y := b.Year() - a.Year()
		if b.Month() < a.Month() || b.Month() == a.Month() && b.Day() < a.Day() {
			y--
		}
		return I(int64(y)), nil
	case "weekday":
		return I(int64((int(day(0).Weekday())+6)%7 + 1)), nil
	}
	return Value{}, errors.New("unknown function " + strconv.Quote(n.name))
}

func whole(r *big.Rat) int {
	if !r.IsInt() || !r.Num().IsInt64() || r.Num().Int64() > 1e6 || r.Num().Int64() < -1e6 {
		return 1 << 30
	}
	return int(r.Num().Int64())
}

func workdays(a, b time.Time) int64 {
	if b.Before(a) {
		return 0
	}
	n := int64(b.Sub(a).Hours()/24) + 1
	out := n / 7 * 5
	for i := range n % 7 {
		if d := a.AddDate(0, 0, int(i)).Weekday(); d != time.Saturday && d != time.Sunday {
			out++
		}
	}
	return out
}
