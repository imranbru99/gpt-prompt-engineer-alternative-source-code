package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// Progress says how far a round is.
type Progress struct {
	Answers, Need   int64 // answers that exist and are needed
	Failed          int64
	Judged, Pairs   int64 // comparisons decided by whoever decides
	Second, Seconds int64 // comparisons with a second opinion
	Ready           int64 // pairs that people can judge now
	byRules         bool
}

// Percent is the share of the work that is done.
func (p Progress) Percent() int64 {
	if p.Need+p.Pairs == 0 {
		return 0
	}
	return 100 * (p.Answers + p.Judged) / (p.Need + p.Pairs)
}

// Missing is the number of answers that nobody has given yet.
func (p Progress) Missing() int64 { return p.Need - p.Answers }

const needed = `SELECT a_id AS c,example_id AS e FROM yard_pairs WHERE round_id=?1 AND (people='open' OR model='open') UNION SELECT b_id,example_id FROM yard_pairs WHERE round_id=?1 AND (people='open' OR model='open') UNION SELECT k.candidate_id,x.example_id FROM yard_round_cands k JOIN yard_round_examples x ON x.round_id=k.round_id WHERE k.round_id=?1 AND ?2='rules'`

const allNeeded = `SELECT a_id AS c,example_id AS e FROM yard_pairs WHERE round_id=?1 AND (people<>'dropped' AND people<>'' OR model<>'dropped' AND model<>'') UNION SELECT b_id,example_id FROM yard_pairs WHERE round_id=?1 AND (people<>'dropped' AND people<>'' OR model<>'dropped' AND model<>'') UNION SELECT k.candidate_id,x.example_id FROM yard_round_cands k JOIN yard_round_examples x ON x.round_id=k.round_id WHERE k.round_id=?1 AND ?2='rules'`

func (y *yard) progress(t store, con, round Row) Progress {
	id, by := round.I("id"), con.S("decides")
	p := Progress{byRules: by == "rules"}
	p.Need = t.Int("SELECT COUNT(*) FROM ("+allNeeded+")", id, by)
	p.Answers = t.Int("SELECT COUNT(*) FROM ("+allNeeded+") q JOIN yard_answers w ON w.candidate_id=q.c AND w.example_id=q.e AND w.state='done'", id, by)
	p.Failed = t.Int("SELECT COUNT(*) FROM ("+allNeeded+") q JOIN yard_answers w ON w.candidate_id=q.c AND w.example_id=q.e AND w.state IN ('failed','lost')", id, by) + t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND model='open' AND (m0 IN ('failed','lost') OR m1 IN ('failed','lost'))", id)
	if by != "rules" {
		main, other := "people", "model"
		if by == "model" {
			main, other = "model", "people"
		}
		p.Pairs = t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND "+main+"<>'dropped'", id)
		p.Judged = t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND "+main+"='done'", id)
		p.Seconds = t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND "+other+" IN ('open','done')", id)
		p.Second = t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND "+other+"='done'", id)
		p.Ready = t.Int("SELECT COUNT(*) FROM yard_pairs p JOIN yard_answers a ON a.candidate_id=p.a_id AND a.example_id=p.example_id AND a.state='done' JOIN yard_answers b ON b.candidate_id=p.b_id AND b.example_id=p.example_id AND b.state='done' WHERE p.round_id=? AND p.people='open'", id)
	}
	return p
}

func openRound(t store, con int64) (Row, error) {
	return t.One("SELECT * FROM yard_rounds WHERE contest_id=? AND status='open'", con)
}

func ints(rs []Row, k string) []int {
	out := []int{}
	for _, r := range rs {
		out = append(out, int(r.I(k)))
	}
	return out
}

func (y *yard) addRound(t store, con Row, kind string, examples, cands []int, bouts []contest.Bout) (int64, error) {
	id := con.I("id")
	n := t.Int("SELECT COUNT(*) FROM yard_rounds WHERE contest_id=? AND season=? AND kind=?", id, con.I("season"), kind) + 1
	rid, err := t.Insert("yard_rounds", Row{"workspace_id": con.I("workspace_id"), "contest_id": id, "season": con.I("season"), "n": n, "kind": kind, "created_at": platform.Now()})
	if err != nil {
		return 0, err
	}
	for _, e := range examples {
		if _, err := t.Insert("yard_round_examples", Row{"round_id": rid, "example_id": e, "workspace_id": con.I("workspace_id"), "contest_id": id}); err != nil {
			return 0, err
		}
	}
	for _, c := range cands {
		if _, err := t.Insert("yard_round_cands", Row{"round_id": rid, "candidate_id": c, "workspace_id": con.I("workspace_id"), "contest_id": id}); err != nil {
			return 0, err
		}
	}
	people, model := "", ""
	if con.S("decides") == "people" || con.S("second") == "people" {
		people = "open"
	}
	if con.S("decides") == "model" || con.S("second") == "model" {
		model = "open"
	}
	for _, b := range bouts {
		if _, err := t.Insert("yard_pairs", Row{"workspace_id": con.I("workspace_id"), "contest_id": id, "round_id": rid, "example_id": b.Example, "a_id": b.A, "b_id": b.B, "code": platform.Token(12), "people": people, "model": model}); err != nil {
			return 0, err
		}
	}
	return rid, nil
}

