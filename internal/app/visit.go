package app

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// guard sets the headers of a page for visitors. Only the websites of the version can show it in a frame.
func guard(c *ctx, frames []string) {
	h, who := c.W.Header(), "'none'"
	if len(frames) > 0 {
		who = "'self' " + strings.Join(frames, " ")
	}
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors "+who+"; base-uri 'none'; form-action 'self'")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex")
}

func (s *service) visitRoutes() {
	a := s.a
	a.Public("GET /a/{slug}", func(c *ctx) error { return s.start(c, "", 200) })
	a.Public("POST /a/{slug}/begin", s.begin)
	a.Public("POST /a/{slug}/door", s.knock)
	a.Public("GET /a/{slug}/door/{key}", func(c *ctx) error { return s.start(c, "", 200) })
	a.Public("POST /a/{slug}/door/{key}", s.enter)
	a.Public("GET /r/{key}", func(c *ctx) error { return s.visit(c, nil, nil, "") })
	a.Public("POST /r/{key}", s.answer)
	a.Public("GET /r/{key}/state", s.state)
	a.Public("GET /r/{key}/save", s.save)
	a.Public("GET /r/{key}/file/{id}", func(c *ctx) error {
		run, _, err := s.mine(c)
		if err != nil {
			return s.gone(c)
		}
		return s.file(c, run.I("id"))
	})
	a.Public("POST /r/{key}/mail", s.mail)
	a.Public("POST /r/{key}/feedback", s.vote)
	a.Public("POST /r/{key}/delete", s.erase)
	a.Mux.HandleFunc("GET /embed.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=600")
		_, _ = io.WriteString(w, embed)
	})
}

// embed puts the frame where the script stands. It works without any access to the page around it.
const embed = `(() => {
  const me = document.currentScript, app = me && me.dataset.app;
  if (!app || !/^[a-z0-9-]+$/.test(app)) return;
  const home = new URL(me.src).origin, box = document.createElement('div'), f = document.createElement('iframe'), a = document.createElement('a');
  f.src = home + '/a/' + app + '?via=frame' + (/^[a-z]{2}$/.test(me.dataset.lang || '') ? '&lang=' + me.dataset.lang : '');
  f.title = me.dataset.title || 'App'; f.style.cssText = 'width:100%;height:' + (parseInt(me.dataset.height, 10) || 720) + 'px;border:0'; f.loading = 'lazy';
  a.href = home + '/a/' + app; a.target = '_blank'; a.rel = 'noopener'; a.textContent = me.dataset.title || 'Open';
  box.append(f, a); me.after(box);
})();
`

// gone looks the same for wrong, old, foreign and deleted links.
func (s *service) gone(c *ctx) error {
	guard(c, nil)
	lang := langOf(c, flow.Langs, "en")
	c.W.WriteHeader(404)
	return page(c, "visit_note", Row{"Title": flow.UI(lang, "wasnot"), "Text": flow.UI(lang, "wasnottext"), "Lang": lang, "Dir": dir(lang), "Color": "sky", "App": Row{}})
}

func dir(lang string) string {
	if flow.RTL(lang) {
		return "rtl"
	}
	return "ltr"
}

func langOf(c *ctx, have []string, first string) string {
	if l := c.R.URL.Query().Get("lang"); slices.Contains(have, l) {
		return l
	}
	for _, p := range strings.Split(c.R.Header.Get("Accept-Language"), ",") {
		p, _, _ = strings.Cut(strings.TrimSpace(p), ";")
		p, _, _ = strings.Cut(strings.ToLower(p), "-")
		if slices.Contains(have, p) {
			return p
		}
	}
	return first
}

func (s *service) live(slug string) (Row, *flow.App, error) {
	r, err := s.a.DB.One("SELECT a.*,w.name AS company,w.status AS ws_status FROM apps a JOIN workspaces w ON w.id=a.workspace_id WHERE a.slug=? AND a.live_id>0", slug)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		return nil, nil, platform.ErrNotFound
	}
	f, err := s.version(r.I("live_id"))
	return r, f, err
}

func (s *service) member(ws, user int64) bool {
	return user > 0 && s.a.DB.Int("SELECT COUNT(*) FROM members WHERE workspace_id=? AND user_id=?", ws, user) > 0
}

