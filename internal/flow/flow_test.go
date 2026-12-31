package flow

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

func sample() Snapshot {
	return Snapshot{
		Tables: map[string]string{"rates": "City,Rate,Floors\nOslo,95.50,3\nRome,61,8\n"},
		Papers: map[string]Paper{"rules": {"House rules", "# Refunds\nMoney comes back within 14 days.\n\nVouchers are never refunded.\n\n# Opening\n- Monday to Friday from nine."}},
		Def: Def{Name: "Trip", Lang: "en", Langs: []string{"de"}, Mode: "form", Words: map[string]map[string]string{"de": {"city=oslo": "Oslo (NO)", "end.text": "**{who}** in {city}: {total:2}"}},
			Rules: Rules{See: "nobody", Days: 30, CallCents: 2, MonthCents: 100, Door: "link"},
			Screens: []Screen{
				{ID: "s1", Kind: "ask", Title: "Trip", Items: []Item{
					{Key: "who", Kind: "text", Label: "Name", Must: true},
					{Key: "city", Kind: "choice", Label: "City", Must: true, Options: []Option{{"oslo", "Oslo"}, {"rome", "Rome"}, {"bonn", "Bonn"}}},
					{Key: "days", Kind: "number", Label: "Days", Must: true, Min: "1", Max: "60", Decimals: 1}}},
				{ID: "s2", Kind: "ask", Title: "More about {city}", When: `city <> "bonn"`, Items: []Item{
					{Key: "hotel", Kind: "yes", Label: "Hotel?", Must: true},
					{Key: "stars", Kind: "number", Label: "Stars"}}},
				{ID: "s3", Kind: "ask", Title: "Night", When: "hotel", Items: []Item{{Key: "price", Kind: "number", Label: "Price", Must: true, Decimals: 2}}},
				{ID: "w1", Kind: "work", Items: []Item{
					{Key: "rate", Kind: "lookup", Table: "rates", Column: "city", Match: "equal", Formula: "city", Take: "rate", Else: "40"},
					{Key: "total", Kind: "calc", Formula: "round(rate * days + either(price, 0), 2)"},
					{Key: "found", Kind: "find", Text: "refund {who}", Papers: []string{"rules"}, Limit: 3},
					{Key: "ask", Kind: "model", Text: "Judge the trip.", Send: []string{"who", "found"}, Without: "words", Fields: []Out{{Key: "kind", Label: "Kind", Kind: "choice", Options: []Option{{"money", "refund, money"}, {"other", "anything else"}}}, {Key: "note", Label: "Note", Kind: "text", Plain: "Dear {who}"}, {Key: "facts", Label: "Facts", Kind: "cited", Plain: "none"}}}}},
				{ID: "end", Kind: "result", Text: "**{who}** in {city}: {total:2}", Items: []Item{{Key: "sum", Kind: "total", Label: "Total", Formula: "total", Decimals: 2, Unit: "EUR"}, {Key: "p", Kind: "part", Text: "{ask.note}\n\n{found}"}}},
			}}}
}

