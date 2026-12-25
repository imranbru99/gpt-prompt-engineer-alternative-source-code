package app

import (
	"context"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/agent"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

const schema = `
CREATE TABLE IF NOT EXISTS yard_contests(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, title TEXT NOT NULL, task TEXT NOT NULL, good TEXT NOT NULL DEFAULT '', decides TEXT NOT NULL, second TEXT NOT NULL DEFAULT '', judges INTEGER NOT NULL DEFAULT 1, no_authors INTEGER NOT NULL DEFAULT 0, rules TEXT NOT NULL DEFAULT '{}', seed INTEGER NOT NULL, season INTEGER NOT NULL DEFAULT 1, phase TEXT NOT NULL DEFAULT 'practice', champion_id INTEGER NOT NULL DEFAULT 0, champion_why TEXT NOT NULL DEFAULT '', champion_at INTEGER NOT NULL DEFAULT 0, auto_retire INTEGER NOT NULL DEFAULT 1, per_round INTEGER NOT NULL DEFAULT 6,
 model TEXT NOT NULL DEFAULT '', judge_model TEXT NOT NULL DEFAULT '', temperature TEXT NOT NULL DEFAULT '', max_out INTEGER NOT NULL DEFAULT 500, price_in INTEGER NOT NULL DEFAULT 0, price_out INTEGER NOT NULL DEFAULT 0, judge_in INTEGER NOT NULL DEFAULT 0, judge_out INTEGER NOT NULL DEFAULT 0, limit_calls INTEGER NOT NULL DEFAULT 0, used_calls INTEGER NOT NULL DEFAULT 0, limit_nano INTEGER NOT NULL DEFAULT 0, spent INTEGER NOT NULL DEFAULT 0, held INTEGER NOT NULL DEFAULT 0, busy INTEGER NOT NULL DEFAULT 0, thinking INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '',
 share_hash TEXT NOT NULL DEFAULT '', share_seal TEXT NOT NULL DEFAULT '', share_until INTEGER NOT NULL DEFAULT 0, share_texts INTEGER NOT NULL DEFAULT 0, created_by INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_yard_contests ON yard_contests(workspace_id);
CREATE INDEX IF NOT EXISTS ix_yard_share ON yard_contests(share_hash) WHERE share_hash<>'';
CREATE TABLE IF NOT EXISTS yard_examples(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, n INTEGER NOT NULL, input TEXT NOT NULL, expected TEXT NOT NULL DEFAULT '', good TEXT NOT NULL DEFAULT '', sealed INTEGER NOT NULL DEFAULT 0, opened_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, UNIQUE(contest_id,n));
CREATE TABLE IF NOT EXISTS yard_parts(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, slot TEXT NOT NULL, label TEXT NOT NULL, body TEXT NOT NULL, created_at INTEGER NOT NULL, UNIQUE(contest_id,slot,label));
CREATE TABLE IF NOT EXISTS yard_candidates(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, label TEXT NOT NULL, body TEXT NOT NULL, parts TEXT NOT NULL DEFAULT '', parent_id INTEGER NOT NULL DEFAULT 0, origin TEXT NOT NULL DEFAULT 'person', author_id INTEGER NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'in', why TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, UNIQUE(contest_id,label));
CREATE TABLE IF NOT EXISTS yard_rounds(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, season INTEGER NOT NULL, n INTEGER NOT NULL, kind TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', verdict TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX IF NOT EXISTS ix_yard_open ON yard_rounds(contest_id) WHERE status='open';
CREATE TABLE IF NOT EXISTS yard_round_examples(round_id INTEGER NOT NULL, example_id INTEGER NOT NULL, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, PRIMARY KEY(round_id,example_id));
CREATE TABLE IF NOT EXISTS yard_round_cands(round_id INTEGER NOT NULL, candidate_id INTEGER NOT NULL, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, PRIMARY KEY(round_id,candidate_id));
CREATE TABLE IF NOT EXISTS yard_answers(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, candidate_id INTEGER NOT NULL, example_id INTEGER NOT NULL, body TEXT NOT NULL DEFAULT '', state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', source TEXT NOT NULL, tokens_in INTEGER NOT NULL DEFAULT 0, tokens_out INTEGER NOT NULL DEFAULT 0, counted INTEGER NOT NULL DEFAULT 0, author_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, UNIQUE(candidate_id,example_id));
CREATE INDEX IF NOT EXISTS ix_yard_answers ON yard_answers(contest_id);
CREATE TABLE IF NOT EXISTS yard_pairs(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, round_id INTEGER NOT NULL, example_id INTEGER NOT NULL, a_id INTEGER NOT NULL, b_id INTEGER NOT NULL, code TEXT NOT NULL UNIQUE, people TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '', m0 TEXT NOT NULL DEFAULT '', m1 TEXT NOT NULL DEFAULT '', same INTEGER NOT NULL DEFAULT 0, UNIQUE(example_id,a_id,b_id));
CREATE INDEX IF NOT EXISTS ix_yard_pairs ON yard_pairs(contest_id,round_id);
CREATE TABLE IF NOT EXISTS yard_leases(pair_id INTEGER NOT NULL, user_id INTEGER NOT NULL, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, until INTEGER NOT NULL, PRIMARY KEY(pair_id,user_id));
CREATE TABLE IF NOT EXISTS yard_votes(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, pair_id INTEGER NOT NULL, kind TEXT NOT NULL, user_id INTEGER NOT NULL DEFAULT 0, swapped INTEGER NOT NULL DEFAULT 0, side TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '', own INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, UNIQUE(pair_id,kind,user_id,swapped));
CREATE INDEX IF NOT EXISTS ix_yard_votes ON yard_votes(contest_id);
CREATE TABLE IF NOT EXISTS yard_calls(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, kind TEXT NOT NULL, hash TEXT NOT NULL, state TEXT NOT NULL, hold INTEGER NOT NULL DEFAULT 0, cost INTEGER NOT NULL DEFAULT 0, tokens_in INTEGER NOT NULL DEFAULT 0, tokens_out INTEGER NOT NULL DEFAULT 0, counted INTEGER NOT NULL DEFAULT 0, reply TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', times INTEGER NOT NULL DEFAULT 1, reused INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, done_at INTEGER NOT NULL DEFAULT 0, UNIQUE(workspace_id,hash));
CREATE INDEX IF NOT EXISTS ix_yard_calls ON yard_calls(contest_id);
CREATE TABLE IF NOT EXISTS yard_ideas(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, parent_id INTEGER NOT NULL DEFAULT 0, label TEXT NOT NULL, body TEXT NOT NULL, why TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS yard_log(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL, contest_id INTEGER NOT NULL, text TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_yard_log ON yard_log(contest_id);
`

// tables lists everything that belongs to one contest.
var tables = []string{"yard_examples", "yard_parts", "yard_candidates", "yard_rounds", "yard_round_examples", "yard_round_cands", "yard_answers", "yard_pairs", "yard_leases", "yard_votes", "yard_calls", "yard_ideas", "yard_log"}

type yard struct {
	a       *platform.App
	ctx     context.Context
	mu      sync.Mutex // one decision at a time
	tell    []func()
	wake    chan struct{}
	workers int
	wait    time.Duration
	flying  map[int64]int       // requests on their way, by contest
	cool    map[int64]time.Time // contests that wait a moment
	fails   map[int64]int       // failures in a row
	full    map[int64]bool      // contests whose ceiling has no room until a running request is done
	memo    sync.Mutex
	tabs    map[string]*contest.Table
}

func number(name string, def, most int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 && n <= most {
		return n
	}
	return def
}

func newYard(ctx context.Context, a *platform.App) *yard {
	return &yard{a: a, ctx: ctx, wake: make(chan struct{}, 1), workers: number("WORKERS", 4, 64), wait: time.Duration(number("ANSWER_SECONDS", 120, 900)) * time.Second,
		flying: map[int64]int{}, cool: map[int64]time.Time{}, fails: map[int64]int{}, full: map[int64]bool{}, tabs: map[string]*contest.Table{}}
}

// Setup adds the product to the server.
func Setup(ctx context.Context, a *platform.App) error {
	if _, err := a.DB.Exec(schema); err != nil {
		return err
	}
	y := newYard(ctx, a)
	if err := y.recover(); err != nil {
		return err
	}
	for _, rs := range modules() {
		if err := a.AddResource(rs); err != nil {
			return err
		}
	}
	a.Dashboard = y.home
	y.contestRoutes()
	y.exampleRoutes()
	y.candidateRoutes()
	y.roundRoutes()
	y.judgeRoutes()
	y.askRoutes()
	y.reportRoutes()
	y.apiRoutes()
	go y.work()
	return nil
}

// model is the connection of a workspace, or the shared one of the server.
func (y *yard) model(ws Row) agent.Model {
	m := agent.Model{Base: ws.S("llm_base"), Name: ws.S("llm_model"), Key: y.a.Open(ws.S("llm_key")), AllowPrivate: y.a.Cfg.AllowPrivateNet}
	if m.Base == "" {
		m = agent.Model{Base: y.a.Cfg.LLMBase, Name: y.a.Cfg.LLMModel, Key: y.a.Cfg.LLMKey, AllowPrivate: true}
	}
	return m
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// home is the first page of the panel.
func (y *yard) home(c *platform.Ctx) (string, Row, error) {
	db, ws := y.a.DB, c.WSID()
	cons, err := db.All("SELECT t.*,(SELECT COUNT(*) FROM yard_candidates x WHERE x.contest_id=t.id AND x.status='in') AS cands,(SELECT COUNT(*) FROM yard_examples x WHERE x.contest_id=t.id) AS examples,(SELECT x.label FROM yard_candidates x WHERE x.id=t.champion_id) AS champion FROM yard_contests t WHERE t.workspace_id=? ORDER BY t.updated_at DESC,t.id DESC LIMIT 8", ws)
	if err != nil {
		return "", nil, err
	}
	for _, r := range cons {
		y.brief(r)
	}
	wait, err := y.waiting(c)
	if err != nil {
		return "", nil, err
	}
	count := func(q string) int64 { return db.Int("SELECT COUNT(*) FROM "+q+" WHERE workspace_id=?", ws) }
	return "dashboard", Row{"Title": "Overview", "Contests": cons, "Waiting": wait, "Model": y.model(c.WS).Ready(), "Sample": y.a.Setting("sample_workspace", "") == itoa(ws),
		"N": Row{"contests": count("yard_contests"), "candidates": count("yard_candidates"), "votes": db.Int("SELECT COUNT(*) FROM yard_votes WHERE workspace_id=? AND kind='person'", ws), "champions": db.Int("SELECT COUNT(*) FROM yard_contests WHERE workspace_id=? AND champion_id>0", ws)}}, nil
}

// brief adds the state of a contest in words.
func (y *yard) brief(con Row) {
	r, _ := y.a.DB.One("SELECT * FROM yard_rounds WHERE contest_id=? ORDER BY id DESC LIMIT 1", con.I("id"))
	con["state"], con["pct"] = "Being set up", int64(0)
	if r == nil {
		return
	}
	switch {
	case r.S("status") == "open":
		p := y.progress(y.a.DB, con, r)
		con["state"], con["pct"] = roundName(r), p.Percent()
	case con.S("phase") == "done" && con.I("champion_id") > 0:
		con["state"], con["pct"] = "Champion found", int64(100)
	case con.S("phase") == "done":
		con["state"], con["pct"] = "Final is over", int64(100)
	default:
		con["state"], con["pct"] = roundName(r)+" is over", int64(100)
	}
}

func roundName(r Row) string {
	if r.S("kind") == "final" {
		return "Final"
	}
	return "Practice round " + r.S("n")
}
