package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

func (s *service) versionRoutes() {
	a := s.a
	a.Member("GET /app/apps/{id}/versions", "viewer", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		vs, err := a.DB.All("SELECT v.id,v.n,v.note,v.report,v.alone,v.created_at,u.name AS who,(SELECT COUNT(*) FROM runs WHERE version_id=v.id AND status='open') AS inside FROM versions v LEFT JOIN users u ON u.id=v.created_by WHERE v.app_id=? AND v.kind='live' ORDER BY v.n DESC", r.I("id"))
		if err != nil {
			return err
		}
		for _, v := range vs {
			v["tests"] = len(unpack[[]flow.Verdict](v.S("report")))
		}
		rd, err := s.readiness(c, r, d)
		if err != nil {
			return err
		}
		pg := Row{"Versions": vs, "Ready": rd, "Asked": Row{}}
		if u := r.I("asked_by"); u > 0 {
			pg["Asked"], _ = a.DB.One("SELECT name FROM users WHERE id=?", u)
		}
		return s.tab(c, r, "app_versions", "versions", pg)
	})
	a.Member("GET /app/apps/{id}/versions/{v}", "viewer", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		v, _ := a.DB.One("SELECT v.*,u.name AS who FROM versions v LEFT JOIN users u ON u.id=v.created_by WHERE v.app_id=? AND v.id=? AND v.kind='live'", r.I("id"), c.ID("v"))
		if v == nil {
			return platform.ErrNotFound
		}
		b, _ := a.DB.One("SELECT snapshot FROM versions WHERE app_id=? AND kind='live' AND n<? ORDER BY n DESC LIMIT 1", r.I("id"), v.I("n"))
		ch := []flow.Change{}
		if b != nil {
			ch = flow.Compare(unpack[flow.Snapshot](b.S("snapshot")), unpack[flow.Snapshot](v.S("snapshot")))
		}
		return s.tab(c, r, "app_version", "versions", Row{"V": v, "First": b == nil, "Changes": ch, "Report": unpack[[]flow.Verdict](v.S("report"))})
	})
	a.Member("POST /app/apps/{id}/ask", "editor", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		_, err = a.DB.Run("UPDATE apps SET asked_by=?,asked_note=? WHERE id=?", c.UID(), flow.Trunc(c.F("note"), 500), r.I("id"))
		if err != nil {
			return err
		}
		a.NotifyWorkspace(c.WSID(), "manager", c.User.S("name")+" asks for a second look at “"+r.S("name")+"”", fmt.Sprintf("/app/apps/%d/versions", r.I("id")))
		return c.Go(fmt.Sprintf("/app/apps/%d/versions", r.I("id")), "The managers were told.")
	})
	a.Member("POST /app/apps/{id}/release", "manager", s.release)
	a.Member("POST /app/apps/{id}/versions/{v}/back", "manager", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		v, _ := a.DB.One("SELECT * FROM versions WHERE app_id=? AND id=? AND kind='live'", r.I("id"), c.ID("v"))
		if v == nil {
			return platform.ErrNotFound
		}
		if v.I("id") == r.I("live_id") {
			return fail("Visitors have this version already.")
		}
		n, err := s.publish(c, r, v.S("snapshot"), v.S("mark"), fmt.Sprintf("Back to version %d", v.I("n")), v.S("report"), v.S("authors"), 0, nil)
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/apps/%d/versions", r.I("id")), fmt.Sprintf("New visitors get version %d, which is the same as version %d. The draft stays as it is.", n, v.I("n")))
	})
	a.Member("POST /app/apps/{id}/pause", "manager", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		to, msg := "paused", "Paused. Nobody can begin, and people who are in the middle can finish."
		if r.S("status") == "paused" {
			to, msg = "live", "The app is open again."
		}
		if r.I("live_id") == 0 {
			return fail("The app is not released yet.")
		}
		_, err = a.DB.Run("UPDATE apps SET status=? WHERE id=?", to, r.I("id"))
		if err != nil {
			return err
		}
		c.Audit("apps."+to, r.S("name"))
		return c.Go(fmt.Sprintf("/app/apps/%d/versions", r.I("id")), msg)
	})
	a.Member("POST /app/apps/{id}/checked", "manager", func(c *ctx) error {
		r, _, err := s.draft(c)
		if err != nil {
			return err
		}
		if r.I("live_id") == 0 {
			return fail("The app is not released yet.")
		}
		_, err = a.DB.Run("UPDATE apps SET checked_at=?,checked_by=?,check_note=? WHERE id=?", platform.Now(), c.UID(), flow.Trunc(c.F("note"), 300), r.I("id"))
		if err != nil {
			return err
		}
		c.Audit("apps.checked", r.S("name"))
		return c.Go(fmt.Sprintf("/app/apps/%d/versions", r.I("id")), "Written down. The window shows the date.")
	})
	a.Member("GET /app/window", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT a.*,u.name AS owner,k.name AS checker,v.snapshot,v.n FROM apps a JOIN versions v ON v.id=a.live_id LEFT JOIN users u ON u.id=a.owner_id LEFT JOIN users k ON k.id=a.checked_by WHERE a.workspace_id=? AND a.status='live' AND a.listed=1 ORDER BY a.name", c.WSID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			d := unpack[flow.Snapshot](r.S("snapshot")).Def
			r["snapshot"], r["color"], r["door"], r["langs"] = "", d.Color, d.Rules.Door, len(d.All())
			r["due"] = r.I("checked_at") + r.I("check_days")*86400
			r["late"] = r.I("due") < platform.Now()
		}
		return c.Render("window", Row{"Title": "Window", "Rows": rs})
	})
	a.Member("GET /app/apps/{id}/examples", "viewer", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		f, err := s.prepared(c, d)
		if err != nil {
			return err
		}
		es, err := a.DB.All("SELECT * FROM examples WHERE app_id=? ORDER BY id", r.I("id"))
		if err != nil {
			return err
		}
		write := c.Can("editor")
		for _, e := range es {
			v, _ := f.Try(example(e))
			e["good"], e["why"] = v.Good, v.Why
			if e.I("run_id") > 0 && !write { // the words of a visitor are for people who work on the app
				e["name"], e["why"] = "From a visitor", ""
			}
			if t, _ := a.DB.One("SELECT * FROM runs WHERE example_id=? AND trial=1 ORDER BY id DESC LIMIT 1", e.I("id")); t != nil && write {
				e["trial"] = s.judge(e, t)
			}
		}
		fb := []Row{}
		if write {
			fb, _ = a.DB.All("SELECT f.*,r.answers,r.see FROM feedback f JOIN runs r ON r.id=f.run_id WHERE f.app_id=? AND f.status='new' ORDER BY f.id DESC LIMIT 100", r.I("id"))
			for _, x := range fb {
				if !x.B("keep") {
					x["answers"] = ""
				}
			}
		}
		pg := Row{"Rows": es, "Feedback": fb, "Def": d}
		if n := (Row{"n": c.F("edit")}).I("n"); n > 0 && write {
			if pg["Edit"], err = a.Record("examples", c.WSID(), n); err != nil {
				return err
			}
			e := pg["Edit"].(Row)
			if e.I("app_id") != r.I("id") {
				return platform.ErrNotFound
			}
			pg["Lines"] = answerLines(&d, unpack[flow.Answers](e.S("answers")))
			pg["Given"] = givenLines(unpack[map[string]map[string]string](e.S("given")))
			_, st := f.Try(example(e))
			pg["Values"] = f.Lines(st, d.Lang)
		} else if c.F("edit") == "new" && write {
			pg["Edit"] = Row{"id": int64(0), "name": "", "expect": "", "day": s.day(c.WSID())}
			pg["Lines"] = answerLines(&d, flow.Answers{})
		}
		return s.tab(c, r, "app_examples", "examples", pg)
	})
	a.Member("POST /app/apps/{id}/examples", "editor", s.saveExample)
	a.Member("POST /app/apps/{id}/examples/{ex}/try", "editor", func(c *ctx) error {
		if a.DB.Int("SELECT COUNT(*) FROM examples WHERE id=? AND app_id=? AND workspace_id=?", c.ID("ex"), c.ID("id"), c.WSID()) == 0 {
			return platform.ErrNotFound
		}
		return s.trial(c, c.ID("ex"))
	})
	a.Member("POST /app/apps/{id}/examples/{ex}/delete", "editor", func(c *ctx) error {
		_, err := a.DB.Run("DELETE FROM examples WHERE id=? AND app_id=? AND workspace_id=?", c.ID("ex"), c.ID("id"), c.WSID())
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/apps/%d/examples", c.ID("id")), "Deleted.")
	})
	a.Member("POST /app/apps/{id}/feedback/{f}", "editor", func(c *ctx) error {
		f, _ := a.DB.One("SELECT f.*,r.answers,r.day,r.version_id FROM feedback f JOIN runs r ON r.id=f.run_id WHERE f.id=? AND f.app_id=? AND f.workspace_id=? AND f.status='new'", c.ID("f"), c.ID("id"), c.WSID())
		if f == nil {
			return platform.ErrNotFound
		}
		base := fmt.Sprintf("/app/apps/%d/examples", c.ID("id"))
		to := base
		if c.F("do") == "example" {
			if !f.B("keep") {
				return fail("This visitor did not allow a copy of the answers.")
			}
			ans := unpack[flow.Answers](f.S("answers"))
			v, err := s.version(f.I("version_id"))
			if err != nil {
				return err
			}
			for k := range ans {
				if _, it := v.Def.Item(k); it != nil && it.Kind == "file" {
					delete(ans, k)
				}
			}
			id, err := a.DB.Insert("examples", Row{"workspace_id": c.WSID(), "app_id": c.ID("id"), "run_id": f.I("run_id"), "name": "From a visitor: " + flow.Trunc(either(f.S("comment"), "no comment"), 80), "answers": pack(ans), "expect": "", "day": f.S("day"), "created_by": c.UID(), "created_at": platform.Now()})
			if err != nil {
				return err
			}
			to = fmt.Sprintf("%s?edit=%d", base, id)
		}
		_, _ = a.DB.Run("UPDATE feedback SET status='seen' WHERE id=?", f.I("id"))
		if to != base {
			return c.Go(to, "Now write what should come out for this visitor. If the visitor deletes everything, this example goes too.")
		}
		return c.Go(to, "Put away.")
	})
}

