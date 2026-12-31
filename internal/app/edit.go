package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

func (s *service) editRoutes() {
	a := s.a
	a.Member("GET /app/apps", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT a.*,u.name AS owner,(SELECT n FROM versions WHERE id=a.live_id) AS version,(SELECT SUM(n) FROM counts WHERE app_id=a.id AND kind='begun' AND day>=?) AS begun FROM apps a LEFT JOIN users u ON u.id=a.owner_id WHERE a.workspace_id=? ORDER BY a.name", time.Now().UTC().AddDate(0, 0, -29).Format("2006-01-02"), c.WSID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["color"] = unpack[flow.Def](r.S("draft")).Color
		}
		return c.Render("apps", Row{"Title": "Apps", "Rows": rs, "Starters": starters, "Write": c.Can("editor")})
	})
	a.Member("POST /app/apps", "editor", func(c *ctx) error {
		var id int64
		var err error
		if t := c.F("file"); t != "" || c.F("starter") == "file" {
			id, err = s.bring(c, t)
		} else {
			if err = s.room(c); err != nil {
				return err
			}
			id, err = s.plant(c.WSID(), c.UID(), c.F("starter"))
		}
		if err != nil {
			return err
		}
		c.Audit("apps.create", strconv.FormatInt(id, 10))
		return c.Go(fmt.Sprintf("/app/apps/%d", id), "The app is a draft. Nobody outside of your team sees it before you release it.")
	})
	a.Member("GET /app/apps/{id}", "viewer", s.studio)
	a.Member("POST /app/apps/{id}/edit", "editor", s.edit)
	a.Member("POST /app/apps/{id}/look", "viewer", s.look)
	a.Member("GET /app/apps/{id}/share", "viewer", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		ms, _ := a.DB.All("SELECT u.id,u.name FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? ORDER BY u.name", c.WSID())
		return s.tab(c, r, "app_share", "share", Row{"On": ticked(d.Langs), "Allowed": strings.Join(d.Rules.Allowed, "\n"), "Frames": strings.Join(d.Rules.Frames, "\n"), "Call": fmt.Sprintf("%.2f", float64(d.Rules.CallCents)/100), "Month": fmt.Sprintf("%.2f", float64(d.Rules.MonthCents)/100), "Def": d, "Members": ms, "Base": a.Cfg.BaseURL, "Langs": flow.Langs, "Names": flow.LangNames, "Colors": flow.ColorNames, "Paint": flow.Colors, "Model": d.Has("model")})
	})
	a.Member("GET /app/apps/{id}/words", "viewer", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		l := c.F("lang")
		if !slices.Contains(d.Langs, l) && len(d.Langs) > 0 {
			l = d.Langs[0]
		}
		left := 0
		for _, t := range d.Texts() {
			if d.Words[l][t.Place] == "" {
				left++
			}
		}
		return s.tab(c, r, "app_words", "words", Row{"Def": d, "Lang": l, "Texts": d.Texts(), "Have": d.Words[l], "Names": flow.LangNames, "Left": left, "Dir": dir(l)})
	})
	a.Member("POST /app/apps/{id}/trial", "editor", func(c *ctx) error { return s.trial(c, 0) })
	a.Member("POST /app/apps/{id}/copy", "editor", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		if err := s.room(c); err != nil {
			return err
		}
		d.Name = flow.Trunc(d.Name, 70) + " (copy)"
		id, err := s.add(c.WSID(), c.UID(), d, r.S("purpose"))
		if err != nil {
			return err
		}
		ex, _ := a.DB.All("SELECT * FROM examples WHERE app_id=? AND run_id IS NULL", r.I("id")) // not what visitors gave
		for _, e := range ex {
			_, _ = a.DB.Insert("examples", Row{"workspace_id": c.WSID(), "app_id": id, "name": e["name"], "answers": e["answers"], "given": e["given"], "expect": e["expect"], "day": e["day"], "created_by": c.UID(), "created_at": platform.Now()})
		}
		return c.Go(fmt.Sprintf("/app/apps/%d", id), "Copied.")
	})
	a.Member("GET /app/apps/{id}/file.json", "editor", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		snap, err := s.snapshot(c.WSID(), d)
		if err != nil {
			return err
		}
		out, err := json.MarshalIndent(Row{"counterfoil": 1, "purpose": r.S("purpose"), "app": snap}, "", "  ")
		if err != nil {
			return err
		}
		attach(c, "application/json", r.S("slug")+".json")
		_, err = c.W.Write(out)
		return err
	})
	a.Member("POST /app/apps/{id}/delete", "manager", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		if c.F("name") != r.S("name") {
			return fail("Write the name of the app to delete it with all answers.")
		}
		if _, err := a.DB.Run("DELETE FROM apps WHERE id=?", r.I("id")); err != nil {
			return err
		}
		_, _ = a.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		c.Audit("apps.delete", r.S("name"))
		return c.Go("/app/apps", "The app and everything that visitors left in it are deleted.")
	})
}