// start shows what the app does and what happens to the answers, before anything is asked.
func (s *service) start(c *ctx, problem string, code int) error {
	r, f, err := s.live(c.R.PathValue("slug"))
	if err != nil {
		return s.gone(c)
	}
	d := &f.Def
	lang := langOf(c, d.All(), d.Lang)
	if c.R.Method == "POST" && slices.Contains(d.All(), c.F("lang")) {
		lang = c.F("lang")
	}
	guard(c, d.Rules.Frames)
	pg := Row{"Title": d.Say(lang, "name", d.Name), "Lang": lang, "Dir": dir(lang), "Color": d.Color, "App": r, "Def": d, "Langs": d.All(), "Names": flow.LangNames, "Intro": flow.HTML(f.Blocks(d.Say(lang, "intro", d.Intro), flow.State{}, lang), lang), "Problem": problem, "Via": c.F("via"), "Company": r.S("company"), "Contact": d.Say(lang, "contact", d.Rules.Contact)}
	if r.S("status") != "live" || r.S("ws_status") != "active" {
		c.W.WriteHeader(503)
		pg["Text"] = flow.UI(lang, "paused")
		return page(c, "visit_note", pg)
	}
	key := c.R.PathValue("key")
	switch d.Rules.Door {
	case "members":
		if !s.member(r.I("workspace_id"), c.UID()) {
			if c.User != nil {
				return platform.ErrForbidden
			}
			http.Redirect(c.W, c.R, "/login?next="+url.QueryEscape("/app/window"), http.StatusSeeOther)
			return nil
		}
	case "mail":
		pg["Door"] = "mail"
		if key != "" {
			k, _ := s.a.DB.One("SELECT * FROM doors WHERE token=? AND app_id=? AND expires_at>?", platform.Hash(key), r.I("id"), platform.Now())
			if k == nil {
				return s.gone(c)
			}
			pg["Key"] = key
			if pg["Door"] = "code"; k.B("open") {
				pg["Door"] = ""
			}
		}
	}
	what := []string{flow.UI(lang, "see-"+d.Rules.See, r.S("company")), flow.UI(lang, "days", flow.UInt(d.Rules.Days))}
	if d.Has("model") && s.modelOf(Row{"workspace_id": r.I("workspace_id")}).Ready() {
		what = append(what, flow.UI(lang, "tomodel"))
	}
	to, conns := []string{}, s.connections(r.I("workspace_id"))
	for _, k := range uses(d, "connections") {
		if n := conns[k].Name; n != "" && !slices.Contains(to, n) {
			to = append(to, n)
		}
	}
	if len(to) > 0 {
		what = append(what, flow.UI(lang, "tosystem", strings.Join(to, ", ")))
	}
	pg["What"], pg["Consent"] = what, d.Say(lang, "consent", d.Rules.Consent)
	if code != 200 {
		c.W.WriteHeader(code)
	}
	return page(c, "visit_start", pg)
}

// begin makes a run. Limits are counted here, and only here.
func (s *service) begin(c *ctx) error {
	r, f, err := s.live(c.R.PathValue("slug"))
	if err != nil {
		return s.gone(c)
	}
	if r.S("status") != "live" || r.S("ws_status") != "active" {
		return s.start(c, "", 200)
	}
	d := &f.Def
	lang := d.Lang
	if slices.Contains(d.All(), c.F("lang")) {
		lang = c.F("lang")
	}
	var person int64
	switch d.Rules.Door {
	case "members":
		if person = c.UID(); !s.member(r.I("workspace_id"), person) {
			return s.start(c, "", 200)
		}
	case "mail":
		if s.a.DB.Int("SELECT COUNT(*) FROM doors WHERE token=? AND app_id=? AND open=1 AND expires_at>?", platform.Hash(c.F("key")), r.I("id"), platform.Now()) == 0 {
			return s.gone(c)
		}
	}
	if d.Rules.Consent != "" && c.F("agree") != "1" {
		c.R.SetPathValue("key", c.F("key"))
		return s.start(c, flow.UI(lang, "agreemust"), 422)
	}
	via := "link"
	if c.F("via") == "frame" || c.F("via") == "window" {
		via = c.F("via")
	}
	tok, why, err := s.open(r, f, lang, via, "v:"+visitor(c), person)
	if err != nil {
		return err
	}
	if why != "" {
		return s.full(c, r, d, lang, why)
	}
	return c.Go("/r/"+tok, "")
}

