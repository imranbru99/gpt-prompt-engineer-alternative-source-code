package app

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

const mostExamples = 3000

type example struct{ input, expected, good string }

var exampleNames = map[string][]string{"input": {"input", "text", "question", "example", "message", "mail"}, "expected": {"expected", "answer", "solution", "expected answer", "result"}, "good": {"good", "note", "description", "a good answer", "criteria"}}

// readExamples understands a table with headings, or up to three columns without.
func readExamples(raw []byte) ([]example, error) {
	rows, err := contest.ReadTable(raw)
	if err != nil {
		return nil, platform.UserError(err.Error())
	}
	cols := contest.Columns(rows[0], exampleNames)
	if _, ok := cols["input"]; ok {
		rows = rows[1:]
	} else {
		cols = map[string]int{"input": 0, "expected": 1, "good": 2}
	}
	at := func(r []string, k string) string {
		if i, ok := cols[k]; ok && i < len(r) {
			return r[i]
		}
		return ""
	}
	out := []example{}
	for _, r := range rows {
		if e := (example{at(r, "input"), at(r, "expected"), at(r, "good")}); e.input != "" {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, bad("No example was found. Each needs a text in the column “input”.")
	}
	return out, nil
}

// upload reads a file or a text field of a form.
func upload(c *platform.Ctx, file, text string) ([]byte, error) {
	if err := c.R.ParseMultipartForm(6 << 20); err != nil && c.R.MultipartForm == nil && strings.HasPrefix(c.R.Header.Get("Content-Type"), "multipart/") {
		return nil, bad("The file is too large. At most 5 MB fit at once, so split it into parts.")
	}
	f, _, err := c.R.FormFile(file)
	if err != nil {
		return []byte(c.R.FormValue(text)), nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 6<<20))
	if len(b) == 0 && err == nil {
		b = []byte(c.R.FormValue(text))
	}
	return b, err
}

// addExamples stores examples and puts a number of them under seal. Which ones is drawn with the seed of the contest.
func (y *yard) addExamples(t store, con Row, es []example, seal int) error {
	id := con.I("id")
	if con.S("phase") == "final" {
		return bad("A final is running. Add examples when it is over.")
	}
	if t.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=?", id)+int64(len(es)) > mostExamples {
		return bad("A contest holds at most %d examples.", mostExamples)
	}
	if seal < 0 || seal > len(es) {
		return bad("Choose between 0 and %d examples to seal.", len(es))
	}
	n := t.Int("SELECT COALESCE(MAX(n),0) FROM yard_examples WHERE contest_id=?", id)
	order := contest.Rand(seedOf(con), uint64(1000+n)).Perm(len(es))
	hidden := map[int]bool{}
	for _, k := range order[:seal] {
		hidden[k] = true
	}
	for i, e := range es {
		s := 0
		if hidden[i] {
			s = 1
		}
		if _, err := t.Insert("yard_examples", Row{"workspace_id": con.I("workspace_id"), "contest_id": id, "n": n + int64(i) + 1, "input": e.input, "expected": e.expected, "good": e.good, "sealed": s, "created_at": platform.Now()}); err != nil {
			return err
		}
	}
	return y.log(t, con, "%d examples added, %d of them sealed for the final", len(es), seal)
}

// open tells whether the text of an example may be shown. Sealed ones stay closed for everybody until the final.
func open(e Row) bool { return !e.B("sealed") || e.I("opened_at") > 0 }

func (y *yard) exampleRoutes() {
	a := y.a
	a.Member("GET /app/contests/{id}/examples", "viewer", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		pg, _ := strconv.Atoi(c.F("page"))
		pg = max(1, min(pg, 1000))
		rs, err := a.DB.All("SELECT e.*,(SELECT COUNT(*) FROM yard_round_examples r WHERE r.example_id=e.id) AS used,(SELECT COUNT(*) FROM yard_answers x WHERE x.example_id=e.id) AS answers FROM yard_examples e WHERE e.contest_id=? ORDER BY n LIMIT 51 OFFSET ?", con.I("id"), (pg-1)*50)
		if err != nil {
			return err
		}
		more := len(rs) > 50
		if more {
			rs = rs[:50]
		}
		for _, r := range rs {
			if !open(r) {
				r["input"], r["expected"], r["good"], r["closed"] = "", "", "", int64(1)
			}
		}
		sealed := a.DB.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=? AND sealed=1 AND opened_at=0", con.I("id"))
		return y.page(c, con, "examples", "examples", Row{"Rows": rs, "N": pg, "Prev": pg - 1, "Next": pg + 1, "More": more, "Sealed": sealed, "Practice": a.DB.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=? AND sealed=0", con.I("id")),
			"NoExpected": a.DB.Int("SELECT COUNT(*) FROM yard_examples WHERE contest_id=? AND trim(expected)=''", con.I("id")), "Needs": rulesOf(con).NeedsExpected(), "Least": contest.Least(2)})
	})
	a.Member("POST /app/contests/{id}/examples", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		raw, err := upload(c, "file", "table")
		if err != nil {
			return err
		}
		es := []example{}
		if c.F("input") != "" {
			es = append(es, example{c.F("input"), c.F("expected"), c.F("good")})
			for _, s := range []string{c.F("input"), c.F("expected"), c.F("good")} {
				if utf8.RuneCountInString(s) > contest.MostRunes {
					return bad("A field holds at most %d characters.", contest.MostRunes)
				}
			}
		} else if es, err = readExamples(raw); err != nil {
			return err
		}
		seal := 0
		switch s := c.F("seal"); s {
		case "":
		case "third":
			seal = (len(es) + 1) / 3
		case "half":
			seal = len(es) / 2
		case "all":
			seal = len(es)
		default:
			return bad("Choose how many examples to seal.")
		}
		err = y.change(func(t store) error {
			con, err := y.load(t, c.WSID(), con.I("id"))
			if err != nil {
				return err
			}
			return y.addExamples(t, con, es, seal)
		})
		if err != nil {
			return err
		}
		return c.Go("/app/contests/"+itoa(con.I("id"))+"/examples", strconv.Itoa(len(es))+" added, "+strconv.Itoa(seal)+" of them sealed.")
	})
	a.Member("POST /app/contests/{id}/examples/{ex}/delete", "editor", func(c *platform.Ctx) error {
		con, err := y.contest(c)
		if err != nil {
			return err
		}
		err = y.change(func(t store) error {
			n, err := t.Changed("DELETE FROM yard_examples WHERE id=?1 AND contest_id=?2 AND NOT EXISTS(SELECT 1 FROM yard_round_examples WHERE example_id=?1) AND NOT EXISTS(SELECT 1 FROM yard_answers WHERE example_id=?1)", c.ID("ex"), con.I("id"))
			if err == nil && n == 0 {
				err = bad("An example that was used in a round stays, because results depend on it.")
			}
			return err
		})
		if err != nil {
			return err
		}
		return c.Go("/app/contests/"+itoa(con.I("id"))+"/examples", "The example is deleted.")
	})
}
