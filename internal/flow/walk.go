package flow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

type value = calc.Value

// Answers are what a visitor said, in a neutral form. A question that was seen and left empty has an empty list.
type Answers map[string][]string

// Call is the outcome of a step that leaves this server. Calls are kept by their mark, so a changed question has no answer yet
// and a question that was paid for once is not paid for again.
type Call struct {
	Status string            // queued, out, done, failed or unsure
	Out    map[string]string // the fields
	How    string            // model, words, read, sent, trial
	Note   string
}

// Need is a step that has to leave the server before the app can go on.
type Need struct {
	Item  *Item
	Mark  string
	Data  map[string]string // the values the step may see, by their labels
	Path  string            // the address of a fetch
	Finds [][]string        // passages for a model
}

// Stop is one page with questions.
type Stop struct {
	ID     string
	Screen *Screen
	Items  []*Item
}

// Line is one worked out value, for the people who answer for the app.
type Line struct{ Key, Label, Kind, Value, How string }

// State is where a visitor stands.
type State struct {
	Vars  map[string]value
	How   map[string]string // how each step got its value
	Stops []Stop            // the pages so far; the last one can be without answers
	At    int               // the first page without answers, or -1
	Need  *Need
	Busy  bool    // a call is on its way
	Stuck string  // why the app cannot go on
	Where string  // the step or screen at which it stopped
	End   *Screen // the ending
	Sent  bool    // something was passed on, so earlier answers cannot change any more
	Gone  []string
}

// Input is everything that decides a state.
type Input struct {
	Answers Answers
	Calls   map[string]Call // by mark
	Day     string          // the date on which the visitor began
	Lang    string
}

// Walk follows the app from the first screen as far as the answers reach.
func (a *App) Walk(in Input) State {
	st := State{Vars: map[string]value{}, How: map[string]string{}, At: -1}
	sc := calc.Scope{Vars: st.Vars, Today: in.Day}
	stuck := func(where string, err error) State {
		st.Stuck, st.Where = err.Error(), where
		return st
	}
	when := func(src string) (bool, error) {
		if strings.TrimSpace(src) == "" {
			return true, nil
		}
		e, err := a.expr(src)
		if err != nil {
			return false, err
		}
		return e.True(sc)
	}
	for i := range a.Def.Screens {
		s := &a.Def.Screens[i]
		ok, err := when(s.When)
		if err != nil {
			return stuck(s.ID, err)
		}
		if !ok {
			for j := range s.Items {
				st.Gone = append(st.Gone, s.Items[j].Key)
			}
			st.Gone = append(st.Gone, "~"+s.ID)
			continue
		}
		switch s.Kind {
		case "result":
			st.End = s
			return st
		case "ask":
			seen := []*Item{}
			for j := range s.Items {
				it := &s.Items[j]
				ok, err := when(it.When)
				if err != nil {
					return stuck(it.Key, err)
				}
				if ok {
					seen = append(seen, it)
				} else {
					st.Gone = append(st.Gone, it.Key)
				}
			}
			for _, stop := range a.stops(s, seen) {
				st.Stops = append(st.Stops, stop)
				done := true
				for _, it := range stop.Items {
					if it.Question() {
						if _, ok := in.Answers[it.Key]; !ok {
							done = false
						}
					}
				}
				if len(stop.Items) == 0 || !slices.ContainsFunc(stop.Items, (*Item).Question) {
					_, done = in.Answers["~"+stop.ID]
				}
				if !done {
					st.At = len(st.Stops) - 1
					return st
				}
			}
			for _, it := range seen {
				if it.Question() {
					st.Vars[it.Key] = typed(it, in.Answers[it.Key])
				}
			}
		case "work":
			for j := range s.Items {
				it := &s.Items[j]
				ok, err := when(it.When)
				if err != nil {
					return stuck(it.Key, err)
				}
				if !ok {
					continue
				}
				if !it.Reaches() {
					v, err := a.exact(it, sc, in.Lang)
					if err != nil {
						return stuck(it.Key, err)
					}
					st.Vars[it.Key], st.How[it.Key] = v, "exact"
					continue
				}
				need, err := a.need(it, sc, in.Lang)
				if err != nil {
					return stuck(it.Key, err)
				}
				c, ok := in.Calls[need.Mark]
				if !ok {
					st.Need, st.Where = need, it.Key
					return st
				}
				if it.Kind == "send" {
					st.Sent = true
				}
				if c.Status == "queued" || c.Status == "out" {
					st.Busy, st.Where = true, it.Key
					return st
				}
				if err := a.take(it, c, need, sc, in.Lang, &st); err != nil {
					return stuck(it.Key, err)
				}
			}
		}
	}
	return stuck("", calc.Problem("The app has no ending for these answers."))
}

