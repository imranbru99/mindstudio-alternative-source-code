package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/agent"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// calls reads the outcomes of the steps of a run that left the server.
func (s *service) calls(run int64) (map[string]flow.Call, error) {
	rs, err := s.a.DB.All("SELECT * FROM calls WHERE run_id=?", run)
	out := map[string]flow.Call{}
	for _, r := range rs {
		out[r.S("mark")] = flow.Call{Status: r.S("status"), How: r.S("how"), Note: r.S("note"), Out: unpack[map[string]string](r.S("fields"))}
	}
	return out, err
}

// walk gives the state of a run and changes nothing.
func (s *service) walk(run Row) (*flow.App, flow.State, error) {
	a, err := s.version(run.I("version_id"))
	if err != nil {
		return nil, flow.State{}, err
	}
	cs, err := s.calls(run.I("id"))
	if err != nil {
		return nil, flow.State{}, err
	}
	return a, a.Walk(flow.Input{Answers: unpack[flow.Answers](run.S("answers")), Calls: cs, Day: run.S("day"), Lang: run.S("lang")}), nil
}

// advance goes on with a run: steps that have to leave the server are put into the queue, and what was reached is counted.
func (s *service) advance(run Row) (*flow.App, flow.State, error) {
	for range 200 {
		a, st, err := s.walk(run)
		if err != nil {
			return a, st, err
		}
		if st.Need == nil {
			s.reached(run, a, st)
			return a, st, nil
		}
		it, status, how, note := st.Need.Item, "queued", "", ""
		switch {
		case it.Kind == "send" && run.B("trial"):
			status, how, note = "done", "trial", "Not sent, because this is a trial."
		case it.Kind == "model" && (s.still || !s.modelOf(run).Ready()):
			status, how, note = "failed", "", "No language model is connected."
		}
		_, err = s.a.DB.Run("INSERT INTO calls(workspace_id,app_id,run_id,step,kind,mark,rev,status,how,note,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO UPDATE SET rev=excluded.rev WHERE status='queued'",
			run.I("workspace_id"), run.I("app_id"), run.I("id"), it.Key, it.Kind, st.Need.Mark, run.I("rev"), status, how, note, platform.Now())
		if err != nil {
			return a, st, err
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return nil, flow.State{}, errors.New("a run does not come to rest")
}

func (s *service) modelOf(run Row) agent.Model {
	ws, _ := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", run.I("workspace_id"))
	if ws == nil {
		return agent.Model{}
	}
	return s.model(ws)
}

// reached counts each screen once per run, and the end once. Trials are not counted.
func (s *service) reached(run Row, a *flow.App, st flow.State) {
	ws, app, id := run.I("workspace_id"), run.I("app_id"), run.I("id")
	far, key := -1, ""
	switch {
	case st.End != nil:
		_, far = a.Def.Screen(st.End.ID)
		key = st.End.ID
	case st.At >= 0:
		_, far = a.Def.Screen(st.Stops[st.At].Screen.ID)
		key = st.Stops[st.At].Screen.ID
	}
	if far >= 0 {
		if n, _ := s.a.DB.Changed("UPDATE runs SET far=? WHERE id=? AND far<?", far, id, far); n > 0 && !run.B("trial") {
			s.count(ws, app, today(), "seen", key)
		}
	}
	if st.End != nil && run.S("status") == "open" {
		days := int64(a.Def.Rules.Days)
		if run.B("trial") {
			days = 1
		}
		if n, _ := s.a.DB.Changed("UPDATE runs SET status='done',done_at=?,expires_at=? WHERE id=? AND status='open'", platform.Now(), platform.Now()+days*86400, id); n > 0 && !run.B("trial") {
			s.count(ws, app, today(), "done", "")
		}
	}
	if st.Stuck != "" && run.S("status") == "open" {
		if n, _ := s.a.DB.Changed("UPDATE runs SET status='stuck' WHERE id=? AND status='open'", id); n > 0 && !run.B("trial") {
			s.count(ws, app, today(), "stuck", st.Where)
			if s.a.DB.Int("SELECT n FROM counts WHERE app_id=? AND day=? AND kind='stuck' AND key=?", app, today(), st.Where) == 1 {
				if r, _ := s.a.DB.One("SELECT name,owner_id FROM apps WHERE id=?", app); r != nil && r.I("owner_id") > 0 {
					s.a.Notify(r.I("owner_id"), "“"+r.S("name")+"” could not go on for a visitor", fmt.Sprintf("/app/apps/%d/numbers", app))
				}
			}
		}
	}
}

// recover runs once at the start. A paid question or a message that was out when the server stopped is never sent again.
func (s *service) recover() error {
	if _, err := s.a.DB.Run("UPDATE calls SET status='unsure',note='The server stopped while the request was out. It is not sent again.',ended_at=? WHERE status='out' AND kind<>'fetch'", platform.Now()); err != nil {
		return err
	}
	_, err := s.a.DB.Run("UPDATE calls SET status='queued' WHERE status='out'")
	return err
}

const (
	atOnce    = 8 // requests of the whole server
	perTenant = 3 // requests of one workspace, so that nobody blocks the others
)

func (s *service) dispatch(bg context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	slots := make(chan struct{}, atOnce)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-bg.Done():
			return
		case <-s.wake:
		case <-tick.C:
		}
		for {
			select {
			case slots <- struct{}{}:
			case <-bg.Done():
				return
			}
			c, err := s.a.DB.One("SELECT c.* FROM calls c WHERE status='queued' AND (SELECT COUNT(*) FROM calls o WHERE o.workspace_id=c.workspace_id AND o.status='out')<? ORDER BY id LIMIT 1", perTenant)
			if err != nil || c == nil {
				<-slots
				break
			}
			// The claim fails when the visitor changed an answer meanwhile. Then the step is asked for again with the new values.
			n, err := s.a.DB.Changed("UPDATE calls SET status='out',started_at=? WHERE id=? AND status='queued' AND rev=(SELECT rev FROM runs WHERE id=run_id)", platform.Now(), c.I("id"))
			if err != nil || n == 0 {
				_, _ = s.a.DB.Run("DELETE FROM calls WHERE id=? AND status='queued'", c.I("id"))
				<-slots
				if err != nil {
					break
				}
				continue
			}
			wg.Add(1)
			go func() {
				defer func() {
					if v := recover(); v != nil {
						slog.Error("step", "value", v)
						s.settle(c, "failed", "", nil, "The step could not be done.")
					}
					<-slots
					wg.Done()
					select {
					case s.wake <- struct{}{}:
					default:
					}
				}()
				s.do(bg, c)
			}()
		}
	}
}

