package app

import (
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

func body(c *platform.Ctx, v any) error {
	d := json.NewDecoder(io.LimitReader(c.R.Body, 6<<20))
	if err := d.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return bad("The request has no content.")
		}
		return bad("The content is not valid JSON of the described form.")
	}
	return nil
}

func (y *yard) apiRoutes() {
	a := y.a
	short := func(r Row) Row {
		return Row{"id": r.I("id"), "title": r.S("title"), "decides": r.S("decides"), "phase": r.S("phase"), "season": r.I("season"), "champion": r.I("champion_id"), "created_at": r.I("created_at"), "updated_at": r.I("updated_at")}
	}
	a.API("GET /api/v1/contests", "viewer", func(c *platform.Ctx) error {
		rs, err := a.DB.All("SELECT * FROM yard_contests WHERE workspace_id=? ORDER BY id DESC LIMIT 500", c.WSID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, short(r))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/contests/{id}", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		out := short(con)
		out["task"], out["a_good_answer"], out["rules"] = con.S("task"), con.S("good"), rulesOf(con)
		if out["candidates"], err = a.DB.All("SELECT id,label AS name,body AS prompt,status,parent_id AS parent FROM yard_candidates WHERE contest_id=? ORDER BY id", con.I("id")); err != nil {
			return err
		}
		es, err := a.DB.All("SELECT id,n AS number,input,expected,good,sealed,opened_at FROM yard_examples WHERE contest_id=? ORDER BY n", con.I("id"))
		if err != nil {
			return err
		}
		list := []Row{}
		for _, e := range es {
			if open(e) {
				delete(e, "sealed")
				delete(e, "opened_at")
				list = append(list, e)
			}
		}
		out["examples"], out["sealed_examples"] = list, len(es)-len(list)
		if r, _ := openRound(a.DB, con.I("id")); r != nil {
			p := y.progress(a.DB, con, r)
			out["round"] = Row{"kind": r.S("kind"), "number": r.I("n"), "answers": p.Answers, "answers_needed": p.Need, "judged": p.Judged, "pairs": p.Pairs}
		}
		return c.JSON(200, out)
	})
	a.API("GET /api/v1/contests/{id}/table", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		st, err := y.standings(con)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, l := range st.Rows {
			r := Row{"id": l.ID, "name": l.Label, "status": l.Status, "comparisons": l.Games, "points": l.Standing.Won, "examples": l.Examples, "champion": l.Champion}
			if l.Played {
				r["rating"], r["from"], r["to"] = int64(l.Rating), int64(l.Lo), int64(l.Hi)
			}
			out = append(out, r)
		}
		res := Row{"data": out, "examples": st.Examples, "comparisons": st.Pairs, "leader_is_clearly_ahead": st.Ahead && st.Leader != nil && st.Pairs > 0, "note": "Practice results. Only a final on sealed examples names a winner."}
		f, err := a.DB.One("SELECT * FROM yard_rounds WHERE contest_id=? AND kind='final' AND verdict<>'' ORDER BY id DESC LIMIT 1", con.I("id"))
		if err != nil {
			return err
		}
		if o := readOutcome(f); o != nil {
			fin := Row{"says": o.Says(), "examples": o.Examples, "clear_winner": nil}
			if o.Winner >= 0 {
				fin["clear_winner"] = o.IDs[o.Winner]
			}
			res["final"] = fin
		}
		return c.JSON(200, res)
	})
	a.API("GET /api/v1/contests/{id}/champion", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		x, err := a.DB.One("SELECT id,label AS name,body AS prompt FROM yard_candidates WHERE id=? AND contest_id=?", con.I("champion_id"), con.I("id"))
		if err != nil {
			return err
		}
		if x == nil {
			return c.JSON(404, Row{"error": "this contest has no champion yet"})
		}
		x["why"], x["since"] = con.S("champion_why"), con.I("champion_at")
		return c.JSON(200, x)
	})
	a.API("GET /api/v1/contests/{id}/missing", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		rs, err := y.missing(con, 1000)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, Row{"candidate": r.I("c"), "example": r.I("e"), "messages": compose(r.S("prompt"), r.S("input"))})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/contests/{id}/answers", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		var in struct {
			Answers []struct {
				Candidate, Example int64
				Answer             *string
			}
		}
		if err := body(c, &in); err != nil {
			return err
		}
		if len(in.Answers) == 0 || len(in.Answers) > 1000 {
			return bad("Send between 1 and 1,000 answers.")
		}
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			for i, w := range in.Answers {
				if w.Answer == nil {
					return bad("Entry %d has no field “answer”.", i+1)
				}
				if err := y.putAnswer(t, con, w.Candidate, w.Example, *w.Answer, "sent", 0); err != nil {
					if errors.Is(err, platform.ErrNotFound) {
						return bad("Entry %d names a candidate or an example that is not in this contest or still sealed.", i+1)
					}
					var ue platform.UserError
					if errors.As(err, &ue) {
						return bad("Entry %d: %s", i+1, ue.Error())
					}
					return err
				}
			}
			return y.settle(t, con)
		})
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"saved": len(in.Answers)})
	})
	a.API("POST /api/v1/contests/{id}/examples", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		var in struct {
			Examples []struct{ Input, Expected, Good string }
			Seal     int
		}
		if err := body(c, &in); err != nil {
			return err
		}
		es := []example{}
		for i, e := range in.Examples {
			if e.Input == "" || utf8.RuneCountInString(e.Input) > contest.MostRunes || utf8.RuneCountInString(e.Expected) > contest.MostRunes || utf8.RuneCountInString(e.Good) > contest.MostRunes {
				return bad("Example %d needs an input, and no field may have more than %d characters.", i+1, contest.MostRunes)
			}
			es = append(es, example{e.Input, e.Expected, e.Good})
		}
		if len(es) == 0 {
			return bad("Send at least one example.")
		}
		if err := y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			return y.addExamples(t, con, es, in.Seal)
		}); err != nil {
			return err
		}
		return c.JSON(201, Row{"added": len(es), "sealed": in.Seal})
	})
	a.API("POST /api/v1/contests/{id}/candidates", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		var in struct {
			Name, Prompt, Note string
			Parent             int64
		}
		if err := body(c, &in); err != nil {
			return err
		}
		if in.Parent != 0 && a.DB.Int("SELECT COUNT(*) FROM yard_candidates WHERE id=? AND contest_id=?", in.Parent, con.I("id")) == 0 {
			return bad("The parent is not in this contest.")
		}
		id := int64(0)
		if err := y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err == nil {
				id, err = y.addCandidate(t, con, c.Plan(), Row{"label": in.Name, "body": in.Prompt, "note": contest.Short(in.Note, 500), "parent_id": in.Parent, "origin": "sent", "author_id": c.UID()})
			}
			return err
		}); err != nil {
			return err
		}
		return c.JSON(201, Row{"id": id})
	})
}
