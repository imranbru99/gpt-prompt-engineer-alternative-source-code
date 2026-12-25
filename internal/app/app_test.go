package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// service is a pretend model service. It keeps what it was asked.
type service struct {
	*httptest.Server
	mu    sync.Mutex
	asked []string
	reply func(n int, body string) (int, string) // status and text
}

func (s *service) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.asked...)
}

func newService(t *testing.T, reply func(n int, body string) (int, string)) *service {
	s := &service{reply: reply}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.asked = append(s.asked, string(b))
		n := len(s.asked)
		s.mu.Unlock()
		code, text := s.reply(n, string(b))
		w.WriteHeader(code)
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": text}}}, "usage": map[string]any{"prompt_tokens": 50, "completion_tokens": 10}})
		_, _ = w.Write(out)
	}))
	t.Cleanup(s.Close)
	return s
}

func ground(t *testing.T, s *service) (*yard, context.CancelFunc, int64) {
	t.Helper()
	cfg := platform.Config{DataDir: t.TempDir(), Secret: "for tests"}
	if s != nil {
		cfg.LLMBase, cfg.LLMModel = s.URL, "pretend"
	}
	a, err := platform.New(cfg, Brand, fstest.MapFS{"templates/_x.html": {Data: []byte("x")}, "templates/x.html": {Data: []byte("x")}, "static/x": {Data: []byte("x")}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.DB.Close() })
	if _, err := a.DB.Exec(schema); err != nil {
		t.Fatal(err)
	}
	for _, m := range modules() {
		if err := a.AddResource(m); err != nil {
			t.Fatal(err)
		}
	}
	u, err := a.CreateUser("Test Person", "person@example.com", "a long password", "user")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := a.CreateWorkspace("Test", u)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	y := newYard(ctx, a)
	y.wait = 5 * time.Second
	return y, stop, ws
}

func (y *yard) must(t *testing.T, fn func(store) error) {
	t.Helper()
	if err := y.change(fn); err != nil {
		t.Fatal(err)
	}
}

func setUp(t *testing.T, y *yard, ws int64, r Row, cands, practice, sealed int) int64 {
	t.Helper()
	n := Row{"workspace_id": ws, "title": "Test", "task": "Say the number.", "decides": "people", "seed": 7, "created_by": 1, "created_at": platform.Now(), "updated_at": platform.Now(), "limit_calls": 1000, "limit_nano": int64(1_000_000_000), "per_round": 100, "auto_retire": 0}
	for k, v := range r {
		n[k] = v
	}
	id := int64(0)
	y.must(t, func(tx store) error {
		var err error
		if id, err = tx.Insert("yard_contests", n); err != nil {
			return err
		}
		con, err := y.load(tx, ws, id)
		if err != nil {
			return err
		}
		es := []example{}
		for i := range practice + sealed {
			es = append(es, example{input: fmt.Sprintf("number %d", i+1), expected: fmt.Sprint(i + 1)})
		}
		if len(es) > 0 {
			if err := y.addExamples(tx, con, es, sealed); err != nil {
				return err
			}
		}
		for i := range cands {
			if _, err := y.addCandidate(tx, con, Brand.Plans[2], Row{"label": fmt.Sprintf("C%d", i+1), "body": fmt.Sprintf("Prompt %d: {{input}}", i+1)}); err != nil {
				return err
			}
		}
		return nil
	})
	return id
}

func (y *yard) con(t *testing.T, id int64) Row {
	t.Helper()
	r, err := y.a.DB.One("SELECT * FROM yard_contests WHERE id=?", id)
	if err != nil || r == nil {
		t.Fatal(r, err)
	}
	return r
}

func (y *yard) draw(t *testing.T, id int64) {
	t.Helper()
	y.must(t, func(tx store) error {
		con, err := y.load(tx, y.con(t, id).I("workspace_id"), id)
		if err != nil {
			return err
		}
		return y.practice(tx, con)
	})
}

func (y *yard) ask(t *testing.T, id int64) {
	t.Helper()
	y.must(t, func(tx store) error {
		_, err := tx.Run("UPDATE yard_contests SET busy=1,note='' WHERE id=?", id)
		return err
	})
	y.nudge()
}