func (s *service) settle(c Row, status, how string, out map[string]string, note string) {
	if out == nil {
		out = map[string]string{}
	}
	_, err := s.a.DB.Run("UPDATE calls SET status=?,how=?,fields=?,note=?,ended_at=? WHERE id=?", status, how, pack(out), note, platform.Now(), c.I("id"))
	if err != nil {
		slog.Error("a step could not be written down", "err", err)
	}
	if run, _ := s.a.DB.One("SELECT * FROM runs WHERE id=?", c.I("run_id")); run != nil && status != "queued" {
		if _, _, err := s.advance(run); err != nil {
			slog.Error("a run could not go on", "err", err)
		}
	}
}

// do carries out one claimed step.
func (s *service) do(bg context.Context, c Row) {
	run, _ := s.a.DB.One("SELECT * FROM runs WHERE id=?", c.I("run_id"))
	if run == nil {
		return // the visitor deleted everything
	}
	a, err := s.version(run.I("version_id"))
	if err != nil {
		s.settle(c, "failed", "", nil, "The version is gone.")
		return
	}
	cs, _ := s.calls(run.I("id"))
	delete(cs, c.S("mark"))
	st := a.Walk(flow.Input{Answers: unpack[flow.Answers](run.S("answers")), Calls: cs, Day: run.S("day"), Lang: run.S("lang")})
	if st.Need == nil || st.Need.Mark != c.S("mark") {
		_, _ = s.a.DB.Run("DELETE FROM calls WHERE id=?", c.I("id"))
		if _, _, err := s.advance(run); err != nil {
			slog.Error("a run could not go on", "err", err)
		}
		return
	}
	switch c.S("kind") {
	case "model":
		s.ask(bg, c, run, a, st.Need)
	case "fetch":
		s.fetch(bg, c, st.Need)
	case "send":
		s.send(bg, c, run, a, st.Need)
	}
}

