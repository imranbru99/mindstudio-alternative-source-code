package flow

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
)

var hole = regexp.MustCompile(`\{([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)?)(?::([0-6]))?\}`)

// Holes lists the names in curly brackets of a text.
func Holes(s string) []string {
	out := []string{}
	for _, m := range hole.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func showDate(s, lang string) string {
	t, err := calc.ReadDate(s)
	if err != nil {
		return s
	}
	switch lang {
	case "en":
		return t.Format("2 January 2006")
	case "de":
		return t.Format("02.01.2006")
	}
	return t.Format("02/01/2006")
}

// Show writes a value for a visitor: the wording of an answer and not its short name, and numbers as in the language.
func (a *App) Show(name string, v value, decimals int, lang string) string {
	label := func(k string) string {
		if _, it := a.Def.Item(name); it != nil {
			for _, o := range it.Options {
				if strings.EqualFold(o.Key, k) {
					return a.Def.Say(lang, it.Key+"="+o.Key, o.Label)
				}
			}
		}
		return k
	}
	switch v.K {
	case calc.Num:
		return calc.ShowNumber(v.N, decimals, Comma(lang))
	case calc.Yes:
		return UI(lang, v.Plain())
	case calc.Date:
		return showDate(v.S, lang)
	case calc.List:
		out := []string{}
		for _, s := range v.L {
			out = append(out, label(s))
		}
		return strings.Join(out, ", ")
	case calc.Text:
		return label(v.S)
	}
	return v.Plain()
}

// fill puts values into a text. What a value contains is never read as a hole or as markup.
func (a *App) fill(s string, vars map[string]value, lang string) string {
	return hole.ReplaceAllStringFunc(s, func(h string) string {
		m := hole.FindStringSubmatch(h)
		return a.Show(m[1], vars[m[1]], places(m[2]), lang)
	})
}

// Fill is fill for the texts of the screens.
func (a *App) Fill(s string, vars map[string]value, lang string) string { return a.fill(s, vars, lang) }

func places(s string) int {
	if s == "" {
		return -1
	}
	n, _ := strconv.Atoi(s)
	return n
}

// path puts values into an address. Each value can fill only its own place: it cannot add a folder, a question mark or a host.
func (a *App) path(s string, vars map[string]value) string {
	return hole.ReplaceAllStringFunc(s, func(h string) string {
		v := vars[hole.FindStringSubmatch(h)[1]].Plain()
		if strings.Trim(v, ".") == "" && v != "" {
			v = "-" // "." and ".." would leave the folder
		}
		return strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
	})
}

// Run is a piece of text.
type Run struct {
	Text string
	Bold bool
}

// Block is a paragraph, a heading, a line of a list, a large value or a table.
type Block struct {
	Kind  string // h, p, li, total, table
	Runs  []Run
	Label string
	Head  []string
	Rows  [][]string
	Mark  string // how it came about, when it was not exact
}

func (a *App) runs(s string, vars map[string]value, lang string) []Run {
	out, bold := []Run{}, false
	add := func(t string) {
		if t != "" {
			out = append(out, Run{t, bold})
		}
	}
	plain := func(t string) { // the author's own words: ** switches bold
		for i, p := range strings.Split(t, "**") {
			if i > 0 {
				bold = !bold
			}
			add(p)
		}
	}
	last := 0
	for _, m := range hole.FindAllStringSubmatchIndex(s, -1) {
		plain(s[last:m[0]])
		name, dec := s[m[2]:m[3]], ""
		if m[4] >= 0 {
			dec = s[m[4]:m[5]]
		}
		add(a.Show(name, vars[name], places(dec), lang))
		last = m[1]
	}
	plain(s[last:])
	return out
}

// Blocks builds text with values into pieces that can be shown, printed or saved.
func (a *App) Blocks(text string, st State, lang string) []Block {
	out, para := []Block{}, []string{}
	end := func() {
		if len(para) > 0 {
			out = append(out, Block{Kind: "p", Runs: a.runs(strings.Join(para, "\n"), st.Vars, lang)})
			para = nil
		}
	}
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		t := strings.TrimSpace(l)
		if m := hole.FindStringSubmatch(t); m != nil && m[0] == t && m[2] == "" {
			v := st.Vars[m[1]]
			if v.K == calc.Rows {
				end()
				out = append(out, Block{Kind: "table", Head: v.Head, Rows: v.Rows})
				continue
			}
			if _, it := a.Def.Item(m[1]); v.K == calc.List && it == nil { // a list from a model
				end()
				for _, x := range v.L {
					out = append(out, Block{Kind: "li", Runs: []Run{{Text: x}}})
				}
				continue
			}
		}
		switch {
		case t == "":
			end()
		case strings.HasPrefix(t, "# "):
			end()
			out = append(out, Block{Kind: "h", Runs: a.runs(t[2:], st.Vars, lang)})
		case strings.HasPrefix(t, "- "):
			end()
			out = append(out, Block{Kind: "li", Runs: a.runs(t[2:], st.Vars, lang)})
		default:
			para = append(para, l)
		}
	}
	end()
	return out
}