func (y *yard) idle(t *testing.T, id int64) Row {
	t.Helper()
	for range 1500 {
		y.mu.Lock()
		n := y.flying[id]
		y.mu.Unlock()
		if c := y.con(t, id); !c.B("busy") && !c.B("thinking") && n == 0 {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("still at work", y.con(t, id))
	return nil
}

func say(text string) func(int, string) (int, string) {
	return func(int, string) (int, string) { return 200, text }
}

func TestMoney(t *testing.T) {
	for n, want := range map[int64]string{0: "$0.00", 1: "less than $0.000001", 1000: "$0.000001", 1_230_000: "$0.00123", 1_500_000_000: "$1.50", 12_345_000_000_000: "$12345.00"} {
		if s := usd(n); s != want {
			t.Errorf("%d: %s", n, s)
		}
	}
	for s, want := range map[string]int64{"": 0, "0.15": 150, "3": 3000, ".5": 500, "10.125": 10125} {
		if n, err := price(s); err != nil || n != want {
			t.Errorf("%q: %d %v", s, n, err)
		}
	}
	for _, s := range []string{"-1", "1,5", "0.0001", "1e3", ".", "٣", "9999999999"} {
		if n, err := price(s); err == nil {
			t.Errorf("%q was read as %d", s, n)
		}
	}
}

func TestCeilingHoldsWithManyWorkers(t *testing.T) {
	for _, c := range []struct {
		name  string
		row   Row
		calls int
	}{
		{"requests", Row{"limit_calls": 7}, 7},
		{"money", Row{"price_in": 1000, "price_out": 1000, "max_out": 100, "limit_nano": int64(1_000_000)}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var now, most int
			var mu sync.Mutex
			s := newService(t, func(n int, _ string) (int, string) {
				mu.Lock()
				now++
				most = max(most, now)
				mu.Unlock()
				time.Sleep(15 * time.Millisecond)
				mu.Lock()
				now--
				mu.Unlock()
				return 200, fmt.Sprint(n)
			})
			y, _, ws := ground(t, s)
			y.workers = 32
			c.row["decides"], c.row["rules"] = "rules", `{"number":true}`
			id := setUp(t, y, ws, c.row, 4, 20, 0)
			y.draw(t, id)
			go y.work()
			y.ask(t, id)
			con := y.idle(t, id)
			asked := len(s.all())
			if con.S("note") == "" || con.I("held") != 0 || int64(asked) != con.I("used_calls") {
				t.Errorf("asked %d, state %v", asked, con)
			}
			if c.calls > 0 && asked != c.calls {
				t.Errorf("%d requests left, not %d", asked, c.calls)
			}
			if c.calls == 0 { // 60 tokens at a thousand billionths each really cost 60,000
				if con.I("spent") > con.I("limit_nano") || con.I("spent") != int64(asked)*60_000 || asked < 5 {
					t.Errorf("%d spent of %d with %d requests", con.I("spent"), con.I("limit_nano"), asked)
				}
			}
			if most < 2 || most > 32 {
				t.Errorf("%d requests at the same time", most)
			}
			if u := y.a.Used(ws, "calls"); u != int64(asked) {
				t.Errorf("the plan counted %d of %d", u, asked)
			}
		})
	}
}

func TestStopWhileAnswersAreOut(t *testing.T) {
	hold := make(chan struct{})
	s := newService(t, func(n int, _ string) (int, string) {
		if n <= 4 {
			<-hold
		}
		return 200, fmt.Sprint(n)
	})
	y, stop, ws := ground(t, s)
	id := setUp(t, y, ws, Row{"decides": "rules", "rules": `{"number":true}`, "price_in": 1000, "price_out": 1000}, 2, 5, 0)
	y.draw(t, id)
	go y.work()
	y.ask(t, id)
	for range 500 {
		if len(s.all()) == 4 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	held := y.con(t, id).I("held")
	if held == 0 {
		t.Fatal("nothing was set aside")
	}
	// the process ends without a chance to tidy up: the state on disk is copied to a new server
	rows := map[string]int64{"answers": y.a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE state='open'"), "calls": y.a.DB.Int("SELECT COUNT(*) FROM yard_calls WHERE state='open'")}
	if rows["answers"] != 4 || rows["calls"] != 4 {
		t.Fatal(rows)
	}
	y.mu.Lock() // the old server never gets to write its results
	z := newYard(context.Background(), y.a)
	z.wait = 5 * time.Second
	if err := z.recover(); err != nil {
		t.Fatal(err)
	}
	con := z.con(t, id)
	if con.I("held") != 0 || con.I("spent") != held || con.B("busy") || con.S("note") == "" {
		t.Error("after the restart", con)
	}
	if n := z.a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE state='lost'"); n != 4 {
		t.Error("lost answers", n)
	}
	stop()
	close(hold)
	ctx, end := context.WithCancel(context.Background())
	defer end()
	z.ctx = ctx
	go z.work()
	z.ask(t, id) // going on does not repeat what may have been paid for
	con = z.idle(t, id)
	if got := s.all(); len(got) != 10 {
		t.Errorf("%d requests, not 10", len(got))
	}
	seen := map[string]bool{}
	for _, b := range s.all() {
		if seen[b] {
			t.Error("asked twice", b)
		}
		seen[b] = true
	}
	if !strings.Contains(con.S("note"), "4 requests failed") {
		t.Error(con.S("note"))
	}
	y.mu.Unlock()
}

func TestRecordedAnswersAreUsedAgain(t *testing.T) {
	s := newService(t, func(n int, _ string) (int, string) { return 200, fmt.Sprint(n) })
	y, _, ws := ground(t, s)
	go y.work()
	row := func() Row { return Row{"decides": "rules", "rules": `{"number":true}`, "price_in": 1000} }
	one, two := setUp(t, y, ws, row(), 2, 6, 0), setUp(t, y, ws, row(), 2, 6, 0)
	for _, id := range []int64{one, two} {
		y.draw(t, id)
		y.ask(t, id)
		y.idle(t, id)
	}
	if n := len(s.all()); n != 12 {
		t.Errorf("%d requests, not 12", n)
	}
	if c := y.con(t, two); c.I("spent") != 0 || c.I("used_calls") != 0 {
		t.Error("the second contest paid", c)
	}
	if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_answers a JOIN yard_answers b ON a.body=b.body AND a.contest_id=? AND b.contest_id=?", one, two); n != 12 {
		t.Error("answers differ", n)
	}
	// another workspace does not see what was recorded here
	u, _ := y.a.CreateUser("Other Person", "other@example.com", "a long password", "user")
	ws2, _ := y.a.CreateWorkspace("Other", u)
	three := setUp(t, y, ws2, row(), 2, 6, 0)
	y.draw(t, three)
	y.ask(t, three)
	y.idle(t, three)
	if n := len(s.all()); n != 24 {
		t.Errorf("%d requests, not 24", n)
	}
}

func TestModelJudges(t *testing.T) {
	judge := func(pick func(first, second string) string) *service {
		return newService(t, func(n int, body string) (int, string) {
			var q struct {
				Messages []struct{ Role, Content string }
			}
			_ = json.Unmarshal([]byte(body), &q)
			if len(q.Messages) < 2 {
				return 200, "answer of " + q.Messages[0].Content
			}
			var d struct{ First, Second string }
			if err := json.Unmarshal([]byte(q.Messages[1].Content), &d); err != nil {
				t.Error(err)
			}
			return 200, pick(d.First, d.Second)
		})
	}
	for _, c := range []struct {
		name string
		pick func(a, b string) string
		won  string
	}{
		{"fair", func(a, _ string) string {
			if strings.Contains(a, "Prompt 1") {
				return `{"better":"first","why":"x"}`
			}
			return "```json\n{\"better\":\"second\",\"why\":\"x\"}\n```"
		}, "C1"},
		{"always the first", func(_, _ string) string { return `{"better":"first","why":"it is first"}` }, ""},
		{"equal", func(_, _ string) string { return `{"better":"equal"}` }, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			y, _, ws := ground(t, judge(c.pick))
			go y.work()
			id := setUp(t, y, ws, Row{"decides": "model"}, 2, 2, 8)
			ids, _ := y.a.DB.All("SELECT id FROM yard_candidates ORDER BY id")
			y.must(t, func(tx store) error {
				con, _ := y.load(tx, ws, id)
				return y.openFinal(tx, con, []int64{ids[0].I("id"), ids[1].I("id")})
			})
			y.ask(t, id)
			con := y.idle(t, id)
			r, _ := y.a.DB.One("SELECT * FROM yard_rounds WHERE contest_id=?", id)
			o := readOutcome(r)
			if con.S("phase") != "done" || o == nil {
				t.Fatal("no outcome", con, r)
			}
			won := ""
			if o.Winner >= 0 {
				won = o.Labels[o.Winner]
			}
			if won != c.won || (con.I("champion_id") > 0) != (c.won != "") {
				t.Errorf("winner %q, says %s", won, o.Says())
			}
			if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_votes WHERE kind='model'"); n != 16 {
				t.Error("judgements", n)
			}
		})
	}
	t.Run("nonsense stops the round", func(t *testing.T) {
		s := judge(func(_, _ string) string { return "I prefer C1, obviously." })
		y, _, ws := ground(t, s)
		y.workers = 1
		go y.work()
		id := setUp(t, y, ws, Row{"decides": "model"}, 2, 10, 0)
		y.draw(t, id)
		y.ask(t, id)
		con := y.idle(t, id)
		if n := len(s.all()); n != 23 || !strings.Contains(con.S("note"), "three judgements") {
			t.Errorf("%d requests: %s", n, con.S("note"))
		}
		if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_votes"); n != 0 {
			t.Error("votes", n)
		}
	})
}