func (s *service) ask(bg context.Context, c, run Row, a *flow.App, n *flow.Need) {
	m, r := s.modelOf(run), a.Def.Rules
	if !m.Ready() {
		s.settle(c, "failed", "", nil, "No language model is connected.")
		return
	}
	system, data := flow.Ask(n.Item, n, run.S("lang"))
	msgs := []agent.Message{{Role: "system", Content: system}, {Role: "user", Content: data}}
	why := ""
	for try := range 2 {
		if !s.countUpTo(run.I("workspace_id"), run.I("app_id"), time.Now().UTC().Format("2006-01"), "cents", r.CallCents, r.MonthCents) {
			s.settle(c, "failed", "", nil, "The ceiling of this month is reached.")
			return
		}
		if err := s.a.Spend(run.I("workspace_id"), "asks", 1); err != nil {
			s.settle(c, "failed", "", nil, "The plan has no requests left this month.")
			return
		}
		x, cancel := context.WithTimeout(bg, 90*time.Second)
		ans, _, err := m.Chat(x, msgs, nil)
		cancel()
		if err != nil {
			if bg.Err() != nil {
				return // the server stops; the start marks this request as unsure
			}
			status := "failed"
			var f *agent.Failure
			if errors.As(err, &f) && f.Status == 0 {
				status = "unsure" // it may have arrived, so it is not sent again
			}
			s.settle(c, status, "", nil, "The request failed: "+err.Error()+".")
			return
		}
		out, err := flow.ReadModel(n.Item, ans.Content, len(n.Finds))
		if err == nil {
			s.settle(c, "done", "model", out, "")
			return
		}
		if why = "The answer did not have the agreed form."; try == 0 {
			msgs = append(msgs, agent.Message{Role: "assistant", Content: flow.Trunc(ans.Content, 4000)}, agent.Message{Role: "user", Content: "That did not have the agreed form. Answer again with one JSON object that has exactly the fields named above."})
		}
	}
	s.settle(c, "failed", "", nil, why)
}

func (s *service) connection(ws int64, key, kind string) Row {
	r, _ := s.a.DB.One("SELECT * FROM connections WHERE workspace_id=? AND short=? AND kind=?", ws, key, kind)
	return r
}

// fetch reads one value. Redirects are not followed, so the answer always comes from the address that a manager allowed.
func (s *service) fetch(bg context.Context, c Row, n *flow.Need) {
	bad := func(note string) { s.settle(c, "failed", "", nil, note) }
	k := s.connection(c.I("workspace_id"), n.Item.Link, "read")
	if k == nil {
		bad("The connection does not exist any more.")
		return
	}
	base := strings.TrimRight(k.S("address"), "/")
	u, err := url.Parse(base + "/" + strings.TrimLeft(n.Path, "/"))
	b, err2 := url.Parse(base)
	if err != nil || err2 != nil || u.Host != b.Host || u.Scheme != b.Scheme || !strings.HasPrefix(u.Path, b.Path) || strings.Contains("/"+u.Path+"/", "/../") {
		bad("The address leaves the connection.")
		return
	}
	x, cancel := context.WithTimeout(bg, 20*time.Second)
	defer cancel()
	rq, err := http.NewRequestWithContext(x, "GET", u.String(), nil)
	if err != nil {
		bad("The address is not valid.")
		return
	}
	rq.Header.Set("User-Agent", "Counterfoil/1.0")
	if sec := s.a.Open(k.S("secret")); sec != "" {
		rq.Header.Set("Authorization", "Bearer "+sec)
	}
	rs, err := agent.ModelClient(s.a.Cfg.AllowPrivateNet, 20*time.Second).Do(rq)
	if err != nil {
		if bg.Err() == nil {
			slog.Warn("a read step failed", "err", err)
			bad("The address could not be reached.")
		}
		return
	}
	defer rs.Body.Close()
	body, err := io.ReadAll(io.LimitReader(rs.Body, 1<<20+1))
	if err != nil || len(body) > 1<<20 {
		bad("The answer is longer than 1 MB or broke off.")
		return
	}
	if rs.StatusCode != 200 {
		bad(fmt.Sprintf("The address answered with %d.", rs.StatusCode))
		return
	}
	v, ok := pick(body, n.Item.Pick)
	if !ok || len(v) > 20000 {
		bad("The value is not in the answer.")
		return
	}
	s.settle(c, "done", "read", map[string]string{"value": v}, "")
}

