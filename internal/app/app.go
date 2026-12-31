package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/agent"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/calc"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

// A version is a full copy of the app with its tables and papers. A visitor stays with the version they began with.
// Private links are stored as hashes, so nobody can read them from the database. Everything a visitor gave hangs on the
// row in runs and goes with it.
const schema = `
CREATE TABLE IF NOT EXISTS apps(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, purpose TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'draft', live_id INTEGER NOT NULL DEFAULT 0, draft TEXT NOT NULL, rev INTEGER NOT NULL DEFAULT 1, touched TEXT NOT NULL DEFAULT '[]', asked_by INTEGER NOT NULL DEFAULT 0, asked_note TEXT NOT NULL DEFAULT '', owner_id INTEGER NOT NULL DEFAULT 0, checked_at INTEGER NOT NULL DEFAULT 0, checked_by INTEGER NOT NULL DEFAULT 0, check_note TEXT NOT NULL DEFAULT '', check_days INTEGER NOT NULL DEFAULT 90, listed INTEGER NOT NULL DEFAULT 1, created_by INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_apps ON apps(workspace_id,id);
CREATE TABLE IF NOT EXISTS versions(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, n INTEGER NOT NULL, kind TEXT NOT NULL, snapshot TEXT NOT NULL, mark TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', report TEXT NOT NULL DEFAULT '[]', authors TEXT NOT NULL DEFAULT '[]', alone INTEGER NOT NULL DEFAULT 0, created_by INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS ux_versions ON versions(app_id,n) WHERE kind='live';
CREATE TABLE IF NOT EXISTS runs(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, version_id INTEGER NOT NULL REFERENCES versions(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE, trial INTEGER NOT NULL DEFAULT 0, example_id INTEGER NOT NULL DEFAULT 0, via TEXT NOT NULL DEFAULT 'link', lang TEXT NOT NULL, day TEXT NOT NULL, answers TEXT NOT NULL DEFAULT '{}', rev INTEGER NOT NULL DEFAULT 1, far INTEGER NOT NULL DEFAULT -1, status TEXT NOT NULL DEFAULT 'open', see TEXT NOT NULL DEFAULT 'nobody', consent TEXT NOT NULL DEFAULT '', person_id INTEGER NOT NULL DEFAULT 0, mail TEXT NOT NULL DEFAULT '', mails INTEGER NOT NULL DEFAULT 0, handled TEXT NOT NULL DEFAULT 'new', remark TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0, expires_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_runs ON runs(workspace_id,app_id,id);
CREATE INDEX IF NOT EXISTS ix_runs_end ON runs(expires_at);
CREATE INDEX IF NOT EXISTS ix_runs_version ON runs(version_id);
CREATE TABLE IF NOT EXISTS files(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, run_id INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE, item TEXT NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL, size INTEGER NOT NULL, data BLOB NOT NULL, created_at INTEGER NOT NULL, UNIQUE(run_id,item));
CREATE TABLE IF NOT EXISTS calls(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, run_id INTEGER NOT NULL REFERENCES runs(id) ON DELETE CASCADE, step TEXT NOT NULL, kind TEXT NOT NULL, mark TEXT NOT NULL, rev INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'queued', fields TEXT NOT NULL DEFAULT '{}', how TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, started_at INTEGER NOT NULL DEFAULT 0, ended_at INTEGER NOT NULL DEFAULT 0, UNIQUE(run_id,mark));
CREATE INDEX IF NOT EXISTS ix_calls ON calls(status,id);
CREATE TABLE IF NOT EXISTS feedback(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, run_id INTEGER NOT NULL UNIQUE REFERENCES runs(id) ON DELETE CASCADE, good INTEGER NOT NULL, comment TEXT NOT NULL, keep INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'new', created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS examples(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, run_id INTEGER REFERENCES runs(id) ON DELETE CASCADE, name TEXT NOT NULL, answers TEXT NOT NULL, given TEXT NOT NULL DEFAULT '{}', expect TEXT NOT NULL, day TEXT NOT NULL, created_by INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_examples ON examples(app_id,id);
CREATE TABLE IF NOT EXISTS counts(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, day TEXT NOT NULL, kind TEXT NOT NULL, key TEXT NOT NULL DEFAULT '', n INTEGER NOT NULL, PRIMARY KEY(app_id,day,kind,key));
CREATE TABLE IF NOT EXISTS doors(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE, mail TEXT NOT NULL, code TEXT NOT NULL, tries INTEGER NOT NULL DEFAULT 0, open INTEGER NOT NULL DEFAULT 0, expires_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS hands(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, kind TEXT NOT NULL, short TEXT NOT NULL, user_id INTEGER NOT NULL, at INTEGER NOT NULL, PRIMARY KEY(workspace_id,kind,short,user_id));
CREATE UNIQUE INDEX IF NOT EXISTS ux_tables ON tables(workspace_id,short);
CREATE UNIQUE INDEX IF NOT EXISTS ux_papers ON papers(workspace_id,short);
CREATE UNIQUE INDEX IF NOT EXISTS ux_connections ON connections(workspace_id,short);
`