// room checks the number of apps of the plan.
func (s *service) room(c *ctx) error {
	if lim, ok := s.a.PlanOf(c.WS).Limits["apps"]; ok && lim >= 0 && s.a.DB.Int("SELECT COUNT(*) FROM apps WHERE workspace_id=?", c.WSID()) >= lim {
		return fail("Your plan includes %d apps. Upgrade to add more.", lim)
	}
	return nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// add stores a new draft. The address has a random end, so nobody can guess the apps of a company.
func (s *service) add(ws, user int64, d flow.Def, purpose string) (int64, error) {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(d.Name), "-"), "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	slug = strings.TrimLeft(slug+"-"+platform.Token(3), "-")
	return s.a.DB.Insert("apps", Row{"workspace_id": ws, "slug": slug, "name": d.Name, "purpose": purpose, "draft": pack(tidy(d)), "touched": pack([]int64{user}), "owner_id": user, "created_by": user, "created_at": platform.Now(), "updated_at": platform.Now()})
}

// bring reads an app that was saved as a file. It comes as a draft and reaches nothing until its connections are chosen here.
func (s *service) bring(c *ctx, src string) (int64, error) {
	if src == "" {
		fh, _, err := c.R.FormFile("upload")
		if err != nil {
			return 0, fail("Choose a file that was saved from an app.")
		}
		defer fh.Close()
		b, err := io.ReadAll(io.LimitReader(fh, 4<<20))
		if err != nil {
			return 0, err
		}
		src = string(b)
	}
	var in struct {
		Counterfoil int
		Purpose     string
		App         flow.Snapshot
	}
	if err := json.Unmarshal([]byte(src), &in); err != nil || in.Counterfoil != 1 {
		return 0, fail("This is not a file that was saved from an app.")
	}
	if err := s.room(c); err != nil {
		return 0, err
	}
	d := tidy(in.App.Def)
	if d.Name == "" {
		return 0, fail("The app in this file has no name.")
	}
	for i := range d.Screens {
		for j := range d.Screens[i].Items {
			d.Screens[i].Items[j].Link = "" // connections of the same name may lead elsewhere here
		}
	}
	d.Rules.Frames, d.Rules.Allowed, d.Rules.API = nil, nil, false
	for k, v := range in.App.Tables {
		if _, err := calc.ReadTable(k, v); err != nil || calc.GoodKey(k) != nil {
			return 0, fail("The table “%s” in this file cannot be read.", flow.Trunc(k, 40))
		}
		if err := s.keep(c, "tables", k, Row{"name": k, "rows": v}); err != nil {
			return 0, err
		}
	}
	for k, v := range in.App.Papers {
		if calc.GoodKey(k) != nil || len(v.Text) > 200000 {
			return 0, fail("A paper in this file cannot be read.")
		}
		if err := s.keep(c, "papers", k, Row{"name": either(v.Name, k), "text": flow.Clean(v.Text)}); err != nil {
			return 0, err
		}
	}
	return s.add(c.WSID(), c.UID(), d, flow.Trunc(in.Purpose, 300))
}

func ticked(ks []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range ks {
		out[k] = true
	}
	return out
}

func either(a, b string) string {
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

// keep adds a table or paper unless one with the same short name exists. An existing one is never replaced.
func (s *service) keep(c *ctx, table, short string, more Row) error {
	if s.a.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=? AND short=?", c.WSID(), short) > 0 {
		return nil
	}
	if lim, ok := s.a.PlanOf(c.WS).Limits[table]; ok && lim >= 0 && s.a.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=?", c.WSID()) >= lim {
		return fail("Your plan includes %d %s. Upgrade to add more.", lim, table)
	}
	return s.put(c.WSID(), c.UID(), table, short, more)
}

