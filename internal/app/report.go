package app

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// sheet sends a table. Texts that a spreadsheet would run as a formula are made harmless.
func sheet(c *platform.Ctx, name string, head []string, rows [][]string) error {
	h := c.W.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	h.Set("Cache-Control", "no-store")
	w := csv.NewWriter(c.W)
	if err := w.Write(head); err != nil {
		return err
	}
	for _, r := range rows {
		for i := range r {
			r[i] = contest.Safe(r[i])
		}
		if err := w.Write(r); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// report collects what a reader outside the team needs. texts adds the words of the champion.
func (y *yard) report(con Row, texts bool) (Row, error) {
	db, id := y.a.DB, con.I("id")
	st, err := y.standings(con)
	if err != nil {
		return nil, err
	}
	n := func(q string) int64 { return db.Int("SELECT COUNT(*) FROM "+q, id) }
	out := Row{"T": st, "Words": rulesOf(con).Words(), "Money": con.I("price_in")+con.I("price_out") > 0, "Rules": rulesOf(con).Any(),
		"N":     Row{"practice": n("yard_examples WHERE contest_id=? AND sealed=0"), "opened": n("yard_examples WHERE contest_id=? AND sealed=1 AND opened_at>0"), "sealed": n("yard_examples WHERE contest_id=? AND sealed=1 AND opened_at=0"), "people": n("yard_votes WHERE contest_id=? AND kind='person'"), "judges": db.Int("SELECT COUNT(DISTINCT user_id) FROM yard_votes WHERE contest_id=? AND kind='person'", id), "own": n("yard_votes WHERE contest_id=? AND own=1"), "model": n("yard_votes WHERE contest_id=? AND kind='model'"), "calls": con.I("used_calls")},
		"Spent": usd(con.I("spent"))}
	f, err := db.One("SELECT * FROM yard_rounds WHERE contest_id=? AND kind='final' AND verdict<>'' ORDER BY id DESC LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	if o := readOutcome(f); o != nil {
		out["Final"], out["FinalAt"] = o, f.I("done_at")
	}
	if con.I("champion_id") > 0 {
		x, err := db.One("SELECT id,label,body FROM yard_candidates WHERE id=?", con.I("champion_id"))
		if err != nil {
			return nil, err
		}
		if x != nil && !texts {
			x["body"] = ""
		}
		out["Champion"] = x
	}
	return out, nil
}

// Odd is one line of the calculator for the size of a final.
type Odd struct {
	Better   int
	Now      int64
	Need     int
	NeedNote string
}

// unnamed takes the name of the person who chose out of the reason, because strangers read it.
func unnamed(why string) string {
	if s, ok := strings.CutPrefix(why, "Chosen by "); ok {
		if _, rest, ok := strings.Cut(s, " among finalists without a clear difference."); ok {
			return "Chosen by a person among finalists without a clear difference." + rest
		}
	}
	return why
}

func (y *yard) reportRoutes() {
	a := y.a
	name := func(con Row, what string) string { return fmt.Sprintf("contest-%d-%s", con.I("id"), what) }
	a.Member("GET /app/contests/{id}/report", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		data, err := y.report(con, true)
		if err != nil {
			return err
		}
		return y.page(c, con, "report", "report", data)
	})
	a.Member("POST /app/contests/{id}/share", "manager", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		to := "/app/contests/" + itoa(con.I("id")) + "/setup"
		if c.F("do") == "end" {
			if _, err := a.DB.Run("UPDATE yard_contests SET share_hash='',share_seal='',share_until=0 WHERE id=?", con.I("id")); err != nil {
				return err
			}
			c.Audit("report.unshare", con.S("title"))
			return c.Go(to, "The link does not work any more.")
		}
		days, err := strconv.ParseInt(c.F("days"), 10, 64)
		if err != nil || days < 1 || days > 365 {
			return bad("A link works for 1 to 365 days.")
		}
		tok := platform.Token(20)
		if _, err := a.DB.Run("UPDATE yard_contests SET share_hash=?,share_seal=?,share_until=?,share_texts=? WHERE id=?", platform.Hash("report:"+tok), a.Seal(tok), platform.Now()+days*86400, flag(c, "texts"), con.I("id")); err != nil {
			return err
		}
		c.Audit("report.share", con.S("title"))
		return c.Go(to, "The report has a link now. An older link stopped working.")
	})
	a.Public("GET /r/{token}", func(c *platform.Ctx) error {
		h := c.W.Header()
		h.Set("X-Robots-Tag", "noindex")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		if !a.Allow("report:"+c.IP(), 120, time.Minute) {
			c.W.WriteHeader(429)
			return c.Render("error", Row{"Title": "Too many requests", "Text": "Please wait a minute.", "Code": 429})
		}
		con, err := a.DB.One("SELECT t.* FROM yard_contests t JOIN workspaces w ON w.id=t.workspace_id AND w.status='active' WHERE t.share_hash=? AND t.share_until>?", platform.Hash("report:"+c.R.PathValue("token")), platform.Now())
		if err != nil {
			return err
		}
		if con == nil {
			return platform.ErrNotFound
		}
		data, err := y.report(con, con.B("share_texts"))
		if err != nil {
			return err
		}
		data["Title"], data["Con"], data["Texts"] = con.S("title"), Row{"title": con.S("title"), "task": con.S("task"), "good": con.S("good"), "decides": con.S("decides"), "judges": con.I("judges"), "phase": con.S("phase"), "seed": con.I("seed"), "season": con.I("season"), "champion_why": unnamed(con.S("champion_why"))}, con.B("share_texts")
		return c.Render("shared", data)
	})
	a.Public("GET /how-many", func(c *platform.Ctx) error {
		n, _ := strconv.Atoi(c.F("n"))
		k, _ := strconv.Atoi(c.F("k"))
		if c.F("n") == "" {
			n = 20
		}
		if c.F("k") == "" {
			k = 2
		}
		n, k = max(1, min(n, 2000)), max(2, min(k, 4))
		odds := []Odd{}
		for _, b := range []int{55, 60, 65, 70, 75, 80, 90} {
			o := Odd{Better: b, Now: pc(contest.Chance(n, k, float64(b)/100)), Need: contest.Needed(k, float64(b)/100, 0.8, 2000)}
			odds = append(odds, o)
		}
		return c.Render("howmany", Row{"Title": "How many examples does a fair comparison need?", "N": n, "K": k, "Odds": odds, "Least": contest.Least(k)})
	})
	a.Member("GET /app/contests/{id}/table.csv", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		st, err := y.standings(con)
		if err != nil {
			return err
		}
		rows := [][]string{}
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }
		for i, l := range st.Rows {
			r := []string{strconv.Itoa(i + 1), l.Label, map[string]string{"in": "competes", "retired": "retired"}[l.Status], f(l.Rating), f(l.Lo), f(l.Hi), strconv.Itoa(l.Games), l.Won, strconv.Itoa(l.Examples), itoa(l.Prompt), itoa(l.Length), ""}
			if !l.Played {
				r[0], r[3], r[4], r[5] = "", "", "", ""
			}
			if l.Thousand > 0 {
				r[11] = usd(l.Thousand)[1:]
			}
			rows = append(rows, r)
		}
		return sheet(c, name(con, "table"), []string{"place", "candidate", "state", "rating", "range from", "range to", "comparisons", "points", "examples", "prompt length", "average answer length", "cost of 1000 answers"}, rows)
	})
	a.Member("GET /app/contests/{id}/answers.csv", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT w.*,x.label,e.n,e.input,e.expected FROM yard_answers w JOIN yard_candidates x ON x.id=w.candidate_id JOIN yard_examples e ON e.id=w.example_id AND (e.sealed=0 OR e.opened_at>0) WHERE w.contest_id=? AND w.state='done' ORDER BY e.n,x.id", con.I("id"))
		if err != nil {
			return err
		}
		hide, err := y.hidden(con.I("id"))
		if err != nil {
			return err
		}
		rules, rows := rulesOf(con), [][]string{}
		for _, r := range rs {
			if hide[[2]int64{r.I("candidate_id"), r.I("example_id")}] {
				continue
			}
			kept := ""
			if rules.Any() {
				ok, _ := rules.Check(r.S("body"), r.S("expected"))
				kept = map[bool]string{true: "yes", false: "no"}[ok]
			}
			rows = append(rows, []string{r.S("label"), r.S("n"), r.S("input"), r.S("expected"), r.S("body"), kept, r.S("source"), r.S("tokens_in"), r.S("tokens_out")})
		}
		return sheet(c, name(con, "answers"), []string{"candidate", "example", "input", "expected", "answer", "keeps the rules", "source", "tokens in", "tokens out"}, rows)
	})
	a.Member("GET /app/contests/{id}/missing.csv", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		rs, err := y.missing(con, 20000)
		if err != nil {
			return err
		}
		rows := [][]string{}
		for _, r := range rs {
			rows = append(rows, []string{r.S("label"), r.S("n"), r.S("prompt"), r.S("input"), ""})
		}
		return sheet(c, name(con, "missing"), []string{"candidate", "example", "prompt", "input", "answer"}, rows)
	})
	a.Member("GET /app/contests/{id}/judgements.csv", "manager", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT v.*,u.name,e.n,x.label AS la,z.label AS lb,r.kind AS stage,r.n AS round,r.season FROM yard_votes v JOIN yard_pairs p ON p.id=v.pair_id JOIN yard_rounds r ON r.id=p.round_id AND r.status='done' JOIN yard_examples e ON e.id=p.example_id JOIN yard_candidates x ON x.id=p.a_id JOIN yard_candidates z ON z.id=p.b_id LEFT JOIN users u ON u.id=v.user_id WHERE v.contest_id=? AND p.people<>'open' ORDER BY v.id", con.I("id"))
		if err != nil {
			return err
		}
		rows := [][]string{}
		for _, r := range rs {
			who := r.S("name")
			if r.S("kind") == "model" {
				who = "model"
			}
			better := map[string]string{"a": r.S("la"), "b": r.S("lb"), "tie": "equal"}[r.S("side")]
			rows = append(rows, []string{r.S("season"), r.S("stage"), r.S("round"), r.S("n"), r.S("la"), r.S("lb"), better, who, r.S("reason"), map[bool]string{true: "yes", false: ""}[r.B("own")]})
		}
		return sheet(c, name(con, "judgements"), []string{"season", "stage", "round", "example", "first candidate", "second candidate", "better", "judge", "reason", "own prompt or answer"}, rows)
	})
}