type service struct {
	a     *platform.App
	wake  chan struct{}
	mu    sync.Mutex
	ready map[int64]*prepared // versions that were used lately
	turn  int64
	still bool // demo data never asks a model
}

type prepared struct {
	app  *flow.App
	used int64
}

// Setup registers modules, pages and background work.
func Setup(bg context.Context, a *platform.App) error {
	s := &service{a: a, wake: make(chan struct{}, 1), ready: map[int64]*prepared{}}
	for _, m := range s.modules() {
		if err := a.AddResource(m); err != nil {
			return err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	s.editRoutes()
	s.versionRoutes()
	s.visitRoutes()
	s.answerRoutes()
	s.numberRoutes()
	s.apiRoutes()
	a.Dashboard = s.dashboard
	a.Starter = func(ws, owner int64) error { _, err := s.plant(ws, owner, "expenses"); return err }
	if err := s.recover(); err != nil {
		return err
	}
	go s.dispatch(bg)
	a.Every(bg, 30*time.Second, func(context.Context) { s.tidy(time.Now().Unix()) })
	return nil
}

func (s *service) modules() []*platform.Resource {
	short := func(c *ctx, r Row, table string) error {
		k := strings.ToLower(r.S("short"))
		if k == "" {
			k = calc.Key(r.S("name"))
		}
		if err := calc.GoodKey(k); err != nil {
			return told(err)
		}
		if id := r.I("id"); id > 0 {
			if old := c.App.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE id=? AND short=?", id, k); old == 0 {
				if u := s.users(c.WSID(), table, c.App.DB, id); len(u) > 0 {
					return fail("The short name stays as it is, because it is used by: %s.", strings.Join(u, ", "))
				}
			}
		}
		if c.App.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=? AND short=? AND id<>?", c.WSID(), k, r.I("id")) > 0 {
			return fail("The short name “%s” is used already.", k)
		}
		r["short"] = k
		return nil
	}
	hand := func(kind string) func(*ctx, int64, bool) {
		return func(c *ctx, id int64, _ bool) {
			_, _ = c.App.DB.Run("INSERT INTO hands(workspace_id,kind,short,user_id,at) SELECT workspace_id,?,short,?,? FROM "+kind+" WHERE id=? ON CONFLICT DO UPDATE SET at=excluded.at", kind, c.UID(), platform.Now(), id)
		}
	}
	show := func(table string) func(*ctx, Row) error {
		return func(c *ctx, r Row) error {
			d := Row{"Title": r.S("name"), "Rec": r, "Kind": table, "Write": c.Can("editor"), "Uses": s.users(c.WSID(), table, c.App.DB, r.I("id"))}
			if table == "tables" {
				t, err := calc.ReadTable(r.S("short"), r.S("rows"))
				if err != nil {
					return told(err)
				}
				d["T"], d["First"], d["Total"] = t, t.Raw[:min(len(t.Raw), 100)], len(t.Raw)
			} else {
				d["Passages"] = flow.Passages(flow.Paper{Name: r.S("name"), Text: r.S("text")})
			}
			return c.Render("sheet", d)
		}
	}
	return []*platform.Resource{
		{Key: "tables", Title: "Tables", Singular: "table", Icon: "list", Order: "name", Limit: "tables", Desc: "Price lists, rates and other rows that apps look things up in. A released app keeps the rows of its version until you release it again.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "short", Label: "Short name", Type: "text", List: true, Help: "Apps refer to the table by this name. Leave empty to make it from the name."},
			{Name: "remark", Label: "Remark", Type: "text", List: true, Help: "For your team, for example where the rows come from."},
			{Name: "rows", Label: "Rows (CSV)", Type: "textarea", Required: true, Help: "The first line names the columns. Commas, semicolons and tabs are recognised. Write numbers with a point before the decimals and dates like 2026-05-31. Up to 5,000 rows."},
		}, Check: func(c *ctx, r Row) error {
			if _, err := calc.ReadTable("t", r.S("rows")); err != nil {
				return told(err)
			}
			return short(c, r, "tables")
		}, Saved: hand("tables"), Show: show("tables")},
		{Key: "papers", Title: "Papers", Singular: "paper", Icon: "book", Order: "name", Limit: "papers", Desc: "Rules, handbooks and notes in which apps can search. Every finding names its place.", Fields: []platform.Field{
			{Name: "name", Label: "Title", Type: "text", Required: true, List: true, Help: "Visitors see it next to a finding."},
			{Name: "short", Label: "Short name", Type: "text", List: true, Help: "Leave empty to make it from the title."},
			{Name: "remark", Label: "Remark", Type: "text", List: true, Help: "For your team, for example who keeps it up to date."},
			{Name: "text", Label: "Text", Type: "textarea", Required: true, Help: "Paste the text. A line that begins with # is a heading, and an empty line begins a new passage."},
		}, Check: func(c *ctx, r Row) error {
			if len(r.S("text")) > 200000 {
				return fail("A paper can have 200,000 characters. Divide it into two.")
			}
			r["text"] = flow.Clean(r.S("text"))
			return short(c, r, "papers")
		}, Saved: hand("papers"), Show: show("papers")},
		{Key: "connections", Title: "Connections", Singular: "connection", Icon: "plug", Order: "name", Write: "manager", Desc: "The only addresses that apps can reach. Managers set them up, and editors choose among them.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true, Help: "Visitors see it when something is passed on to this system."},
			{Name: "short", Label: "Short name", Type: "text", List: true, Help: "Leave empty to make it from the name."},
			{Name: "kind", Label: "Kind", Type: "select", Options: []string{"send", "read"}, Default: "send", Required: true, List: true, Help: "Send: signed messages go to exactly this address. Read: apps can read below this address."},
			{Name: "address", Label: "Address", Type: "url", Required: true, List: true},
			{Name: "secret", Label: "Secret", Type: "secret", Help: "Send: signs each message. Read: goes along as a bearer token. Stored encrypted, and removed when the address changes."},
		}, Check: func(c *ctx, r Row) error {
			u, err := url.Parse(r.S("address"))
			if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || r.S("kind") == "read" && u.RawQuery != "" {
				return fail("Write a full address without a name, password or #.")
			}
			return short(c, r, "connections")
		}},
	}
}

