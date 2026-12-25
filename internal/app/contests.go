package app

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

func bad(f string, a ...any) error { return platform.UserError(fmt.Sprintf(f, a...)) }

// contest loads the contest of an address, or nothing when it belongs to somebody else.
func (y *yard) contest(c *platform.Ctx) (Row, error) {
	return y.load(y.a.DB, c.WSID(), c.ID("id"))
}

func (y *yard) load(t store, ws, id int64) (Row, error) {
	r, err := t.One("SELECT * FROM yard_contests WHERE id=? AND workspace_id=?", id, ws)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

func rulesOf(con Row) contest.Rules {
	var r contest.Rules
	_ = json.Unmarshal([]byte(con.S("rules")), &r)
	return r
}

func seedOf(con Row) uint64 { return uint64(con.I("seed")) }

func (y *yard) log(t store, con Row, f string, a ...any) error {
	_, err := t.Insert("yard_log", Row{"workspace_id": con.I("workspace_id"), "contest_id": con.I("id"), "text": fmt.Sprintf(f, a...), "created_at": platform.Now()})
	if err == nil {
		_, err = t.Run("UPDATE yard_contests SET updated_at=? WHERE id=?", platform.Now(), con.I("id"))
	}
	return err
}

// ---- money: whole billionths of a unit, so that sums are exact

// price reads an amount for a million tokens, with up to three decimals. That is a whole number of billionths for one.
func price(s string) (int64, error) {
	n, ok := decimal(s, 3)
	if !ok || n > 100_000_000 {
		return 0, bad("A price is a number such as 0.15, with at most three decimals, for a million tokens.")
	}
	return n, nil
}

func decimal(s string, places int) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	whole, part, _ := strings.Cut(s, ".")
	if len(part) > places || len(whole) > 9 || whole+part == "" || strings.Trim(whole+part, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(whole+part+strings.Repeat("0", places-len(part)), 10, 64)
	return n, err == nil
}

func perMillion(nano int64) string { return plain(nano, 3) }

func plain(n int64, places int) string {
	unit := int64(1)
	for range places {
		unit *= 10
	}
	s := fmt.Sprintf("%d.%0*d", n/unit, places, n%unit)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// usd writes billionths as dollars: two decimals at least, and as many as a small amount needs.
func usd(n int64) string {
	if n > 0 && n < 1000 {
		return "less than $0.000001"
	}
	micro := (n + 500) / 1000
	s := fmt.Sprintf("%d.%06d", micro/1_000_000, micro%1_000_000)
	for strings.HasSuffix(s, "0") && len(s)-strings.IndexByte(s, '.') > 3 {
		s = s[:len(s)-1]
	}
	return "$" + s
}

var slots = []string{"role", "instructions", "examples", "format"}

var slotNames = map[string]string{"role": "Role", "instructions": "Instructions", "examples": "Examples", "format": "Format"}

func modules() []*platform.Resource {
	text := func(name, label, help string) platform.Field {
		return platform.Field{Name: name, Label: label, Type: "textarea", Help: help}
	}
	must := func(f platform.Field) platform.Field { f.Required = true; return f }
	return []*platform.Resource{
		{Key: "prompts", Title: "Prompt library", Singular: "prompt", Desc: "Prompts that proved themselves, ready to be used elsewhere or to enter the next contest.", Order: "title COLLATE NOCASE,id",
			Fields: []platform.Field{{Name: "title", Label: "Title", Type: "text", Required: true, List: true}, {Name: "topic", Label: "Used for", Type: "text", List: true}, {Name: "result", Label: "How it did", Type: "text", List: true, Help: "For example the result of a final."}, must(text("body", "Prompt", "Write {{input}} where the text to work on belongs."))}},
		{Key: "blocks", Title: "Building blocks", Singular: "block", Desc: "Parts that many prompts share. In a contest, each part can be exchanged on its own.", Order: "slot,title COLLATE NOCASE,id",
			Fields: []platform.Field{{Name: "title", Label: "Title", Type: "text", Required: true, List: true}, {Name: "slot", Label: "Kind", Type: "select", Options: slots, List: true}, must(text("body", "Text", ""))}},
		{Key: "guides", Title: "Judging guides", Singular: "guide", Desc: "What a good answer has, written down once for everybody who judges.", Order: "title COLLATE NOCASE,id",
			Fields: []platform.Field{{Name: "title", Label: "Title", Type: "text", Required: true, List: true}, must(text("body", "What a good answer has", "Judges read this beside every pair. Name what matters most first."))}},
	}
}

// form reads the settings of a contest. fixed says that rounds exist, so what decides them can no longer change.
func (y *yard) form(c *platform.Ctx, old Row) (Row, error) {
	r := Row{}
	fixed := old != nil && old.B("fixed")
	r["title"] = strings.Join(strings.Fields(c.F("title")), " ")
	if r.S("title") == "" || utf8.RuneCountInString(r.S("title")) > 120 {
		return nil, bad("Give the contest a name of at most 120 characters.")
	}
	n, err := strconv.ParseInt(c.F("per_round"), 10, 64)
	if err != nil || n < 1 || n > 100 {
		return nil, bad("A round uses 1 to 100 examples.")
	}
	r["per_round"], r["auto_retire"] = n, flag(c, "auto_retire")
	if !fixed {
		r["task"], r["good"] = c.F("task"), c.F("good")
		if r.S("task") == "" || utf8.RuneCountInString(r.S("task")) > 8000 || utf8.RuneCountInString(r.S("good")) > 8000 {
			return nil, bad("Describe the task in at most 8,000 characters, and what a good answer has in at most as many.")
		}
		r["decides"], r["second"], r["no_authors"] = c.F("decides"), c.F("second"), flag(c, "no_authors")
		if r["judges"], err = strconv.ParseInt(c.F("judges"), 10, 64); err != nil || r.I("judges") < 1 || r.I("judges") > 5 {
			return nil, bad("Between one and five people judge a pair.")
		}
		rules, err := readRules(c)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(rules)
		r["rules"] = string(b)
		switch r.S("decides") {
		case "people", "model":
		case "rules":
			if !rules.Any() {
				return nil, bad("Choose at least one rule, because rules decide this contest.")
			}
			r["second"] = ""
		default:
			return nil, bad("Choose who decides: people, exact rules or a model.")
		}
		if s := r.S("second"); s == r.S("decides") || s != "people" && s != "model" {
			r["second"] = ""
		}
	}
	return r, nil
}

func flag(c *platform.Ctx, k string) int64 {
	if c.F(k) != "" {
		return 1
	}
	return 0
}

func readRules(c *platform.Ctx) (contest.Rules, error) {
	r := contest.Rules{Equals: c.F("r_equals") != "", Contains: c.F("r_contains") != "", Number: c.F("r_number") != "", JSON: c.F("r_json") != ""}
	if r.Number {
		if _, ok := decimal(c.F("r_within"), 9); !ok {
			return r, bad("The allowed distance is a number such as 0.05.")
		}
		r.Within = c.F("r_within")
	}
	split := func(s string) []string {
		out := []string{}
		for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
			if w = strings.TrimSpace(w); w != "" && len(out) < 30 {
				out = append(out, contest.Short(w, 100))
			}
		}
		return out
	}
	if r.JSON {
		r.Fields = split(c.F("r_fields"))
	}
	r.Without = split(c.F("r_without"))
	if s := c.F("r_longest"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 100000 {
			return r, bad("The longest answer is a number of characters up to 100,000.")
		}
		r.Longest = n
	}
	return r, nil
}

// money reads model names, prices and ceilings. Only managers get here.
func (y *yard) money(c *platform.Ctx, con Row) (Row, error) {
	r, err := Row{}, error(nil)
	if con.I("asked") == 0 { // answers of two different models would not be comparable
		r["model"], r["temperature"] = c.F("model"), c.F("temperature")
		if s := r.S("temperature"); s != "" {
			if n, ok := decimal(s, 2); !ok || n > 200 {
				return nil, bad("The temperature is empty or between 0 and 2.")
			}
		}
		if r["max_out"], err = strconv.ParseInt(c.F("max_out"), 10, 64); err != nil || r.I("max_out") < 1 || r.I("max_out") > 32000 {
			return nil, bad("The longest answer is between 1 and 32,000 tokens.")
		}
		if len(r.S("model")) > 200 {
			return nil, bad("The name of the model is too long.")
		}
	}
	r["judge_model"] = c.F("judge_model")
	if con.I("asked") > 0 && r.S("judge_model") != con.S("judge_model") && y.a.DB.Int("SELECT COUNT(*) FROM yard_votes WHERE contest_id=? AND kind='model'", con.I("id")) > 0 {
		return nil, bad("The judging model has already judged. A copy of the contest can use another one.")
	}
	for _, k := range []string{"price_in", "price_out", "judge_in", "judge_out"} {
		if r[k], err = price(c.F(k)); err != nil {
			return nil, err
		}
	}
	if r["limit_calls"], err = strconv.ParseInt(c.F("limit_calls"), 10, 64); err != nil || r.I("limit_calls") < 0 || r.I("limit_calls") > 10_000_000 {
		return nil, bad("The ceiling for requests is a whole number.")
	}
	d, ok := decimal(c.F("limit_usd"), 6)
	if !ok {
		return nil, bad("The ceiling is an amount such as 2.50.")
	}
	r["limit_nano"] = d * 1000
	if priced(r) && r.I("limit_calls") > 0 && d == 0 {
		return nil, bad("Prices are set, so the contest also needs a ceiling in dollars.")
	}
	return r, nil
}

func priced(r Row) bool {
	return r.I("price_in")+r.I("price_out")+r.I("judge_in")+r.I("judge_out") > 0
}

func set(r Row) (string, []any) {
	cols, args := []string{}, []any{}
	for k, v := range r {
		cols, args = append(cols, k+"=?"), append(args, v)
	}
	return strings.Join(cols, ","), args
}

// page shows one part of a contest with the shared head.
func (y *yard) page(c *platform.Ctx, con Row, name, tab string, data Row) error {
	db, id := y.a.DB, con.I("id")
	data["Title"], data["Con"], data["Tab"] = con.S("title"), con, tab
	data["Edit"], data["Lead"] = c.Can("editor"), c.Can("manager")
	data["Count"] = Row{"examples": db.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=?", id), "candidates": db.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=?", id), "ideas": db.Int("SELECT COUNT(*) FROM yard_ideas WHERE contest_id=?", id)}
	return c.Render(name, data)
}