// practice draws the next round on open examples.
func (y *yard) practice(t store, con Row) error {
	id := con.I("id")
	if con.S("phase") != "practice" {
		return bad("Practice is over. Start a new season to go on.")
	}
	if r, err := openRound(t, id); err != nil || r != nil {
		if err == nil {
			err = bad("Finish the open round first.")
		}
		return err
	}
	cs, err := t.All("SELECT id FROM yard_candidates WHERE contest_id=? AND status='in' ORDER BY id", id)
	if err != nil {
		return err
	}
	if len(cs) < 2 {
		return bad("A round needs at least two candidates.")
	}
	es, err := t.All("SELECT e.id,(SELECT COUNT(*) FROM yard_round_examples r WHERE r.example_id=e.id) AS used FROM yard_examples e WHERE e.contest_id=? AND e.sealed=0 ORDER BY e.id", id)
	if err != nil {
		return err
	}
	if len(es) == 0 {
		return bad("A round needs at least one example that is not sealed.")
	}
	round := uint64(t.Int("SELECT COUNT(*) FROM yard_rounds WHERE contest_id=?", id))
	rng := contest.Rand(seedOf(con), 100+round)
	rng.Shuffle(len(es), func(i, j int) { es[i], es[j] = es[j], es[i] })
	cands, per := ints(cs, "id"), int(con.I("per_round"))
	examples, bouts := []int{}, []contest.Bout{}
	if con.S("decides") == "rules" {
		have, err := t.All("SELECT DISTINCT k.candidate_id AS c,x.example_id AS e FROM yard_rounds r JOIN yard_round_cands k ON k.round_id=r.id JOIN yard_round_examples x ON x.round_id=r.id WHERE r.contest_id=? AND r.status='done'", id)
		if err != nil {
			return err
		}
		seen := map[[2]int64]bool{}
		for _, h := range have {
			seen[[2]int64{h.I("e"), h.I("c")}] = true
		}
		lack := map[int64]int{}
		for _, e := range es {
			for _, c := range cs {
				if !seen[[2]int64{e.I("id"), c.I("id")}] {
					lack[e.I("id")]++
				}
			}
		}
		slices.SortStableFunc(es, func(a, b Row) int { return lack[b.I("id")] - lack[a.I("id")] })
		for _, e := range es {
			if lack[e.I("id")] > 0 && len(examples) < per {
				examples = append(examples, int(e.I("id")))
			}
		}
	} else {
		slices.SortStableFunc(es, func(a, b Row) int { return int(a.I("used") - b.I("used")) })
		old, err := t.All("SELECT example_id,a_id,b_id FROM yard_pairs WHERE contest_id=?", id)
		if err != nil {
			return err
		}
		done, met := map[[3]int64]bool{}, map[[2]int64]int{}
		for _, p := range old {
			done[[3]int64{p.I("example_id"), p.I("a_id"), p.I("b_id")}] = true
			met[[2]int64{p.I("a_id"), p.I("b_id")}]++
		}
		st, err := y.stand(t, con)
		if err != nil {
			return err
		}
		ranked := []int{}
		if st.Pairs > 0 {
			for _, l := range st.Rows {
				ranked = append(ranked, int(l.ID))
			}
		}
		for _, e := range es {
			if len(examples) == per {
				break
			}
			got := contest.Draw([]int{int(e.I("id"))}, cands, ranked, func(a, b int) int { return met[[2]int64{int64(min(a, b)), int64(max(a, b))}] },
				func(e, a, b int) bool { return done[[3]int64{int64(e), int64(min(a, b)), int64(max(a, b))}] }, rng)
			for _, b := range got {
				met[[2]int64{int64(b.A), int64(b.B)}]++
			}
			if len(got) > 0 {
				examples, bouts = append(examples, int(e.I("id"))), append(bouts, got...)
			}
		}
	}
	if len(examples) == 0 {
		return bad("Everybody has met on every open example. Add examples, or go on to the final.")
	}
	if _, err := y.addRound(t, con, "practice", examples, cands, bouts); err != nil {
		return err
	}
	if err := y.log(t, con, "Practice round drawn: %d candidates, %d examples", len(cands), len(examples)); err != nil {
		return err
	}
	return y.settle(t, con)
}