func TestFailures(t *testing.T) {
	for _, c := range []struct {
		name         string
		code, asked  int
		spent, state string
	}{{"refused key", 401, 1, "no", "failed"}, {"broken service", 500, 3, "no", "failed"}, {"gateway gave up", 504, 3, "yes", "lost"}} {
		t.Run(c.name, func(t *testing.T) {
			s := newService(t, func(int, string) (int, string) { return c.code, "secret detail of the service" })
			y, _, ws := ground(t, s)
			y.workers = 1
			go y.work()
			id := setUp(t, y, ws, Row{"decides": "rules", "rules": `{"number":true}`, "price_in": 1000}, 2, 5, 0)
			y.draw(t, id)
			y.ask(t, id)
			con := y.idle(t, id)
			if n := len(s.all()); n != c.asked || (con.I("spent") > 0) != (c.spent == "yes") || con.I("held") != 0 {
				t.Errorf("%d requests, %v", n, con)
			}
			if !strings.HasPrefix(con.S("note"), "Stopped") || strings.Contains(con.S("note"), "secret") || strings.Contains(con.S("note"), s.URL) {
				t.Error(con.S("note"))
			}
			if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE state=?", c.state); n != int64(c.asked) {
				t.Error(c.state, n)
			}
		})
	}
	t.Run("too many at once", func(t *testing.T) {
		s := newService(t, func(n int, _ string) (int, string) {
			if n == 1 {
				return 429, ""
			}
			return 200, "1"
		})
		y, _, ws := ground(t, s)
		y.workers = 1
		go y.work()
		id := setUp(t, y, ws, Row{"decides": "rules", "rules": `{"number":true}`}, 2, 1, 0)
		y.draw(t, id)
		y.ask(t, id)
		con := y.idle(t, id)
		if n := len(s.all()); n != 3 || con.I("used_calls") != 2 || y.a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE state='done'") != 2 {
			t.Error(n, con)
		}
	})
}

