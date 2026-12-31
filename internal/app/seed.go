package app

import (
	"fmt"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// DemoVisit is the private link of a finished visit in the demo data.
const DemoVisit = "demo-move"

// Seed loads an invented removal company with its apps. It runs only with -demo.
func Seed(a *platform.App, ws, owner int64) error {
	s := &service{a: a, wake: make(chan struct{}, 1), ready: map[int64]*prepared{}, still: true}
	now := platform.Now()
	if _, err := a.DB.Run("UPDATE workspaces SET name='Tamber Hill Removals' WHERE id=?", ws); err != nil {
		return err
	}
	who := func(name string) int64 { return a.DB.Int("SELECT id FROM users WHERE email=?", name+"@demo.test") }
	editor, manager := who("editor"), who("manager")
	for _, k := range []Row{
		{"name": "Dispatch desk", "short": "dispatch", "kind": "send", "address": "https://hooks.tamber-hill.example/moves"},
		{"name": "Fuel price", "short": "fuel", "kind": "read", "address": "https://prices.tamber-hill.example/v1"},
	} {
		if err := s.put(ws, manager, "connections", k.S("short"), k); err != nil {
			return err
		}
	}
	base := map[string]int{"quote": 17, "complaint": 5, "rules": 7, "ithelp": 4, "expenses": 6, "leave": 3}
	ids, live := map[string]int64{}, map[string]int64{}
	for i, key := range []string{"quote", "complaint", "rules", "ithelp", "expenses", "leave", "event"} {
		id, err := s.plant(ws, editor, key)
		if err != nil {
			return err
		}
		ids[key] = id
		r, _ := a.DB.One("SELECT * FROM apps WHERE id=?", id)
		d := unpack[flow.Def](r.S("draft"))
		if d.Rules.Contact = "office@tamber-hill.example"; key == "quote" {
			d.Rules.Frames, d.Rules.API = []string{"https://www.tamber-hill.example"}, true
			for _, l := range d.Langs {
				d.Words[l]["contact"] = d.Rules.Contact
			}
		}
		if key == "expenses" || key == "leave" {
			d.Rules.Door, d.Rules.Mail = "members", false
		}
		if key == "event" { // waits for a second look
			_, err = a.DB.Run("UPDATE apps SET draft=?,asked_by=?,asked_note='The open day is in five weeks. Please look at the prices.' WHERE id=?", pack(tidy(d)), editor, id)
			if err != nil {
				return err
			}
			continue
		}
		snap, err := s.snapshot(ws, tidy(d))
		if err != nil {
			return err
		}
		at := now - int64(40+i*9)*86400
		if key == "quote" { // an earlier version with other prices, so that there is something to compare
			old := unpack[flow.Snapshot](pack(snap))
			old.Tables["moving_rates"] = "Size,People,Hours\none,2,3\ntwo,2,4\nthree,3,6\nfour,4,8\n"
			_, x := old.Def.Item("climb")
			x.Formula = "if(floor > 0 and not either(lift, no), floor * 30, 0)"
			if _, err := s.seedVersion(ws, id, 1, false, old, "First version", editor, manager, at-50*86400); err != nil {
				return err
			}
		}
		n := 1
		note := "First version"
		if key == "quote" {
			n, note = 2, "Stairs cost more, and two rooms take five hours"
		}
		v, err := s.seedVersion(ws, id, n, true, snap, note, editor, manager, at)
		if err != nil {
			return err
		}
		live[key] = v
		checked := at
		if key == "leave" {
			checked = now - 104*86400
		}
		if _, err := a.DB.Run("UPDATE apps SET draft=?,status='live',live_id=?,touched='[]',owner_id=?,checked_at=?,checked_by=?,check_note='Prices compared with the list' WHERE id=?", pack(snap.Def), v, map[bool]int64{true: manager, false: editor}[i%2 == 0], checked, manager, id); err != nil {
			return err
		}
		if err := s.seedCounts(ws, id, &snap.Def, base[key], i); err != nil {
			return err
		}
	}
	// a change that is not released yet
	r, _ := a.DB.One("SELECT * FROM apps WHERE id=?", ids["quote"])
	d := unpack[flow.Def](r.S("draft"))
	_, x := d.Item("work")
	x.Formula = "crew * hours * 44 + km * 1.95"
	if _, err := a.DB.Run("UPDATE apps SET draft=?,touched=?,rev=rev+1 WHERE id=?", pack(d), pack([]int64{editor}), ids["quote"]); err != nil {
		return err
	}
	return s.seedPeople(ws, ids, live, now)
}

func (s *service) seedVersion(ws, app int64, n int, last bool, snap flow.Snapshot, note string, author, by, at int64) (int64, error) {
	f, err := flow.Open(snap)
	if err != nil {
		return 0, err
	}
	for _, x := range f.Check(s.connections(ws)) {
		if x.Hard {
			return 0, fmt.Errorf("%s, %s: %s", snap.Def.Name, x.Where, x.Text)
		}
	}
	es, _ := s.a.DB.All("SELECT * FROM examples WHERE app_id=? ORDER BY id", app)
	rep := []flow.Verdict{}
	for _, e := range es {
		v, _ := f.Try(example(e))
		if last && !v.Good {
			return 0, fmt.Errorf("%s: %s", v.Name, v.Why)
		}
		rep = append(rep, flow.Verdict{Name: v.Name, Good: true}) // the first version had examples with its own prices
	}
	return s.a.DB.Insert("versions", Row{"workspace_id": ws, "app_id": app, "n": n, "kind": "live", "snapshot": pack(snap), "mark": platform.Hash(pack(snap)), "note": note, "report": pack(rep), "authors": pack([]int64{author}), "created_by": by, "created_at": at})
}

func (s *service) seedCounts(ws, app int64, d *flow.Def, base, turn int) error {
	put := func(day, kind, key string, n int) error {
		if n <= 0 {
			return nil
		}
		_, err := s.a.DB.Insert("counts", Row{"workspace_id": ws, "app_id": app, "day": day, "kind": kind, "key": key, "n": n})
		return err
	}
	month := time.Now().UTC().Format("2006-01")
	for i := 29; i >= 1; i-- {
		t := time.Now().UTC().AddDate(0, 0, -i)
		n := base + (i*7+turn*5)%(base/2+2) + (30-i)/6
		if w := t.Weekday(); w == time.Saturday || w == time.Sunday {
			n = n * 2 / 5
		}
		day, left := t.Format("2006-01-02"), n
		if err := put(day, "begun", "", n); err != nil {
			return err
		}
		if t.Format("2006-01") == month {
			s.a.Meter(ws, "runs", int64(n))
		}
		for j, sc := range d.Screens {
			k := left
			switch {
			case sc.Kind == "work" || sc.Kind == "result" && sc.When != "" && (i+j)%6 > 0:
				continue
			case sc.Kind == "result" && sc.When != "":
				k = min(1, left)
				left -= k
			case sc.Kind == "ask" && sc.When != "":
				k = left * 2 / 3
			case sc.Kind == "ask" && j > 0:
				left -= (left*(j+1) + i%4) / 12
				k = left
			case sc.Kind == "result":
				left -= (left + i%3) / 9
				k = left
			}
			if err := put(day, "seen", sc.ID, k); err != nil {
				return err
			}
		}
		if err := put(day, "done", "", left); err != nil {
			return err
		}
		if err := put(day, "up", "", left/4); err != nil {
			return err
		}
		if i%5 == turn%5 {
			if err := put(day, "down", "", 1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *service) seedPeople(ws int64, ids, live map[string]int64, now int64) error {
	sat := time.Now().UTC().AddDate(0, 0, 21)
	for sat.Weekday() != time.Saturday {
		sat = sat.AddDate(0, 0, 1)
	}
	day := func(ago int64) string { return time.Unix(now-ago, 0).UTC().Format("2006-01-02") }
	add := func(app, token, lang string, ago int64, ans flow.Answers, more Row) (int64, error) {
		f, err := s.version(live[app])
		if err != nil {
			return 0, err
		}
		for i := range f.Def.Screens {
			for j := range f.Def.Screens[i].Items {
				if it := &f.Def.Screens[i].Items[j]; it.Question() && ans[it.Key] == nil && !it.Must {
					ans[it.Key] = []string{}
				}
			}
		}
		row := Row{"workspace_id": ws, "app_id": ids[app], "version_id": live[app], "token": platform.Hash(token), "lang": lang, "day": day(ago), "answers": pack(ans), "see": f.Def.Rules.See, "consent": f.Def.Rules.Consent, "created_at": now - ago, "expires_at": now + 30*86400}
		for k, v := range more {
			row[k] = v
		}
		id, err := s.a.DB.Insert("runs", row)
		if err != nil {
			return 0, err
		}
		run, err := s.a.DB.One("SELECT * FROM runs WHERE id=?", id)
		if err != nil {
			return 0, err
		}
		_, st, err := s.advance(run)
		if err == nil && st.End == nil {
			err = fmt.Errorf("the demo visit of %s does not end: %s", app, st.Stuck)
		}
		_, _ = s.a.DB.Run("UPDATE runs SET done_at=? WHERE id=?", now-ago+140, id)
		return id, err
	}
	if _, err := add("quote", DemoVisit, "en", 1200, flow.Answers{"size": {"three"}, "floor": {"4"}, "lift": {"no"}, "km": {"36"}, "day": {sat.Format("2006-01-02")}, "extras": {"boxes", "piano"}}, nil); err != nil {
		return err
	}
	for i, x := range []struct {
		name, area, many, stop, say string
		ago                         int64
		done                        bool
	}{
		{"Priya Lamb", "network", "yes", "yes", "Since nine o'clock no page opens in the dispatch room. The phones work.", 2400, false},
		{"Marek Dunn", "print", "no", "no", "The labels come out two centimetres too far to the left.", 9000, false},
		{"Sofia Brandt", "login", "no", "yes", "The page says that my account is locked. I came back from leave today.", 88000, true},
		{"Tariq Boone", "other", "yes", "no", "The clock on the screen in the hall is one hour behind.", 182000, true},
	} {
		h := Row{"handled": "new"}
		if x.done {
			h = Row{"handled": "done", "remark": "Called back, solved."}
		}
		id, err := add("ithelp", fmt.Sprintf("demo-it-%d", i), "en", x.ago, flow.Answers{"person": {x.name}, "area": {x.area}, "many_people": {x.many}, "stopped": {x.stop}, "details": {x.say}}, h)
		if err != nil {
			return err
		}
		if i == 2 {
			if _, err := s.a.DB.Insert("feedback", Row{"workspace_id": ws, "app_id": ids["ithelp"], "run_id": id, "good": 1, "comment": "", "keep": 0, "status": "seen", "created_at": now - x.ago + 200}); err != nil {
				return err
			}
		}
	}
	id, err := add("rules", "demo-rules", "en", 30000, flow.Answers{"question": {"Where can I charge my bicycle battery?"}}, nil)
	if err != nil {
		return err
	}
	_, err = s.a.DB.Insert("feedback", Row{"workspace_id": ws, "app_id": ids["rules"], "run_id": id, "good": 0, "comment": "Is the cabinet locked? I could not find out who has the key.", "keep": 1, "created_at": now - 29000})
	return err
}
