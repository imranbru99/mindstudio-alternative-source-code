package flow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

// Finding is something to repair. Only hard ones stand in the way of a release.
type Finding struct {
	At, Where, Text string // At is the screen and item for the editor
	Hard            bool
}

// Connection is what the check needs to know about an address of another system.
type Connection struct{ Name, Kind string }

// Check looks for everything that can be known before the first visitor comes.
func (a *App) Check(conns map[string]Connection) []Finding {
	out, d := []Finding{}, &a.Def
	at, where := "", ""
	add := func(hard bool, f string, v ...any) {
		out = append(out, Finding{at, where, fmt.Sprintf(f, v...), hard})
	}
	env, all := calc.Env{}, map[string]bool{}
	for _, s := range d.Screens {
		for _, it := range s.Items {
			all[it.Key] = true
		}
	}
	formula := func(what, src string, want calc.Kind, env calc.Env) calc.Kind {
		if strings.TrimSpace(src) == "" {
			add(true, "%s is empty.", what)
			return calc.Any
		}
		e, err := calc.Parse(src)
		if err != nil {
			add(true, "%s: %v", what, err)
			return calc.Any
		}
		k, err := e.Check(env)
		if err != nil {
			for _, n := range e.Names() {
				if _, ok := env[n]; !ok && all[strings.Split(n, ".")[0]] {
					add(true, "%s uses “%s”, which comes later or on the same page. A condition can only look back, so nothing can go in circles.", what, n)
					return calc.Any
				}
			}
			add(true, "%s: %v", what, err)
			return calc.Any
		}
		if want != calc.Any && k != want && k != calc.Any {
			add(true, "%s gives %s, but %s is needed.", what, k, want)
		}
		return k
	}
	when := func(src string, env calc.Env) bool {
		if strings.TrimSpace(src) == "" {
			return false
		}
		formula("The condition", src, calc.Yes, env)
		return true
	}
	holes := func(what, s string, env calc.Env) {
		for _, h := range Holes(s) {
			if _, ok := env[h]; !ok {
				add(true, "%s uses {%s}, which is not known here.", what, h)
			}
		}
		left := hole.ReplaceAllString(s, "")
		if strings.Contains(left, "{") {
			add(false, "%s has a { that does not begin a value.", what)
		}
	}
	words := func(place, what, s string, env calc.Env) {
		holes(what, s, env)
		for _, l := range d.Langs {
			if w := d.Words[l][place]; w != "" {
				a, b := Holes(s), Holes(w)
				slices.Sort(a)
				slices.Sort(b)
				if !slices.Equal(slices.Compact(a), slices.Compact(b)) {
					add(true, "%s: the translation into %s uses other values than the original.", what, LangNames[l])
				}
			}
		}
	}
	if strings.TrimSpace(d.Name) == "" {
		add(true, "The app needs a name.")
	}
	if !slices.Contains(Langs, d.Lang) {
		add(true, "Choose the language of the app.")
	}
	if len(d.Screens) > 60 {
		add(true, "An app can have 60 screens.")
	}
	r := &d.Rules
	where = "Sharing"
	at = "share"
	if r.See != "nobody" && strings.TrimSpace(r.Consent) == "" {
		add(true, "People at your company read the answers. Write what for, so that visitors can agree.")
	}
	if r.Days < 1 || r.Days > 365 {
		add(true, "Answers can be kept for 1 to 365 days.")
	}
	if r.Door == "mail" && len(r.Allowed) == 0 {
		add(true, "The app is for certain mail addresses, but the list is empty.")
	}
	if r.Door == "members" && len(r.Frames) > 0 {
		add(true, "An app for signed-in people cannot be shown inside of other websites.")
	}
	if d.Has("model") && (r.CallCents < 1 || r.MonthCents < r.CallCents) {
		add(true, "The app asks a language model. Set what one request can cost at most, and a ceiling per month.")
	}
	at, where = "", ""
	ended, hasFile := false, false
	seen := map[string]bool{}
	for i := range d.Screens {
		s := &d.Screens[i]
		at, where = s.ID, either(s.Title, KindName[s.Kind]+" "+UInt(i+1))
		if ended {
			add(true, "Nobody can reach this screen, because the ending before it has no condition.")
		}
		cond := when(s.When, env)
		words(s.ID+".title", "The title", s.Title, env)
		words(s.ID+".text", "The text", s.Text, env)
		if len(s.Items) > 40 {
			add(true, "A screen can have 40 entries.")
		}
		if s.Kind == "ask" && strings.TrimSpace(s.Title) == "" && d.Mode != "chat" {
			add(false, "A title helps visitors, and is read out first by screen readers.")
		}
		if s.Kind == "work" && len(s.Items) == 0 {
			add(false, "This group has no steps.")
		}
		if s.Kind == "result" {
			if !cond {
				ended = true
			}
			if len(s.Items) == 0 && s.Text == "" {
				add(true, "This ending is empty.")
			}
		}
		page := calc.Env{} // questions of one page become known after the page
		for j := range s.Items {
			it := &s.Items[j]
			at, where = s.ID+"."+it.Key, either(it.Label, KindName[it.Kind])
			if err := calc.GoodKey(it.Key); err != nil {
				add(true, "%v", err)
			}
			if seen[it.Key] {
				add(true, "The short name “%s” is used twice.", it.Key)
			}
			seen[it.Key] = true
			if !slices.Contains(Kinds[s.Kind], it.Kind) {
				add(true, "“%s” does not belong on this screen.", it.Kind)
				continue
			}
			may := when(it.When, env)
			if s.Kind != "work" { // steps of one group run together or not at all
				may = may || cond
			}
			words(it.Key+".label", "The wording", it.Label, env)
			words(it.Key+".help", "The help", it.Help, env)
			know := func(k calc.Kind, o []string, m bool) {
				page[it.Key] = calc.Sym{K: k, Options: o, Maybe: m || may}
			}
			opts := func(os []Option, least int) []string {
				ks := []string{}
				for _, o := range os {
					if o.Key == "" || slices.Contains(ks, o.Key) {
						add(true, "Each answer needs a short name of its own.")
					}
					ks = append(ks, o.Key)
				}
				if len(ks) < least || len(ks) > 100 {
					add(true, "Give %d to 100 answers to choose from.", least)
				}
				return ks
			}
			table := func(k string) *calc.Table {
				t := a.tables[k]
				if t == nil {
					add(true, "Choose a table that exists.")
				}
				return t
			}
			col := func(t *calc.Table, k string) (calc.Kind, bool) {
				if t == nil {
					return calc.Any, false
				}
				if i, ok := t.Col(k); ok {
					return t.Cols[i].K, true
				}
				add(true, "The table has no column “%s”. It has: %s.", k, t.Keys())
				return calc.Any, false
			}
			send := func() {
				for _, k := range it.Send {
					if _, ok := env[k]; !ok {
						add(true, "“%s” is not known here and cannot be handed to the step.", k)
					}
				}
			}
			if it.Question() && strings.TrimSpace(it.Label) == "" {
				add(true, "The question has no wording.")
			}
			switch it.Kind {
			case "text", "long", "email", "document":
				know(calc.Text, nil, !it.Must)
			case "file":
				hasFile = true
				know(calc.Text, nil, !it.Must)
				if r.See == "nobody" {
					add(false, "Nobody reads the answers, so nobody will see this file.")
				}
			case "number", "date":
				read := func(s string) (value, bool) {
					if s == "" {
						return value{}, false
					}
					if it.Kind == "date" {
						if _, err := calc.ReadDate(s); err != nil {
							add(true, "The limits must be dates.")
							return value{}, false
						}
						return calc.T(s), true
					}
					n, err := calc.ReadNumber(s, false)
					if err != nil {
						add(true, "The limits must be numbers, with a point before the decimals.")
						return value{}, false
					}
					return calc.N(n), true
				}
				lo, ok1 := read(it.Min)
				hi, ok2 := read(it.Max)
				if ok1 && ok2 && (it.Kind == "date" && lo.S > hi.S || it.Kind == "number" && lo.N.Cmp(hi.N) > 0) {
					add(true, "The lower limit is above the upper limit.")
				}
				if it.Kind == "date" {
					know(calc.Date, nil, !it.Must)
				} else {
					know(calc.Num, nil, !it.Must)
				}
			case "yes":
				know(calc.Yes, nil, !it.Must)
			case "choice":
				know(calc.Text, opts(it.Options, 2), !it.Must)
			case "many":
				know(calc.List, opts(it.Options, 1), false)
			case "note":
				words(it.Key+".text", "The text", it.Text, env)
			case "calc":
				know(formula("The formula", it.Formula, calc.Any, env), nil, false)
			case "lookup":
				t := table(it.Table)
				k, ok := col(t, it.Column)
				got := formula("The value to look up", it.Formula, calc.Any, env)
				if ok && got != calc.Any && k != calc.Text && got != k {
					add(true, "The column “%s” holds %s, but %s is looked up.", it.Column, k, got)
				}
				if it.Match == "below" && k == calc.Text {
					add(true, "“The nearest row below” needs a column of numbers or dates.")
				}
				take, ok := col(t, it.Take)
				if strings.TrimSpace(it.Else) != "" {
					e := formula("The replacement", it.Else, calc.Any, env)
					if ok && e != calc.Any && e != take {
						add(true, "The replacement is %s, but the column “%s” holds %s.", e, it.Take, take)
					}
				} else {
					add(false, "Without a replacement, the app stops when the table has no fitting row.")
				}
				know(take, nil, false)
			case "rows":
				t := table(it.Table)
				more := calc.Env{}
				for k, v := range env {
					more[k] = v
				}
				if t != nil {
					for i, c := range t.Cols {
						gap := slices.ContainsFunc(t.Raw, func(r []string) bool { return i >= len(r) || strings.TrimSpace(r[i]) == "" })
						more["row."+c.Key] = calc.Sym{K: c.K, Maybe: gap}
					}
					if len(it.Show) == 0 {
						add(true, "Choose the columns to show.")
					}
					for _, c := range it.Show {
						col(t, c)
					}
					formula("The condition for a row", it.Formula, calc.Yes, more)
				}
				know(calc.Rows, nil, false)
			case "choose":
				k, last := calc.Any, false
				for n, c := range it.Cases {
					if last {
						add(true, "The lines after “all other cases” are never used.")
						break
					}
					if strings.TrimSpace(c.When) != "" {
						formula("Condition "+UInt(n+1), c.When, calc.Yes, env)
					} else {
						last = true
					}
					got := formula("Value "+UInt(n+1), c.Formula, calc.Any, env)
					if k != calc.Any && got != calc.Any && got != k {
						add(true, "All values must be of the same kind, not %s and %s.", k, got)
					}
					if k == calc.Any {
						k = got
					}
				}
				if len(it.Cases) == 0 {
					add(true, "Add at least one line.")
				} else if !last {
					add(false, "There is no line for all other cases. The app stops when no condition fits.")
				}
				know(k, nil, false)
			case "compose":
				if strings.TrimSpace(it.Text) == "" {
					add(true, "The text is empty.")
				}
				words(it.Key+".text", "The text", it.Text, env)
				know(calc.Text, nil, false)
			case "find":
				if strings.TrimSpace(it.Text) == "" {
					add(true, "Say what to look for, for example {question}.")
				}
				holes("The search", it.Text, env)
				if len(it.Papers) == 0 {
					add(true, "Choose at least one paper.")
				}
				for _, p := range it.Papers {
					if _, ok := a.Papers[p]; !ok {
						add(true, "The paper “%s” does not exist.", p)
					}
				}
				know(calc.Rows, nil, false)
			case "model":
				if strings.TrimSpace(it.Text) == "" {
					add(true, "Describe the task for the model.")
				}
				if len(Holes(it.Text)) > 0 {
					add(true, "The task stays the same for all visitors. Hand values over with the list below instead of { }.")
				}
				if len(it.Send) == 0 {
					add(true, "Choose what the model may see.")
				}
				send()
				if len(it.Fields) == 0 || len(it.Fields) > 12 {
					add(true, "Name 1 to 12 fields that the model fills in.")
				}
				fk := map[string]bool{}
				for _, f := range it.Fields {
					if err := calc.GoodKey(f.Key); err != nil || fk[f.Key] {
						add(true, "Each field needs a short name of its own, in small letters.")
					}
					fk[f.Key] = true
					sym := calc.Sym{K: calc.Text, Maybe: may}
					switch f.Kind {
					case "choice":
						sym.Options = opts(f.Options, 2)
					case "yes":
						sym.K = calc.Yes
					case "number":
						sym.K = calc.Num
					case "list":
						sym.K = calc.List
					case "cited":
						ok := slices.ContainsFunc(it.Send, func(k string) bool { return env[k].K == calc.Rows })
						if !ok {
							add(true, "Statements with a source need a step “Find in papers” among the values.")
						}
					case "text":
					default:
						add(true, "Choose what kind of field “%s” is.", f.Key)
					}
					if it.Without != "stop" && f.Plain == "" && (f.Kind == "text" || f.Kind == "list") {
						add(true, "Write what stands in “%s” when there is no model.", either(f.Label, f.Key))
					}
					words(it.Key+"."+f.Key+".plain", "The prepared text", f.Plain, env)
					page[it.Key+"."+f.Key] = sym
				}
			case "fetch", "send":
				c, ok := conns[it.Link]
				if !ok || c.Kind != map[string]string{"fetch": "read", "send": "send"}[it.Kind] {
					add(true, "Choose a connection for this. A manager sets them up under Connections.")
				}
				send()
				if it.Kind == "send" {
					if len(it.Send) == 0 {
						add(true, "Choose what is passed on.")
					}
					know(calc.Yes, nil, false)
					break
				}
				holes("The address", it.Path, env)
				k := calc.Text
				if it.Take == "number" {
					k = calc.Num
				}
				if strings.TrimSpace(it.Else) != "" {
					formula("The replacement", it.Else, k, env)
				} else {
					add(false, "Without a replacement, the app stops when the address does not answer.")
				}
				know(k, nil, false)
			case "part":
				if strings.TrimSpace(it.Text) == "" {
					add(true, "The text is empty.")
				}
				words(it.Key+".text", "The text", it.Text, env)
			case "total":
				formula("The value", it.Formula, calc.Any, env)
			case "table":
				if env[it.Table].K != calc.Rows {
					add(true, "Choose a step that gives rows.")
				}
			}
			if s.Kind == "work" { // steps see the steps before them
				for k, v := range page {
					env[k] = v
				}
			}
		}
		for k, v := range page {
			v.Maybe = v.Maybe || cond
			env[k] = v
		}
	}
	at, where = "", ""
	if !ended {
		add(true, "The app needs an ending without a condition, so that nobody is left without a result.")
	}
	if hasFile && r.Days > 180 {
		add(false, "Files of visitors are kept for more than half a year. Is this necessary?")
	}
	for _, l := range d.Langs {
		n := 0
		for _, t := range d.Texts() {
			if d.Words[l][t.Place] == "" {
				n++
			}
		}
		if n > 0 {
			at, where = "words", LangNames[l]
			add(false, "%d texts have no translation. Visitors see the original there.", n)
		}
	}
	return out
}