func (s *service) put(ws, user int64, table, short string, more Row) error {
	r := Row{"workspace_id": ws, "created_by": user, "created_at": platform.Now(), "updated_at": platform.Now(), "short": short}
	for k, v := range more {
		r[k] = v
	}
	_, err := s.a.DB.Insert(table, r)
	return err
}

// tidy brings a definition into a form that every page can rely on.
func tidy(d flow.Def) flow.Def {
	if d.Mode != "chat" {
		d.Mode = "form"
	}
	if _, ok := flow.Colors[d.Color]; !ok {
		d.Color = "lemon"
	}
	if !slices.Contains(flow.Langs, d.Lang) {
		d.Lang = "en"
	}
	ls := []string{}
	for _, l := range flow.Langs {
		if l != d.Lang && slices.Contains(d.Langs, l) {
			ls = append(ls, l)
		}
	}
	d.Langs = ls
	w := map[string]map[string]string{}
	for _, l := range ls {
		w[l] = map[string]string{}
		for _, t := range d.Texts() {
			if x := d.Words[l][t.Place]; strings.TrimSpace(x) != "" {
				w[l][t.Place] = flow.Trunc(flow.Clean(x), 6000)
			}
		}
	}
	d.Words = w
	r := &d.Rules
	if !slices.Contains([]string{"link", "mail", "members"}, r.Door) {
		r.Door = "link"
	}
	if !slices.Contains([]string{"nobody", "manager", "editor"}, r.See) {
		r.See = "nobody"
	}
	for _, n := range []*int{&r.Visitor, &r.Daily, &r.CallCents, &r.MonthCents} {
		*n = max(0, min(*n, 10000000))
	}
	fs := []string{}
	for _, f := range r.Frames {
		if o, ok := origin(f); ok && !slices.Contains(fs, o) && len(fs) < 20 {
			fs = append(fs, o)
		}
	}
	r.Frames = fs
	ids := map[string]bool{}
	for i := range d.Screens {
		sc := &d.Screens[i]
		if ids[sc.ID] || calc.GoodKey(sc.ID) != nil {
			sc.ID = free("s", func(k string) bool { return ids[k] || exists(&d, k) })
		}
		ids[sc.ID] = true
	}
	return d
}

func exists(d *flow.Def, id string) bool { s, _ := d.Screen(id); return s != nil }

func free(p string, taken func(string) bool) string {
	for i := 1; ; i++ {
		if k := p + strconv.Itoa(i); !taken(k) {
			return k
		}
	}
}

// origin accepts an address of a website and nothing that could add another rule to the header.
func origin(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || strings.Trim(u.Host, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-:") != "" {
		return "", false
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), true
}

func (s *service) draft(c *ctx) (Row, flow.Def, error) {
	r, err := s.a.Record("apps", c.WSID(), c.ID("id"))
	if err != nil {
		return nil, flow.Def{}, err
	}
	return r, unpack[flow.Def](r.S("draft")), nil
}

// tab renders a page of the editor with the bar on top.
func (s *service) tab(c *ctx, r Row, page, tab string, d Row) error {
	d["Title"], d["App"], d["Tab"], d["Write"], d["Boss"] = r.S("name"), r, tab, c.Can("editor"), c.Can("manager")
	d["Color"] = unpack[flow.Def](r.S("draft")).Color
	d["Live"], _ = s.a.DB.One("SELECT id,n,created_at FROM versions WHERE id=?", r.I("live_id"))
	return c.Render(page, d)
}

func (s *service) prepared(c *ctx, d flow.Def) (*flow.App, error) {
	snap, err := s.snapshot(c.WSID(), d)
	if err != nil {
		return nil, err
	}
	a, err := flow.Open(snap)
	if err != nil {
		return nil, told(err)
	}
	return a, nil
}