// open counts the limits and makes a run. why names the limit that is reached.
func (s *service) open(r Row, f *flow.App, lang, via, who string, person int64) (tok, why string, err error) {
	ws, id, rules := r.I("workspace_id"), r.I("id"), f.Def.Rules
	if rules.Visitor > 0 && who != "" && !s.a.Allow(fmt.Sprintf("app:%d:%s:%s", id, today(), who), rules.Visitor, 24*time.Hour) {
		s.count(ws, id, today(), "often", "")
		return "", "often", nil
	}
	if rules.Daily > 0 && !s.countUpTo(ws, id, today(), "begun", 1, rules.Daily) {
		s.count(ws, id, today(), "full", "")
		return "", "full", nil
	}
	if err := s.a.Spend(ws, "runs", 1); err != nil {
		var ue platform.UserError
		if !errors.As(err, &ue) {
			return "", "", err
		}
		s.count(ws, id, today(), "full", "plan")
		return "", "full", nil
	}
	if rules.Daily <= 0 {
		s.count(ws, id, today(), "begun", "")
	}
	tok, err = s.run(ws, id, r.I("live_id"), Row{"lang": lang, "via": via, "see": rules.See, "consent": f.Def.Say(lang, "consent", rules.Consent), "person_id": person})
	return tok, "", err
}

func (s *service) run(ws, app, version int64, more Row) (string, error) {
	tok := platform.Token(20)
	row := Row{"workspace_id": ws, "app_id": app, "version_id": version, "token": platform.Hash(tok), "day": s.day(ws), "created_at": platform.Now(), "expires_at": platform.Now() + 86400}
	for k, v := range more {
		row[k] = v
	}
	_, err := s.a.DB.Insert("runs", row)
	return tok, err
}

// day is the date at the company, in the time zone of its owner.
func (s *service) day(ws int64) string {
	z, _ := s.a.DB.One("SELECT u.timezone FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? AND m.role='owner' ORDER BY m.created_at LIMIT 1", ws)
	if l, err := time.LoadLocation(z.S("timezone")); err == nil {
		return time.Now().In(l).Format("2006-01-02")
	}
	return today()
}

func (s *service) full(c *ctx, r Row, d *flow.Def, lang, why string) error {
	guard(c, d.Rules.Frames)
	c.W.WriteHeader(429)
	t := flow.UI(lang, why)
	if why == "full" && d.Rules.Full != "" {
		t = d.Say(lang, "full", d.Rules.Full)
	}
	return page(c, "visit_note", Row{"Title": d.Say(lang, "name", d.Name), "Text": t, "Lang": lang, "Dir": dir(lang), "Color": d.Color, "App": r, "Contact": d.Say(lang, "contact", d.Rules.Contact)})
}

// knock sends a code when the address is on the list. The page looks the same for every address.
func (s *service) knock(c *ctx) error {
	r, f, err := s.live(c.R.PathValue("slug"))
	if err != nil || f.Def.Rules.Door != "mail" {
		return s.gone(c)
	}
	m := strings.ToLower(c.F("mail"))
	if x, err := flow.Read(&flow.Item{Kind: "email", Must: true}, []string{m}, "en"); err != nil || len(x) == 0 {
		return s.start(c, flow.UI(langOf(c, f.Def.All(), f.Def.Lang), "email"), 422)
	}
	tok, code := platform.Token(20), fmt.Sprintf("%06d", number())
	if s.a.Allow("knock:"+visitor(c), 10, time.Hour) && s.a.Allow("knock:"+m, 5, time.Hour) {
		listed := onList(f.Def.Rules.Allowed, m)
		if !listed {
			code = "" // nothing fits this door
		}
		if _, err := s.a.DB.Insert("doors", Row{"workspace_id": r.I("workspace_id"), "app_id": r.I("id"), "token": platform.Hash(tok), "mail": m, "code": platform.Hash("code:" + tok + code), "expires_at": platform.Now() + 1200}); err != nil {
			return err
		}
		if listed {
			s.a.MailPrivate(m, "Your code for "+f.Def.Name, "The code is "+code+". It is valid for 20 minutes and only on the page where you asked for it.\n\nIf you did not ask for it, you need not do anything.")
		}
	}
	return c.Go("/a/"+r.S("slug")+"/door/"+tok+query(c), "")
}

