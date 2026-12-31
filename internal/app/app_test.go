package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
	"github.com/imranbru99/mindstudio-alternative-source-code/web"
)

func start(t *testing.T) (*service, int64, int64) {
	t.Helper()
	a, err := platform.New(platform.Config{DataDir: t.TempDir(), Secret: strings.Repeat("s", 40), BaseURL: "http://127.0.0.1"}, Brand, web.FS)
	if err != nil {
		t.Fatal(err)
	}
	bg, stop := context.WithCancel(context.Background())
	if err := Setup(bg, a); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stop(); time.Sleep(20 * time.Millisecond); _ = a.DB.Close() })
	u, err := a.CreateUser("Ann", "ann@example.com", "a-long-password", "user")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := a.CreateWorkspace("Test", u)
	if err != nil {
		t.Fatal(err)
	}
	return &service{a: a, wake: make(chan struct{}, 1), ready: map[int64]*prepared{}}, ws, u
}

func TestStarters(t *testing.T) {
	for _, x := range starters {
		snap := flow.Snapshot{Def: x.Def, Tables: map[string]string{}, Papers: map[string]flow.Paper{}}
		for k, v := range x.Tables {
			snap.Tables[k] = v[1]
		}
		for k, v := range x.Papers {
			snap.Papers[k] = flow.Paper{Name: v[0], Text: v[1]}
		}
		a, err := flow.Open(snap)
		if err != nil {
			t.Fatal(x.Key, err)
		}
		for _, f := range a.Check(nil) {
			if f.Hard || strings.Contains(f.Text, "translation") {
				t.Error(x.Key, f)
			}
		}
		if len(x.Examples) < 2 {
			t.Error(x.Key, "has too few examples")
		}
		for _, e := range x.Examples {
			if v, _ := a.Try(e); !v.Good {
				t.Error(x.Key, v.Name, v.Why)
			}
		}
	}
}

func TestSeed(t *testing.T) {
	s, _, _ := start(t)
	if err := s.a.SeedDemo(Seed); err != nil {
		t.Fatal(err)
	}
}

func TestCeilingHoldsInACrowd(t *testing.T) {
	s, ws, u := start(t)
	id, err := s.plant(ws, u, "quote")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	in := 0
	for range 60 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.countUpTo(ws, id, "2026-05", "cents", 7, 100) {
				mu.Lock()
				in++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if n := s.a.DB.Int("SELECT n FROM counts WHERE app_id=? AND kind='cents'", id); in != 14 || n != 98 {
		t.Error(in, n)
	}
}

func TestTidyRemovesEverything(t *testing.T) {
	s, ws, u := start(t)
	id, _ := s.plant(ws, u, "event")
	v, err := s.a.DB.Insert("versions", Row{"workspace_id": ws, "app_id": id, "n": 1, "kind": "live", "snapshot": "{}", "mark": "", "created_by": u, "created_at": 1})
	if err != nil {
		t.Fatal(err)
	}
	const secret = "Zanzibar-Quellwolke"
	tok, err := s.run(ws, id, v, Row{"lang": "en", "answers": pack(flow.Answers{"guest": {secret}}), "expires_at": 100})
	if err != nil || tok == "" {
		t.Fatal(err)
	}
	run := s.a.DB.Int("SELECT id FROM runs")
	for _, q := range []struct {
		table string
		row   Row
	}{{"files", Row{"item": "x", "name": secret, "kind": "image/png", "size": 1, "data": secret, "created_at": 1}}, {"calls", Row{"app_id": id, "step": "a", "kind": "model", "mark": "m", "rev": 1, "note": secret, "created_at": 1}}, {"feedback", Row{"app_id": id, "good": 0, "comment": secret, "keep": 0, "created_at": 1}}} {
		q.row["workspace_id"], q.row["run_id"] = ws, run
		if _, err := s.a.DB.Insert(q.table, q.row); err != nil {
			t.Fatal(err)
		}
	}
	s.tidy(200)
	for _, x := range []string{"runs", "files", "calls", "feedback"} {
		if n := s.a.DB.Int("SELECT COUNT(*) FROM " + x); n != 0 {
			t.Error(x, n)
		}
	}
	_, _ = s.a.DB.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	fs, _ := filepath.Glob(filepath.Join(s.a.Cfg.DataDir, "*"))
	for _, f := range fs {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), secret) {
			t.Error("the words are still in", filepath.Base(f))
		}
	}
}

func TestPick(t *testing.T) {
	for _, c := range [][3]string{{`{"a":[{"b":1.10}]}`, "a.0.b", "1.10"}, {`{"a":true}`, "a", "yes"}, {`{"a":{}}`, "a", "!"}, {`{"a":[1]}`, "a.1", "!"}, {`{"a":[1]}`, "a.-1", "!"}, {`oops`, "a", "!"}, {" 12 \n", "", "12"}, {`{"a":null}`, "a", "!"}} {
		got, ok := pick([]byte(c[0]), c[1])
		if !ok {
			got = "!"
		}
		if got != c[2] {
			t.Error(c, got)
		}
	}
}

func TestCell(t *testing.T) {
	for in, want := range map[string]string{"=1+1": "'=1+1", "-5.2": "-5.2", "+49 30": "'+49 30", " =x": "' =x", "\tx": "'\tx", "＝x": "'＝x", "a": "a", "": "", "@x": "'@x", "|x": "'|x"} {
		if got := cell(in); got != want {
			t.Errorf("%q gives %q", in, got)
		}
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{"https://www.Example.com/page": "https://www.example.com", "example.com": "", "https://a.b;script-src *": "", "https://a.b c": "", "https://*": "", "https://u:p@a.b": "", "javascript:x": "", "http://localhost:3000": "http://localhost:3000"} {
		if got, ok := origin(in); got != want || ok != (want != "") {
			t.Errorf("%q gives %q", in, got)
		}
	}
}

func TestRename(t *testing.T) {
	d := flow.Def{Lang: "en", Screens: []screen{{ID: "a", When: `km > 3 and size = "km"`, Items: []item{{Key: "n", Formula: "km*km+km2+row.km+max(km,1)", Text: "{km:2} {km} km", Send: list{"km", "km.x", "km2"}}}}}, Words: map[string]map[string]string{"de": {"n.text": "{km}"}}}
	rename(&d, "km", "way")
	x := d.Screens[0]
	if x.When != `way > 3 and size = "km"` || x.Items[0].Formula != "way*way+km2+row.km+max(way,1)" || x.Items[0].Text != "{way:2} {way} km" || strings.Join(x.Items[0].Send, " ") != "way way.x km2" || d.Words["de"]["n.text"] != "{way}" {
		t.Error(x, d.Words)
	}
}