func fail(f string, a ...any) error { return platform.UserError(fmt.Sprintf(f, a...)) }

// told makes a problem of the inner packages readable for the person.
func told(err error) error {
	if p, ok := err.(calc.Problem); ok {
		return platform.UserError(p)
	}
	return err
}

func pack(v any) string { b, _ := json.Marshal(v); return string(b) }

func unpack[T any](s string) T {
	var v T
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

func today() string { return time.Now().UTC().Format("2006-01-02") }

// users lists the apps whose draft or released version names a record.
func (s *service) users(ws int64, table string, db *platform.DB, id int64) []string {
	r, _ := db.One("SELECT short FROM "+table+" WHERE id=?", id)
	out := []string{}
	if r == nil {
		return out
	}
	as, _ := db.All("SELECT a.name,a.draft,v.snapshot FROM apps a LEFT JOIN versions v ON v.id=a.live_id WHERE a.workspace_id=? ORDER BY a.name", ws)
	for _, a := range as {
		for _, d := range []flow.Def{unpack[flow.Def](a.S("draft")), unpack[flow.Snapshot](a.S("snapshot")).Def} {
			if slices.Contains(uses(&d, table), r.S("short")) {
				out = append(out, a.S("name"))
				break
			}
		}
	}
	return out
}

func uses(d *flow.Def, table string) []string {
	out := []string{}
	for _, sc := range d.Screens {
		for _, it := range sc.Items {
			switch table {
			case "tables":
				if sc.Kind == "work" && it.Table != "" {
					out = append(out, it.Table)
				}
			case "papers":
				out = append(out, it.Papers...)
			case "connections":
				if it.Link != "" {
					out = append(out, it.Link)
				}
			}
		}
	}
	return out
}

// snapshot collects a definition with the tables and papers that it names.
func (s *service) snapshot(ws int64, d flow.Def) (flow.Snapshot, error) {
	out := flow.Snapshot{Def: d, Tables: map[string]string{}, Papers: map[string]flow.Paper{}}
	for _, k := range uses(&d, "tables") {
		r, err := s.a.DB.One("SELECT rows FROM tables WHERE workspace_id=? AND short=?", ws, k)
		if err != nil {
			return out, err
		}
		if r != nil {
			out.Tables[k] = r.S("rows")
		}
	}
	for _, k := range uses(&d, "papers") {
		r, err := s.a.DB.One("SELECT name,text FROM papers WHERE workspace_id=? AND short=?", ws, k)
		if err != nil {
			return out, err
		}
		if r != nil {
			out.Papers[k] = flow.Paper{Name: r.S("name"), Text: r.S("text")}
		}
	}
	return out, nil
}

func (s *service) connections(ws int64) map[string]flow.Connection {
	rs, _ := s.a.DB.All("SELECT short,name,kind FROM connections WHERE workspace_id=?", ws)
	out := map[string]flow.Connection{}
	for _, r := range rs {
		out[r.S("short")] = flow.Connection{Name: r.S("name"), Kind: r.S("kind")}
	}
	return out
}

// version gives a prepared version. Prepared versions never change, so visitors share them.
func (s *service) version(id int64) (*flow.App, error) {
	s.mu.Lock()
	s.turn++
	if p := s.ready[id]; p != nil {
		p.used = s.turn
		s.mu.Unlock()
		return p.app, nil
	}
	s.mu.Unlock()
	r, err := s.a.DB.One("SELECT snapshot FROM versions WHERE id=?", id)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, platform.ErrNotFound
	}
	a, err := flow.Open(unpack[flow.Snapshot](r.S("snapshot")))
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ready[id] = &prepared{a, s.turn}
	if len(s.ready) > 200 {
		old := id
		for k, p := range s.ready {
			if p.used < s.ready[old].used {
				old = k
			}
		}
		delete(s.ready, old)
	}
	return a, nil
}