// page renders for visitors: with the fixed texts of their language and the colours of the app.
func page(c *ctx, name string, d Row) error {
	d["T"] = texts(d["Lang"].(string))
	ink, ok := flow.Colors[fmt.Sprint(d["Color"])]
	if !ok {
		ink = flow.Colors["lemon"]
	}
	d["Ground"], d["Ink"] = ink[0], ink[1]
	return c.Render(name, d)
}

func texts(lang string) func(string, ...string) string {
	return func(k string, with ...string) string { return flow.UI(lang, k, with...) }
}

// number is a random code from 0 to 999999.
func number() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	return n.Int64()
}

func query(c *ctx) string {
	if l := c.F("lang"); slices.Contains(flow.Langs, l) {
		return "?lang=" + l
	}
	return ""
}

func onList(list []string, mail string) bool {
	_, host, _ := strings.Cut(mail, "@")
	return slices.ContainsFunc(list, func(x string) bool {
		x = strings.ToLower(strings.TrimSpace(x))
		return x == mail || strings.HasPrefix(x, "@") && x[1:] == host
	})
}

func (s *service) enter(c *ctx) error {
	key := c.R.PathValue("key")
	r, f, err := s.live(c.R.PathValue("slug"))
	if err != nil || f.Def.Rules.Door != "mail" {
		return s.gone(c)
	}
	h := platform.Hash(key)
	// the try is counted before the code is looked at, so many requests at once do not get more tries
	n, err := s.a.DB.Changed("UPDATE doors SET tries=tries+1 WHERE token=? AND app_id=? AND open=0 AND tries<5 AND expires_at>?", h, r.I("id"), platform.Now())
	if err != nil {
		return err
	}
	k, _ := s.a.DB.One("SELECT * FROM doors WHERE token=?", h)
	code := strings.Join(strings.Fields(c.F("code")), "")
	if n == 0 || k == nil || len(code) != 6 || subtle.ConstantTimeCompare([]byte(k.S("code")), []byte(platform.Hash("code:"+key+code))) != 1 {
		return s.start(c, flow.UI(langOf(c, f.Def.All(), f.Def.Lang), "codebad"), 422)
	}
	_, _ = s.a.DB.Run("UPDATE doors SET open=1 WHERE token=?", h)
	return c.Go("/a/"+r.S("slug")+"/door/"+key+query(c), "")
}

// mine finds the run of a private link. The link has 160 random bits, and only its hash is stored.
func (s *service) mine(c *ctx) (Row, *flow.App, error) {
	key := c.R.PathValue("key")
	run, err := s.a.DB.One("SELECT r.*,a.slug,a.name AS app_name,a.status AS app_status,w.name AS company FROM runs r JOIN apps a ON a.id=r.app_id JOIN workspaces w ON w.id=r.workspace_id WHERE r.token=? AND (r.expires_at>? OR r.status='stub')", platform.Hash(key), platform.Now())
	if err != nil {
		return nil, nil, err
	}
	if run == nil {
		return nil, nil, platform.ErrNotFound
	}
	f, err := s.version(run.I("version_id"))
	if err != nil {
		return nil, nil, err
	}
	if p := run.I("person_id"); p > 0 && (p != c.UID() || !s.member(run.I("workspace_id"), p)) {
		return nil, nil, platform.ErrNotFound
	}
	if run.B("trial") && !s.member(run.I("workspace_id"), c.UID()) {
		return nil, nil, platform.ErrNotFound
	}
	return run, f, nil
}

// ask is one question as the page shows it.
type ask struct {
	*flow.Item
	Name, Say, HelpText, Unit string
	Body                      template.HTML
	Options                   []choice
	Value, Error, File, Type  string
	Note                      bool
}

type choice struct {
	Key, Label string
	On         bool
}

