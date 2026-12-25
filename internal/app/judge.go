package app

import (
	"strings"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

const lease = 600 // seconds a pair stays with the person who opened it

// mine is the condition for a pair that a person can judge now. The contest is t, the pair p.
const mine = `p.people='open' AND a.state='done' AND b.state='done' AND NOT EXISTS(SELECT 1 FROM yard_votes v WHERE v.pair_id=p.id AND v.kind='person' AND v.user_id=?1)
 AND (t.no_authors=0 OR a.author_id<>?1 AND b.author_id<>?1 AND NOT EXISTS(SELECT 1 FROM yard_candidates k WHERE k.id IN (p.a_id,p.b_id) AND k.author_id=?1))
 AND (SELECT COUNT(*) FROM yard_votes v WHERE v.pair_id=p.id AND v.kind='person')+(SELECT COUNT(*) FROM yard_leases l WHERE l.pair_id=p.id AND l.user_id<>?1 AND l.until>?2 AND NOT EXISTS(SELECT 1 FROM yard_votes v WHERE v.pair_id=p.id AND v.kind='person' AND v.user_id=l.user_id))<t.judges`

const pairs = ` FROM yard_pairs p JOIN yard_contests t ON t.id=p.contest_id JOIN yard_answers a ON a.candidate_id=p.a_id AND a.example_id=p.example_id JOIN yard_answers b ON b.candidate_id=p.b_id AND b.example_id=p.example_id WHERE `

func (y *yard) mineLeft(c *platform.Ctx, con Row) int64 {
	if !c.Can("editor") {
		return 0
	}
	return y.a.DB.Int("SELECT COUNT(*)"+pairs+mine+" AND p.contest_id=?3", c.UID(), platform.Now(), con.I("id"))
}

// waiting lists the contests in which a person can judge something.
func (y *yard) waiting(c *platform.Ctx) ([]Row, error) {
	if !c.Can("editor") {
		return nil, nil
	}
	return y.a.DB.All("SELECT t.id,t.title,t.phase,COUNT(*) AS n,(SELECT COUNT(*) FROM yard_votes v WHERE v.contest_id=t.id AND v.user_id=?1 AND v.kind='person') AS mine"+pairs+mine+" AND t.workspace_id=?3 GROUP BY t.id ORDER BY t.phase='final' DESC,n DESC,t.id", c.UID(), platform.Now(), c.WSID())
}

// turned tells whether this person sees answer B on the left. It is the same each time the page is opened, and it
// cannot be worked out from anything on the page.
func (y *yard) turned(pair, user int64) bool {
	h := platform.Hash("side:" + y.a.Cfg.Secret + ":" + itoa(pair) + ":" + itoa(user))
	return strings.IndexByte("0123456789abcdef", h[0])%2 == 1
}

func (y *yard) judgeRoutes() {
	a := y.a
	a.Member("GET /app/judge", "viewer", func(c *platform.Ctx) error {
		w, err := y.waiting(c)
		if err != nil {
			return err
		}
		return c.Render("judge", Row{"Title": "Judge", "Rows": w, "Edit": c.Can("editor")})
	})
	next := func(c *platform.Ctx, con Row, msg string) error {
		code := ""
		err := y.change(func(t store) error {
			now := platform.Now()
			p, err := t.One("SELECT p.id,p.code"+pairs+mine+" AND p.contest_id=?3 ORDER BY EXISTS(SELECT 1 FROM yard_leases l WHERE l.pair_id=p.id AND l.user_id=?1 AND l.until>?2) DESC,p.round_id,p.id LIMIT 1", c.UID(), now, con.I("id"))
			if err != nil || p == nil {
				return err
			}
			code = p.S("code")
			_, err = t.Run("INSERT INTO yard_leases(pair_id,user_id,workspace_id,contest_id,until) VALUES(?1,?2,?3,?4,?5) ON CONFLICT(pair_id,user_id) DO UPDATE SET until=excluded.until", p.I("id"), c.UID(), c.WSID(), con.I("id"), now+lease)
			return err
		})
		if err != nil {
			return err
		}
		if code == "" {
			if msg == "" {
				msg = "Nothing is waiting for you in this contest."
			} else {
				msg += " That was the last pair for you."
			}
			return c.Go("/app/judge", msg)
		}
		return c.Go("/app/judge/"+code, msg)
	}
	a.Member("GET /app/contests/{id}/judge", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		return next(c, con, "")
	})
	a.Member("GET /app/judge/{code}", "editor", func(c *platform.Ctx) error {
		p, con, e, err := y.pair(c)
		if err != nil {
			return err
		}
		if p.S("people") != "open" || a.DB.Int("SELECT COUNT(*) FROM yard_votes WHERE pair_id=? AND kind='person' AND user_id=?", p.I("id"), c.UID()) > 0 {
			return c.Go("/app/contests/"+itoa(con.I("id"))+"/judge", "")
		}
		left, right := p.S("ta"), p.S("tb")
		if y.turned(p.I("id"), c.UID()) {
			left, right = right, left
		}
		c.W.Header().Set("Cache-Control", "no-store")
		return c.Render("pair", Row{"Title": "Judge", "Con": Row{"id": con.I("id"), "title": con.S("title"), "task": con.S("task"), "good": con.S("good")}, "E": Row{"input": e.S("input"), "expected": e.S("expected"), "good": e.S("good")}, "Left": left, "Right": right, "Code": p.S("code"),
			"Mine": y.mineLeft(c, con), "Undo": a.DB.Int("SELECT COUNT(*) FROM yard_votes v JOIN yard_pairs q ON q.id=v.pair_id JOIN yard_rounds r ON r.id=q.round_id WHERE v.contest_id=? AND v.user_id=? AND v.kind='person' AND r.status='open'", con.I("id"), c.UID())})
	})
	a.Member("POST /app/judge/{code}", "editor", func(c *platform.Ctx) error {
		p, con, _, err := y.pair(c)
		if err != nil {
			return err
		}
		side := map[string]string{"left": "a", "right": "b", "equal": "tie"}[c.F("better")]
		if side == "" {
			return bad("Choose the left answer, the right one, or equally good.")
		}
		if side != "tie" && y.turned(p.I("id"), c.UID()) {
			side = map[string]string{"a": "b", "b": "a"}[side]
		}
		msg := "Saved."
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			own := t.Int("SELECT COUNT(*) FROM yard_candidates WHERE id IN (?1,?2) AND author_id=?3", p.I("a_id"), p.I("b_id"), c.UID()) + t.Int("SELECT COUNT(*) FROM yard_answers WHERE example_id=?1 AND candidate_id IN (?2,?3) AND author_id=?4", p.I("example_id"), p.I("a_id"), p.I("b_id"), c.UID())
			if own > 0 && con.B("no_authors") {
				return bad("In this contest nobody judges a prompt or an answer of their own.")
			}
			n, err := t.Changed("INSERT INTO yard_votes(workspace_id,contest_id,pair_id,kind,user_id,side,reason,own,created_at) SELECT p.workspace_id,p.contest_id,p.id,'person',?1,?2,?3,?4,?5 FROM yard_pairs p WHERE p.id=?6 AND p.people='open' AND (SELECT COUNT(*) FROM yard_votes v WHERE v.pair_id=p.id AND v.kind='person')<?7 ON CONFLICT DO NOTHING",
				c.UID(), side, contest.Short(c.F("reason"), 500), btoi(own > 0), platform.Now(), p.I("id"), con.I("judges"))
			if err != nil {
				return err
			}
			if n == 0 {
				msg = "This pair was finished in the meantime, so your last choice was not needed."
				return nil
			}
			if _, err := t.Run("DELETE FROM yard_leases WHERE pair_id=? AND user_id=?", p.I("id"), c.UID()); err != nil {
				return err
			}
			if _, err := t.Run("UPDATE yard_pairs SET people='done' WHERE id=?1 AND (SELECT COUNT(*) FROM yard_votes v WHERE v.pair_id=?1 AND v.kind='person')>=?2", p.I("id"), con.I("judges")); err != nil {
				return err
			}
			return y.settle(t, con)
		})
		if err != nil {
			return err
		}
		return next(c, con, msg)
	})
	a.Member("POST /app/contests/{id}/undo", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		code := ""
		err = y.change(func(t store) error {
			v, err := t.One("SELECT v.id,v.pair_id,q.code FROM yard_votes v JOIN yard_pairs q ON q.id=v.pair_id JOIN yard_rounds r ON r.id=q.round_id WHERE v.contest_id=? AND v.user_id=? AND v.kind='person' AND r.status='open' ORDER BY v.id DESC LIMIT 1", con.I("id"), c.UID())
			if err != nil {
				return err
			}
			if v == nil {
				return bad("There is nothing to take back. When a round is over, its judgements stay.")
			}
			code = v.S("code")
			if _, err := t.Run("DELETE FROM yard_votes WHERE id=?", v.I("id")); err != nil {
				return err
			}
			if _, err := t.Run("UPDATE yard_pairs SET people='open' WHERE id=?", v.I("pair_id")); err != nil {
				return err
			}
			_, err = t.Run("INSERT INTO yard_leases(pair_id,user_id,workspace_id,contest_id,until) VALUES(?1,?2,?3,?4,?5) ON CONFLICT(pair_id,user_id) DO UPDATE SET until=excluded.until", v.I("pair_id"), c.UID(), c.WSID(), con.I("id"), platform.Now()+lease)
			return err
		})
		if err != nil {
			return err
		}
		return c.Go("/app/judge/"+code, "Your last judgement is taken back. Decide again.")
	})
	a.Member("GET /app/contests/{id}/judges", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		data, err := y.agreement(c, con)
		if err != nil {
			return err
		}
		return y.page(c, con, "judges", "judges", data)
	})
}