func open(t *testing.T, s Snapshot) *App {
	t.Helper()
	a, err := Open(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSampleIsGood(t *testing.T) {
	for _, f := range open(t, sample()).Check(nil) {
		if f.Hard {
			t.Error(f)
		}
	}
}

func TestWalk(t *testing.T) {
	a := open(t, sample())
	in := Input{Answers: Answers{}, Calls: map[string]Call{}, Day: "2026-05-04", Lang: "de"}
	if st := a.Walk(in); st.At != 0 || st.Stops[0].ID != "s1" {
		t.Fatal(st)
	}
	in.Answers = Answers{"who": {"**Ann** {total} <b>"}, "city": {"rome"}, "days": {"2.5"}}
	if st := a.Walk(in); st.Stops[st.At].ID != "s2" {
		t.Fatal(st)
	}
	in.Answers["hotel"], in.Answers["stars"], in.Answers["price"] = []string{"no"}, []string{}, []string{"100"}
	st := a.Walk(in)
	if st.Need == nil || st.Vars["total"].Plain() != "152.5" {
		t.Fatal("an answer to a question that is not asked was used", st.Vars["total"].Plain())
	}
	if !strings.Contains(strings.Join(st.Gone, " "), "price") {
		t.Error("the hidden answer is not reported", st.Gone)
	}
	if len(st.Need.Data) != 1 || len(st.Need.Finds) == 0 {
		t.Error("the step sees more or less than it was given", st.Need)
	}
	in.Calls[st.Need.Mark] = Call{Status: "failed"}
	st = a.Walk(in)
	if st.End == nil || st.How["ask.note"] != "words" || st.Vars["ask.kind"].S != "other" {
		t.Fatal(st.Stuck, st.How)
	}
	bs, err := a.Result(st, in.Day, "de")
	if err != nil {
		t.Fatal(err)
	}
	h := string(HTML(bs, "de"))
	if !strings.Contains(h, "<b>**Ann** {total} &lt;b&gt;</b> in Rome: 152,50") || !strings.Contains(h, "152,50 EUR") || strings.Contains(h, "<b>Ann") {
		t.Error("words of a visitor became markup or values", h)
	}
	in.Answers["days"] = []string{"3"}
	if st = a.Walk(in); st.Need != nil {
		t.Error("an unchanged question to the model is asked again")
	}
	in.Answers["who"] = []string{"Bob"}
	if st = a.Walk(in); st.Need == nil {
		t.Error("a changed question kept the old answer")
	}
	in.Answers["city"] = []string{"bonn"}
	if st = a.Walk(in); st.Vars["rate"].Plain() != "40" || st.Vars["hotel"].K != calc.None {
		t.Error("the replacement", st.Vars["rate"].Plain())
	}
	if got := fmt.Sprint(a.Def.Dependents([]string{"city"})); got != "[hotel stars price]" {
		t.Error(got)
	}
	if got := a.Def.Dependents([]string{"days"}); len(got) != 0 {
		t.Error(got)
	}
}

func TestChat(t *testing.T) {
	s := sample()
	s.Def.Mode = "chat"
	a := open(t, s)
	in := Input{Answers: Answers{"who": {"A"}}, Day: "2026-05-04", Lang: "en"}
	st := a.Walk(in)
	if len(st.Stops) != 2 || st.Stops[1].ID != "s1.city" || st.At != 1 {
		t.Fatal(st.Stops, st.At)
	}
}

func TestCheckFinds(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Snapshot)
		want   string
	}{
		"circle":      {func(s *Snapshot) { s.Def.Screens[0].When = "hotel" }, "circles"},
		"same page":   {func(s *Snapshot) { s.Def.Screens[0].Items[1].When = `who = "x"` }, "circles"},
		"self":        {func(s *Snapshot) { s.Def.Screens[3].Items[1].Formula = "total + 1" }, "circles"},
		"typo":        {func(s *Snapshot) { s.Def.Screens[1].When = `city = "roma"` }, "The answers are"},
		"no end":      {func(s *Snapshot) { s.Def.Screens[4].When = "hotel" }, "needs an ending"},
		"behind end":  {func(s *Snapshot) { s.Def.Screens = append(s.Def.Screens, Screen{ID: "z", Kind: "ask"}) }, "Nobody can reach"},
		"optional":    {func(s *Snapshot) { s.Def.Screens[3].Items[1].Formula = "rate * stars" }, "either(stars"},
		"column":      {func(s *Snapshot) { s.Def.Screens[3].Items[0].Take = "prize" }, "It has: city, rate, floors"},
		"translation": {func(s *Snapshot) { s.Def.Words["de"]["end.text"] = "{who}" }, "other values"},
		"consent":     {func(s *Snapshot) { s.Def.Rules.See = "editor" }, "Write what for"},
		"model task":  {func(s *Snapshot) { s.Def.Screens[3].Items[3].Text = "Judge {who}" }, "stays the same"},
		"ceiling":     {func(s *Snapshot) { s.Def.Rules.MonthCents = 1 }, "ceiling"},
		"frame":       {func(s *Snapshot) { s.Def.Rules.Door, s.Def.Rules.Frames = "members", []string{"https://a.example"} }, "inside of other"},
		"twice":       {func(s *Snapshot) { s.Def.Screens[1].Items[0].Key = "who" }, "used twice"},
		"hole":        {func(s *Snapshot) { s.Def.Screens[4].Text = "{nobody}" }, "not known here"},
	} {
		s := sample()
		c.change(&s)
		hit := false
		for _, f := range open(t, s).Check(nil) {
			hit = hit || f.Hard && strings.Contains(f.Text, c.want)
		}
		if !hit {
			t.Errorf("%s was not found", name)
		}
	}
}