func TestProposalsNeverSeeSealedExamples(t *testing.T) {
	s := newService(t, say(`{"candidates":[{"name":"New","prompt":"A new prompt {{input}}","why":"shorter"},{"name":"Twin","prompt":"Prompt 1: {{input}}"},{"name":"","prompt":""}]}`))
	y, _, ws := ground(t, s)
	id := setUp(t, y, ws, nil, 2, 3, 6)
	w, _ := y.a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	c := &platform.Ctx{App: y.a, WS: w, User: Row{"id": int64(1), "name": "Test Person"}, R: httptest.NewRequest("GET", "/", nil)}
	if err := y.think(c, Row{"id": id}, 3, "", "short"); err != nil {
		t.Fatal(err)
	}
	y.idle(t, id)
	sent := strings.Join(s.all(), "\n")
	es, _ := y.a.DB.All("SELECT * FROM yard_examples")
	for _, e := range es {
		if in := strings.Contains(sent, `\"`+e.S("input")+`\"`); in == e.B("sealed") {
			t.Errorf("%s: sealed %v, sent %v", e.S("input"), e.B("sealed"), in)
		}
	}
	if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_ideas"); n != 1 {
		t.Error("a twin or an empty prompt came through", n)
	}
}

func TestSmallAndEmpty(t *testing.T) {
	y, _, ws := ground(t, nil)
	for _, c := range [][3]int{{0, 0, 0}, {1, 1, 0}, {2, 0, 1}} { // too little for a round
		id := setUp(t, y, ws, nil, c[0], c[1], c[2])
		if err := y.change(func(tx store) error { con, _ := y.load(tx, ws, id); return y.practice(tx, con) }); err == nil {
			t.Error("a round was drawn with", c)
		}
		if _, err := y.standings(y.con(t, id)); err != nil {
			t.Error(err)
		}
	}
	// everybody answers nothing at all: identical answers are ties, and nobody has to judge
	id := setUp(t, y, ws, nil, 3, 1, 8)
	fill := func() {
		y.must(t, func(tx store) error {
			con, _ := y.load(tx, ws, id)
			r, _ := openRound(tx, id)
			rs, err := tx.All(needed, r.I("id"), "people")
			if err != nil {
				return err
			}
			for _, q := range rs {
				if err := y.putAnswer(tx, con, q.I("c"), q.I("e"), "", "empty", 0); err != nil {
					return err
				}
			}
			return y.settle(tx, con)
		})
	}
	y.draw(t, id)
	fill()
	y.must(t, func(tx store) error {
		con, _ := y.load(tx, ws, id)
		cs, _ := tx.All("SELECT id FROM yard_candidates WHERE contest_id=?", id)
		return y.openFinal(tx, con, []int64{cs[0].I("id"), cs[1].I("id"), cs[2].I("id")})
	})
	fill()
	con := y.con(t, id)
	r, _ := y.a.DB.One("SELECT * FROM yard_rounds WHERE contest_id=? AND kind='final'", id)
	o := readOutcome(r)
	if con.S("phase") != "done" || con.I("champion_id") != 0 || o == nil || o.Winner != -1 || len(o.Best) != 3 {
		t.Fatal(con, r)
	}
	st, err := y.standings(con)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range st.Rows {
		if l.R() != 1000 || l.Status != "in" {
			t.Error(l)
		}
	}
	// an answer that exists cannot be replaced
	if err := y.change(func(tx store) error {
		a, _ := tx.One("SELECT candidate_id,example_id FROM yard_answers WHERE contest_id=?", id)
		return y.putAnswer(tx, con, a.I("candidate_id"), a.I("example_id"), "better", "pasted", 0)
	}); err == nil {
		t.Error("an answer was replaced")
	}
}

