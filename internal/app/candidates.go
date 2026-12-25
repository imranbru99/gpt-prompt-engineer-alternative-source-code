package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/agent"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

const (
	mostActive = 40
	mostAll    = 60
)

// compose puts a prompt and an example together. Only the prompt is searched for the place of the example.
func compose(prompt, input string) []agent.Message {
	if strings.Contains(prompt, "{{input}}") {
		return []agent.Message{{Role: "user", Content: strings.ReplaceAll(prompt, "{{input}}", input)}}
	}
	return []agent.Message{{Role: "system", Content: prompt}, {Role: "user", Content: input}}
}

func (y *yard) addCandidate(t store, con Row, plan platform.Plan, r Row) (int64, error) {
	if con.S("phase") == "final" {
		return 0, bad("A final is running. New candidates can enter when it is over.")
	}
	label, body := strings.Join(strings.Fields(r.S("label")), " "), strings.TrimSpace(strings.ReplaceAll(r.S("body"), "\r\n", "\n"))
	if body == "" || utf8.RuneCountInString(body) > contest.MostRunes {
		return 0, bad("A prompt has between 1 and %d characters.", contest.MostRunes)
	}
	id := con.I("id")
	if twin, _ := t.One("SELECT label FROM yard_candidates WHERE contest_id=? AND body=?", id, body); twin != nil {
		return 0, bad("“%s” has exactly this text already.", twin.S("label"))
	}
	all := t.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=?", id)
	lim := int64(mostAll)
	if n, ok := plan.Limits["candidates"]; ok && n >= 0 {
		lim = min(lim, n)
	}
	if all >= lim {
		return 0, bad("This contest holds %d candidates, which is the most your plan or the app allows.", all)
	}
	if t.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=? AND status='in'", id) >= mostActive {
		return 0, bad("At most %d candidates can compete at the same time. Retire one first.", mostActive)
	}
	if label == "" {
		label = "Candidate " + itoa(all+1)
	}
	label = contest.Short(label, 60)
	for base, i := label, 2; t.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=? AND label=?", id, label) > 0; i++ {
		label = fmt.Sprintf("%s %d", contest.Short(base, 55), i)
	}
	n := Row{"workspace_id": con.I("workspace_id"), "contest_id": id, "label": label, "body": body, "created_at": platform.Now()}
	for _, k := range []string{"parts", "parent_id", "origin", "author_id", "note"} {
		if v, ok := r[k]; ok {
			n[k] = v
		}
	}
	cid, err := t.Insert("yard_candidates", n)
	if err == nil {
		err = y.log(t, con, "%s entered the contest", label)
	}
	return cid, err
}

// hidden lists the answers that people still have to judge without knowing the author.
func (y *yard) hidden(con int64) (map[[2]int64]bool, error) {
	rs, err := y.a.DB.All("SELECT a_id,b_id,example_id FROM yard_pairs WHERE contest_id=? AND people='open'", con)
	out := map[[2]int64]bool{}
	for _, r := range rs {
		out[[2]int64{r.I("a_id"), r.I("example_id")}] = true
		out[[2]int64{r.I("b_id"), r.I("example_id")}] = true
	}
	return out, err
}