// pick follows a path such as rates.0.price through JSON. Without a path the whole text counts.
func pick(body []byte, path string) (string, bool) {
	if strings.TrimSpace(path) == "" {
		return strings.TrimSpace(flow.Clean(string(body))), true
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return "", false
	}
	for _, p := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			y, ok := x[p]
			if !ok {
				return "", false
			}
			v = y
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return "", false
			}
			v = x[i]
		default:
			return "", false
		}
	}
	switch x := v.(type) {
	case string:
		return flow.Clean(x), true
	case json.Number:
		return x.String(), true
	case bool:
		if x {
			return "yes", true
		}
		return "no", true
	}
	return "", false
}

// Sign makes the signature of a message: HMAC-SHA256 over the time, a point and the body.
func Sign(secret, at string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(at + "."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// send passes values on, once. An unclear outcome is written down and never repeated by itself.
func (s *service) send(bg context.Context, c, run Row, a *flow.App, n *flow.Need) {
	k := s.connection(c.I("workspace_id"), n.Item.Link, "send")
	if k == nil {
		s.settle(c, "failed", "", nil, "The connection does not exist any more.")
		return
	}
	vs := map[string]string{}
	for key, v := range n.Data {
		vs[key] = v
	}
	event := platform.Hash("event:" + s.a.Cfg.Secret + c.S("id"))[:24]
	body := []byte(pack(map[string]any{"event": event, "app": a.Def.Name, "step": n.Item.Key, "language": run.S("lang"), "values": vs}))
	x, cancel := context.WithTimeout(bg, 20*time.Second)
	defer cancel()
	rq, err := http.NewRequestWithContext(x, "POST", k.S("address"), bytes.NewReader(body))
	if err != nil {
		s.settle(c, "failed", "", nil, "The address is not valid.")
		return
	}
	at := strconv.FormatInt(time.Now().Unix(), 10)
	rq.Header.Set("Content-Type", "application/json")
	rq.Header.Set("User-Agent", "Counterfoil/1.0")
	rq.Header.Set("X-Counterfoil-Event", event)
	if sec := s.a.Open(k.S("secret")); sec != "" {
		rq.Header.Set("X-Counterfoil-Signature", "t="+at+",v1="+Sign(sec, at, body))
	}
	rs, err := agent.ModelClient(s.a.Cfg.AllowPrivateNet, 20*time.Second).Do(rq)
	if err != nil {
		if bg.Err() == nil {
			slog.Warn("a send step failed", "err", err)
			s.settle(c, "unsure", "", nil, "No answer came. The message may have arrived, so it is not sent again.")
		}
		return
	}
	defer rs.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(rs.Body, 1<<16))
	if rs.StatusCode < 200 || rs.StatusCode > 299 {
		s.settle(c, "failed", "", nil, fmt.Sprintf("The other system refused with %d.", rs.StatusCode))
		return
	}
	s.settle(c, "done", "sent", nil, "")
}