// openFinal breaks the seal. From here on the field is fixed, and the number of comparisons is known.
func (y *yard) openFinal(t store, con Row, ids []int64) error {
	id := con.I("id")
	if con.S("phase") != "practice" {
		return bad("This season has had its final. Start a new season first.")
	}
	if r, err := openRound(t, id); err != nil || r != nil {
		if err == nil {
			err = bad("Finish the open round first.")
		}
		return err
	}
	if len(ids) < 2 || len(ids) > 4 {
		return bad("Choose two to four finalists.")
	}
	cands := []int{}
	for _, c := range ids {
		if t.Int("SELECT COUNT(*) FROM yard_candidates WHERE id=? AND contest_id=? AND status='in'", c, id) == 0 || slices.Contains(cands, int(c)) {
			return bad("Choose finalists that are still in the contest.")
		}
		cands = append(cands, int(c))
	}
	slices.Sort(cands)
	es, err := t.All("SELECT id FROM yard_examples WHERE contest_id=? AND sealed=1 AND opened_at=0 ORDER BY id", id)
	if err != nil {
		return err
	}
	if len(es) == 0 {
		return bad("There is no sealed example. Add new ones and seal them, so that no prompt could be fitted to them.")
	}
	bouts := []contest.Bout{}
	if con.S("decides") != "rules" {
		for _, e := range es {
			for i, a := range cands {
				for _, b := range cands[i+1:] {
					bouts = append(bouts, contest.Bout{Example: int(e.I("id")), A: a, B: b})
				}
			}
		}
		// pairs come up in a drawn order, so that nobody can tell the finalists apart by their turn
		contest.Rand(seedOf(con), 9000+uint64(con.I("season"))).Shuffle(len(bouts), func(i, j int) { bouts[i], bouts[j] = bouts[j], bouts[i] })
	}
	if _, err := t.Run("UPDATE yard_contests SET phase='final' WHERE id=?", id); err != nil {
		return err
	}
	if _, err := t.Run("UPDATE yard_examples SET opened_at=? WHERE contest_id=? AND sealed=1 AND opened_at=0", platform.Now(), id); err != nil {
		return err
	}
	if _, err := y.addRound(t, con, "final", ints(es, "id"), cands, bouts); err != nil {
		return err
	}
	con["phase"] = "final"
	if err := y.log(t, con, "The seal is broken: final with %d candidates on %d examples", len(cands), len(es)); err != nil {
		return err
	}
	return y.settle(t, con)
}

// settle is called after every answer and judgement. It closes a round as soon as nothing is missing.
func (y *yard) settle(t store, con Row) error {
	id := con.I("id")
	r, err := openRound(t, id)
	if err != nil || r == nil {
		return err
	}
	// two identical answers are a tie, nobody has to look at them
	if _, err := t.Run("UPDATE yard_pairs SET same=1,people=CASE people WHEN 'open' THEN 'done' ELSE people END,model=CASE model WHEN 'open' THEN 'done' ELSE model END WHERE round_id=? AND same=0 AND (people='open' OR model='open') AND EXISTS(SELECT 1 FROM yard_answers a JOIN yard_answers b ON b.candidate_id=yard_pairs.b_id AND b.example_id=yard_pairs.example_id AND b.state='done' WHERE a.candidate_id=yard_pairs.a_id AND a.example_id=yard_pairs.example_id AND a.state='done' AND trim(a.body,char(9,10,13,32))=trim(b.body,char(9,10,13,32)))", r.I("id")); err != nil {
		return err
	}
	left := int64(0)
	if con.S("decides") == "rules" {
		left = t.Int("SELECT COUNT(*) FROM yard_round_cands k JOIN yard_round_examples x ON x.round_id=k.round_id WHERE k.round_id=? AND NOT EXISTS(SELECT 1 FROM yard_answers w WHERE w.candidate_id=k.candidate_id AND w.example_id=x.example_id AND w.state='done')", r.I("id"))
	} else {
		left = t.Int("SELECT COUNT(*) FROM yard_pairs WHERE round_id=? AND "+con.S("decides")+"='open'", r.I("id"))
	}
	if left > 0 {
		return nil
	}
	if _, err := t.Run("UPDATE yard_rounds SET status='done',done_at=? WHERE id=?", platform.Now(), r.I("id")); err != nil {
		return err
	}
	r["status"] = "done"
	ws, title, link := con.I("workspace_id"), con.S("title"), "/app/contests/"+itoa(id)
	if r.S("kind") == "final" {
		o, err := y.decide(t, con, r)
		if err != nil {
			return err
		}
		b, _ := json.Marshal(o)
		if _, err := t.Run("UPDATE yard_rounds SET verdict=? WHERE id=?", string(b), r.I("id")); err != nil {
			return err
		}
		if o.Winner >= 0 {
			if _, err := t.Run("UPDATE yard_contests SET champion_id=?,champion_why=?,champion_at=? WHERE id=?", o.IDs[o.Winner], o.Says(), platform.Now(), id); err != nil {
				return err
			}
		}
		if _, err := t.Run("UPDATE yard_contests SET phase='done',busy=0 WHERE id=?", id); err != nil {
			return err
		}
		y.tell = append(y.tell, func() { y.a.NotifyWorkspace(ws, "editor", "The final of “"+title+"” is over", link+"/final") })
		return y.log(t, con, "Final: %s", o.Says())
	}
	if err := y.log(t, con, "%s is over", roundName(r)); err != nil {
		return err
	}
	if con.B("auto_retire") {
		if err := y.retire(t, con); err != nil {
			return err
		}
	}
	y.tell = append(y.tell, func() { y.a.NotifyWorkspace(ws, "editor", roundName(r)+" of “"+title+"” is over", link) })
	return nil
}