func TestSidesAreMixed(t *testing.T) {
	y, _, _ := ground(t, nil)
	left, apart := 0, 0
	for p := range int64(1000) {
		left += btoi(y.turned(p, 1))
		apart += btoi(y.turned(p, 1) != y.turned(p, 2))
	}
	if left < 400 || left > 600 || apart < 400 || apart > 600 {
		t.Error(left, apart)
	}
}

func TestDemo(t *testing.T) {
	a := Brand.Plans
	for _, p := range a {
		if len(p.Limits) != 4 {
			t.Error(p.Key, "lacks a limit")
		}
	}
	for i, o := range orders { // what the demo calls the right total is the right total
		_, _, _, total := o.sums(0)
		if n, ok := contest.LastNumber(o.answer(2)); !ok || n.FloatString(2) != cents(total) {
			t.Error(i, o.answer(2))
		}
	}
	y, _, ws := ground(t, nil)
	for i, r := range []string{"manager", "editor"} {
		u, err := y.a.CreateUser("Demo", fmt.Sprintf("demo%d@example.com", i), "a long password", "user")
		if err != nil {
			t.Fatal(err)
		}
		if err := y.a.AddMember(ws, u, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Seed(y.a, ws, 1); err != nil {
		t.Fatal(err)
	}
	if n := y.a.DB.Int("SELECT COUNT(*) FROM yard_contests WHERE champion_id>0"); n != 1 {
		t.Error("champions", n)
	}
}
