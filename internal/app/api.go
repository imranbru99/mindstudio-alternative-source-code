package app

import (
	"encoding/json"
	"io"
	"slices"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

func (s *service) apiRoutes() {
	a := s.a
	a.API("GET /api/v1/apps", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT id,name,purpose,status,slug FROM apps WHERE workspace_id=? ORDER BY id", c.WSID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["address"] = a.Cfg.BaseURL + "/a/" + r.S("slug")
			delete(r, "slug")
		}
		return c.JSON(200, Row{"data": rs, "total": len(rs)})
	})
	find := func(c *ctx) (Row, *flow.App, error) {
		r, err := a.Record("apps", c.WSID(), c.ID("id"))
		if err != nil {
			return nil, nil, err
		}
		if r.I("live_id") == 0 {
			return nil, nil, fail("The app is not released yet.")
		}
		f, err := s.version(r.I("live_id"))
		return r, f, err
	}
	a.API("GET /api/v1/apps/{id}", "viewer", func(c *ctx) error {
		r, f, err := find(c)
		if err != nil {
			return err
		}
		qs := []Row{}
		for _, sc := range f.Def.Screens {
			for i := range sc.Items {
				if it := &sc.Items[i]; it.Question() {
					qs = append(qs, question(it))
				}
			}
		}
		return c.JSON(200, Row{"id": r.I("id"), "name": f.Def.Name, "purpose": r.S("purpose"), "status": r.S("status"), "api": f.Def.Rules.API, "languages": f.Def.All(), "questions": qs})
	})
	a.API("GET /api/v1/apps/{id}/numbers", "viewer", func(c *ctx) error {
		r, f, err := find(c)
		if err != nil {
			return err
		}
		days := int(Row{"n": c.F("days")}.I("n"))
		if days < 1 || days > 366 {
			days = 30
		}
		n, err := s.numbers(r, &f.Def, days)
		if err != nil {
			return err
		}
		sc := []Row{}
		for _, x := range n.Screens {
			sc = append(sc, Row{"screen": x.Name, "reached": x.N, "stopped": x.Lost})
		}
		return c.JSON(200, Row{"days": days, "begun": n.Begun, "finished": n.Done, "helped": n.Up, "not_helped": n.Down, "refused": n.Full + n.Often, "screens": sc})
	})
	a.API("POST /api/v1/apps/{id}/run", "editor", s.runAPI)
	a.API("GET /api/v1/results/{key}", "viewer", func(c *ctx) error {
		run, err := a.DB.One("SELECT * FROM runs WHERE token=? AND workspace_id=? AND via='api' AND expires_at>?", platform.Hash(c.R.PathValue("key")), c.WSID(), platform.Now())
		if err != nil {
			return err
		}
		if run == nil {
			return platform.ErrNotFound
		}
		return s.resultAPI(c, run, c.R.PathValue("key"), 200)
	})
	a.API("DELETE /api/v1/results/{key}", "editor", func(c *ctx) error {
		n, err := a.DB.Changed("DELETE FROM runs WHERE token=? AND workspace_id=? AND via='api'", platform.Hash(c.R.PathValue("key")), c.WSID())
		if err != nil {
			return err
		}
		if n == 0 {
			return platform.ErrNotFound
		}
		_, _ = a.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		c.W.WriteHeader(204)
		return nil
	})
}

func question(it *flow.Item) Row {
	q := Row{"key": it.Key, "kind": it.Kind, "label": it.Label, "required": it.Must}
	if len(it.Options) > 0 {
		ks := []string{}
		for _, o := range it.Options {
			ks = append(ks, o.Key)
		}
		q["answers"] = ks
	}
	if it.Min != "" {
		q["min"] = it.Min
	}
	if it.Max != "" {
		q["max"] = it.Max
	}
	return q
}