// retire takes candidates out that are clearly behind the leader. Two always stay.
func (y *yard) retire(t store, con Row) error {
	st, err := y.stand(t, con)
	if err != nil || st.Leader == nil {
		return err
	}
	in, lead := 0, st.index[st.Leader.ID]
	for _, l := range st.Rows {
		in += btoi(l.Status == "in")
	}
	for i := len(st.Rows) - 1; i >= 0 && in > 2; i-- {
		l := st.Rows[i]
		if l.Status != "in" || l.Champion || !st.stats.Behind(st.index[l.ID], lead) {
			continue
		}
		why := fmt.Sprintf("clearly behind %s after %d examples", st.Leader.Label, l.Examples)
		if _, err := t.Run("UPDATE yard_candidates SET status='retired',why=? WHERE id=?", why, l.ID); err != nil {
			return err
		}
		if err := y.log(t, con, "%s retired: %s", l.Label, why); err != nil {
			return err
		}
		in--
	}
	return nil
}

func estTokens(s string) int64 { return int64(len(s)+3) / 4 }

// putAnswer stores an answer that did not come from the engine. It never replaces one that exists.
func (y *yard) putAnswer(t store, con Row, cand, ex int64, body, source string, author int64) error {
	x, err := t.One("SELECT body FROM yard_candidates WHERE id=? AND contest_id=?", cand, con.I("id"))
	if err != nil {
		return err
	}
	e, err := t.One("SELECT * FROM yard_examples WHERE id=? AND contest_id=?", ex, con.I("id"))
	if err != nil {
		return err
	}
	if x == nil || e == nil || !open(e) {
		return platform.ErrNotFound
	}
	if utf8.RuneCountInString(body) > 100_000 {
		return bad("An answer has at most 100,000 characters.")
	}
	n := estTokens(x.S("body") + e.S("input"))
	done, err := t.Changed("INSERT INTO yard_answers(workspace_id,contest_id,candidate_id,example_id,body,state,source,tokens_in,tokens_out,author_id,created_at) VALUES(?,?,?,?,?,'done',?,?,?,?,?) ON CONFLICT(candidate_id,example_id) DO UPDATE SET body=excluded.body,state='done',note='',source=excluded.source,tokens_in=excluded.tokens_in,tokens_out=excluded.tokens_out,author_id=excluded.author_id WHERE yard_answers.state IN ('failed','lost')",
		con.I("workspace_id"), con.I("id"), cand, ex, strings.ReplaceAll(body, "\r\n", "\n"), source, n, estTokens(body), author, platform.Now())
	if err == nil && done == 0 {
		err = bad("This answer exists already. An answer stays as it was given.")
	}
	return err
}