// asks prepares the questions of a stop. typed holds what was just written, for a page with mistakes.
func asks(f *flow.App, st flow.State, stop flow.Stop, ans flow.Answers, typed map[string][]string, wrong map[string]string, lang string) []ask {
	out := []ask{}
	for _, it := range stop.Items {
		q := ask{Item: it, Name: it.Key, Error: wrong[it.Key], Note: it.Kind == "note",
			Say: f.Fill(f.Def.Say(lang, it.Key+".label", it.Label), st.Vars, lang), HelpText: f.Fill(f.Def.Say(lang, it.Key+".help", it.Help), st.Vars, lang), Unit: f.Def.Say(lang, it.Key+".unit", it.Unit)}
		if it.Kind == "note" {
			q.Body = flow.HTML(f.Blocks(f.Def.Say(lang, it.Key+".text", it.Text), st, lang), lang)
		}
		have, isTyped := typed[it.Key]
		if !isTyped {
			have = ans[it.Key]
		}
		if len(have) > 0 {
			q.Value = have[0]
			if it.Kind == "number" && !isTyped {
				if n, err := calc.ReadNumber(have[0], false); err == nil {
					q.Value = calc.ShowNumber(n, -1, flow.Comma(lang))
				}
			}
		}
		if it.Kind == "file" {
			q.Value = ""
			if len(ans[it.Key]) > 0 {
				q.File = ans[it.Key][0]
			}
		}
		if it.Kind == "document" {
			q.Value = ""
			if len(ans[it.Key]) > 0 {
				q.File = flow.Trunc(ans[it.Key][0], 60)
			}
		}
		for _, o := range it.Options {
			q.Options = append(q.Options, choice{o.Key, f.Def.Say(lang, it.Key+"="+o.Key, o.Label), slices.Contains(have, o.Key)})
		}
		if it.Kind == "yes" {
			q.Options = []choice{{"yes", flow.UI(lang, "yes"), slices.Contains(have, "yes")}, {"no", flow.UI(lang, "no"), slices.Contains(have, "no")}}
		}
		out = append(out, q)
	}
	return out
}

// visit shows where the visitor stands. An earlier page can be asked for by its name, a later one cannot.
func (s *service) visit(c *ctx, typed map[string][]string, wrong map[string]string, notice string) error {
	run, f, err := s.mine(c)
	if err != nil {
		if errors.Is(err, platform.ErrNotFound) {
			return s.gone(c)
		}
		return err
	}
	lang, d := run.S("lang"), &f.Def
	guard(c, d.Rules.Frames)
	pg := Row{"Title": d.Say(lang, "name", d.Name), "Lang": lang, "Dir": dir(lang), "Color": d.Color, "Run": run, "Key": c.R.PathValue("key"), "Def": d, "Company": run.S("company"), "Contact": d.Say(lang, "contact", d.Rules.Contact), "App": Row{"slug": run.S("slug"), "name": run.S("app_name")}, "Base": s.a.Cfg.BaseURL, "Trial": run.B("trial"), "Until": f.Show("", calc.D(time.Unix(run.I("expires_at"), 0).UTC().Format("2006-01-02")), -1, lang)}
	if m := c.R.URL.Query().Get("m"); slices.Contains([]string{"older", "cleared", "locked", "mailed", "mailmany", "thanks"}, m) {
		notice = m
	}
	if notice != "" {
		pg["Notice"] = flow.UI(lang, notice)
	}
	if run.S("status") == "stub" {
		pg["Stub"] = true
		return page(c, "visit", pg)
	}
	f, st, err := s.advance(run)
	if err != nil {
		return err
	}
	ans := unpack[flow.Answers](run.S("answers"))
	at := st.At
	if w := c.R.URL.Query().Get("at"); w != "" {
		for i, x := range st.Stops {
			if x.ID == w && !st.Sent {
				at = i
			}
		}
	}
	if wrong != nil {
		for i, x := range st.Stops {
			if x.ID == c.F("stop") {
				at = i
			}
		}
	}
	past := []Row{}
	for i, x := range st.Stops {
		if (i >= at && at >= 0) || i == st.At {
			break
		}
		ls := []Row{}
		for _, it := range x.Items {
			if !it.Question() {
				continue
			}
			v := ""
			if raw := ans[it.Key]; len(raw) > 0 {
				v = f.Show(it.Key, st.Vars[it.Key], -1, lang)
			}
			ls = append(ls, Row{"Say": f.Fill(d.Say(lang, it.Key+".label", it.Label), st.Vars, lang), "Value": flow.Trunc(v, 300), "Unit": d.Say(lang, it.Key+".unit", it.Unit)})
		}
		past = append(past, Row{"ID": x.ID, "Title": f.Fill(d.Say(lang, x.Screen.ID+".title", x.Screen.Title), st.Vars, lang), "Lines": ls})
	}
	pg["Past"], pg["Locked"], pg["Chat"], pg["Busy"], pg["Rev"] = past, st.Sent, d.Mode == "chat", st.Busy, run.I("rev")
	pg["Marked"] = len(wrong) > 0
	switch {
	case at >= 0:
		x := st.Stops[at]
		pg["Stop"], pg["Number"] = x.ID, at+1
		pg["Head"] = f.Fill(d.Say(lang, x.Screen.ID+".title", x.Screen.Title), st.Vars, lang)
		pg["Text"] = flow.HTML(f.Blocks(d.Say(lang, x.Screen.ID+".text", x.Screen.Text), st, lang), lang)
		pg["Asks"] = asks(f, st, x, ans, typed, wrong, lang)
		if at > 0 {
			pg["Prev"] = st.Stops[at-1].ID
		}
	case st.End != nil:
		bs, err := f.Result(st, run.S("day"), lang)
		if err != nil {
			pg["Stuck"] = true
			break
		}
		pg["End"], pg["Head"], pg["Result"], pg["Plain"] = true, f.Fill(d.Say(lang, st.End.ID+".title", st.End.Title), st.Vars, lang), flow.HTML(bs, lang), flow.Plain(bs, lang)
		pg["Voted"] = s.a.DB.Int("SELECT COUNT(*) FROM feedback WHERE run_id=?", run.I("id")) > 0
		pg["Again"] = run.S("via") != "api" && !run.B("trial")
		if run.B("trial") {
			pg["Lines"] = f.Lines(st, lang)
		}
	case st.Stuck != "":
		pg["Stuck"] = true
		if run.B("trial") {
			pg["Why"], pg["Lines"] = st.Stuck, f.Lines(st, lang)
		}
	}
	if len(wrong) > 0 {
		c.W.WriteHeader(422)
	}
	return page(c, "visit", pg)
}

