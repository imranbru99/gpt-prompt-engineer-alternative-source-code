package app

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// Line is one candidate in the table of a contest.
type Line struct {
	ID                 int64
	Label, Status, Why string
	Champion, Played   bool
	contest.Standing
	Won10         string // points of ten against an average candidate
	Won           string
	Length        int64 // average characters of an answer
	Prompt        int64 // characters of the prompt
	Thousand      int64 // billionths for a thousand answers, 0 when there is no price
	Counted       bool
	Rate          int64 // share of answers that keep all rules, in percent, or -1
	LoX, HiX, AtX int64 // positions on the drawn scale, in percent
}

// Table is the state of a contest after all finished rounds.
type Table struct {
	Rows     []Line
	Examples int
	Pairs    int
	Rounds   int
	Leader   *Line
	Ahead    bool // the range of the leader does not touch the next one
	Low, Top int64
	stats    *contest.Table
	index    map[int64]int
}

// points is what candidate A got in a pair, in sixtieths from -60 to 60, or false when the pair was not decided.
func points(votes []Row, kind string) (int, bool) {
	val := map[string]int{"a": 1, "b": -1, "tie": 0}
	sum, n, seen := 0, 0, []int{}
	for _, v := range votes {
		if v.S("kind") == kind {
			sum, n = sum+val[v.S("side")], n+1
			seen = append(seen, val[v.S("side")])
		}
	}
	switch {
	case n == 0:
		return 0, false
	case kind == "model":
		if n < 2 {
			return 0, false
		}
		if seen[0] != seen[1] { // the order of the answers decided, so nobody did
			return 0, true
		}
		return seen[0] * contest.Unit, true
	}
	return sum * contest.Unit / n, true
}

func voteMap(t store, con int64) (map[int64][]Row, error) {
	vs, err := t.All("SELECT pair_id,kind,side,user_id,reason,own,swapped FROM yard_votes WHERE contest_id=? ORDER BY id", con)
	out := map[int64][]Row{}
	for _, v := range vs {
		out[v.I("pair_id")] = append(out[v.I("pair_id")], v)
	}
	return out, err
}

type game struct {
	example, a, b int64
	points        int
}

// games lists every decided comparison of finished rounds. round limits the list to one round.
func (y *yard) games(t store, con Row, round int64) ([]game, error) {
	id, out := con.I("id"), []game{}
	if con.S("decides") == "rules" {
		rules := rulesOf(con)
		rs, err := t.All("SELECT DISTINCT w.candidate_id,w.example_id,w.body,e.expected FROM yard_rounds r JOIN yard_round_examples x ON x.round_id=r.id JOIN yard_round_cands k ON k.round_id=r.id JOIN yard_answers w ON w.example_id=x.example_id AND w.candidate_id=k.candidate_id AND w.state='done' JOIN yard_examples e ON e.id=w.example_id WHERE r.contest_id=?1 AND r.status='done' AND (?2=0 OR r.id=?2) ORDER BY w.example_id,w.candidate_id", id, round)
		if err != nil {
			return nil, err
		}
		pass := make([]bool, len(rs))
		for i, r := range rs {
			pass[i], _ = rules.Check(r.S("body"), r.S("expected"))
		}
		for i := range rs {
			for j := i + 1; j < len(rs) && rs[j].I("example_id") == rs[i].I("example_id"); j++ {
				p := 0
				if pass[i] && !pass[j] {
					p = contest.Unit
				} else if pass[j] && !pass[i] {
					p = -contest.Unit
				}
				out = append(out, game{rs[i].I("example_id"), rs[i].I("candidate_id"), rs[j].I("candidate_id"), p})
			}
		}
		return out, nil
	}
	kind := "person"
	if con.S("decides") == "model" {
		kind = "model"
	}
	votes, err := voteMap(t, id)
	if err != nil {
		return nil, err
	}
	ps, err := t.All("SELECT p.* FROM yard_pairs p JOIN yard_rounds r ON r.id=p.round_id WHERE p.contest_id=?1 AND r.status='done' AND (?2=0 OR r.id=?2) ORDER BY p.id", id, round)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		n, ok := points(votes[p.I("id")], kind)
		if p.B("same") {
			n, ok = 0, true
		}
		if ok {
			out = append(out, game{p.I("example_id"), p.I("a_id"), p.I("b_id"), n})
		}
	}
	return out, nil
}

func hashGames(gs []contest.Game, n int, seed uint64, more string) string {
	return platform.Hash(fmt.Sprint(gs, n, seed, more))
}

// cached keeps the last tables, because a page is often opened again before anything changed.
func (y *yard) cached(key string, make func() *contest.Table) *contest.Table {
	y.memo.Lock()
	t := y.tabs[key]
	y.memo.Unlock()
	if t != nil {
		return t
	}
	t = make()
	y.memo.Lock()
	if len(y.tabs) > 200 {
		clear(y.tabs)
	}
	y.tabs[key] = t
	y.memo.Unlock()
	return t
}