// missing lists the answers of the open round that people can give.
func (y *yard) missing(con Row, limit int) ([]Row, error) {
	r, err := openRound(y.a.DB, con.I("id"))
	if err != nil || r == nil {
		return nil, err
	}
	return y.a.DB.All("SELECT q.c,q.e,x.label,x.body AS prompt,e.n,e.input,w.state,w.note FROM ("+needed+") q JOIN yard_candidates x ON x.id=q.c JOIN yard_examples e ON e.id=q.e LEFT JOIN yard_answers w ON w.candidate_id=q.c AND w.example_id=q.e WHERE w.id IS NULL OR w.state IN ('failed','lost') ORDER BY x.id,e.n LIMIT ?3", r.I("id"), con.S("decides"), limit)
}

func (y *yard) roundRoutes() {
	a := y.a
	base := func(con Row) string { return "/app/contests/" + itoa(con.I("id")) }
	a.Member("GET /app/contests/{id}", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		st, err := y.standings(con)
		if err != nil {
			return err
		}
		rounds, err := a.DB.All("SELECT r.*,(SELECT COUNT(*) FROM yard_round_examples x WHERE x.round_id=r.id) AS examples,(SELECT COUNT(*) FROM yard_round_cands x WHERE x.round_id=r.id) AS cands,(SELECT COUNT(*) FROM yard_pairs x WHERE x.round_id=r.id) AS pairs FROM yard_rounds r WHERE r.contest_id=? ORDER BY r.id DESC", con.I("id"))
		if err != nil {
			return err
		}
		data := Row{"T": st, "Rounds": rounds, "Priced": con.I("price_in")+con.I("price_out") > 0, "Rules": rulesOf(con).Any()}
		for _, r := range rounds {
			r["name"] = roundName(r)
			if r.S("status") == "open" {
				p := y.progress(a.DB, con, r)
				data["Open"], data["P"] = r, p
				if data["Cost"], err = y.estimate(con, r); err != nil {
					return err
				}
				data["Mine"] = y.mineLeft(c, con)
			}
			if data["Final"] == nil && r.S("kind") == "final" {
				if o := readOutcome(r); o != nil {
					data["Final"] = o
				}
			}
		}
		if data["Log"], err = a.DB.All("SELECT * FROM yard_log WHERE contest_id=? ORDER BY id DESC LIMIT 12", con.I("id")); err != nil {
			return err
		}
		n := func(q string) int64 { return a.DB.Int("SELECT COUNT(*) FROM "+q, con.I("id")) }
		data["N"] = Row{"in": n("yard_candidates WHERE contest_id=? AND status='in'"), "practice": n("yard_examples WHERE contest_id=? AND sealed=0"), "sealed": n("yard_examples WHERE contest_id=? AND sealed=1 AND opened_at=0")}
		data["Ready"] = y.model(c.WS).Ready()
		data["Saved"], data["SpentX"] = y.saved(con), usd(con.I("spent"))
		data["Stamp"] = y.stamp(con.I("id"))
		if con.I("champion_id") > 0 {
			data["Champion"], _ = a.DB.One("SELECT id,label,body FROM yard_candidates WHERE id=?", con.I("champion_id"))
		}
		return y.page(c, con, "contest", "table", data)
	})
	a.Member("GET /app/contests/{id}/state", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		out := Row{"stamp": y.stamp(con.I("id")), "busy": con.B("busy"), "note": con.S("note"), "spent": usd(con.I("spent"))}
		if r, _ := openRound(a.DB, con.I("id")); r != nil {
			p := y.progress(a.DB, con, r)
			out["answers"], out["need"], out["judged"], out["pairs"], out["percent"] = p.Answers, p.Need, p.Judged, p.Pairs, p.Percent()
		}
		c.W.Header().Set("Cache-Control", "no-store")
		return c.JSON(200, out)
	})
	a.Member("POST /app/contests/{id}/round", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		if err := y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			return y.practice(t, con)
		}); err != nil {
			return err
		}
		return c.Go(base(con), "The round is drawn.")
	})
	a.Member("POST /app/contests/{id}/close", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		if err := y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			r, err := openRound(t, con.I("id"))
			if err != nil {
				return err
			}
			if r == nil || r.S("kind") != "practice" {
				return bad("Only a practice round can be closed early.")
			}
			if con.S("decides") == "rules" { // an example counts only with the answers of everybody
				if _, err := t.Run("DELETE FROM yard_round_examples WHERE round_id=?1 AND EXISTS(SELECT 1 FROM yard_round_cands k WHERE k.round_id=?1 AND NOT EXISTS(SELECT 1 FROM yard_answers w WHERE w.candidate_id=k.candidate_id AND w.example_id=yard_round_examples.example_id AND w.state='done'))", r.I("id")); err != nil {
					return err
				}
			} else if _, err := t.Run("UPDATE yard_pairs SET people=CASE people WHEN 'open' THEN 'dropped' ELSE people END,model=CASE model WHEN 'open' THEN 'dropped' ELSE model END WHERE round_id=?", r.I("id")); err != nil {
				return err
			}
			if err := y.log(t, con, "%s was closed early by %s. What was open does not count.", roundName(r), c.User.S("name")); err != nil {
				return err
			}
			return y.settle(t, con)
		}); err != nil {
			return err
		}
		return c.Go(base(con), "The round is closed.")
	})
	a.Member("GET /app/contests/{id}/final", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		st, err := y.standings(con)
		if err != nil {
			return err
		}
		sealed := int(a.DB.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=? AND sealed=1 AND opened_at=0", con.I("id")))
		data := Row{"T": st, "Sealed": sealed, "Least": contest.Least(2), "NextSeason": con.I("season") + 1}
		odds := []Row{}
		for n := 2; n <= 4; n++ {
			odds = append(odds, Row{"n": int64(n), "least": int64(contest.Least(n)), "a": pc(contest.Chance(sealed, n, 0.65)), "b": pc(contest.Chance(sealed, n, 0.8)), "c": pc(contest.Chance(sealed, n, 0.95))})
		}
		data["Odds"] = odds
		past, err := a.DB.All("SELECT * FROM yard_rounds WHERE contest_id=? AND kind='final' ORDER BY id DESC", con.I("id"))
		if err != nil {
			return err
		}
		old := []Row{}
		for _, r := range past {
			if r.S("status") == "open" {
				data["Open"], data["P"] = r, y.progress(a.DB, con, r)
			} else if o := readOutcome(r); o != nil {
				old = append(old, Row{"o": o, "season": r.I("season"), "at": r.I("done_at")})
			}
		}
		data["Past"] = old
		if len(old) > 0 && con.S("phase") == "done" {
			if o := old[0]["o"].(*Outcome); o.Winner < 0 && !o.Stopped && con.I("champion_id") == 0 {
				pick := []Line{}
				for _, l := range st.Rows {
					for _, i := range o.Best {
						if o.IDs[i] == l.ID {
							pick = append(pick, l)
						}
					}
				}
				slices.SortStableFunc(pick, func(a, b Line) int { // the cheaper one is the suggestion, then the shorter one
					if a.Thousand != b.Thousand {
						return cmp.Compare(a.Thousand, b.Thousand)
					}
					return cmp.Compare(a.Prompt, b.Prompt)
				})
				data["Choice"] = pick
			}
		}
		return y.page(c, con, "final", "final", data)
	})
	a.Member("POST /app/contests/{id}/final", "manager", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		_ = c.F("do")
		ids := []int64{}
		for _, v := range c.R.PostForm["finalist"] {
			n, _ := strconv.ParseInt(v, 10, 64)
			ids = append(ids, n)
		}
		msg := ""
		if err := y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			switch c.F("do") {
			case "open":
				msg = "The seal is broken. The final is running."
				return y.openFinal(t, con, ids)
			case "stop":
				msg = "The final is stopped. Its examples are known now and cannot decide another final."
				return y.stopFinal(t, con, c.User.S("name"))
			case "season":
				msg = "A new season is open. Add new examples and seal some of them for the next final."
				return y.newSeason(t, con)
			case "crown":
				return y.crown(t, con, c, &msg)
			}
			return bad("Unknown action.")
		}); err != nil {
			return err
		}
		c.Audit("contest.final", con.S("title")+": "+c.F("do"))
		return c.Go(base(con)+"/final", msg)
	})
	a.Member("GET /app/contests/{id}/answers", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		ms, err := y.missing(con, 41)
		if err != nil {
			return err
		}
		more := len(ms) > 40
		if more {
			ms = ms[:40]
		}
		data := Row{"Rows": ms, "More": more, "Ready": y.model(c.WS).Ready()}
		if r, _ := openRound(a.DB, con.I("id")); r != nil {
			data["Open"], data["P"] = r, y.progress(a.DB, con, r)
		}
		return y.page(c, con, "answers", "answers", data)
	})
	a.Member("GET /app/contests/{id}/answers/{cand}/{ex}", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		x, err := y.candidate(c, con)
		if err != nil {
			return err
		}
		e, err := a.DB.One("SELECT * FROM yard_examples WHERE id=? AND contest_id=?", c.ID("ex"), con.I("id"))
		if err != nil {
			return err
		}
		if e == nil || !open(e) {
			return platform.ErrNotFound
		}
		if a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE candidate_id=? AND example_id=? AND state IN ('done','open')", x.I("id"), e.I("id")) > 0 {
			return c.Go(base(con)+"/answers", "This answer is there already.")
		}
		return y.page(c, con, "answer", "answers", Row{"X": x, "E": e, "Full": compose(x.S("body"), e.S("input"))})
	})
	a.Member("POST /app/contests/{id}/answers", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		raw, err := upload(c, "file", "table")
		if err != nil {
			return err
		}
		n, msg := 0, ""
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			switch c.F("do") {
			case "one":
				cand, _ := strconv.ParseInt(c.F("cand"), 10, 64)
				ex, _ := strconv.ParseInt(c.F("ex"), 10, 64)
				if strings.TrimSpace(c.R.FormValue("answer")) == "" && c.F("empty") == "" {
					return bad("Paste the answer, or tick that it was empty.")
				}
				if err := y.putAnswer(t, con, cand, ex, c.R.FormValue("answer"), "pasted", c.UID()); err != nil {
					return err
				}
				msg = "The answer is saved."
			case "empty":
				r, err := openRound(t, con.I("id"))
				if err != nil {
					return err
				}
				if r == nil {
					return bad("No round is open.")
				}
				rs, err := t.All("SELECT q.c,q.e FROM ("+needed+") q LEFT JOIN yard_answers w ON w.candidate_id=q.c AND w.example_id=q.e WHERE w.state IN ('failed','lost')", r.I("id"), con.S("decides"))
				if err != nil {
					return err
				}
				for _, m := range rs {
					if err := y.putAnswer(t, con, m.I("c"), m.I("e"), "", "empty", 0); err != nil {
						return err
					}
				}
				msg = fmt.Sprintf("%d failed answers count as empty now.", len(rs))
			default:
				if n, err = y.importAnswers(t, con, raw, c.UID()); err != nil {
					return err
				}
				msg = fmt.Sprintf("%d answers imported.", n)
			}
			return y.settle(t, con)
		})
		if err != nil {
			return err
		}
		return c.Go(base(con)+"/answers", msg)
	})
}