func TestRead(t *testing.T) {
	num := &Item{Key: "n", Kind: "number", Min: "1", Max: "10", Decimals: 1}
	ch := &Item{Key: "c", Kind: "choice", Options: []Option{{"a", "A"}, {"b", "B"}}}
	many := &Item{Key: "m", Kind: "many", Options: ch.Options}
	text := &Item{Key: "t", Kind: "text", Must: true}
	mail := &Item{Key: "e", Kind: "email"}
	date := &Item{Key: "d", Kind: "date", Min: "2026-01-01"}
	for _, c := range []struct {
		it   *Item
		in   string
		lang string
		want string
	}{{num, "2,5", "de", "[2.5]"}, {num, "2.5", "en", "[2.5]"}, {num, "2.5", "de", "!"}, {num, "0", "en", "!"}, {num, "11", "en", "!"}, {num, "2.55", "en", "!"}, {num, "", "en", "[]"}, {ch, "b", "en", "[b]"}, {ch, "z", "en", "!"}, {ch, "a|b", "en", "!"}, {many, "b|a|b", "en", "[a b]"}, {many, "a|x", "en", "!"}, {text, "  ", "en", "!"}, {text, "a\nb", "en", "!"}, {text, "x\u202ey\x00z", "en", "[xyz]"}, {mail, "a@b.co", "en", "[a@b.co]"}, {mail, "A <a@b.co>", "en", "!"}, {mail, "a@b.co\r\nBcc: x@y.zz", "en", "!"}, {mail, "a@b", "en", "!"}, {date, "2026-02-30", "en", "!"}, {date, "2025-12-31", "en", "!"}, {date, "2026-02-28", "en", "[2026-02-28]"}} {
		got, err := Read(c.it, strings.Split(c.in, "|"), c.lang)
		s := fmt.Sprint(got)
		if err != nil {
			s = "!"
		}
		if s != c.want {
			t.Errorf("%s %q: %s, want %s", c.it.Kind, c.in, s, c.want)
		}
	}
}

func TestReadModel(t *testing.T) {
	s := sample()
	it := &s.Def.Screens[3].Items[3]
	good, err := ReadModel(it, "Sure:\n{\"kind\":\"Money\",\"note\":\"Hi\",\"facts\":\"Wrong one. Money comes back [1]. Made up [9]. Also this. [2]\",\"extra\":1}", 2)
	if err != nil || good["kind"] != "money" || good["facts"] != "Money comes back [1]\nAlso this. [2]" || len(good) != 3 {
		t.Errorf("%q %v", good, err)
	}
	for _, bad := range []string{"", "no", `{"kind":"money"}`, `{"kind":"x","note":"a","facts":""}`, `{"kind":"money","note":"","facts":""}`, `{"kind":"money","note":["a"],"facts":""}`, `{"kind":"money","note":"a","facts":"without a source"}`, `{"kind":"money","note":"` + strings.Repeat("a", 1300) + `","facts":""}`} {
		if got, err := ReadModel(it, bad, 2); err == nil {
			t.Errorf("%.60s was accepted: %v", bad, got)
		}
	}
}

func TestPath(t *testing.T) {
	a := open(t, sample())
	for in, want := range map[string]string{"../admin?x=1#a": "/v1/..%2Fadmin%3Fx%3D1%23a/x", "..": "/v1/-/x", "a b&c": "/v1/a%20b%26c/x", "@evil.example": "/v1/%40evil.example/x"} {
		if got := a.path("/v1/{q}/x", map[string]value{"q": calc.T(in)}); got != want {
			t.Error(got, want)
		}
	}
}

func docx(body string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	_, _ = io.WriteString(w, body)
	_ = z.Close()
	return b.Bytes()
}