func (s *service) model(ws Row) agent.Model {
	t := 0.2
	if ws.S("llm_base") != "" && ws.S("llm_model") != "" {
		return agent.Model{Base: ws.S("llm_base"), Name: ws.S("llm_model"), Key: s.a.Open(ws.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 1500}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 1500}
}

// count adds to a number of the day. Numbers are all that statistics keep about a visitor.
func (s *service) count(ws, app int64, day, kind, key string) {
	_, _ = s.a.DB.Run("INSERT INTO counts(workspace_id,app_id,day,kind,key,n) VALUES(?,?,?,?,?,1) ON CONFLICT DO UPDATE SET n=n+1", ws, app, day, kind, key)
}

// countUpTo adds n unless the limit would be passed. Check and count are one statement, so a crowd cannot slip through.
func (s *service) countUpTo(ws, app int64, day, kind string, n, limit int) bool {
	c, err := s.a.DB.Changed("INSERT INTO counts(workspace_id,app_id,day,kind,key,n) SELECT ?1,?2,?3,?4,'',?5 WHERE ?5<=?6 ON CONFLICT DO UPDATE SET n=n+?5 WHERE n+?5<=?6", ws, app, day, kind, n, limit)
	return err == nil && c > 0
}

// visitor is a key for limits. It lives in memory only and covers the whole network of an IPv6 connection.
func visitor(c *ctx) string {
	ip := net.ParseIP(c.IP())
	if ip != nil && ip.To4() == nil {
		ip = ip.Mask(net.CIDRMask(64, 128))
	}
	return platform.Hash("visitor:" + c.App.Cfg.Secret + ip.String())[:20]
}

// tidy removes what has reached its end.
func (s *service) tidy(now int64) {
	db := s.a.DB
	// an example that the visitor allowed outlives the answers, but the private link still removes it
	_, _ = db.Run("UPDATE runs SET answers='{}',status='stub',mail='',remark='' WHERE expires_at<? AND status<>'stub' AND EXISTS(SELECT 1 FROM examples e WHERE e.run_id=runs.id)", now)
	for _, t := range []string{"files", "calls", "feedback"} {
		_, _ = db.Run("DELETE FROM " + t + " WHERE run_id IN(SELECT id FROM runs WHERE status='stub')")
	}
	_, _ = db.Run("DELETE FROM runs WHERE expires_at<? AND NOT EXISTS(SELECT 1 FROM examples e WHERE e.run_id=runs.id)", now)
	_, _ = db.Run("DELETE FROM doors WHERE expires_at<?", now)
	s.remind(now)
	_, _ = db.Run("DELETE FROM versions WHERE kind='trial' AND created_at<? AND NOT EXISTS(SELECT 1 FROM runs WHERE version_id=versions.id)", now-86400)
}