// importAnswers fills missing answers from a table with the columns candidate, example and answer.
func (y *yard) importAnswers(t store, con Row, raw []byte, author int64) (int, error) {
	rows, err := contest.ReadTable(raw)
	if err != nil {
		return 0, platform.UserError(err.Error())
	}
	cols := contest.Columns(rows[0], map[string][]string{"candidate": {"candidate", "prompt name"}, "example": {"example", "number"}, "answer": {"answer", "output"}})
	if len(cols) < 3 {
		return 0, bad("The first line has to name the columns candidate, example and answer.")
	}
	cs, err := t.All("SELECT id,label FROM yard_candidates WHERE contest_id=?", con.I("id"))
	if err != nil {
		return 0, err
	}
	es, err := t.All("SELECT id,n,sealed,opened_at FROM yard_examples WHERE contest_id=?", con.I("id"))
	if err != nil {
		return 0, err
	}
	cand, ex := map[string]int64{}, map[string]int64{}
	for _, c := range cs {
		cand[c.S("label")], cand[contest.Safe(c.S("label"))] = c.I("id"), c.I("id")
	}
	for _, e := range es {
		if open(e) {
			ex[e.S("n")] = e.I("id")
		}
	}
	n := 0
	at := func(r []string, k string) string {
		if cols[k] < len(r) {
			return r[cols[k]]
		}
		return ""
	}
	for i, r := range rows[1:] {
		body := at(r, "answer")
		if body == "" {
			continue // not answered yet
		}
		c, okC := cand[at(r, "candidate")]
		e, okE := ex[at(r, "example")]
		if !okC {
			return 0, bad("Row %d names the candidate “%s”, which is not in this contest. Nothing was imported.", i+2, contest.Short(at(r, "candidate"), 60))
		}
		if !okE {
			return 0, bad("Row %d names example “%s”, which does not exist or is still sealed. Nothing was imported.", i+2, contest.Short(at(r, "example"), 20))
		}
		if t.Int("SELECT COUNT(*) FROM yard_answers WHERE candidate_id=? AND example_id=? AND state IN ('done','open')", c, e) > 0 {
			continue
		}
		if err := y.putAnswer(t, con, c, e, body, "imported", author); err != nil {
			return 0, err
		}
		n++
	}
	if n == 0 {
		return 0, bad("The table has no new answer.")
	}
	return n, y.log(t, con, "%d answers imported", n)
}