func TestDocuments(t *testing.T) {
	got, err := DocumentText("a.docx", docx(`<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>Hello</w:t></w:r></w:p><w:p><w:r><w:t>World &amp; more</w:t></w:r></w:p></w:body></w:document>`))
	if err != nil || got != "Hello\nWorld & more" {
		t.Error(got, err)
	}
	bomb := docx("<a>" + strings.Repeat("<w:p>          </w:p>", 4<<20))
	if len(bomb) > MaxFile {
		t.Fatal("the bomb is too large to be one", len(bomb))
	}
	if s, err := DocumentText("b.docx", bomb); err == nil && len(s) > 300000 {
		t.Error("a bomb was unpacked")
	}
	for name, b := range map[string][]byte{"a.exe": []byte("x"), "a.txt": {0xff, 0xfe, 0}, "a.docx": []byte("PK nope"), "x.docx": docx("<a><b>")} {
		if _, err := DocumentText(name, b); err == nil {
			t.Error(name)
		}
	}
	if _, ok := FileKind("a.pdf", []byte("<html>")); ok {
		t.Error("a page was taken for a PDF")
	}
	if _, ok := FileKind("a.html", []byte("%PDF-1.4")); ok {
		t.Error("wrong name")
	}
	for in, want := range map[string]string{"../../etc/passwd": "passwd", `C:\x\a.pdf`: "a.pdf", "a\r\nb\".pdf": "a_b_.pdf", "": "file", "...": "file"} {
		if got := FileName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	a := open(t, sample())
	st := a.Walk(Input{Answers: Answers{"who": {"<w:p/>&"}, "city": {"bonn"}, "days": {"1"}}, Calls: map[string]Call{}, Day: "2026-05-04", Lang: "en"})
	w, err := Word("T <x>", a.Blocks("# {who}\n- a **b**\n\n{found}", st, "ar"), "foot", "ar")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(w), int64(len(w)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		r, _ := f.Open()
		d := xml.NewDecoder(r)
		for {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(f.Name, err)
			}
		}
	}
	if s, err := DocumentText("own.docx", w); err != nil || !strings.Contains(s, "<w:p/>&") {
		t.Error("own document", s, err)
	}
}

func TestExamplesAndDifferences(t *testing.T) {
	a := open(t, sample())
	ex := Example{Name: "Rome", Day: "2026-05-04", Answers: Answers{"who": {"Ann"}, "city": {"rome"}, "days": {"2"}, "hotel": {"yes"}, "price": {"80.10"}}, Expect: []string{"total = 202.10", `ask.kind = "other"`}}
	if v, _ := a.Try(ex); !v.Good {
		t.Error(v)
	}
	ex.Given = map[string]map[string]string{"ask": {"kind": "money", "note": "x", "facts": ""}}
	if v, _ := a.Try(ex); v.Good || !strings.Contains(v.Why, "ask.kind is money") {
		t.Error(v)
	}
	delete(ex.Answers, "price")
	if v, _ := a.Try(ex); v.Good || !strings.Contains(v.Why, "no answer") {
		t.Error(v)
	}
	now := sample()
	now.Def.Rules.See, now.Tables["rates"] = "manager", "City,Rate,Floors\nOslo,99,3\nRome,61,8\n"
	now.Def.Screens[0].Items = now.Def.Screens[0].Items[:2]
	got := fmt.Sprint(Compare(sample(), now))
	for _, w := range []string{"{Sharing See nobody manager}", "Oslo,95.50,3 Oslo,99,3", "Days removed"} {
		if !strings.Contains(got, w) {
			t.Error(w, got)
		}
	}
	if c := Compare(sample(), sample()); len(c) != 0 {
		t.Error(c)
	}
}

func TestWords(t *testing.T) {
	for k, w := range ui {
		for i, s := range w {
			if s == "" || strings.Count(s, "{1}") != strings.Count(w[0], "{1}") {
				t.Error(k, Langs[i])
			}
		}
	}
	p := Passages(Paper{"H", "# A\none\ntwo\n\n- three"})
	if len(p) != 2 || p[1].Place() != "H, A, line 5" || p[0].Text != "one two" {
		t.Error(p)
	}
}

func TestSame(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"dog", "dogs", true}, {"boxes", "box", true}, {"return", "returned", true}, {"do", "dogs", false}, {"car", "care", false}, {"cat", "category", false}, {"gebühr", "gebühren", true}, {"key", "keys", true}} {
		if same(x.a, x.b) != x.want {
			t.Errorf("same(%q, %q) is %v", x.a, x.b, !x.want)
		}
	}
}