// judge compares a trial with a real model with what the example expects.
func (s *service) judge(e, run Row) Row {
	out := Row{"at": run["created_at"]}
	a, st, err := s.walk(run)
	switch {
	case err != nil:
		return nil
	case st.Busy || st.Need != nil:
		out["say"] = "still working"
		return out
	case st.End == nil:
		out["say"] = "did not reach an ending"
		return out
	}
	how := "with rules"
	for _, h := range st.How {
		if h == "model" {
			how = "with the model"
		}
	}
	for _, x := range linesOf(e.S("expect")) {
		p, err := calc.Parse(x)
		if err == nil {
			var ok bool
			if ok, err = p.True(calc.Scope{Vars: st.Vars, Today: run.S("day")}); err == nil && !ok {
				out["say"] = "Last trial " + how + ": not fulfilled: " + x
				return out
			}
		}
		if err != nil {
			out["say"] = "Last trial " + how + ": " + err.Error()
			return out
		}
	}
	_ = a
	out["good"], out["say"] = true, "Last trial "+how+": as expected"
	return out
}

// line is one answer of an example in its form.
type line struct{ Key, Label, Kind, Value, Hint string }

func answerLines(d *flow.Def, ans flow.Answers) []line {
	out := []line{}
	for _, sc := range d.Screens {
		for i := range sc.Items {
			it := &sc.Items[i]
			if !it.Question() || it.Kind == "file" {
				continue
			}
			l := line{it.Key, either(it.Label, it.Key), it.Kind, strings.Join(ans[it.Key], "\n"), ""}
			switch it.Kind {
			case "choice", "many":
				ks := []string{}
				for _, o := range it.Options {
					ks = append(ks, o.Key)
				}
				l.Hint, l.Value = strings.Join(ks, ", "), strings.Join(ans[it.Key], ", ")
			case "yes":
				l.Hint = "yes or no"
			case "number":
				l.Hint = "like 1234.5"
			case "date":
				l.Hint = "like 2026-05-31"
			}
			out = append(out, l)
		}
	}
	return out
}

