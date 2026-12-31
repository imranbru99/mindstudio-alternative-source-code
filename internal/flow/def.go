// Package flow describes an app for visitors: its screens, questions, steps and endings.
// It decides what comes next and what every value is, without a database and without a network.
package flow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

// Def is a whole app as its authors wrote it.
type Def struct {
	Name    string
	Intro   string
	Mode    string // form or chat
	Color   string
	Lang    string   // the language in which the app is written
	Langs   []string // further languages
	Screens []Screen
	Rules   Rules
	Words   map[string]map[string]string // language, place of the text, translation
}

// Rules say who may use the app, what is kept and how much it may cost.
type Rules struct {
	Door       string   // link, mail or members
	Allowed    []string // addresses or @domains for the door "mail"
	Frames     []string // websites that may show the app in a frame
	API        bool
	See        string // who reads the answers: nobody, manager or editor
	Days       int    // how long answers are kept
	Consent    string
	Mail       bool // a visitor can have the private link sent by mail
	Visitor    int  // begins per visitor and day
	Daily      int  // begins per day
	CallCents  int  // the most that one request to a model can cost
	MonthCents int  // the ceiling per month
	Full       string
	Contact    string
}

// Screen is one page of the app, one group of steps, or one ending.
type Screen struct {
	ID    string
	Kind  string // ask, work or result
	Title string
	Text  string
	When  string
	Items []Item
}

// Option is one possible answer.
type Option struct{ Key, Label string }

// Case is one line of a choose step.
type Case struct{ When, Formula string }

// Out is one field that a language model has to fill in.
type Out struct {
	Key, Label, Kind string // text, choice, yes, number, list or cited
	Options          []Option
	Plain            string // what stands there without a model
	Max              int
}

// Item is a question, a step or a part of a result.
type Item struct {
	Key, Kind string
	Label     string
	Help      string
	When      string
	Must      bool
	Min, Max  string
	Decimals  int
	Unit      string
	Options   []Option
	Formula   string // calc, total, the value of a lookup, the condition of rows
	Else      string // the replacement of lookup and fetch
	Table     string
	Match     string // equal or below
	Column    string
	Take      string
	Show      []string
	Limit     int
	Cases     []Case
	Text      string // the words of a text, a search or an instruction
	Link      string // the connection of fetch and send
	Path      string
	Pick      string
	Papers    []string
	Send      []string
	Fields    []Out
	Without   string // words or stop
}

// Kinds of items per kind of screen, in the order of the editor.
var Kinds = map[string][]string{
	"ask":    {"text", "long", "number", "choice", "many", "yes", "date", "email", "document", "file", "note"},
	"work":   {"calc", "lookup", "rows", "choose", "compose", "find", "model", "fetch", "send"},
	"result": {"part", "total", "table"},
}

// KindName is the name of a kind for the editor.
var KindName = map[string]string{
	"text": "Short text", "long": "Long text", "number": "Number", "choice": "One of several", "many": "Several of several", "yes": "Yes or no", "date": "Date", "email": "E-mail address", "document": "Document to read", "file": "File to hand over", "note": "Text without a question",
	"calc": "Calculate", "lookup": "Look up in a table", "rows": "Rows that fit", "choose": "Choose by conditions", "compose": "Put a text together", "find": "Find in papers", "model": "Ask a language model", "fetch": "Read from an address", "send": "Pass on to a system",
	"part": "Text", "total": "Large value", "table": "Table",
	"ask": "Questions", "work": "Steps", "result": "Ending",
}

// Colors are the paper colours of an app. The first is the ground, the second the ink on top.
var Colors = map[string][2]string{
	"rose": {"#f6c9c4", "#8f1f3a"}, "lemon": {"#f7df8c", "#6b4700"}, "mint": {"#b9e2c8", "#0f5a3c"}, "sky": {"#bcdcf2", "#124c78"}, "apricot": {"#fbd0a4", "#863b00"}, "lilac": {"#d9ccf1", "#4b2a86"},
}

// ColorNames lists the colours in a fixed order.
var ColorNames = []string{"rose", "lemon", "mint", "sky", "apricot", "lilac"}

// Question reports whether the item asks for something.
func (it *Item) Question() bool {
	return slices.Contains(Kinds["ask"], it.Kind) && it.Kind != "note"
}

// Reaches reports whether the step leaves this server.
func (it *Item) Reaches() bool { return it.Kind == "model" || it.Kind == "fetch" || it.Kind == "send" }