func (y *yard) facts(con Row) {
	id := con.I("id")
	con["fixed"] = y.a.DB.Int("SELECT COUNT(*) FROM yard_rounds WHERE contest_id=?", id)
	con["asked"] = y.a.DB.Int("SELECT COUNT(*) FROM yard_answers WHERE contest_id=? AND source='model'", id)
}

func (y *yard) contestRoutes() {
	a := y.a
	a.Member("GET /app/contests", "viewer", func(c *platform.Ctx) error {
		q := c.F("q")
		rs, err := a.DB.All("SELECT t.*,(SELECT COUNT(*) FROM yard_candidates x WHERE x.contest_id=t.id) AS cands,(SELECT COUNT(*) FROM yard_examples x WHERE x.contest_id=t.id) AS examples,(SELECT x.label FROM yard_candidates x WHERE x.id=t.champion_id) AS champion FROM yard_contests t WHERE t.workspace_id=?1 AND (?2='' OR instr(lower(t.title),lower(?2))>0) ORDER BY t.updated_at DESC,t.id DESC LIMIT 300", c.WSID(), q)
		if err != nil {
			return err
		}
		for _, r := range rs {
			y.brief(r)
		}
		return c.Render("contests", Row{"Title": "Contests", "Rows": rs, "Q": q, "Edit": c.Can("editor")})
	})
	start := func(c *platform.Ctx, v Row, msg string) error {
		gs, err := a.DB.All("SELECT id,title,body FROM guides WHERE workspace_id=? ORDER BY title COLLATE NOCASE", c.WSID())
		if err != nil {
			return err
		}
		if msg != "" {
			c.W.WriteHeader(422)
		}
		return c.Render("start", Row{"Title": "New contest", "Rec": v, "R": rulesOf(v), "Guides": gs, "Problem": msg})
	}
	a.Member("GET /app/contests/start", "editor", func(c *platform.Ctx) error {
		return start(c, Row{"decides": "people", "judges": int64(1), "per_round": int64(6), "auto_retire": int64(1), "rules": "{}"}, "")
	})
	a.Member("POST /app/contests", "editor", func(c *platform.Ctx) error {
		if c.F("good") == "" && c.F("guide") != "" {
			if g, _ := a.DB.One("SELECT body FROM guides WHERE id=? AND workspace_id=?", c.F("guide"), c.WSID()); g != nil {
				c.R.Form.Set("good", g.S("body"))
			}
		}
		r, err := y.form(c, nil)
		if ue, ok := err.(platform.UserError); ok { // nothing that was typed gets lost
			v := Row{}
			for _, k := range []string{"title", "task", "good", "decides", "second", "judges", "per_round", "no_authors", "auto_retire"} {
				v[k] = c.F(k)
			}
			rules, _ := readRules(c)
			b, _ := json.Marshal(rules)
			v["rules"] = string(b)
			return start(c, v, ue.Error())
		} else if err != nil {
			return err
		}
		id := int64(0)
		err = y.change(func(t store) error {
			if id, err = y.create(t, c, r); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		c.Audit("contest.create", r.S("title"))
		return c.Go("/app/contests/"+itoa(id)+"/examples", "The contest is ready. Add examples first.")
	})
	a.Member("GET /app/contests/{id}/setup", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		y.facts(con)
		share := ""
		if con.S("share_hash") != "" && con.I("share_until") > platform.Now() && c.Can("manager") {
			share = a.Cfg.BaseURL + "/r/" + a.Open(con.S("share_seal"))
		}
		m := y.model(c.WS)
		return y.page(c, con, "setup", "setup", Row{"R": rulesOf(con), "Words": rulesOf(con).Words(), "Share": share, "ModelName": m.Name, "Ready": m.Ready(),
			"P":     Row{"price_in": perMillion(con.I("price_in")), "price_out": perMillion(con.I("price_out")), "judge_in": perMillion(con.I("judge_in")), "judge_out": perMillion(con.I("judge_out")), "limit": plain(con.I("limit_nano")/1000, 6)},
			"Spent": usd(con.I("spent")), "Held": usd(con.I("held")), "Limit": usd(con.I("limit_nano")), "Priced": priced(con)})
	})
	a.Member("POST /app/contests/{id}/setup", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id")) // again, now that nobody else can change it
			if err != nil {
				return err
			}
			con["fixed"] = t.Int("SELECT COUNT(*) FROM yard_rounds WHERE contest_id=?", con.I("id"))
			r, err := y.form(c, con)
			if err != nil {
				return err
			}
			r["updated_at"] = platform.Now()
			cols, args := set(r)
			_, err = t.Run("UPDATE yard_contests SET "+cols+" WHERE id=?", append(args, con.I("id"))...)
			return err
		})
		if err != nil {
			return err
		}
		return c.Go("/app/contests/"+itoa(con.I("id"))+"/setup", "Saved.")
	})
	a.Member("POST /app/contests/{id}/money", "manager", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		y.mu.Lock()
		defer y.mu.Unlock()
		y.facts(con)
		r, err := y.money(c, con)
		if err != nil {
			return err
		}
		cols, args := set(r)
		if _, err := a.DB.Run("UPDATE yard_contests SET "+cols+" WHERE id=?", append(args, con.I("id"))...); err != nil {
			return err
		}
		c.Audit("contest.ceiling", fmt.Sprintf("%s: %d requests, %s", con.S("title"), r.I("limit_calls"), usd(r.I("limit_nano"))))
		return c.Go("/app/contests/"+itoa(con.I("id"))+"/setup", "Model, prices and ceiling saved.")
	})
	a.Member("POST /app/contests/{id}/copy", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		id := int64(0)
		err = y.change(func(t store) error {
			r := Row{}
			for _, k := range []string{"task", "good", "decides", "second", "judges", "no_authors", "rules", "auto_retire", "per_round"} {
				r[k] = con[k]
			}
			r["title"] = contest.Short(con.S("title"), 112) + " (copy)"
			if id, err = y.create(t, c, r); err != nil {
				return err
			}
			// examples that were opened stay known, the others stay sealed
			if _, err := t.Run("INSERT INTO yard_examples(workspace_id,contest_id,n,input,expected,good,sealed,created_at) SELECT workspace_id,?,n,input,expected,good,CASE WHEN opened_at>0 THEN 0 ELSE sealed END,? FROM yard_examples WHERE contest_id=?", id, platform.Now(), con.I("id")); err != nil {
				return err
			}
			if _, err := t.Run("INSERT INTO yard_candidates(workspace_id,contest_id,label,body,origin,author_id,note,created_at) SELECT workspace_id,?,label,body,origin,author_id,note,? FROM yard_candidates WHERE contest_id=?", id, platform.Now(), con.I("id")); err != nil {
				return err
			}
			_, err := t.Run("INSERT INTO yard_parts(workspace_id,contest_id,slot,label,body,created_at) SELECT workspace_id,?,slot,label,body,? FROM yard_parts WHERE contest_id=?", id, platform.Now(), con.I("id"))
			return err
		})
		if err != nil {
			return err
		}
		return c.Go("/app/contests/"+itoa(id)+"/setup", "Copied with its examples and candidates. Answers and judgements stay with the original.")
	})
	a.Member("POST /app/contests/{id}/delete", "manager", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		err = y.change(func(t store) error {
			for _, n := range tables {
				if _, err := t.Run("DELETE FROM "+n+" WHERE contest_id=?", con.I("id")); err != nil {
					return err
				}
			}
			_, err := t.Run("DELETE FROM yard_contests WHERE id=?", con.I("id"))
			return err
		})
		if err != nil {
			return err
		}
		y.flush()
		c.Audit("contest.delete", con.S("title"))
		return c.Go("/app/contests", "The contest and all its texts are deleted.")
	})
	a.Member("GET /app/champions", "viewer", func(c *platform.Ctx) error {
		rs, err := a.DB.All("SELECT t.id,t.title,t.champion_at,t.champion_why,x.id AS cand,x.label,x.body FROM yard_contests t JOIN yard_candidates x ON x.id=t.champion_id WHERE t.workspace_id=? ORDER BY t.champion_at DESC,t.id DESC", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("champions", Row{"Title": "Champions", "Rows": rs})
	})
}

func (y *yard) create(t store, c *platform.Ctx, r Row) (int64, error) {
	if lim, ok := c.Plan().Limits["contests"]; ok && lim >= 0 && t.Int("SELECT COUNT(*) FROM yard_contests WHERE workspace_id=?", c.WSID()) >= lim {
		return 0, bad("Your plan includes %d contests. Delete one that is over, or change the plan under Billing.", lim)
	}
	n := Row{"workspace_id": c.WSID(), "created_by": c.UID(), "created_at": platform.Now(), "updated_at": platform.Now(), "seed": rand.Int64N(1 << 40)}
	for k, v := range r {
		n[k] = v
	}
	return t.Insert("yard_contests", n)
}

// flush moves deleted texts out of the write-ahead file as well.
func (y *yard) flush() {
	for range 5 {
		if r, err := y.a.DB.One("PRAGMA wal_checkpoint(TRUNCATE)"); err == nil && r.I("busy") == 0 {
			return
		}
		pause()
	}
}
