package app

import (
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// seen lists what a role may read. The rule is the one the visitor agreed to, not the one of today.
func seen(c *ctx) string {
	if c.Can("manager") {
		return "'manager','editor'"
	}
	return "'editor'"
}

func (s *service) answerRoutes() {
	a := s.a
	a.Member("GET /app/answers", "editor", func(c *ctx) error {
		q, args := "SELECT r.id,r.app_id,r.status,r.handled,r.lang,r.via,r.created_at,r.expires_at,a.name AS app,a.draft,p.name AS person FROM runs r JOIN apps a ON a.id=r.app_id LEFT JOIN users p ON p.id=r.person_id WHERE r.workspace_id=? AND r.trial=0 AND r.status='done' AND r.see IN("+seen(c)+")", []any{c.WSID()}
		app := Row{"n": c.F("app")}.I("n")
		if app > 0 {
			q, args = q+" AND r.app_id=?", append(args, app)
		}
		if h := c.F("handled"); h == "new" || h == "done" {
			q, args = q+" AND r.handled=?", append(args, h)
		}
		if w := c.F("q"); w != "" {
			q, args = q+` AND r.answers LIKE ? ESCAPE '\'`, append(args, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w)+"%")
		}
		pg := max(1, Row{"n": c.F("page")}.I("n"))
		rs, err := a.DB.All(q+" ORDER BY r.id DESC LIMIT 51 OFFSET ?", append(args, (pg-1)*50)...)
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["color"], r["draft"] = unpack[flow.Def](r.S("draft")).Color, ""
		}
		apps, _ := a.DB.All("SELECT id,name FROM apps WHERE workspace_id=? ORDER BY name", c.WSID())
		return c.Render("answers", Row{"Title": "Answers", "Rows": rs[:min(50, len(rs))], "More": len(rs) > 50, "Page": pg, "Next": pg + 1, "Prev": pg - 1, "Apps": apps, "App": app, "Q": c.F("q"), "Handled": c.F("handled"), "Hidden": a.DB.Int("SELECT COUNT(*) FROM runs WHERE workspace_id=? AND trial=0 AND status='done' AND see NOT IN("+seen(c)+")", c.WSID())})
	})
	one := func(c *ctx) (Row, error) {
		r, err := a.DB.One("SELECT r.*,a.name AS app,p.name AS person,v.n FROM runs r JOIN apps a ON a.id=r.app_id JOIN versions v ON v.id=r.version_id LEFT JOIN users p ON p.id=r.person_id WHERE r.id=? AND r.workspace_id=? AND r.trial=0 AND r.status='done' AND r.see IN("+seen(c)+")", c.ID("id"), c.WSID())
		if err == nil && r == nil {
			err = platform.ErrNotFound
		}
		return r, err
	}
	a.Member("GET /app/answers/{id}", "editor", func(c *ctx) error {
		r, err := one(c)
		if err != nil {
			return err
		}
		f, st, err := s.walk(r)
		if err != nil {
			return err
		}
		bs, err := f.Result(st, r.S("day"), r.S("lang"))
		if err != nil {
			bs = nil
		}
		fs, _ := a.DB.All("SELECT id,item,name,kind,size FROM files WHERE run_id=?", r.I("id"))
		cs, _ := a.DB.All("SELECT step,kind,status,how,note,started_at,ended_at FROM calls WHERE run_id=? ORDER BY id", r.I("id"))
		fb, _ := a.DB.One("SELECT * FROM feedback WHERE run_id=?", r.I("id"))
		head := ""
		if st.End != nil {
			head = f.Fill(f.Def.Say(r.S("lang"), st.End.ID+".title", st.End.Title), st.Vars, r.S("lang"))
		}
		return c.Render("answer", Row{"Title": fmt.Sprintf("Answer %d", r.I("id")), "R": r, "Lines": f.Lines(st, r.S("lang")), "Head": head, "Result": flow.HTML(bs, r.S("lang")), "Dir": dir(r.S("lang")), "Files": fs, "Calls": cs, "Feedback": fb, "Ground": flow.Colors[f.Def.Color][0], "Ink": flow.Colors[f.Def.Color][1], "Boss": c.Can("manager"), "LangName": flow.LangNames[r.S("lang")]})
	})
	a.Member("GET /app/answers/{id}/file/{file}", "editor", func(c *ctx) error {
		r, err := one(c)
		if err != nil {
			return err
		}
		c.R.SetPathValue("id", c.R.PathValue("file"))
		return s.file(c, r.I("id"))
	})
	a.Member("POST /app/answers/{id}", "editor", func(c *ctx) error {
		r, err := one(c)
		if err != nil {
			return err
		}
		h := "new"
		if c.F("handled") == "done" {
			h = "done"
		}
		if _, err := a.DB.Run("UPDATE runs SET handled=?,remark=? WHERE id=?", h, flow.Trunc(flow.Clean(c.F("remark")), 1000), r.I("id")); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/answers/%d", r.I("id")), "Saved.")
	})
	a.Member("POST /app/answers/{id}/delete", "manager", func(c *ctx) error {
		r, err := one(c)
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("DELETE FROM runs WHERE id=?", r.I("id")); err != nil {
			return err
		}
		_, _ = a.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		c.Audit("answers.delete", strconv.FormatInt(r.I("id"), 10))
		return c.Go("/app/answers", "Deleted with files and result.")
	})
	a.Member("GET /app/apps/{id}/answers.csv", "manager", func(c *ctx) error {
		app, _, err := s.draft(c)
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT * FROM runs WHERE app_id=? AND trial=0 AND status='done' AND see IN("+seen(c)+") ORDER BY id LIMIT 20000", app.I("id"))
		if err != nil {
			return err
		}
		head, rows := []string{}, []map[string]string{}
		for _, r := range rs {
			f, st, err := s.walk(r)
			if err != nil {
				return err
			}
			row := map[string]string{}
			for _, l := range f.Lines(st, r.S("lang")) {
				if l.Kind == "rows" || l.Kind == "find" {
					continue
				}
				if !slices.Contains(head, l.Key) {
					head = append(head, l.Key)
				}
				row[l.Key] = st.Vars[l.Key].Plain()
			}
			rows = append(rows, row)
		}
		attach(c, "text/csv; charset=utf-8", app.S("slug")+".csv")
		w := csv.NewWriter(c.W)
		_ = w.Write(append([]string{"answer", "finished", "language", "state"}, head...))
		for i, r := range rs {
			rec := []string{r.S("id"), time.Unix(r.I("done_at"), 0).UTC().Format(time.RFC3339), r.S("lang"), r.S("handled")}
			for _, h := range head {
				rec = append(rec, cell(rows[i][h]))
			}
			_ = w.Write(rec)
		}
		w.Flush()
		c.Audit("answers.export", app.S("name"))
		return w.Error()
	})
}

// cell stops spreadsheet programs from running the words of a visitor as a formula.
func cell(s string) string {
	t := strings.TrimLeft(s, " \t\r\n\u00a0\ufeff\u3000")
	if t != "" && strings.ContainsRune("=+-@＝＋－＠|%", []rune(t)[0]) || s != "" && strings.ContainsRune("\t\r\n", rune(s[0])) {
		if _, err := calc.ReadNumber(s, false); err != nil {
			return "'" + s
		}
	}
	return s
}