// Item finds an item by its key.
func (d *Def) Item(key string) (*Screen, *Item) {
	for i := range d.Screens {
		for j := range d.Screens[i].Items {
			if d.Screens[i].Items[j].Key == key {
				return &d.Screens[i], &d.Screens[i].Items[j]
			}
		}
	}
	return nil, nil
}

// Screen finds a screen by its id.
func (d *Def) Screen(id string) (*Screen, int) {
	for i := range d.Screens {
		if d.Screens[i].ID == id {
			return &d.Screens[i], i
		}
	}
	return nil, -1
}

// All lists the languages of the app.
func (d *Def) All() []string { return append([]string{d.Lang}, d.Langs...) }

// Has reports whether any step has the kind.
func (d *Def) Has(kind string) bool {
	return slices.ContainsFunc(d.Screens, func(s Screen) bool {
		return slices.ContainsFunc(s.Items, func(i Item) bool { return i.Kind == kind })
	})
}

// Snapshot is a version: the app with the tables, papers and names of connections of that moment.
type Snapshot struct {
	Def    Def
	Tables map[string]string // short name to CSV
	Papers map[string]Paper
}

// Paper is a text with a title in which apps can search.
type Paper struct{ Name, Text string }

// App is a snapshot that is ready for use.
type App struct {
	Snapshot
	tables map[string]*calc.Table
	exprs  map[string]*calc.Expr
	index  map[string][]Passage
}

// Open prepares a snapshot.
func Open(s Snapshot) (*App, error) {
	a := &App{Snapshot: s, tables: map[string]*calc.Table{}, exprs: map[string]*calc.Expr{}, index: map[string][]Passage{}}
	for k, v := range s.Tables {
		t, err := calc.ReadTable(k, v)
		if err != nil {
			return nil, fmt.Errorf("table %s: %w", k, err)
		}
		a.tables[k] = t
	}
	for k, p := range s.Papers {
		a.index[k] = Passages(p)
	}
	for _, sc := range s.Def.Screens {
		a.keep(sc.When)
		for _, it := range sc.Items {
			a.keep(it.When, it.Formula, it.Else)
			for _, c := range it.Cases {
				a.keep(c.When, c.Formula)
			}
		}
	}
	return a, nil
}

// keep reads formulas once. After this the app is only read, so many visitors can share it.
func (a *App) keep(src ...string) {
	for _, s := range src {
		if strings.TrimSpace(s) != "" && a.exprs[s] == nil {
			if e, err := calc.Parse(s); err == nil {
				a.exprs[s] = e
			}
		}
	}
}

func (a *App) expr(src string) (*calc.Expr, error) {
	if e := a.exprs[src]; e != nil {
		return e, nil
	}
	return calc.Parse(src)
}

// Table gives a prepared table.
func (a *App) Table(k string) *calc.Table { return a.tables[k] }

// Text is one text of the app that can be translated.
type Text struct{ Place, Where, Words string }

// Texts lists every text that visitors can see.
func (d *Def) Texts() []Text {
	out := []Text{}
	add := func(place, where, s string) {
		if strings.TrimSpace(s) != "" {
			out = append(out, Text{place, where, s})
		}
	}
	add("name", "Name", d.Name)
	add("intro", "Introduction", d.Intro)
	add("consent", "Consent", d.Rules.Consent)
	add("full", "When the app is full", d.Rules.Full)
	add("contact", "Contact", d.Rules.Contact)
	for _, s := range d.Screens {
		if s.Kind != "work" {
			add(s.ID+".title", "Screen", s.Title)
			add(s.ID+".text", "Text of the screen", s.Text)
		}
		for _, it := range s.Items {
			if s.Kind != "work" {
				add(it.Key+".label", KindName[it.Kind], it.Label)
				add(it.Key+".help", "Help", it.Help)
				add(it.Key+".unit", "Unit", it.Unit)
			}
			if it.Kind == "note" || it.Kind == "part" || it.Kind == "compose" {
				add(it.Key+".text", KindName[it.Kind], it.Text)
			}
			for _, o := range it.Options {
				add(it.Key+"="+o.Key, "Answer", o.Label)
			}
			for _, f := range it.Fields {
				if f.Kind != "choice" {
					add(it.Key+"."+f.Key+".plain", "Without a model", f.Plain)
				}
			}
		}
	}
	return out
}

// Say gives a text in a language, or the original.
func (d *Def) Say(lang, place, original string) string {
	if w := d.Words[lang][place]; lang != d.Lang && strings.TrimSpace(w) != "" {
		return w
	}
	return original
}