func (y *yard) stopFinal(t store, con Row, who string) error {
	r, err := openRound(t, con.I("id"))
	if err != nil {
		return err
	}
	if r == nil || r.S("kind") != "final" {
		return bad("No final is running.")
	}
	o, err := y.decide(t, con, r)
	if err != nil {
		return err
	}
	o.Stopped, o.Winner, o.Best, o.Duels = true, -1, nil, nil
	b, _ := json.Marshal(o)
	if _, err := t.Run("UPDATE yard_pairs SET people=CASE people WHEN 'open' THEN 'dropped' ELSE people END,model=CASE model WHEN 'open' THEN 'dropped' ELSE model END WHERE round_id=?", r.I("id")); err != nil {
		return err
	}
	if _, err := t.Run("UPDATE yard_rounds SET status='stopped',done_at=?,verdict=? WHERE id=?", platform.Now(), string(b), r.I("id")); err != nil {
		return err
	}
	if _, err := t.Run("UPDATE yard_contests SET phase='done',busy=0 WHERE id=?", con.I("id")); err != nil {
		return err
	}
	return y.log(t, con, "The final was stopped by %s", who)
}

func (y *yard) newSeason(t store, con Row) error {
	if con.S("phase") != "done" {
		return bad("A new season starts after a final.")
	}
	if _, err := t.Run("UPDATE yard_examples SET sealed=0 WHERE contest_id=? AND opened_at>0", con.I("id")); err != nil {
		return err
	}
	if _, err := t.Run("UPDATE yard_contests SET phase='practice',season=season+1 WHERE id=?", con.I("id")); err != nil {
		return err
	}
	if con.I("champion_id") > 0 {
		if _, err := t.Run("UPDATE yard_candidates SET status='in',why='' WHERE id=?", con.I("champion_id")); err != nil {
			return err
		}
	}
	return y.log(t, con, "Season %d begins. The examples of the last final are open for practice now.", con.I("season")+1)
}