func (a *App) stops(s *Screen, seen []*Item) []Stop {
	if len(seen) == 0 && len(s.Items) > 0 {
		return nil // every question of this screen is hidden
	}
	if a.Def.Mode != "chat" {
		return []Stop{{s.ID, s, seen}}
	}
	out, hold := []Stop{}, []*Item{}
	for _, it := range seen {
		hold = append(hold, it)
		if it.Question() {
			out, hold = append(out, Stop{s.ID + "." + it.Key, s, hold}), nil
		}
	}
	if len(hold) > 0 || len(out) == 0 {
		out = append(out, Stop{s.ID, s, hold})
	}
	return out
}

// typed turns a stored answer into a value.
func typed(it *Item, raw []string) value {
	if len(raw) == 0 {
		if it.Kind == "many" {
			return calc.L(nil)
		}
		return value{}
	}
	switch it.Kind {
	case "number":
		n, err := calc.ReadNumber(raw[0], false)
		if err != nil {
			return value{}
		}
		return calc.N(n)
	case "yes":
		return calc.B(raw[0] == "yes")
	case "date":
		return calc.D(raw[0])
	case "many":
		return calc.L(raw)
	}
	return calc.T(raw[0])
}

func (a *App) formula(src string, sc calc.Scope) (value, error) {
	e, err := a.expr(src)
	if err != nil {
		return value{}, err
	}
	return e.Eval(sc)
}

// exact works out a step that needs nothing from outside.
func (a *App) exact(it *Item, sc calc.Scope, lang string) (value, error) {
	switch it.Kind {
	case "calc":
		return a.formula(it.Formula, sc)
	case "choose":
		for _, c := range it.Cases {
			ok := strings.TrimSpace(c.When) == ""
			if !ok {
				e, err := a.expr(c.When)
				if err != nil {
					return value{}, err
				}
				if ok, err = e.True(sc); err != nil {
					return value{}, err
				}
			}
			if ok {
				return a.formula(c.Formula, sc)
			}
		}
		return value{}, calc.Problem("None of the conditions fits, and there is no line for all other cases.")
	case "compose":
		s := a.fill(a.Def.Say(lang, it.Key+".text", it.Text), sc.Vars, lang)
		if len(s) > 20000 {
			return value{}, calc.Problem("A text became too long.")
		}
		return calc.T(s), nil
	case "find":
		return a.find(it, a.fill(it.Text, sc.Vars, lang)), nil
	}
	t := a.tables[it.Table]
	if t == nil {
		return value{}, calc.Problem("The table is missing.")
	}
	if it.Kind == "lookup" {
		v, err := a.formula(it.Formula, sc)
		if err != nil {
			return value{}, err
		}
		col, ok1 := t.Col(it.Column)
		take, ok2 := t.Col(it.Take)
		if !ok1 || !ok2 {
			return value{}, calc.Problem("A column of the table is missing.")
		}
		got, ok, err := t.Lookup(col, v, it.Match == "below", take)
		if err != nil {
			return value{}, err
		}
		if ok && got.K != calc.None {
			return got, nil
		}
		if strings.TrimSpace(it.Else) != "" {
			return a.formula(it.Else, sc)
		}
		return value{}, calc.Problem("The table “" + it.Table + "” has no row for “" + v.Plain() + "”.")
	}
	// rows that fit
	e, err := a.expr(it.Formula)
	if err != nil {
		return value{}, err
	}
	vars := map[string]value{}
	for k, v := range sc.Vars {
		vars[k] = v
	}
	cols, out := []int{}, value{K: calc.Rows}
	for _, k := range it.Show {
		if c, ok := t.Col(k); ok {
			cols, out.Head = append(cols, c), append(out.Head, t.Cols[c].Title)
		}
	}
	for i, r := range t.Cells {
		for j, c := range t.Cols {
			vars["row."+c.Key] = r[j]
		}
		ok, err := e.True(calc.Scope{Vars: vars, Today: sc.Today})
		if err != nil {
			return value{}, err
		}
		if ok {
			line := []string{}
			for _, c := range cols {
				line = append(line, t.Raw[i][c])
			}
			if out.Rows = append(out.Rows, line); len(out.Rows) >= max(1, min(it.Limit, 100)) {
				break
			}
		}
	}
	return out, nil
}

// need collects what a step may see, and marks it, so that the same question is never paid twice.
func (a *App) need(it *Item, sc calc.Scope, lang string) (*Need, error) {
	n := &Need{Item: it, Data: map[string]string{}}
	for _, k := range it.Send {
		v, ok := sc.Vars[k]
		if !ok || v.K == calc.None {
			continue
		}
		if v.K == calc.Rows {
			n.Finds = append(n.Finds, v.Rows...)
			continue
		}
		n.Data[k] = v.Plain()
	}
	if it.Kind == "fetch" {
		n.Path = a.path(it.Path, sc.Vars)
	}
	def, _ := json.Marshal(it)
	data, _ := json.Marshal([]any{n.Data, n.Path, n.Finds, lang})
	h := sha256.Sum256(append(def, data...))
	n.Mark = hex.EncodeToString(h[:12])
	return n, nil
}