func (y *yard) standings(con Row) (*Table, error) { return y.stand(y.a.DB, con) }

func (y *yard) stand(t store, con Row) (*Table, error) {
	id := con.I("id")
	cs, err := t.All("SELECT id,label,status,why,length(body) AS size FROM yard_candidates WHERE contest_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	gs, err := y.games(t, con, 0)
	if err != nil {
		return nil, err
	}
	out := &Table{index: map[int64]int{}, Pairs: len(gs), Rounds: int(t.Int("SELECT COUNT(*) FROM yard_rounds WHERE contest_id=? AND status='done'", id))}
	for i, c := range cs {
		out.index[c.I("id")] = i
	}
	games := []contest.Game{}
	for _, g := range gs {
		a, okA := out.index[g.a]
		b, okB := out.index[g.b]
		if okA && okB {
			games = append(games, contest.Game{Example: int(g.example), A: a, B: b, Share: float64(g.points+contest.Unit) / (2 * contest.Unit)})
		}
	}
	if len(cs) == 0 {
		return out, nil
	}
	seed := seedOf(con)
	out.stats = y.cached(hashGames(games, len(cs), seed, "table"), func() *contest.Table { return contest.Rate(games, len(cs), seed) })
	out.Examples = out.stats.Examples
	sizes, err := t.All("SELECT candidate_id,AVG(length(body)) AS len,AVG(tokens_in) AS tin,AVG(tokens_out) AS tout,MIN(counted) AS counted FROM yard_answers WHERE contest_id=? AND state='done' GROUP BY candidate_id", id)
	if err != nil {
		return nil, err
	}
	size := map[int64]Row{}
	for _, s := range sizes {
		size[s.I("candidate_id")] = s
	}
	rates, err := y.keeps(t, con)
	if err != nil {
		return nil, err
	}
	for i, c := range cs {
		s := out.stats.Rows[i]
		l := Line{ID: c.I("id"), Label: c.S("label"), Status: c.S("status"), Why: c.S("why"), Champion: con.I("champion_id") == c.I("id"), Standing: s, Played: s.Games > 0, Prompt: c.I("size"), Rate: -1}
		l.Won10, l.Won = fmt.Sprintf("%.1f", s.Share*10), strings.TrimSuffix(fmt.Sprintf("%.1f", s.Won), ".0")
		if z := size[l.ID]; z != nil {
			l.Length, l.Counted = z.I("len"), z.B("counted")
			tin, _ := z["tin"].(float64)
			tout, _ := z["tout"].(float64)
			l.Thousand = int64(1000 * (tin*float64(con.I("price_in")) + tout*float64(con.I("price_out"))))
		}
		if r, ok := rates[l.ID]; ok {
			l.Rate = r
		}
		out.Rows = append(out.Rows, l)
	}
	slices.SortStableFunc(out.Rows, func(a, b Line) int {
		if a.Played != b.Played {
			if a.Played {
				return -1
			}
			return 1
		}
		return int(math.Copysign(1, b.Rating-a.Rating)) * btoi(a.Rating != b.Rating)
	})
	lo, hi := 900.0, 1100.0
	for _, l := range out.Rows {
		if l.Played {
			lo, hi = min(lo, l.Lo), max(hi, l.Hi)
		}
	}
	lo, hi = max(lo, 300), min(hi, 1700)
	at := func(v float64) int64 { return int64(max(0, min(100, 100*(v-lo)/(hi-lo)))) }
	out.Low, out.Top = int64(lo), int64(hi)
	for i := range out.Rows {
		l := &out.Rows[i]
		l.LoX, l.HiX, l.AtX = at(l.Lo), at(l.Hi), at(l.Rating)
	}
	for i := range out.Rows {
		l := &out.Rows[i]
		if l.Played && l.Status == "in" {
			if out.Leader == nil {
				out.Leader, out.Ahead = l, true
			} else if l.Hi >= out.Leader.Lo {
				out.Ahead = false
			}
		}
	}
	return out, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// keeps is the share of answers that keep all rules, for each candidate. Answers that wait for a judge are left out.
func (y *yard) keeps(t store, con Row) (map[int64]int64, error) {
	rules, out := rulesOf(con), map[int64]int64{}
	if !rules.Any() {
		return out, nil
	}
	rs, err := t.All("SELECT w.candidate_id,w.body,e.expected FROM yard_answers w JOIN yard_examples e ON e.id=w.example_id WHERE w.contest_id=? AND w.state='done' AND NOT EXISTS(SELECT 1 FROM yard_round_examples x JOIN yard_rounds r ON r.id=x.round_id WHERE x.example_id=w.example_id AND r.status='open')", con.I("id"))
	if err != nil {
		return nil, err
	}
	n, ok := map[int64]int64{}, map[int64]int64{}
	for _, r := range rs {
		n[r.I("candidate_id")]++
		if pass, _ := rules.Check(r.S("body"), r.S("expected")); pass {
			ok[r.I("candidate_id")]++
		}
	}
	for k, v := range n {
		out[k] = (200*ok[k] + v) / (2 * v)
	}
	return out, nil
}

// Effect is what one part does compared with the other parts of its kind.
type Effect struct {
	contest.Standing
	Points        string
	LoP, HiP      string
	LoX, HiX, AtX int64
	Says          string
}

func (y *yard) partTable(con Row, ps []Row) (map[int64]*Effect, int, error) {
	out := map[int64]*Effect{}
	cs, err := y.a.DB.All("SELECT id,parts FROM yard_candidates WHERE contest_id=? AND parts<>'' ORDER BY id", con.I("id"))
	if err != nil || len(cs) == 0 {
		return out, 0, err
	}
	gs, err := y.games(y.a.DB, con, 0)
	if err != nil {
		return nil, 0, err
	}
	at, groups := map[int64]int{}, [][]int{}
	for _, s := range slots {
		g := []int{}
		for _, p := range ps {
			if p.S("slot") == s {
				at[p.I("id")] = len(at)
				g = append(g, at[p.I("id")])
			}
		}
		if len(g) > 0 {
			groups = append(groups, g)
		}
	}
	index, feats := map[int64]int{}, [][]int{}
	for i, c := range cs {
		index[c.I("id")] = i
		f := []int{}
		use := partsOf(c)
		for _, s := range slots {
			if k, ok := at[use[s]]; ok {
				f = append(f, k)
			}
		}
		feats = append(feats, f)
	}
	games := []contest.Game{}
	for _, g := range gs {
		a, okA := index[g.a]
		b, okB := index[g.b]
		if okA && okB {
			games = append(games, contest.Game{Example: int(g.example), A: a, B: b, Share: float64(g.points+contest.Unit) / (2 * contest.Unit)})
		}
	}
	if len(games) == 0 {
		return out, len(cs), nil
	}
	tab := y.cached(hashGames(games, len(at), seedOf(con), fmt.Sprint(feats, groups)), func() *contest.Table { return contest.RateParts(games, feats, len(at), groups, seedOf(con)) })
	span := 100.0
	for _, r := range tab.Rows {
		if r.Games > 0 {
			span = max(span, 1000-r.Lo, r.Hi-1000)
		}
	}
	span = min(span, 700)
	sign := func(v float64) string { return strings.Replace(fmt.Sprintf("%+.0f", v-1000), "-", "−", 1) }
	for id, k := range at {
		r := tab.Rows[k]
		alone := false
		for _, g := range groups {
			alone = alone || len(g) == 1 && g[0] == k
		}
		if r.Games == 0 || alone {
			continue
		}
		x := func(v float64) int64 { return int64(max(0, min(100, 50+50*(v-1000)/span))) }
		e := &Effect{Standing: r, Points: sign(r.Rating), LoP: sign(r.Lo), HiP: sign(r.Hi), LoX: x(r.Lo), HiX: x(r.Hi), AtX: x(r.Rating)}
		switch {
		case r.Lo > 1000:
			e.Says = "helps"
		case r.Hi < 1000:
			e.Says = "hurts"
		default:
			e.Says = "no clear effect"
		}
		out[id] = e
	}
	return out, len(cs), nil
}

// ---- the outcome of a final

// Outcome is a verdict with the names of the finalists, as it is stored.
type Outcome struct {
	contest.Verdict
	IDs     []int64
	Labels  []string
	Stopped bool
}

func (y *yard) decide(t store, con, round Row) (Outcome, error) {
	o := Outcome{}
	cs, err := t.All("SELECT x.id,x.label FROM yard_round_cands k JOIN yard_candidates x ON x.id=k.candidate_id WHERE k.round_id=? ORDER BY x.id", round.I("id"))
	if err != nil {
		return o, err
	}
	pos := map[int64]int{}
	for i, c := range cs {
		o.IDs, o.Labels = append(o.IDs, c.I("id")), append(o.Labels, c.S("label"))
		pos[c.I("id")] = i
	}
	gs, err := y.games(t, con, round.I("id"))
	if err != nil {
		return o, err
	}
	by := map[[2]int][]int{}
	for _, g := range gs {
		a, b, p := pos[g.a], pos[g.b], g.points
		if a > b {
			a, b, p = b, a, -p
		}
		by[[2]int{a, b}] = append(by[[2]int{a, b}], p)
	}
	n := int(t.Int("SELECT COUNT(*) FROM yard_round_examples WHERE round_id=?", round.I("id")))
	o.Verdict = contest.Decide(len(cs), n, func(a, b int) []int { return by[[2]int{a, b}] })
	return o, nil
}

func readOutcome(r Row) *Outcome {
	if r == nil || r.S("verdict") == "" {
		return nil
	}
	o := &Outcome{}
	if json.Unmarshal([]byte(r.S("verdict")), o) != nil || len(o.IDs) == 0 {
		return nil
	}
	return o
}

// Says puts the outcome into words that promise no more than the numbers do.
func (o *Outcome) Says() string {
	ex := fmt.Sprintf("%d sealed examples", o.Examples)
	if o.Examples == 1 {
		ex = "one sealed example"
	}
	if o.Stopped {
		return "The final was stopped, so it has no result."
	}
	if o.Winner >= 0 {
		return o.Labels[o.Winner] + " is the clear winner on " + ex + "."
	}
	if len(o.Best) == len(o.IDs) {
		return "No clear winner yet. On " + ex + " none of the finalists was clearly better than another."
	}
	names := []string{}
	for _, i := range o.Best {
		names = append(names, o.Labels[i])
	}
	if len(names) == 0 {
		return "No clear winner yet. The finalists beat each other in a circle."
	}
	if len(names) == 1 {
		return "No clear winner yet. " + names[0] + " was beaten by nobody, but it did not clearly beat all others."
	}
	last := names[len(names)-1]
	return "No clear winner yet. Between " + strings.Join(names[:len(names)-1], ", ") + " and " + last + " no clear difference was found on " + ex + "."
}

// View is one duel for the page.
type View struct {
	A, B, Better   string
	Won, Lost, Tie int
	Share, Lo, Hi  int64
	Chance         string
	Clear          bool
}

// Duels lists the results of the finalists against each other, the better one first.
func (o *Outcome) Views() []View {
	out := []View{}
	for _, d := range o.Duels {
		a, b := d.A, d.B
		v := View{Won: d.Won, Lost: d.Lost, Tie: d.Tie, Share: pc(d.Share), Lo: pc(d.Lo), Hi: pc(d.Hi), Clear: d.Clear, Chance: chance(d.P)}
		if d.Share < 0.5 {
			a, b = b, a
			v.Won, v.Lost, v.Share, v.Lo, v.Hi = d.Lost, d.Won, pc(1-d.Share), pc(1-d.Hi), pc(1-d.Lo)
		}
		v.A, v.B = o.Labels[a], o.Labels[b]
		out = append(out, v)
	}
	return out
}

func pc(v float64) int64 { return int64(math.Round(v * 100)) }

func chance(p float64) string {
	switch {
	case p >= 0.9995:
		return "100 in 100"
	case p >= 0.001:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", p*100), ".0") + " in 100"
	}
	return "less than 1 in 1,000"
}

// shown lists the answers of a candidate that may be read now, and the number of those that wait for judges.
func (y *yard) shown(con Row, cand int64) ([]Row, int, error) {
	rs, err := y.a.DB.All("SELECT w.*,e.n,e.input,e.expected,e.sealed,e.opened_at FROM yard_answers w JOIN yard_examples e ON e.id=w.example_id WHERE w.candidate_id=? AND w.contest_id=? ORDER BY e.n", cand, con.I("id"))
	if err != nil {
		return nil, 0, err
	}
	hide, err := y.hidden(con.I("id"))
	if err != nil {
		return nil, 0, err
	}
	rules, out, closed := rulesOf(con), []Row{}, 0
	for _, r := range rs {
		if hide[[2]int64{cand, r.I("example_id")}] || !open(r) {
			closed++
			continue
		}
		if rules.Any() && r.S("state") == "done" {
			ok, f := rules.Check(r.S("body"), r.S("expected"))
			r["checked"], r["ok"], r["findings"] = int64(1), ok, f
		}
		out = append(out, r)
	}
	return out, closed, nil
}

// Wide is the length of the range on the drawn scale.
func (l Line) Wide() int64 { return max(1, l.HiX-l.LoX) }

// Wide is the length of the range on the drawn scale.
func (e Effect) Wide() int64 { return max(1, e.HiX-e.LoX) }

// Cost is the price of a thousand answers in words. More than three digits would pretend to know too much.
func (l Line) Cost() string {
	unit := int64(1)
	for l.Thousand/unit >= 1000 {
		unit *= 10
	}
	return usd((l.Thousand + unit/2) / unit * unit)
}

// R, L and H are the rounded rating and its range.
func (l Line) R() int64 { return int64(l.Rating + 0.5) }
func (l Line) L() int64 { return int64(l.Lo + 0.5) }
func (l Line) H() int64 { return int64(l.Hi + 0.5) }

// Wide is the length of the range on the drawn scale.
func (v View) Wide() int64 { return max(1, v.Hi-v.Lo) }