// crown lets a person choose when the final found no clear winner. Only finalists that nobody clearly beat can be chosen.
func (y *yard) crown(t store, con Row, c *platform.Ctx, msg *string) error {
	r, err := t.One("SELECT * FROM yard_rounds WHERE contest_id=? AND kind='final' ORDER BY id DESC LIMIT 1", con.I("id"))
	if err != nil {
		return err
	}
	o := readOutcome(r)
	if con.S("phase") != "done" || o == nil || o.Stopped {
		return bad("A champion is chosen after a final.")
	}
	id, _ := strconv.ParseInt(c.F("cand"), 10, 64)
	for _, i := range o.Best {
		if o.IDs[i] != id {
			continue
		}
		why := o.Says()
		if o.Winner < 0 {
			why = "Chosen by " + c.User.S("name") + " among finalists without a clear difference."
			if w := contest.Short(c.F("why"), 300); w != "" {
				why += " Reason: " + w
			}
		}
		if _, err := t.Run("UPDATE yard_contests SET champion_id=?,champion_why=?,champion_at=? WHERE id=?", id, why, platform.Now(), con.I("id")); err != nil {
			return err
		}
		*msg = o.Labels[i] + " is the champion."
		return y.log(t, con, "%s is the champion. %s", o.Labels[i], why)
	}
	return bad("Choose a finalist that nobody clearly beat.")
}

// saved counts the answers that were not needed because weak candidates left early.
func (y *yard) saved(con Row) int64 {
	return y.a.DB.Int("SELECT COUNT(*) FROM yard_rounds r JOIN yard_round_examples x ON x.round_id=r.id JOIN yard_candidates c ON c.contest_id=r.contest_id AND c.status='retired' WHERE r.contest_id=? AND r.kind='practice' AND r.created_at>=c.created_at AND NOT EXISTS(SELECT 1 FROM yard_round_cands k WHERE k.round_id=r.id AND k.candidate_id=c.id) AND EXISTS(SELECT 1 FROM yard_round_cands k JOIN yard_rounds q ON q.id=k.round_id WHERE k.candidate_id=c.id AND q.id<r.id)", con.I("id"))
}

// stamp changes when a page of the contest would look different.
func (y *yard) stamp(id int64) string {
	r, _ := y.a.DB.One("SELECT (SELECT COALESCE(MAX(id),0) FROM yard_log WHERE contest_id=?1)||'.'||(SELECT busy||'.'||thinking||'.'||phase FROM yard_contests WHERE id=?1)||'.'||(SELECT COUNT(*) FROM yard_ideas WHERE contest_id=?1) AS s", id)
	if r == nil {
		return ""
	}
	return r.S("s")
}