func (s *service) studio(c *ctx) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	a, err := s.prepared(c, d)
	if err != nil {
		return err
	}
	finds := a.Check(s.connections(c.WSID()))
	at := c.F("at")
	sid, key, _ := strings.Cut(at, ".")
	sc, n := d.Screen(sid)
	if sc == nil && len(d.Screens) > 0 {
		sc, n, key = &d.Screens[0], 0, ""
	}
	pg := Row{"Def": d, "Finds": finds, "Kinds": flow.Kinds, "KindName": flow.KindName, "Functions": calc.Functions()}
	hard := 0
	bad := map[string]bool{}
	for _, f := range finds {
		if f.Hard {
			hard++
			bad[f.At] = true
		}
	}
	pg["Hard"], pg["Bad"] = hard, bad
	if sc != nil {
		pg["Screen"], pg["Nr"] = sc, n+1
		var it *flow.Item
		for i := range sc.Items {
			if sc.Items[i].Key == key {
				it = &sc.Items[i]
			}
		}
		pg["Item"], pg["At"] = it, sc.ID
		if it != nil {
			pg["At"] = sc.ID + "." + it.Key
			pg["Known"] = a.Known(sc.ID, it.Key)
			pg["On"] = ticked(append(slices.Clone(it.Send), it.Papers...))
			pg["Fields"] = append(slices.Clone(it.Fields), flow.Out{Kind: "text"})
		} else {
			pg["Known"] = a.Known(sc.ID, "")
		}
		pg["Here"] = func() []flow.Finding {
			out := []flow.Finding{}
			for _, f := range finds {
				if f.At == pg["At"] {
					out = append(out, f)
				}
			}
			return out
		}()
		pg["Look"] = s.preview(c, a, r, sc.ID)
	}
	pg["Tables"], _ = s.a.DB.All("SELECT id,short,name,substr(rows,1,400) AS head FROM tables WHERE workspace_id=? ORDER BY name", c.WSID())
	for _, t := range pg["Tables"].([]Row) {
		h, _, _ := strings.Cut(t.S("head"), "\n")
		if x, err := calc.ReadTable("t", h+"\n"+h); err == nil {
			t["cols"] = x.Keys()
		}
	}
	pg["Papers"], _ = s.a.DB.All("SELECT short,name FROM papers WHERE workspace_id=? ORDER BY name", c.WSID())
	pg["Links"], _ = s.a.DB.All("SELECT short,name,kind,address FROM connections WHERE workspace_id=? ORDER BY name", c.WSID())
	return s.tab(c, r, "app_edit", "build", pg)
}

// preview draws a screen as visitors see it, filled with the first example.
func (s *service) preview(c *ctx, a *flow.App, r Row, screen string) Row {
	d, lang := &a.Def, a.Def.Lang
	if l := c.F("see"); slices.Contains(d.Langs, l) {
		lang = l
	}
	sc, n := d.Screen(screen)
	out := Row{"T": texts(lang), "Lang": lang, "Dir": dir(lang), "Ground": flow.Colors[d.Color][0], "Ink": flow.Colors[d.Color][1], "Color": d.Color, "Kind": sc.Kind, "Number": n + 1}
	ex, _ := s.a.DB.One("SELECT * FROM examples WHERE app_id=? ORDER BY id LIMIT 1", r.I("id"))
	st, ans, day := flow.State{Vars: map[string]calc.Value{}, How: map[string]string{}}, flow.Answers{}, s.day(c.WSID())
	if ex != nil {
		e := example(ex)
		_, st = a.Try(e)
		ans, day = e.Answers, e.Day
		out["Example"] = e.Name
	}
	if st.Vars == nil {
		st.Vars, st.How = map[string]calc.Value{}, map[string]string{}
	}
	out["Head"] = a.Fill(d.Say(lang, sc.ID+".title", sc.Title), st.Vars, lang)
	switch sc.Kind {
	case "ask":
		items := []*flow.Item{}
		for i := range sc.Items {
			items = append(items, &sc.Items[i])
		}
		out["Text"] = flow.HTML(a.Blocks(d.Say(lang, sc.ID+".text", sc.Text), st, lang), lang)
		out["Asks"] = asks(a, st, flow.Stop{ID: sc.ID, Screen: sc, Items: items}, ans, nil, nil, lang)
	case "work":
		ls := []flow.Line{}
		for _, l := range a.Lines(st, lang) {
			if slices.ContainsFunc(sc.Items, func(it flow.Item) bool { return it.Key == strings.Split(l.Key, ".")[0] }) {
				ls = append(ls, l)
			}
		}
		out["Lines"], out["Stuck"], out["Where"] = ls, st.Stuck, st.Where
	case "result":
		st.End = sc
		bs, err := a.Result(st, day, lang)
		if err != nil {
			out["Stuck"] = err.Error()
		}
		out["Result"] = flow.HTML(bs, lang)
	}
	return out
}