// take puts the outcome of a call into the values.
func (a *App) take(it *Item, c Call, n *Need, sc calc.Scope, lang string, st *State) error {
	st.How[it.Key] = c.How
	switch it.Kind {
	case "send":
		st.Vars[it.Key] = calc.B(c.Status == "done" && c.How != "trial")
		if c.Status != "done" {
			st.How[it.Key] = c.Status
		}
		return nil
	case "fetch":
		if c.Status == "done" {
			if it.Take == "number" {
				r, err := calc.ReadNumber(c.Out["value"], false)
				if err == nil {
					st.Vars[it.Key] = calc.N(r)
					return nil
				}
			} else {
				st.Vars[it.Key] = calc.T(c.Out["value"])
				return nil
			}
		}
		if strings.TrimSpace(it.Else) == "" {
			return calc.Problem("The other system gave no usable answer.")
		}
		v, err := a.formula(it.Else, sc)
		st.Vars[it.Key], st.How[it.Key] = v, "replacement"
		return err
	}
	out := c.Out
	if c.Status != "done" {
		if it.Without == "stop" {
			return calc.Problem("The language model gave no usable answer.")
		}
		out, st.How[it.Key] = a.ByWords(it, n, sc.Vars, lang), "words"
	}
	for _, f := range it.Fields {
		k, s := it.Key+"."+f.Key, out[f.Key]
		switch f.Kind {
		case "number":
			r, err := calc.ReadNumber(s, false)
			if err != nil {
				return calc.Problem("The language model gave no usable number.")
			}
			st.Vars[k] = calc.N(r)
		case "yes":
			st.Vars[k] = calc.B(s == "yes")
		case "list":
			l := []string{}
			for _, x := range strings.Split(s, "\n") {
				if x = strings.TrimSpace(x); x != "" {
					l = append(l, x)
				}
			}
			st.Vars[k] = calc.L(l)
		default:
			st.Vars[k] = calc.T(s)
		}
		st.How[k] = st.How[it.Key]
	}
	return nil
}

// Dependents finds every question whose wording or condition rests on the changed answers.
// Steps in between pass a change on.
func (d *Def) Dependents(changed []string) []string {
	moved := map[string]bool{}
	for _, k := range changed {
		moved[k] = true
	}
	touches := func(formulas []string, texts ...string) bool {
		for _, f := range formulas {
			if e, err := calc.Parse(f); err == nil {
				for _, n := range e.Names() {
					if moved[n] || moved[strings.Split(n, ".")[0]] {
						return true
					}
				}
			}
		}
		for _, t := range texts {
			for _, n := range Holes(t) {
				if moved[n] || moved[strings.Split(n, ".")[0]] {
					return true
				}
			}
		}
		return false
	}
	out := []string{}
	for _, s := range d.Screens {
		all := touches([]string{s.When}, s.Title, s.Text)
		for _, it := range s.Items {
			fs := []string{it.When, it.Formula, it.Else}
			for _, c := range it.Cases {
				fs = append(fs, c.When, c.Formula)
			}
			hit := all || touches(fs, it.Label, it.Help, it.Text, it.Path) || slices.ContainsFunc(it.Send, func(k string) bool { return moved[k] || moved[strings.Split(k, ".")[0]] })
			for _, f := range it.Fields {
				hit = hit || touches(nil, f.Plain)
			}
			if !hit || moved[it.Key] {
				continue
			}
			moved[it.Key] = true
			if it.Question() {
				out = append(out, it.Key)
			}
		}
	}
	return out
}

// Lines lists every value of a state in the order of the app.
func (a *App) Lines(st State, lang string) []Line {
	out := []Line{}
	for _, s := range a.Def.Screens {
		for i := range s.Items {
			it := &s.Items[i]
			keys := []string{it.Key}
			for _, f := range it.Fields {
				keys = append(keys, it.Key+"."+f.Key)
			}
			for _, k := range keys {
				v, ok := st.Vars[k]
				if !ok {
					continue
				}
				l := it.Label
				if it.Question() {
					l = a.fill(a.Def.Say(lang, it.Key+".label", it.Label), st.Vars, lang)
				}
				for _, f := range it.Fields {
					if k == it.Key+"."+f.Key {
						l = f.Label
					}
				}
				out = append(out, Line{k, l, it.Kind, a.Show(k, v, -1, lang), st.How[k]})
			}
		}
	}
	return out
}