func (y *yard) candidate(c *platform.Ctx, con Row) (Row, error) {
	r, err := y.a.DB.One("SELECT x.*,u.name AS author FROM yard_candidates x LEFT JOIN users u ON u.id=x.author_id WHERE x.id=? AND x.contest_id=?", c.ID("cand"), con.I("id"))
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

// family sorts candidates so that each version stands below the one it came from.
func family(cands []Row) []Row {
	kids := map[int64][]Row{}
	have := map[int64]bool{}
	for _, c := range cands {
		have[c.I("id")] = true
	}
	for _, c := range cands {
		p := c.I("parent_id")
		if !have[p] {
			p = 0
		}
		kids[p] = append(kids[p], c)
	}
	out := []Row{}
	var walk func(int64, int)
	walk = func(p int64, d int) {
		for _, c := range kids[p] {
			c["depth"], c["pad"] = int64(d), int64(min(d, 6)*18)
			out = append(out, c)
			walk(c.I("id"), d+1)
		}
	}
	walk(0, 0)
	return out
}

func partsOf(c Row) map[string]int64 {
	out := map[string]int64{}
	_ = json.Unmarshal([]byte(c.S("parts")), &out)
	return out
}

func (y *yard) candidateRoutes() {
	a := y.a
	base := func(con Row) string { return "/app/contests/" + itoa(con.I("id")) }
	a.Member("GET /app/contests/{id}/candidates", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		cs, err := a.DB.All("SELECT x.*,u.name AS author,(SELECT COUNT(*) FROM yard_answers w WHERE w.candidate_id=x.id) AS answers FROM yard_candidates x LEFT JOIN users u ON u.id=x.author_id WHERE x.contest_id=? ORDER BY x.id", con.I("id"))
		if err != nil {
			return err
		}
		ideas, err := a.DB.All("SELECT i.*,p.label AS parent,p.body AS before FROM yard_ideas i LEFT JOIN yard_candidates p ON p.id=i.parent_id WHERE i.contest_id=? ORDER BY i.id", con.I("id"))
		if err != nil {
			return err
		}
		for _, i := range ideas {
			if i.S("before") != "" {
				i["diff"] = contest.Diff(i.S("before"), i.S("body"))
			}
		}
		lib, err := a.DB.All("SELECT id,title FROM prompts WHERE workspace_id=? ORDER BY title COLLATE NOCASE", c.WSID())
		if err != nil {
			return err
		}
		return y.page(c, con, "candidates", "candidates", Row{"Rows": family(cs), "Ideas": ideas, "Library": lib, "Ready": y.model(c.WS).Ready()})
	})
	a.Member("POST /app/contests/{id}/candidates", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		r := Row{"label": c.F("label"), "body": c.F("body"), "note": contest.Short(c.F("note"), 500), "origin": "person", "author_id": c.UID()}
		if lib := c.F("prompt"); lib != "" && r.S("body") == "" {
			p, err := a.DB.One("SELECT title,body FROM prompts WHERE id=? AND workspace_id=?", lib, c.WSID())
			if err != nil {
				return err
			}
			if p == nil {
				return platform.ErrNotFound
			}
			r["body"], r["origin"] = p.S("body"), "library"
			if r.S("label") == "" {
				r["label"] = p.S("title")
			}
		}
		if p := c.F("parent"); p != "" {
			if a.DB.Int("SELECT COUNT(*) FROM yard_candidates WHERE id=? AND contest_id=?", p, con.I("id")) == 0 {
				return platform.ErrNotFound
			}
			r["parent_id"], _ = strconv.ParseInt(p, 10, 64)
		}
		id := int64(0)
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err == nil {
				id, err = y.addCandidate(t, con, c.Plan(), r)
			}
			return err
		})
		if err != nil {
			return err
		}
		if r.I("parent_id") > 0 {
			return c.Go(base(con)+"/candidates/"+itoa(id), "The new version competes beside the old one.")
		}
		return c.Go(base(con)+"/candidates", "The candidate is in.")
	})
	a.Member("GET /app/contests/{id}/candidates/{cand}", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		x, err := y.candidate(c, con)
		if err != nil {
			return err
		}
		data := Row{"X": x}
		if x.I("parent_id") > 0 {
			if p, _ := a.DB.One("SELECT id,label,body FROM yard_candidates WHERE id=? AND contest_id=?", x.I("parent_id"), con.I("id")); p != nil {
				data["Parent"], data["Diff"] = p, contest.Diff(p.S("body"), x.S("body"))
			}
		}
		data["Children"], err = a.DB.All("SELECT id,label FROM yard_candidates WHERE parent_id=? AND contest_id=? ORDER BY id", x.I("id"), con.I("id"))
		if err != nil {
			return err
		}
		if data["Answers"], data["Hidden"], err = y.shown(con, x.I("id")); err != nil {
			return err
		}
		st, err := y.standings(con)
		if err != nil {
			return err
		}
		for _, r := range st.Rows {
			if r.ID == x.I("id") {
				data["Stand"] = r
			}
		}
		return y.page(c, con, "candidate", "candidates", data)
	})
	a.Member("POST /app/contests/{id}/candidates/{cand}", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		x, err := y.candidate(c, con)
		if err != nil {
			return err
		}
		to, msg := base(con)+"/candidates", ""
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			if con.S("phase") == "final" {
				return bad("A final is running. The field stays as it is until it is over.")
			}
			id := x.I("id")
			switch c.F("do") {
			case "retire":
				msg = x.S("label") + " no longer competes. Its results stay."
				if _, err := t.Run("UPDATE yard_candidates SET status='retired',why=? WHERE id=?", "taken out by "+c.User.S("name"), id); err != nil {
					return err
				}
				return y.log(t, con, "%s was taken out by %s", x.S("label"), c.User.S("name"))
			case "back":
				if t.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=? AND status='in'", con.I("id")) >= mostActive {
					return bad("At most %d candidates can compete at the same time.", mostActive)
				}
				msg = x.S("label") + " competes again."
				if _, err := t.Run("UPDATE yard_candidates SET status='in',why='' WHERE id=?", id); err != nil {
					return err
				}
				return y.log(t, con, "%s was brought back by %s", x.S("label"), c.User.S("name"))
			case "delete":
				if t.Int("SELECT COUNT(*) FROM yard_answers WHERE candidate_id=?", id)+t.Int("SELECT COUNT(*) FROM yard_round_cands WHERE candidate_id=?", id)+t.Int("SELECT COUNT(*) FROM yard_pairs WHERE a_id=?1 OR b_id=?1", id) > 0 {
					return bad("A candidate that has played stays, because the results of others depend on it. You can take it out.")
				}
				msg = x.S("label") + " is deleted."
				if _, err := t.Run("UPDATE yard_candidates SET parent_id=0 WHERE parent_id=?", id); err != nil {
					return err
				}
				_, err := t.Run("DELETE FROM yard_candidates WHERE id=?", id)
				return err
			}
			return bad("Unknown action.")
		})
		if err != nil {
			return err
		}
		return c.Go(to, msg)
	})
	a.Member("POST /app/contests/{id}/candidates/{cand}/keep", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		x, err := y.candidate(c, con)
		if err != nil {
			return err
		}
		res := "Candidate in “" + con.S("title") + "”"
		if con.I("champion_id") == x.I("id") {
			res = "Champion of “" + con.S("title") + "”: " + con.S("champion_why")
		}
		id, err := a.DB.Insert("prompts", Row{"workspace_id": c.WSID(), "created_by": c.UID(), "created_at": platform.Now(), "title": x.S("label"), "topic": con.S("title"), "result": contest.Short(res, 300), "body": x.S("body")})
		if err != nil {
			return err
		}
		return c.Go("/app/prompts/"+itoa(id), "Kept in the library.")
	})
	a.Member("POST /app/contests/{id}/ideas", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(c.F("n"))
		if err != nil || n < 1 || n > 10 {
			return bad("Ask for one to ten proposals.")
		}
		if err := y.think(c, con, n, c.F("parent"), contest.Short(c.F("wish"), 1000)); err != nil {
			return err
		}
		return c.Go(base(con)+"/candidates", "The model was asked for proposals. They appear here in a moment.")
	})
	a.Member("POST /app/contests/{id}/ideas/{idea}", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		msg := "The proposal is dropped."
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			i, err := t.One("SELECT * FROM yard_ideas WHERE id=? AND contest_id=?", c.ID("idea"), con.I("id"))
			if err != nil {
				return err
			}
			if i == nil {
				return platform.ErrNotFound
			}
			if c.F("do") == "take" {
				msg = "The proposal is in."
				if _, err := y.addCandidate(t, con, c.Plan(), Row{"label": i.S("label"), "body": i.S("body"), "note": i.S("why"), "origin": "model", "parent_id": i.I("parent_id")}); err != nil {
					return err
				}
			}
			_, err = t.Run("DELETE FROM yard_ideas WHERE id=?", i.I("id"))
			return err
		})
		if err != nil {
			return err
		}
		return c.Go(base(con)+"/candidates", msg)
	})
	a.Member("GET /app/contests/{id}/parts", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT * FROM yard_parts WHERE contest_id=? ORDER BY id", con.I("id"))
		if err != nil {
			return err
		}
		eff, n, err := y.partTable(con, ps)
		if err != nil {
			return err
		}
		groups, combos := []Row{}, 1
		for _, s := range slots {
			mine := []Row{}
			for _, p := range ps {
				if p.S("slot") == s {
					p["effect"] = eff[p.I("id")]
					mine = append(mine, p)
				}
			}
			if len(mine) > 0 {
				combos = min(combos*len(mine), 1_000_000)
			}
			groups = append(groups, Row{"slot": s, "name": slotNames[s], "parts": mine})
		}
		if len(ps) == 0 {
			combos = 0
		}
		blocks, err := a.DB.All("SELECT id,title,slot FROM blocks WHERE workspace_id=? ORDER BY slot,title COLLATE NOCASE", c.WSID())
		if err != nil {
			return err
		}
		return y.page(c, con, "parts", "parts", Row{"Groups": groups, "Combos": combos, "Blocks": blocks, "Built": n, "Slots": slots})
	})
	a.Member("POST /app/contests/{id}/parts", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		slot, label, body := c.F("slot"), contest.Short(c.F("label"), 60), c.F("body")
		if b := c.F("block"); b != "" && body == "" {
			r, err := a.DB.One("SELECT * FROM blocks WHERE id=? AND workspace_id=?", b, c.WSID())
			if err != nil {
				return err
			}
			if r == nil {
				return platform.ErrNotFound
			}
			slot, body = r.S("slot"), r.S("body")
			if label == "" {
				label = contest.Short(r.S("title"), 60)
			}
		}
		if !slices.Contains(slots, slot) || body == "" || label == "" || utf8.RuneCountInString(body) > 8000 {
			return bad("A part needs a kind, a name and a text of at most 8,000 characters.")
		}
		err = y.change(func(t store) error {
			if t.Int("SELECT COUNT(*) FROM yard_parts WHERE contest_id=? AND slot=?", con.I("id"), slot) >= 8 {
				return bad("Eight parts of one kind are the most.")
			}
			if t.Int("SELECT COUNT(*) FROM yard_parts WHERE contest_id=? AND slot=? AND label=?", con.I("id"), slot, label) > 0 {
				return bad("There is a part with this name already.")
			}
			_, err := t.Insert("yard_parts", Row{"workspace_id": c.WSID(), "contest_id": con.I("id"), "slot": slot, "label": label, "body": body, "created_at": platform.Now()})
			return err
		})
		if err != nil {
			return err
		}
		return c.Go(base(con)+"/parts", "The part is added.")
	})
	a.Member("POST /app/contests/{id}/parts/{part}/delete", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		err = y.change(func(t store) error {
			cs, err := t.All("SELECT parts FROM yard_candidates WHERE contest_id=? AND parts<>''", con.I("id"))
			if err != nil {
				return err
			}
			for _, x := range cs {
				for _, p := range partsOf(x) {
					if p == c.ID("part") {
						return bad("A candidate uses this part, so it stays.")
					}
				}
			}
			_, err = t.Run("DELETE FROM yard_parts WHERE id=? AND contest_id=?", c.ID("part"), con.I("id"))
			return err
		})
		if err != nil {
			return err
		}
		return c.Go(base(con)+"/parts", "The part is deleted.")
	})
	a.Member("POST /app/contests/{id}/build", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		most, err := strconv.Atoi(c.F("most"))
		if err != nil || most < 2 || most > mostActive {
			return bad("Build between 2 and %d candidates.", mostActive)
		}
		made, skipped := 0, 0
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			made, skipped, err = y.build(t, con, c.Plan(), c.UID(), most)
			return err
		})
		if err != nil {
			return err
		}
		msg := fmt.Sprintf("%d candidates built from the parts.", made)
		if skipped > 0 {
			msg += fmt.Sprintf(" %d were in the contest already.", skipped)
		}
		return c.Go(base(con)+"/candidates", msg)
	})
}