// look draws the preview with what stands in the form at this moment. Nothing is stored.
func (s *service) look(c *ctx) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	_ = c.F("at")
	note := ""
	if err := apply(&d, c.R.Form, c.F("op"), c.F("at")); err != nil {
		note = err.Error()
	}
	a, err := s.prepared(c, d)
	if err != nil {
		note = err.Error()
		a, _ = flow.Open(flow.Snapshot{Def: d})
	}
	sid, _, _ := strings.Cut(c.F("at"), ".")
	if sc, _ := d.Screen(sid); sc == nil {
		return platform.ErrNotFound
	}
	p := s.preview(c, a, r, sid)
	p["Note"] = note
	return c.Render("app_look", p)
}

// change writes a draft. Two people who edit at the same time cannot overwrite each other unnoticed.
func (s *service) change(c *ctx, r Row, d flow.Def, more Row) error {
	d = tidy(d)
	t := unpack[[]int64](r.S("touched"))
	if !slices.Contains(t, c.UID()) {
		t = append(t, c.UID())
	}
	set, args := "draft=?,name=?,touched=?,rev=rev+1,updated_at=?,asked_by=0,asked_note=''", []any{pack(d), d.Name, pack(t), platform.Now()}
	for k, v := range more {
		set, args = set+","+k+"=?", append(args, v)
	}
	if len(pack(d)) > 600000 {
		return fail("The app is too large.")
	}
	n, err := s.a.DB.Changed("UPDATE apps SET "+set+" WHERE id=? AND rev=?", append(args, r.I("id"), c.F("rev"))...)
	if err != nil {
		return err
	}
	if n == 0 {
		return fail("Somebody else changed the app meanwhile. This is the current state; please make your change again.")
	}
	return nil
}

func (s *service) edit(c *ctx) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	op, at, base := c.F("op"), c.F("at"), fmt.Sprintf("/app/apps/%d", r.I("id"))
	back := func(to, msg string) error { return c.Go(to, msg) }
	switch op {
	case "share":
		if err := s.shareForm(c, &d); err != nil {
			return err
		}
		more := Row{"purpose": flow.Trunc(c.F("purpose"), 300), "check_days": max(7, min(Row{"n": c.F("check_days")}.I("n"), 730)), "listed": c.F("listed") == "1"}
		if o := (Row{"n": c.F("owner")}).I("n"); o != r.I("owner_id") {
			if !s.member(c.WSID(), o) {
				return fail("The person who answers for the app must be in your team.")
			}
			more["owner_id"] = o
		}
		if err := s.change(c, r, d, more); err != nil {
			return err
		}
		return back(base+"/share", "Saved in the draft. Visitors get it with the next release.")
	case "words":
		l := c.F("lang")
		if !slices.Contains(d.Langs, l) {
			return fail("Add the language under Sharing first.")
		}
		for _, t := range d.Texts() {
			if v, ok := c.R.Form["w:"+t.Place]; ok {
				d.Words[l][t.Place] = v[0]
			}
		}
		if err := s.change(c, r, d, nil); err != nil {
			return err
		}
		return back(base+"/words?lang="+l, "Saved.")
	}
	to := at
	switch op {
	case "add-screen":
		k := c.F("kind")
		if flow.Kinds[k] == nil {
			return fail("Choose what kind of screen it is.")
		}
		id := free("s", func(x string) bool { return exists(&d, x) })
		n := flow.Screen{ID: id, Kind: k, Title: map[string]string{"ask": "New page", "work": "New steps", "result": "New ending"}[k]}
		_, i := d.Screen(strings.Split(at, ".")[0])
		if i < 0 {
			i = len(d.Screens) - 1
		}
		if i >= 0 && d.Screens[i].Kind == "result" && k != "result" { // nothing can follow the last ending
			i--
		}
		d.Screens = slices.Insert(d.Screens, i+1, n)
		to = id
	case "add-item":
		sc, _ := d.Screen(strings.Split(at, ".")[0])
		k := c.F("kind")
		if sc == nil || !slices.Contains(flow.Kinds[sc.Kind], k) {
			return fail("This does not belong on this screen.")
		}
		key := free(map[string]string{"ask": "q", "work": "v", "result": "p"}[sc.Kind], func(x string) bool { _, i := d.Item(x); return i != nil })
		it := flow.Item{Key: key, Kind: k, Label: flow.KindName[k], Must: k != "note" && k != "long" && k != "many"}
		switch k {
		case "choice", "many":
			it.Options = []flow.Option{{Key: "first", Label: "First answer"}, {Key: "second", Label: "Second answer"}}
		case "calc", "total":
			it.Formula = "0"
		case "find":
			it.Limit = 3
		case "rows":
			it.Limit = 10
		case "note", "part":
			it.Text, it.Label = "Write the text here.", ""
		case "model":
			it.Without, it.Fields = "words", []flow.Out{{Key: "text", Label: "Text", Kind: "text", Plain: "Write here what stands there without a model."}}
		}
		sc.Items = append(sc.Items, it)
		to = sc.ID + "." + key
	case "up", "down", "delete":
		sid, key, item := strings.Cut(at, ".")
		sc, i := d.Screen(sid)
		if sc == nil {
			return platform.ErrNotFound
		}
		j := slices.IndexFunc(sc.Items, func(x flow.Item) bool { return x.Key == key })
		if item && j < 0 {
			return platform.ErrNotFound
		}
		step := map[string]int{"up": -1, "down": 1}[op]
		switch {
		case op == "delete" && item:
			sc.Items = slices.Delete(sc.Items, j, j+1)
			to = sid
		case op == "delete":
			d.Screens = slices.Delete(d.Screens, i, i+1)
			to = ""
		case item && j+step >= 0 && j+step < len(sc.Items):
			sc.Items[j], sc.Items[j+step] = sc.Items[j+step], sc.Items[j]
		case !item && i+step >= 0 && i+step < len(d.Screens):
			d.Screens[i], d.Screens[i+step] = d.Screens[i+step], d.Screens[i]
		}
	default:
		if err := apply(&d, c.R.Form, op, at); err != nil {
			return err
		}
		if op == "item" {
			to = strings.Split(at, ".")[0] + "." + strings.ToLower(c.F("key"))
		}
	}
	if err := s.change(c, r, d, nil); err != nil {
		return err
	}
	return back(base+"?at="+url.QueryEscape(to), "Saved.")
}