// answer takes the answers of one page. Only questions that this visitor can see are read; every other field is ignored.
func (s *service) answer(c *ctx) error {
	run, f, err := s.mine(c)
	if err != nil {
		if errors.Is(err, platform.ErrNotFound) {
			return s.gone(c)
		}
		return err
	}
	here := "/r/" + c.R.PathValue("key")
	if run.S("status") == "stub" {
		return c.Go(here, "")
	}
	if err := c.R.ParseMultipartForm(1 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return s.visit(c, nil, nil, "errors")
	}
	if c.R.MultipartForm != nil {
		defer func() { _ = c.R.MultipartForm.RemoveAll() }()
	}
	lang := run.S("lang")
	_, st, err := s.walk(run)
	if err != nil {
		return err
	}
	if st.Sent {
		return c.Go(here+"?m=locked", "")
	}
	if c.F("rev") != run.S("rev") {
		return c.Go(here+"?m=older", "")
	}
	i := slices.IndexFunc(st.Stops, func(x flow.Stop) bool { return x.ID == c.F("stop") })
	if i < 0 {
		return c.Go(here, "") // a page that this visitor has not reached
	}
	ans := unpack[flow.Answers](run.S("answers"))
	if ans == nil {
		ans = flow.Answers{}
	}
	changed, wrong, typed, files := []string{}, map[string]string{}, map[string][]string{}, map[string]Row{}
	for _, it := range st.Stops[i].Items {
		if !it.Question() {
			continue
		}
		raw := c.R.Form[it.Key]
		if len(raw) > 200 {
			raw = raw[:200]
		}
		typed[it.Key] = raw
		if it.Kind == "file" || it.Kind == "document" {
			raw = nil
			fh, h, err := c.R.FormFile(it.Key)
			if err != nil { // no new file: the one from before stays
				if len(ans[it.Key]) > 0 && c.F("drop_"+it.Key) != "1" {
					continue
				}
			} else {
				b, err := io.ReadAll(io.LimitReader(fh, flow.MaxFile+1))
				_ = fh.Close()
				if it.Kind == "document" {
					t, bad := flow.DocumentText(h.Filename, b)
					if err != nil || bad != nil || t == "" {
						wrong[it.Key] = flow.UI(lang, "docbad")
						continue
					}
					raw = []string{t}
				} else {
					kind, ok := flow.FileKind(h.Filename, b)
					if err != nil || !ok || len(b) > flow.MaxFile {
						wrong[it.Key] = flow.UI(lang, "filebad")
						continue
					}
					n := flow.FileName(h.Filename)
					raw, files[it.Key] = []string{n}, Row{"name": n, "kind": kind, "size": len(b), "data": b}
				}
			}
		}
		v, err := flow.Read(it, raw, lang)
		if err != nil {
			wrong[it.Key] = err.Error()
			continue
		}
		old, had := ans[it.Key]
		if !had || !slices.Equal(old, v) || files[it.Key] != nil {
			if changed = append(changed, it.Key); had {
				changed = append(changed, "") // marks a change of something that was there
			}
		}
		ans[it.Key] = v
	}
	if len(wrong) > 0 {
		return s.visit(c, typed, wrong, "errors")
	}
	ans["~"+st.Stops[i].ID] = []string{}
	again := ""
	if slices.Contains(changed, "") { // an answer was replaced, so what was asked because of it has to be answered again
		for _, k := range f.Def.Dependents(changed) {
			if _, ok := ans[k]; ok && !slices.Contains(changed, k) {
				delete(ans, k)
				again = "?m=cleared"
			}
		}
	}
	// answers to questions that are not asked any more are removed, not only hidden
	cs, err := s.calls(run.I("id"))
	if err != nil {
		return err
	}
	for _, k := range f.Walk(flow.Input{Answers: ans, Calls: cs, Day: run.S("day"), Lang: lang}).Gone {
		delete(ans, k)
	}
	tx, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec("UPDATE runs SET answers=?,rev=rev+1,status=CASE status WHEN 'stuck' THEN 'open' ELSE status END WHERE id=? AND rev=? AND NOT EXISTS(SELECT 1 FROM calls WHERE run_id=runs.id AND kind='send' AND status<>'queued')", pack(ans), run.I("id"), run.I("rev"))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return c.Go(here+"?m=older", "")
	}
	for k, x := range files {
		if _, err := tx.Exec("INSERT INTO files(workspace_id,run_id,item,name,kind,size,data,created_at) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(run_id,item) DO UPDATE SET name=excluded.name,kind=excluded.kind,size=excluded.size,data=excluded.data", run.I("workspace_id"), run.I("id"), k, x["name"], x["kind"], x["size"], x["data"], platform.Now()); err != nil {
			return err
		}
	}
	keep := []any{run.I("id")}
	for k, v := range ans {
		if len(v) > 0 {
			keep = append(keep, k)
		}
	}
	if _, err := tx.Exec("DELETE FROM files WHERE run_id=? AND item NOT IN(''"+strings.Repeat(",?", len(keep)-1)+")", keep...); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return c.Go(here+again, "")
}