func givenLines(g map[string]map[string]string) string {
	out := []string{}
	for k, fs := range g {
		for f, v := range fs {
			out = append(out, k+"."+f+" = "+strings.ReplaceAll(v, "\n", " / "))
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func (s *service) saveExample(c *ctx) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	name := flow.Trunc(flow.Clean(c.F("name")), 120)
	if name == "" {
		return fail("Give the example a name.")
	}
	day := either(c.F("day"), s.day(c.WSID()))
	if _, err := calc.ReadDate(day); err != nil {
		return told(err)
	}
	ans := flow.Answers{}
	for _, l := range answerLines(&d, nil) {
		v := strings.TrimSpace(c.F("a:" + l.Key))
		if v == "" {
			continue
		}
		raw := []string{v}
		if l.Kind == "many" {
			raw = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\n' })
		}
		_, it := d.Item(l.Key)
		got, err := flow.Read(it, raw, "en")
		if err != nil {
			return fail("%s: %v", l.Label, err)
		}
		ans[l.Key] = got
	}
	given := map[string]map[string]string{}
	for _, l := range linesOf(c.F("given")) {
		k, v, ok := strings.Cut(l, "=")
		step, f, ok2 := strings.Cut(strings.TrimSpace(k), ".")
		if !ok || !ok2 {
			return fail("Write what a step answers like this: triage.kind = refund")
		}
		if given[step] == nil {
			given[step] = map[string]string{}
		}
		given[step][f] = strings.ReplaceAll(strings.TrimSpace(v), " / ", "\n")
	}
	ex := linesOf(c.F("expect"))
	for _, x := range ex {
		if _, err := calc.Parse(x); err != nil {
			return fail("%s: %v", x, err)
		}
	}
	row := Row{"name": name, "answers": pack(ans), "given": pack(given), "expect": strings.Join(ex, "\n"), "day": day}
	id := Row{"n": c.F("example")}.I("n")
	if id > 0 {
		n, err := s.a.DB.Changed("UPDATE examples SET name=?,answers=?,given=?,expect=?,day=? WHERE id=? AND app_id=? AND workspace_id=?", row["name"], row["answers"], row["given"], row["expect"], row["day"], id, r.I("id"), c.WSID())
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.ErrNotFound
		}
	} else {
		if s.a.DB.Int("SELECT COUNT(*) FROM examples WHERE app_id=?", r.I("id")) >= 200 {
			return fail("An app can have 200 examples.")
		}
		row["workspace_id"], row["app_id"], row["created_by"], row["created_at"] = c.WSID(), r.I("id"), c.UID(), platform.Now()
		if _, err := s.a.DB.Insert("examples", row); err != nil {
			return err
		}
	}
	return c.Go(fmt.Sprintf("/app/apps/%d/examples", r.I("id")), "Saved and run.")
}

// ready is everything a manager needs for the second look.
type ready struct {
	Finds    []flow.Finding
	Verdicts []flow.Verdict
	Changes  []flow.Change
	Hard     int
	Failed   int
	Mark     string
	Same     bool   // visitors have exactly this already
	Author   bool   // the person who looks worked on it
	Alone    bool   // nobody else could take the second look
	Why      string // what stands in the way
	Authors  string
	ids      []int64
	snap     flow.Snapshot
}

func (s *service) readiness(c *ctx, r Row, d flow.Def) (*ready, error) {
	snap, err := s.snapshot(c.WSID(), d)
	if err != nil {
		return nil, err
	}
	a, err := flow.Open(snap)
	if err != nil {
		return nil, told(err)
	}
	out := &ready{Finds: a.Check(s.connections(c.WSID())), snap: snap, Mark: platform.Hash(pack(snap))}
	for _, f := range out.Finds {
		if f.Hard {
			out.Hard++
		}
	}
	es, err := s.a.DB.All("SELECT * FROM examples WHERE app_id=? ORDER BY id", r.I("id"))
	if err != nil {
		return nil, err
	}
	for _, e := range es {
		v, _ := a.Try(example(e))
		if e.I("run_id") > 0 {
			v.Name = fmt.Sprintf("From a visitor (%d)", e.I("id")) // the report outlives the example
			if !v.Good {
				v.Why = "Not as expected."
			}
		}
		if !v.Good {
			out.Failed++
		}
		out.Verdicts = append(out.Verdicts, v)
	}
	var since int64
	if v, _ := s.a.DB.One("SELECT snapshot,mark,created_at FROM versions WHERE id=?", r.I("live_id")); v != nil {
		out.Same, since = v.S("mark") == out.Mark, v.I("created_at")
		out.Changes = flow.Compare(unpack[flow.Snapshot](v.S("snapshot")), snap)
	}
	out.ids = unpack[[]int64](r.S("touched"))
	for _, t := range []string{"tables", "papers"} { // whoever changed a price since then worked on it too
		for _, k := range uses(&d, t) {
			hs, _ := s.a.DB.All("SELECT user_id FROM hands WHERE workspace_id=? AND kind=? AND short=? AND at>=?", c.WSID(), t, k, since)
			for _, h := range hs {
				if !slices.Contains(out.ids, h.I("user_id")) {
					out.ids = append(out.ids, h.I("user_id"))
				}
			}
		}
	}
	names, others := []string{}, 0
	ms, _ := s.a.DB.All("SELECT m.user_id,m.role,u.name FROM members m JOIN users u ON u.id=m.user_id AND u.status='active' WHERE m.workspace_id=? ORDER BY u.name", c.WSID())
	for _, m := range ms {
		in := slices.Contains(out.ids, m.I("user_id"))
		if in {
			names = append(names, m.S("name"))
		} else if m.S("role") == "manager" || m.S("role") == "owner" {
			others++
		}
	}
	out.Authors, out.Author, out.Alone = strings.Join(names, ", "), slices.Contains(out.ids, c.UID()), others == 0
	switch {
	case out.Same:
		out.Why = "Visitors have exactly this already."
	case out.Hard > 0:
		out.Why = "Something has to be repaired first."
	case len(es) == 0:
		out.Why = "Add at least one example: an invented visitor and what has to come out."
	case out.Failed > 0:
		out.Why = "An example does not come out as expected."
	case out.Author && !out.Alone:
		out.Why = "You worked on this version. Somebody else has to look at it."
	}
	return out, nil
}

func (s *service) release(c *ctx) error {
	r, d, err := s.draft(c)
	if err != nil {
		return err
	}
	rd, err := s.readiness(c, r, d)
	if err != nil {
		return err
	}
	if rd.Mark != c.F("mark") {
		return fail("The app, a table or a paper was changed after you opened this page. Please look at it again.")
	}
	if rd.Why != "" {
		return fail("%s", rd.Why)
	}
	alone := 0
	if rd.Author {
		alone = 1
	}
	n, err := s.publish(c, r, pack(rd.snap), rd.Mark, flow.Trunc(c.F("note"), 500), pack(rd.Verdicts), pack(rd.ids), alone, []int64{r.I("rev")})
	if err != nil {
		return err
	}
	return c.Go(fmt.Sprintf("/app/apps/%d/versions", r.I("id")), fmt.Sprintf("Version %d is released.", n))
}

// publish adds a version and gives it to new visitors. rev holds the state of the draft that was looked at.
func (s *service) publish(c *ctx, r Row, snap, mark, note, report, authors string, alone int, rev []int64) (int64, error) {
	tx, err := s.a.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var n int64
	if err := tx.QueryRow("SELECT COALESCE(MAX(n),0)+1 FROM versions WHERE app_id=? AND kind='live'", r.I("id")).Scan(&n); err != nil {
		return 0, err
	}
	res, err := tx.Exec("INSERT INTO versions(workspace_id,app_id,n,kind,snapshot,mark,note,report,authors,alone,created_by,created_at) VALUES(?,?,?,'live',?,?,?,?,?,?,?,?)", c.WSID(), r.I("id"), n, snap, mark, note, report, authors, alone, c.UID(), platform.Now())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	q, args := "UPDATE apps SET live_id=?,status=CASE status WHEN 'paused' THEN 'paused' ELSE 'live' END WHERE id=?", []any{id, r.I("id")}
	if len(rev) > 0 { // a release of the draft is also a check of the app
		q, args = "UPDATE apps SET live_id=?,status=CASE status WHEN 'paused' THEN 'paused' ELSE 'live' END,touched='[]',asked_by=0,asked_note='',checked_at=?,checked_by=?,check_note=? WHERE id=? AND rev=?", []any{id, platform.Now(), c.UID(), "Released as version " + strconv.FormatInt(n, 10), r.I("id"), rev[0]}
	}
	res, err = tx.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return 0, fail("The app was changed meanwhile. Please look at it again.")
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	c.Audit("apps.release", fmt.Sprintf("%s, version %d", r.S("name"), n))
	return n, nil
}

// remind tells owners once when the date for the next look at an app has passed.
func (s *service) remind(now int64) {
	rs, _ := s.a.DB.All("SELECT id,name,owner_id,workspace_id,checked_at,check_days FROM apps WHERE status='live' AND owner_id>0 AND checked_at+check_days*86400<?", now)
	for _, r := range rs {
		if s.countUpTo(r.I("workspace_id"), r.I("id"), time.Unix(r.I("checked_at"), 0).UTC().Format("2006-01-02"), "due", 1, 1) {
			s.a.Notify(r.I("owner_id"), "Please check whether “"+r.S("name")+"” is still right", fmt.Sprintf("/app/apps/%d/versions", r.I("id")))
		}
	}
}