func linesOf(s string) []string {
	out := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// options reads lines such as "van = A van with a driver". Without a short name one is made from the words.
func options(s string) []flow.Option {
	out := []flow.Option{}
	for i, l := range linesOf(s) {
		k, w, ok := strings.Cut(l, "=")
		if k = strings.TrimSpace(k); !ok {
			k, w = calc.Key(l), l
			if k == "" {
				k = "a" + strconv.Itoa(i+1)
			}
		}
		out = append(out, flow.Option{Key: strings.ToLower(flow.Trunc(k, 60)), Label: flow.Trunc(strings.TrimSpace(w), 200)})
	}
	return out
}

// apply puts the form of a screen or an item into a definition.
func apply(d *flow.Def, f url.Values, op, at string) error {
	get := func(k string, most int) string {
		return flow.Trunc(strings.TrimSpace(flow.Clean(f.Get(k))), most)
	}
	num := func(k string) int { n, _ := strconv.Atoi(get(k, 12)); return n }
	sid, key, _ := strings.Cut(at, ".")
	sc, _ := d.Screen(sid)
	if sc == nil {
		return platform.ErrNotFound
	}
	switch op {
	case "screen":
		sc.Title, sc.Text, sc.When = get("title", 200), get("text", 6000), get("when", 1000)
		return nil
	case "item":
	default:
		return fail("Unknown change.")
	}
	i := slices.IndexFunc(sc.Items, func(x flow.Item) bool { return x.Key == key })
	if i < 0 {
		return platform.ErrNotFound
	}
	it := &sc.Items[i]
	if n := strings.ToLower(get("key", 40)); n != it.Key {
		if err := calc.GoodKey(n); err != nil {
			return told(err)
		}
		if _, x := d.Item(n); x != nil {
			return fail("The short name “%s” is used already.", n)
		}
		for _, l := range d.Langs { // translations follow the new name
			for p, w := range d.Words[l] {
				if rest, ok := strings.CutPrefix(p, it.Key); ok && rest != "" && (rest[0] == '.' || rest[0] == '=') {
					delete(d.Words[l], p)
					d.Words[l][n+rest] = w
				}
			}
		}
		rename(d, it.Key, n)
		it.Key = n
	}
	it.Label, it.Help, it.When, it.Must = get("label", 300), get("help", 600), get("when", 1000), f.Get("must") == "1"
	it.Min, it.Max, it.Decimals, it.Unit = get("min", 30), get("max", 30), max(0, min(num("decimals"), 6)), get("unit", 40)
	it.Formula, it.Else, it.Text = get("formula", 1000), get("else", 1000), get("text", 6000)
	it.Table, it.Match, it.Column, it.Take, it.Limit = get("table", 40), get("match", 10), get("column", 40), get("take", 40), max(0, min(num("limit"), 100))
	it.Link, it.Path, it.Pick, it.Without = get("link", 40), get("path", 500), get("pick", 200), get("without", 10)
	it.Options, it.Show, it.Papers, it.Send = options(get("options", 20000)), nil, nil, nil
	for _, k := range strings.FieldsFunc(get("show", 600), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		it.Show = append(it.Show, strings.ToLower(k))
	}
	for _, k := range f["papers"] {
		it.Papers = append(it.Papers, flow.Trunc(k, 40))
	}
	for _, k := range f["send"] {
		it.Send = append(it.Send, flow.Trunc(k, 80))
	}
	it.Cases = nil
	for _, l := range linesOf(get("cases", 20000)) {
		w, v, ok := strings.Cut(l, "=>")
		if !ok {
			return fail("Write each line like this: weight > 20 => 15. The line for all other cases begins with =>.")
		}
		it.Cases = append(it.Cases, flow.Case{When: strings.TrimSpace(w), Formula: strings.TrimSpace(v)})
	}
	it.Fields = nil
	at2 := func(k string, i int, most int) string {
		if i < len(f[k]) {
			return flow.Trunc(strings.TrimSpace(flow.Clean(f[k][i])), most)
		}
		return ""
	}
	for i := range f["f_key"] {
		k := strings.ToLower(at2("f_key", i, 40))
		if k == "" {
			continue
		}
		it.Fields = append(it.Fields, flow.Out{Key: k, Label: at2("f_label", i, 200), Kind: at2("f_kind", i, 10), Options: options(at2("f_options", i, 4000)), Plain: at2("f_plain", i, 4000)})
	}
	return nil
}

// rename follows a short name into formulas, texts and lists, so that an app does not break when a question gets a better name.
func rename(d *flow.Def, old, now string) {
	word := regexp.MustCompile(`(^|[^A-Za-z0-9_."“])` + regexp.QuoteMeta(old) + `($|[^A-Za-z0-9_(“])`)
	hole := regexp.MustCompile(`\{` + regexp.QuoteMeta(old) + `([.:}])`)
	formula := func(s *string) {
		parts := strings.Split(*s, `"`) // what stands in quotation marks is an answer, not a name
		for i := 0; i < len(parts); i += 2 {
			for range 2 { // neighbours share the sign between them
				parts[i] = word.ReplaceAllString(parts[i], "${1}"+now+"${2}")
			}
		}
		*s = strings.Join(parts, `"`)
	}
	text := func(s *string) { *s = hole.ReplaceAllString(*s, "{"+now+"${1}") }
	for i := range d.Screens {
		sc := &d.Screens[i]
		formula(&sc.When)
		text(&sc.Title)
		text(&sc.Text)
		for j := range sc.Items {
			it := &sc.Items[j]
			formula(&it.When)
			formula(&it.Formula)
			formula(&it.Else)
			for k := range it.Cases {
				formula(&it.Cases[k].When)
				formula(&it.Cases[k].Formula)
			}
			for _, t := range []*string{&it.Label, &it.Help, &it.Text, &it.Path} {
				text(t)
			}
			for k := range it.Fields {
				text(&it.Fields[k].Plain)
			}
			for k, v := range it.Send {
				if v == old || strings.HasPrefix(v, old+".") {
					it.Send[k] = now + v[len(old):]
				}
			}
			if sc.Kind == "result" && it.Table == old {
				it.Table = now
			}
		}
	}
	for _, m := range d.Words {
		for k, v := range m {
			text(&v)
			m[k] = v
		}
	}
}

func (s *service) shareForm(c *ctx, d *flow.Def) error {
	name := flow.Trunc(flow.Clean(c.F("name")), 80)
	if name == "" {
		return fail("The app needs a name.")
	}
	num := func(k string) int { return int(max(0, min(Row{"n": c.F(k)}.I("n"), 10000000))) }
	cents := func(k string) (int, error) {
		if c.F(k) == "" {
			return 0, nil
		}
		n, err := calc.ReadNumber(c.F(k), false)
		if err != nil {
			return 0, fail("Write amounts like 0.05.")
		}
		x, _ := n.Float64()
		return int(max(0, min(x*100+0.5, 1e7))), nil
	}
	d.Name, d.Intro, d.Mode, d.Color, d.Lang, d.Langs = name, flow.Trunc(flow.Clean(c.F("intro")), 3000), c.F("mode"), c.F("color"), c.F("lang"), c.R.Form["langs"]
	r := &d.Rules
	r.Door, r.See, r.Days, r.API, r.Mail = c.F("door"), c.F("see"), num("days"), c.F("api") == "1", c.F("mail") == "1"
	r.Consent, r.Full, r.Contact = flow.Trunc(flow.Clean(c.F("consent")), 2000), flow.Trunc(flow.Clean(c.F("full")), 600), flow.Trunc(flow.Clean(c.F("contact")), 300)
	r.Visitor, r.Daily = num("visitor"), num("daily")
	var err error
	if r.CallCents, err = cents("call_cost"); err != nil {
		return err
	}
	if r.MonthCents, err = cents("month_cost"); err != nil {
		return err
	}
	r.Allowed, r.Frames = nil, nil
	for _, l := range linesOf(strings.NewReplacer(",", "\n", ";", "\n").Replace(c.F("allowed"))) {
		l = strings.ToLower(l)
		if _, host, ok := strings.Cut(l, "@"); !ok || host == "" || strings.ContainsAny(l, " <>\"") || len(l) > 200 || len(r.Allowed) >= 500 {
			return fail("“%s” is not an address and not a domain like @example.com.", flow.Trunc(l, 60))
		}
		r.Allowed = append(r.Allowed, l)
	}
	for _, l := range linesOf(c.F("frames")) {
		o, ok := origin(l)
		if !ok {
			return fail("“%s” is not an address of a website like https://www.example.com.", flow.Trunc(l, 60))
		}
		r.Frames = append(r.Frames, o)
	}
	return nil
}

// trial opens the draft as a visitor would see it. With an example, its answers are filled in and the model is really asked.
func (s *service) trial(c *ctx, ex int64) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	snap, err := s.snapshot(c.WSID(), d)
	if err != nil {
		return err
	}
	a, err := flow.Open(snap)
	if err != nil {
		return told(err)
	}
	for _, f := range a.Check(s.connections(c.WSID())) {
		if f.Hard && f.At != "share" {
			return fail("%s: %s", either(f.Where, "The app"), f.Text)
		}
	}
	mark := platform.Hash(pack(snap))
	v, _ := s.a.DB.One("SELECT id FROM versions WHERE app_id=? AND kind='trial' AND mark=?", r.I("id"), mark)
	id := v.I("id")
	if v == nil {
		if id, err = s.a.DB.Insert("versions", Row{"workspace_id": c.WSID(), "app_id": r.I("id"), "n": 0, "kind": "trial", "snapshot": pack(snap), "mark": mark, "created_by": c.UID(), "created_at": platform.Now()}); err != nil {
			return err
		}
	}
	more := Row{"trial": 1, "lang": d.Lang, "via": "trial"}
	if ex > 0 {
		e, err := s.a.Record("examples", c.WSID(), ex)
		if err != nil {
			return err
		}
		x := example(e)
		if x.Answers == nil {
			x.Answers = flow.Answers{}
		}
		for _, sc := range d.Screens { // as in the examples, an optional question without an answer was left empty
			for _, it := range sc.Items {
				if _, ok := x.Answers[it.Key]; !ok && it.Question() && !it.Must {
					x.Answers[it.Key] = []string{}
				}
			}
		}
		more["example_id"], more["answers"], more["day"] = ex, pack(x.Answers), x.Day
	}
	tok, err := s.run(c.WSID(), r.I("id"), id, more)
	if err != nil {
		return err
	}
	return c.Go("/r/"+tok, "")
}

func example(e Row) flow.Example {
	return flow.Example{Name: e.S("name"), Answers: unpack[flow.Answers](e.S("answers")), Given: unpack[map[string]map[string]string](e.S("given")), Expect: linesOf(e.S("expect")), Day: e.S("day")}
}