// runAPI fills in an app in one request. Values have the neutral form: 1234.5, 2026-05-31, yes, and short names of choices.
func (s *service) runAPI(c *ctx) error {
	r, err := s.a.Record("apps", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	if r.S("status") != "live" {
		return fail("The app is not open.")
	}
	f, err := s.version(r.I("live_id"))
	if err != nil {
		return err
	}
	if !f.Def.Rules.API {
		return fail("This app does not take answers through the API. This is part of its sharing.")
	}
	var in struct {
		Language string
		Answers  map[string]any
	}
	d := json.NewDecoder(io.LimitReader(c.R.Body, 1<<20))
	d.UseNumber()
	if d.Decode(&in) != nil {
		return fail("Send a JSON object with “answers”.")
	}
	lang := f.Def.Lang
	if in.Language != "" {
		if lang = in.Language; !slices.Contains(f.Def.All(), lang) {
			return fail("The app has no language “%s”.", flow.Trunc(in.Language, 10))
		}
	}
	wrong := Row{}
	ans := flow.Answers{}
	for k, v := range in.Answers {
		_, it := f.Def.Item(k)
		if it == nil || !it.Question() {
			wrong[flow.Trunc(k, 60)] = "There is no such question."
			continue
		}
		if it.Kind == "file" {
			wrong[k] = "Files cannot be handed over through the API."
			continue
		}
		raw := []string{}
		switch x := v.(type) {
		case nil:
		case string:
			raw = append(raw, x)
		case json.Number:
			raw = append(raw, x.String())
		case bool:
			raw = append(raw, map[bool]string{true: "yes", false: "no"}[x])
		case []any:
			for _, y := range x {
				if t, ok := y.(string); ok {
					raw = append(raw, t)
				} else {
					wrong[k] = "A list may hold texts only."
				}
			}
		default:
			wrong[k] = "This form of value is not possible."
		}
		if wrong[k] != nil {
			continue
		}
		got, err := flow.Read(it, raw, "en")
		if err != nil {
			wrong[k] = err.Error()
			continue
		}
		ans[k] = got
	}
	if len(wrong) > 0 {
		return c.JSON(422, Row{"error": "Some answers cannot be used.", "answers": wrong})
	}
	// first without a run, so that a missing answer costs nothing
	missing := []Row{}
	st := f.Walk(flow.Input{Answers: ans, Calls: map[string]flow.Call{}, Day: s.day(c.WSID()), Lang: lang})
	for range 200 {
		if st.At < 0 || len(missing) > 0 {
			break
		}
		for _, it := range st.Stops[st.At].Items {
			if _, ok := ans[it.Key]; !ok && it.Question() {
				if it.Must {
					missing = append(missing, question(it))
				}
				ans[it.Key] = []string{}
			}
		}
		ans["~"+st.Stops[st.At].ID] = []string{}
		st = f.Walk(flow.Input{Answers: ans, Calls: map[string]flow.Call{}, Day: s.day(c.WSID()), Lang: lang})
	}
	if len(missing) > 0 {
		return c.JSON(422, Row{"error": "Some answers are missing.", "missing": missing})
	}
	for _, k := range st.Gone {
		delete(ans, k)
	}
	tok, why, err := s.open(r, f, lang, "api", "", 0)
	if err != nil {
		return err
	}
	if why != "" {
		return c.JSON(429, Row{"error": flow.UI("en", why)})
	}
	if _, err := s.a.DB.Run("UPDATE runs SET answers=? WHERE token=?", pack(ans), platform.Hash(tok)); err != nil {
		return err
	}
	run, err := s.a.DB.One("SELECT * FROM runs WHERE token=?", platform.Hash(tok))
	if err != nil {
		return err
	}
	return s.resultAPI(c, run, tok, 201)
}

func (s *service) resultAPI(c *ctx, run Row, tok string, code int) error {
	f, st, err := s.advance(run)
	if err != nil {
		return err
	}
	out := Row{"key": tok, "address": s.a.Cfg.BaseURL + "/api/v1/results/" + tok}
	switch {
	case st.Busy:
		out["status"] = "working"
	case st.Stuck != "":
		out["status"], out["reason"] = "stuck", st.Stuck
	case st.At >= 0: // a question that depends on a step
		ms := []Row{}
		for _, it := range st.Stops[st.At].Items {
			if it.Question() {
				ms = append(ms, question(it))
			}
		}
		out["status"], out["missing"] = "waiting", ms
	case st.End != nil:
		bs, err := f.Result(st, run.S("day"), run.S("lang"))
		if err != nil {
			out["status"], out["reason"] = "stuck", err.Error()
			break
		}
		vs := Row{}
		how := Row{}
		for _, l := range f.Lines(st, run.S("lang")) {
			v := st.Vars[l.Key]
			switch v.K {
			case calc.List:
				vs[l.Key] = v.L
			case calc.Rows:
				vs[l.Key] = v.Rows
			case calc.None:
				vs[l.Key] = nil
			default:
				vs[l.Key] = v.Plain() // numbers are texts, so no program rounds them
			}
			if l.How != "" && l.How != "exact" {
				how[l.Key] = l.How
			}
		}
		out["status"], out["ending"], out["values"], out["text"], out["made_by"] = "done", st.End.ID, vs, flow.Plain(bs, run.S("lang")), how
	}
	return c.JSON(code, out)
}
