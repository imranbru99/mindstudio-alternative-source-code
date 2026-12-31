package app

import (
	"fmt"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// funnel is how many people reached a screen, and how many of them went no further.
type funnel struct {
	Name, Kind string
	N, Lost    int64
	Share      int64
}

type numbers struct {
	Begun, Done, Up, Down, Full, Often, Deleted, Stuck int64
	Rate                                               int64
	Days                                               []platform.Point
	Screens                                            []funnel
	Reasons                                            []Row
	Cents                                              int64
}

func (s *service) numbers(app Row, d *flow.Def, days int) (*numbers, error) {
	from := time.Now().UTC().AddDate(0, 0, 1-days)
	rs, err := s.a.DB.All("SELECT day,kind,key,n FROM counts WHERE app_id=? AND day>=? AND length(day)=10", app.I("id"), from.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	out, seen, byDay, why := &numbers{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
	to := map[string]*int64{"begun": &out.Begun, "done": &out.Done, "up": &out.Up, "down": &out.Down, "full": &out.Full, "often": &out.Often, "deleted": &out.Deleted, "stuck": &out.Stuck}
	for _, r := range rs {
		k, n := r.S("kind"), r.I("n")
		if p := to[k]; p != nil {
			*p += n
		}
		switch k {
		case "begun":
			byDay[r.S("day")] += n
		case "seen":
			seen[r.S("key")] += n
		case "stuck":
			why[r.S("key")] += n
		}
	}
	if out.Begun > 0 {
		out.Rate = min(100, out.Done*100/out.Begun)
	}
	for i := range days {
		t := from.AddDate(0, 0, i)
		out.Days = append(out.Days, platform.Point{Label: t.Format("2 Jan"), N: byDay[t.Format("2006-01-02")]})
	}
	ends := int64(0)
	for _, sc := range d.Screens {
		if sc.Kind == "result" {
			ends += seen[sc.ID]
		}
	}
	for i, sc := range d.Screens {
		if sc.Kind == "work" {
			continue
		}
		f := funnel{Name: either(sc.Title, flow.KindName[sc.Kind]), Kind: sc.Kind, N: seen[sc.ID]}
		if out.Begun > 0 {
			f.Share = min(100, f.N*100/out.Begun)
		}
		if sc.Kind == "ask" { // whoever reached no later screen stopped here; conditions can make this an upper bound
			next := int64(0)
			for _, x := range d.Screens[i+1:] {
				if x.Kind == "ask" {
					next = max(next, seen[x.ID])
				}
			}
			f.Lost = max(0, f.N-max(next, ends))
		}
		out.Screens = append(out.Screens, f)
	}
	for k, n := range why {
		w := k
		if _, it := d.Item(k); it != nil {
			w = either(it.Label, k)
		} else if sc, _ := d.Screen(k); sc != nil {
			w = either(sc.Title, k)
		}
		out.Reasons = append(out.Reasons, Row{"where": w, "n": n})
	}
	out.Cents = s.a.DB.Int("SELECT n FROM counts WHERE app_id=? AND day=? AND kind='cents'", app.I("id"), time.Now().UTC().Format("2006-01"))
	return out, nil
}

func (s *service) liveDef(r Row, d flow.Def) *flow.Def {
	if r.I("live_id") > 0 {
		if a, err := s.version(r.I("live_id")); err == nil {
			return &a.Def
		}
	}
	return &d
}

func (s *service) numberRoutes() {
	s.a.Member("GET /app/apps/{id}/numbers", "viewer", func(c *ctx) error {
		r, d, err := s.draft(c)
		if err != nil {
			return err
		}
		days := 30
		if c.F("days") == "7" {
			days = 7
		}
		live := s.liveDef(r, d)
		n, err := s.numbers(r, live, days)
		if err != nil {
			return err
		}
		return s.tab(c, r, "app_numbers", "numbers", Row{"N": n, "Days": days, "Spent": fmt.Sprintf("%.2f", float64(n.Cents)/100), "Ceiling": fmt.Sprintf("%.2f", float64(live.Rules.MonthCents)/100), "HasModel": live.Has("model")})
	})
}

func (s *service) dashboard(c *ctx) (string, Row, error) {
	db, ws := s.a.DB, c.WSID()
	from := time.Now().UTC().AddDate(0, 0, -29).Format("2006-01-02")
	sum := func(kind string) int64 {
		return db.Int("SELECT SUM(n) FROM counts WHERE workspace_id=? AND kind=? AND day>=? AND length(day)=10", ws, kind, from)
	}
	todo := []Row{}
	add := func(text, href, icon string) { todo = append(todo, Row{"text": text, "href": href, "icon": icon}) }
	as, err := db.All("SELECT a.*,u.name AS asker FROM apps a LEFT JOIN users u ON u.id=a.asked_by WHERE a.workspace_id=? ORDER BY a.name", ws)
	if err != nil {
		return "", nil, err
	}
	live := 0
	for _, r := range as {
		href := fmt.Sprintf("/app/apps/%d/", r.I("id"))
		if r.S("status") == "live" {
			live++
			if r.I("checked_at")+r.I("check_days")*86400 < platform.Now() && c.Can("manager") {
				add("“"+r.S("name")+"” is due for a look: is it still right?", href+"versions", "clock")
			}
		}
		if r.I("asked_by") > 0 && c.Can("manager") {
			add(r.S("asker")+" asks for a second look at “"+r.S("name")+"”", href+"versions", "check")
		}
		if n := db.Int("SELECT COUNT(*) FROM feedback WHERE app_id=? AND status='new' AND good=0", r.I("id")); n > 0 && c.Can("editor") {
			add(fmt.Sprintf("%s for “%s”: visitors were not helped", many(n, "note", "notes"), r.S("name")), href+"examples", "chat")
		}
	}
	if c.Can("editor") {
		if n := db.Int("SELECT COUNT(*) FROM runs WHERE workspace_id=? AND trial=0 AND status='done' AND handled='new' AND see IN("+seen(c)+")", ws); n > 0 {
			add(many(n, "answer", "answers")+" not handled yet", "/app/answers?handled=new", "mail")
		}
	}
	days := []platform.Point{}
	rs, _ := db.All("SELECT day,SUM(n) AS n FROM counts WHERE workspace_id=? AND kind='begun' AND day>=? GROUP BY day", ws, from)
	by := map[string]int64{}
	for _, r := range rs {
		by[r.S("day")] = r.I("n")
	}
	for i := 29; i >= 0; i-- {
		t := time.Now().UTC().AddDate(0, 0, -i)
		days = append(days, platform.Point{Label: t.Format("2 Jan"), N: by[t.Format("2006-01-02")]})
	}
	top, _ := db.All("SELECT a.id,a.name,a.draft,(SELECT SUM(n) FROM counts WHERE app_id=a.id AND kind='begun' AND day>=?1) AS begun,(SELECT SUM(n) FROM counts WHERE app_id=a.id AND kind='done' AND day>=?1) AS done FROM apps a WHERE a.workspace_id=?2 AND a.live_id>0 ORDER BY begun DESC LIMIT 6", from, ws)
	for _, r := range top {
		r["color"], r["draft"] = unpack[flow.Def](r.S("draft")).Color, ""
	}
	begun, done, up, down := sum("begun"), sum("done"), sum("up"), sum("down")
	return "dashboard", Row{"Title": "Overview", "Live": live, "Begun": begun, "Done": done, "Up": up, "Votes": up + down, "Todo": todo, "Days": days, "Top": top, "HasModel": s.model(c.WS).Ready(), "Demo": s.a.Cfg.Demo}, nil
}

func many(n int64, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}