// build makes candidates from the parts of a contest.
func (y *yard) build(t store, con Row, plan platform.Plan, author int64, most int) (int, int, error) {
	ps, err := t.All("SELECT * FROM yard_parts WHERE contest_id=? ORDER BY id", con.I("id"))
	if err != nil {
		return 0, 0, err
	}
	groups, names, by := [][]int{}, []string{}, map[int]Row{}
	for _, s := range slots {
		g := []int{}
		for _, p := range ps {
			if p.S("slot") == s {
				g = append(g, int(p.I("id")))
				by[int(p.I("id"))] = p
			}
		}
		if len(g) > 0 {
			groups, names = append(groups, g), append(names, s)
		}
	}
	combos := contest.Combine(groups, most, contest.Rand(seedOf(con), 7))
	if len(groups) == 0 || len(combos) < 2 {
		return 0, 0, bad("Add at least two parts of one kind first.")
	}
	made, skipped := 0, 0
	for _, combo := range combos {
		use, label, body := map[string]int64{}, []string{}, []string{}
		for i, id := range combo {
			use[names[i]] = int64(id)
			body = append(body, strings.TrimSpace(by[id].S("body")))
			if len(groups[i]) > 1 {
				label = append(label, by[id].S("label"))
			}
		}
		text := strings.Join(body, "\n\n")
		if t.Int("SELECT COUNT(*) FROM yard_candidates WHERE contest_id=? AND body=?", con.I("id"), strings.ReplaceAll(text, "\r\n", "\n")) > 0 {
			skipped++
			continue
		}
		b, _ := json.Marshal(use)
		if _, err := y.addCandidate(t, con, plan, Row{"label": strings.Join(label, " + "), "body": text, "parts": string(b), "origin": "parts", "author_id": author}); err != nil {
			return 0, 0, err
		}
		made++
	}
	return made, skipped, nil
}