func (s *service) state(c *ctx) error {
	run, _, err := s.mine(c)
	if err != nil {
		return c.JSON(404, Row{"busy": false})
	}
	_, st, err := s.advance(run)
	if err != nil {
		return err
	}
	guard(c, nil)
	return c.JSON(200, Row{"busy": st.Busy})
}

// save gives the result as a document.
func (s *service) save(c *ctx) error {
	run, f, err := s.mine(c)
	if err != nil {
		return s.gone(c)
	}
	f, st, err := s.walk(run)
	if err != nil {
		return err
	}
	lang := run.S("lang")
	bs, err := f.Result(st, run.S("day"), lang)
	if err != nil || st.End == nil {
		return s.gone(c)
	}
	title := f.Fill(f.Def.Say(lang, st.End.ID+".title", st.End.Title), st.Vars, lang)
	name := f.Def.Say(lang, "name", f.Def.Name)
	if title == "" {
		title = name
	}
	b, err := flow.Word(title, bs, name+", "+run.S("company")+", "+f.Show("", calc.D(run.S("day")), -1, lang), lang)
	if err != nil {
		return err
	}
	guard(c, nil)
	attach(c, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", flow.FileName(name)+".docx")
	_, err = c.W.Write(b)
	return err
}

func attach(c *ctx, kind, name string) {
	h := c.W.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
	h.Set("Cache-Control", "no-store")
}

func (s *service) file(c *ctx, run int64) error {
	r, err := s.a.DB.One("SELECT * FROM files WHERE id=? AND run_id=?", c.ID("id"), run)
	if err != nil {
		return err
	}
	if r == nil {
		return platform.ErrNotFound
	}
	attach(c, r.S("kind"), r.S("name"))
	_, err = c.W.Write([]byte(r.S("data")))
	return err
}

// mail sends the private link, and nothing that the visitor wrote, so the page is of no use for sending own words to strangers.
func (s *service) mail(c *ctx) error {
	run, f, err := s.mine(c)
	if err != nil {
		return s.gone(c)
	}
	here := "/r/" + c.R.PathValue("key")
	if !f.Def.Rules.Mail || run.B("trial") || run.S("status") != "done" || run.I("person_id") > 0 {
		return c.Go(here, "")
	}
	m, err := flow.Read(&flow.Item{Kind: "email", Must: true}, []string{c.F("mail")}, run.S("lang"))
	if err != nil {
		return s.visit(c, nil, nil, "email")
	}
	to := strings.ToLower(m[0])
	if !s.a.Allow("mail:"+visitor(c), 5, 24*time.Hour) || !s.a.Allow("mailto:"+to, 3, 24*time.Hour) {
		return c.Go(here+"?m=mailmany", "")
	}
	if n, err := s.a.DB.Changed("UPDATE runs SET mails=mails+1 WHERE id=? AND mails<2", run.I("id")); err != nil || n == 0 {
		return c.Go(here+"?m=mailmany", "")
	}
	lang := run.S("lang")
	s.a.MailPrivate(to, f.Def.Say(lang, "name", f.Def.Name)+" ("+run.S("company")+")", flow.UI(lang, "private")+":\n"+s.a.Cfg.BaseURL+here+"\n\n"+flow.UI(lang, "privatehelp"))
	return c.Go(here+"?m=mailed", "")
}

func (s *service) vote(c *ctx) error {
	run, f, err := s.mine(c)
	if err != nil {
		return s.gone(c)
	}
	here := "/r/" + c.R.PathValue("key")
	if run.S("status") != "done" || run.B("trial") {
		return c.Go(here, "")
	}
	good, keep := 0, 0
	if c.F("good") == "yes" {
		good = 1
	}
	if c.F("keep") == "1" {
		keep = 1
	}
	n, err := s.a.DB.Changed("INSERT INTO feedback(workspace_id,app_id,run_id,good,comment,keep,created_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING", run.I("workspace_id"), run.I("app_id"), run.I("id"), good, flow.Trunc(flow.Clean(c.F("comment")), 1000), keep, platform.Now())
	if err != nil {
		return err
	}
	if n > 0 {
		kind := "down"
		if good == 1 {
			kind = "up"
		}
		s.count(run.I("workspace_id"), run.I("app_id"), today(), kind, "")
		if r, _ := s.a.DB.One("SELECT owner_id FROM apps WHERE id=?", run.I("app_id")); good == 0 && r.I("owner_id") > 0 {
			s.a.Notify(r.I("owner_id"), "A visitor was not helped by “"+f.Def.Name+"”", fmt.Sprintf("/app/apps/%d/examples", run.I("app_id")))
		}
	}
	return c.Go(here+"?m=thanks", "")
}

// erase removes a run and everything that hangs on it, also an example that was made from it.
func (s *service) erase(c *ctx) error {
	run, f, err := s.mine(c)
	if err != nil {
		return s.gone(c)
	}
	lang := run.S("lang")
	if _, err := s.a.DB.Run("DELETE FROM runs WHERE id=?", run.I("id")); err != nil {
		return err
	}
	_, _ = s.a.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	if !run.B("trial") {
		s.count(run.I("workspace_id"), run.I("app_id"), today(), "deleted", "")
	}
	guard(c, f.Def.Rules.Frames)
	return page(c, "visit_note", Row{"Title": f.Def.Say(lang, "name", f.Def.Name), "Text": flow.UI(lang, "deleted"), "Lang": lang, "Dir": dir(lang), "Color": f.Def.Color, "App": Row{"slug": run.S("slug")}})
}