// pair loads the pair of an address. The address is a random code, so it says nothing about the contest.
func (y *yard) pair(c *platform.Ctx) (p, con, e Row, err error) {
	db := y.a.DB
	p, err = db.One("SELECT p.*,a.body AS ta,b.body AS tb FROM yard_pairs p JOIN yard_answers a ON a.candidate_id=p.a_id AND a.example_id=p.example_id AND a.state='done' JOIN yard_answers b ON b.candidate_id=p.b_id AND b.example_id=p.example_id AND b.state='done' WHERE p.code=? AND p.workspace_id=? AND p.people<>''", c.R.PathValue("code"), c.WSID())
	if err == nil && p == nil {
		err = platform.ErrNotFound
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if con, err = y.load(db, c.WSID(), p.I("contest_id")); err != nil {
		return nil, nil, nil, err
	}
	e, err = db.One("SELECT * FROM yard_examples WHERE id=?", p.I("example_id"))
	if err == nil && e == nil {
		err = platform.ErrNotFound
	}
	return p, con, e, err
}

type match struct{ Same, Half, Not int }

func (m match) N() int { return m.Same + m.Half + m.Not }

// Percent counts a tie against a win as half an agreement.
func (m match) Percent() int64 {
	if m.N() == 0 {
		return 0
	}
	return int64((200*m.Same + 100*m.Half + m.N()) / (2 * m.N()))
}

func (m *match) add(a, b int) {
	switch sa, sb := sign(a), sign(b); {
	case sa == sb:
		m.Same++
	case sa == 0 || sb == 0:
		m.Half++
	default:
		m.Not++
	}
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

// agreement compares the judges with each other. Only finished rounds are used, so nobody learns names too early.
func (y *yard) agreement(c *platform.Ctx, con Row) (Row, error) {
	db, id := y.a.DB, con.I("id")
	votes, err := voteMap(db, id)
	if err != nil {
		return nil, err
	}
	ps, err := db.All("SELECT p.*,e.n,e.input,e.expected,x.label AS la,z.label AS lb,a.body AS ta,b.body AS tb FROM yard_pairs p JOIN yard_rounds r ON r.id=p.round_id AND r.status='done' JOIN yard_examples e ON e.id=p.example_id JOIN yard_candidates x ON x.id=p.a_id JOIN yard_candidates z ON z.id=p.b_id LEFT JOIN yard_answers a ON a.candidate_id=p.a_id AND a.example_id=p.example_id LEFT JOIN yard_answers b ON b.candidate_id=p.b_id AND b.example_id=p.example_id WHERE p.contest_id=? AND p.same=0 AND p.people<>'open' ORDER BY p.id DESC", id)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	us, err := db.All("SELECT DISTINCT v.user_id,u.name FROM yard_votes v LEFT JOIN users u ON u.id=v.user_id WHERE v.contest_id=? AND v.kind='person' ORDER BY v.user_id", id)
	if err != nil {
		return nil, err
	}
	for i, u := range us {
		names[u.I("user_id")] = "Judge " + itoa(int64(i+1))
		if c.Can("manager") && u.S("name") != "" {
			names[u.I("user_id")] = u.S("name")
		}
	}
	rules := rulesOf(con)
	var people, model, exact match
	swayed, swayedOf, own := 0, 0, 0
	per := map[int64]*match{}
	val := map[string]int{"a": 1, "b": -1, "tie": 0}
	apart := []Row{}
	for _, p := range ps {
		vs, said := votes[p.I("id")], []Row{}
		human, okH := points(vs, "person")
		machine, okM := points(vs, "model")
		each, differ := []Row{}, false
		for _, v := range vs {
			who := "Model, first order"
			if v.B("swapped") {
				who = "Model, order swapped"
			}
			if v.S("kind") == "person" {
				who = names[v.I("user_id")]
				each = append(each, v)
				own += int(v.I("own"))
			}
			pick := map[string]string{"a": p.S("la"), "b": p.S("lb"), "tie": "Equal"}[v.S("side")]
			said = append(said, Row{"who": who, "pick": pick, "why": v.S("reason")})
		}
		for i, v := range each {
			for _, w := range each[i+1:] {
				x, z := val[v.S("side")], val[w.S("side")]
				people.add(x, z)
				differ = differ || x*z < 0
				for _, u := range []int64{v.I("user_id"), w.I("user_id")} {
					if per[u] == nil {
						per[u] = &match{}
					}
					per[u].add(x, z)
				}
			}
		}
		if okM {
			swayedOf++
			s := []int{}
			for _, v := range vs {
				if v.S("kind") == "model" {
					s = append(s, val[v.S("side")])
				}
			}
			if s[0] != s[1] {
				swayed++
				differ = true
			}
		}
		if okH && okM {
			model.add(human, machine)
			differ = differ || human*machine < 0
		}
		if rules.Any() && (okH || okM) {
			x, _ := rules.Check(p.S("ta"), p.S("expected"))
			z, _ := rules.Check(p.S("tb"), p.S("expected"))
			if x != z {
				main := human
				if !okH {
					main = machine
				}
				r := btoi(x) - btoi(z)
				exact.add(main, r)
				if main*r < 0 {
					differ = true
					said = append(said, Row{"who": "Exact rules", "pick": map[bool]string{true: p.S("la"), false: p.S("lb")}[x], "why": "Only this answer keeps the rules."})
				}
			}
		}
		if differ && len(apart) < 40 {
			apart = append(apart, Row{"n": p.I("n"), "input": p.S("input"), "a": p.S("la"), "b": p.S("lb"), "ta": p.S("ta"), "tb": p.S("tb"), "said": said})
		}
	}
	lines := []Row{}
	for _, u := range us {
		k := u.I("user_id")
		n := db.Int("SELECT COUNT(*) FROM yard_votes v JOIN yard_pairs p ON p.id=v.pair_id JOIN yard_rounds r ON r.id=p.round_id AND r.status='done' WHERE v.contest_id=? AND v.user_id=? AND v.kind='person'", id, k)
		if n > 0 {
			lines = append(lines, Row{"who": names[k], "n": n, "m": per[k]})
		}
	}
	return Row{"People": people, "Model": model, "Exact": exact, "Swayed": swayed, "SwayedOf": swayedOf, "Own": own, "Lines": lines, "Apart": apart}, nil
}