// Known lists the names that can be used at a place, for the editor.
func (a *App) Known(screen, item string) []string {
	out := []string{}
	for _, s := range a.Def.Screens {
		if s.ID == screen && s.Kind != "work" {
			break
		}
		for _, it := range s.Items {
			if s.ID == screen && it.Key == item {
				return out
			}
			for _, f := range it.Fields {
				out = append(out, it.Key+"."+f.Key)
			}
			if len(it.Fields) == 0 && it.Kind != "note" && s.Kind != "result" {
				out = append(out, it.Key)
			}
		}
		if s.ID == screen {
			break
		}
	}
	return out
}

// Example is an invented visitor with what has to come out.
type Example struct {
	Name    string
	Answers Answers
	Given   map[string]map[string]string // the outcomes of steps that leave the server
	Expect  []string                     // conditions that must be true at the end
	Day     string
}

// Verdict is the outcome of an example.
type Verdict struct {
	Name string
	Good bool
	Why  string
}

// Try runs an example without leaving the server. Steps outside get the outcomes that the example gives them.
func (a *App) Try(ex Example) (Verdict, State) {
	v := Verdict{Name: ex.Name}
	calls := map[string]Call{}
	clean := Answers{}
	for k, raw := range ex.Answers {
		if _, it := a.Def.Item(k); it != nil && it.Question() {
			c := *it // examples are kept in the neutral form, with a point before the decimals
			r, err := Read(&c, raw, "en")
			if err != nil {
				v.Why = fmt.Sprintf("“%s”: %v", either(it.Label, k), err)
				return v, State{}
			}
			clean[k] = r
		} else if strings.HasPrefix(k, "~") {
			clean[k] = []string{}
		}
	}
	for range 200 {
		st := a.Walk(Input{Answers: clean, Calls: calls, Day: ex.Day, Lang: a.Def.Lang})
		switch {
		case st.Stuck != "":
			v.Why = st.Stuck
			return v, st
		case st.Need != nil:
			it := st.Need.Item
			c := Call{Status: "done", How: "given", Out: ex.Given[it.Key]}
			if c.Out == nil {
				c.Status, c.How = "failed", "" // as if nobody answered
			}
			if it.Kind == "send" {
				c.Status, c.How = "done", "trial"
			}
			calls[st.Need.Mark] = c
			continue
		case st.At >= 0:
			stop := st.Stops[st.At]
			ask := false
			for _, it := range stop.Items {
				if _, ok := clean[it.Key]; !ok && it.Question() {
					if ask = true; it.Must {
						v.Why = fmt.Sprintf("“%s” has no answer in this example.", either(it.Label, it.Key))
						return v, st
					}
					clean[it.Key] = []string{}
				}
			}
			if !ask {
				clean["~"+stop.ID] = []string{}
			}
			continue
		}
		sc := calc.Scope{Vars: st.Vars, Today: ex.Day}
		if _, err := a.Result(st, ex.Day, a.Def.Lang); err != nil {
			v.Why = "The ending: " + err.Error()
			return v, st
		}
		if len(ex.Expect) == 0 {
			v.Why = "Nothing is expected of this example."
			return v, st
		}
		for _, x := range ex.Expect {
			e, err := calc.Parse(x)
			if err == nil {
				var ok bool
				if ok, err = e.True(sc); err == nil && !ok {
					had := []string{}
					for _, n := range e.Names() {
						had = append(had, n+" is "+either(Trunc(st.Vars[n].Plain(), 80), "without a value"))
					}
					v.Why = "Expected " + x + ", but " + strings.Join(had, ", ") + "."
					return v, st
				}
			}
			if err != nil {
				v.Why = "Expected " + x + ": " + err.Error()
				return v, st
			}
		}
		v.Good = true
		return v, st
	}
	v.Why = "The app did not reach an ending."
	return v, State{}
}