// Result builds the page of an ending.
func (a *App) Result(st State, day, lang string) ([]Block, error) {
	out, sc := []Block{}, calc.Scope{Vars: st.Vars, Today: day}
	if st.End == nil {
		return out, nil
	}
	mark := func(names []string) string {
		for _, n := range names {
			if h := st.How[n]; h != "" && h != "exact" {
				return h
			}
		}
		return ""
	}
	if st.End.Text != "" {
		out = append(out, a.Blocks(a.Def.Say(lang, st.End.ID+".text", st.End.Text), st, lang)...)
	}
	for i := range st.End.Items {
		it := &st.End.Items[i]
		if strings.TrimSpace(it.When) != "" {
			e, err := a.expr(it.When)
			if err != nil {
				return nil, err
			}
			if ok, err := e.True(sc); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		label := a.fill(a.Def.Say(lang, it.Key+".label", it.Label), st.Vars, lang)
		switch it.Kind {
		case "part":
			if label != "" {
				out = append(out, Block{Kind: "h", Runs: []Run{{Text: label}}})
			}
			bs := a.Blocks(a.Def.Say(lang, it.Key+".text", it.Text), st, lang)
			if m := mark(Holes(it.Text)); m != "" && len(bs) > 0 {
				bs[len(bs)-1].Mark = m
			}
			out = append(out, bs...)
		case "total":
			v, err := a.formula(it.Formula, sc)
			if err != nil {
				return nil, err
			}
			b := Block{Kind: "total", Label: label, Runs: []Run{{Text: strings.TrimSpace(a.Show("", v, it.Decimals, lang) + " " + a.Def.Say(lang, it.Key+".unit", it.Unit)), Bold: true}}}
			if e, _ := a.expr(it.Formula); e != nil {
				b.Mark = mark(e.Names())
				if n := e.Names(); len(n) == 1 && v.K == calc.Text {
					b.Runs[0].Text = a.Show(n[0], v, -1, lang)
				}
			}
			out = append(out, b)
		case "table":
			v := st.Vars[it.Table]
			if v.K == calc.Rows && len(v.Rows) > 0 {
				out = append(out, Block{Kind: "table", Label: label, Head: v.Head, Rows: v.Rows})
			}
		}
	}
	return out, nil
}

// HTML writes blocks as a page. Every text is escaped.
func HTML(bs []Block, lang string) template.HTML {
	var b strings.Builder
	esc, list := template.HTMLEscapeString, false
	runs := func(rs []Run) {
		for _, r := range rs {
			t := strings.ReplaceAll(esc(r.Text), "\n", "<br>")
			if r.Bold {
				t = "<b>" + t + "</b>"
			}
			b.WriteString(t)
		}
	}
	for _, x := range bs {
		if list != (x.Kind == "li") {
			if list = !list; list {
				b.WriteString("<ul>")
			} else {
				b.WriteString("</ul>")
			}
		}
		switch x.Kind {
		case "h":
			b.WriteString("<h2>")
			runs(x.Runs)
			b.WriteString("</h2>")
		case "li":
			b.WriteString("<li>")
			runs(x.Runs)
			b.WriteString("</li>")
		case "total":
			b.WriteString(`<div class="sum"><span>` + esc(x.Label) + "</span><strong>" + esc(x.Runs[0].Text) + "</strong></div>")
		case "table":
			if x.Label != "" {
				b.WriteString("<h2>" + esc(x.Label) + "</h2>")
			}
			if len(x.Rows) == 0 {
				b.WriteString("<p>–</p>")
				break
			}
			b.WriteString(`<div class="scroll" tabindex="0" role="region" aria-label="` + esc(either(x.Label, strings.Join(x.Head, ", "))) + `"><table><thead><tr>`)
			for _, h := range x.Head {
				b.WriteString(`<th scope="col">` + esc(h) + "</th>")
			}
			b.WriteString("</tr></thead><tbody>")
			for _, r := range x.Rows {
				b.WriteString("<tr>")
				for _, c := range r {
					b.WriteString("<td>" + esc(c) + "</td>")
				}
				b.WriteString("</tr>")
			}
			b.WriteString("</tbody></table></div>")
		default:
			b.WriteString("<p>")
			runs(x.Runs)
			b.WriteString("</p>")
		}
		if x.Mark != "" && UI(lang, "how-"+x.Mark) != "" {
			b.WriteString(`<p class="how">` + esc(UI(lang, "how-"+x.Mark)) + "</p>")
		}
	}
	if list {
		b.WriteString("</ul>")
	}
	return template.HTML(b.String())
}

// Plain writes blocks as text for copying.
func Plain(bs []Block, lang string) string {
	var b strings.Builder
	for _, x := range bs {
		t := ""
		for _, r := range x.Runs {
			t += r.Text
		}
		switch x.Kind {
		case "li":
			b.WriteString("- " + t + "\n")
		case "total":
			b.WriteString(x.Label + ": " + t + "\n\n")
		case "table":
			if x.Label != "" {
				b.WriteString(x.Label + "\n")
			}
			b.WriteString(strings.Join(x.Head, " | ") + "\n")
			for _, r := range x.Rows {
				b.WriteString(strings.Join(r, " | ") + "\n")
			}
			b.WriteString("\n")
		default:
			b.WriteString(t + "\n\n")
		}
		if x.Mark != "" && UI(lang, "how-"+x.Mark) != "" {
			b.WriteString("(" + UI(lang, "how-"+x.Mark) + ")\n\n")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

// Word writes a .docx document.
func Word(title string, bs []Block, foot, lang string) ([]byte, error) {
	var x strings.Builder
	esc := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	rtl := ""
	if RTL(lang) {
		rtl = "<w:bidi/>"
	}
	para := func(style string, size int, rs ...Run) {
		x.WriteString("<w:p><w:pPr>" + rtl + `<w:spacing w:after="120"/>` + style + "</w:pPr>")
		for _, r := range rs {
			for i, l := range strings.Split(r.Text, "\n") {
				x.WriteString("<w:r><w:rPr>")
				if r.Bold {
					x.WriteString("<w:b/>")
				}
				x.WriteString(`<w:sz w:val="` + strconv.Itoa(size) + `"/>`)
				if rtl != "" {
					x.WriteString("<w:rtl/>")
				}
				x.WriteString("</w:rPr>")
				if i > 0 {
					x.WriteString("<w:br/>")
				}
				x.WriteString(`<w:t xml:space="preserve">` + esc(l) + "</w:t></w:r>")
			}
		}
		x.WriteString("</w:p>")
	}
	para("", 36, Run{title, true})
	for _, b := range bs {
		switch b.Kind {
		case "h":
			for i := range b.Runs {
				b.Runs[i].Bold = true
			}
			para("", 28, b.Runs...)
		case "li":
			para(`<w:ind w:left="360" w:hanging="200"/>`, 22, append([]Run{{Text: "• "}}, b.Runs...)...)
		case "total":
			para("", 28, Run{Text: b.Label + ": "}, b.Runs[0])
		case "table":
			if b.Label != "" {
				para("", 26, Run{b.Label, true})
			}
			x.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders><w:insideH w:val="single" w:sz="4" w:color="999999"/><w:bottom w:val="single" w:sz="4" w:color="999999"/></w:tblBorders></w:tblPr><w:tblGrid>` + strings.Repeat("<w:gridCol/>", len(b.Head)) + "</w:tblGrid>")
			for i, r := range append([][]string{b.Head}, b.Rows...) {
				x.WriteString("<w:tr>")
				for _, c := range r {
					x.WriteString("<w:tc>")
					para("", 20, Run{c, i == 0})
					x.WriteString("</w:tc>")
				}
				x.WriteString("</w:tr>")
			}
			x.WriteString("</w:tbl>")
			para("", 10)
		default:
			para("", 22, b.Runs...)
		}
		if b.Mark != "" && UI(lang, "how-"+b.Mark) != "" {
			para("", 18, Run{Text: UI(lang, "how-"+b.Mark)})
		}
	}
	para("", 18, Run{Text: foot})
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + x.String() + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134"/></w:sectPr></w:body></w:document>`},
	} {
		w, err := z.Create(f[0])
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f[1])); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return out.Bytes(), err
}
