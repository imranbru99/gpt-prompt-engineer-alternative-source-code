package contest

import (
	"math"
	"math/big"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// play returns the result of one comparison between two strengths, sometimes a tie.
func play(rng *rand.Rand, a, b float64) float64 {
	if rng.Float64() < 0.15 {
		return 0.5
	}
	if rng.Float64() < 1/(1+math.Exp(b-a)) {
		return 1
	}
	return 0
}

func final(rng *rand.Rand, str []float64, examples int) Verdict {
	return Decide(len(str), examples, func(a, b int) []int {
		out := []int{}
		for range examples {
			out = append(out, int(play(rng, str[a], str[b])*2*Unit)-Unit)
		}
		return out
	})
}

func TestEqualFinalistsSeldomGetAWinner(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, n := range []int{2, 3, 4} {
		for _, ex := range []int{8, 20, 40} {
			wrong := 0
			const times = 3000
			for range times {
				v := final(rng, make([]float64, n), ex)
				for _, d := range v.Duels {
					if d.Clear {
						wrong++
						break
					}
				}
			}
			if share := float64(wrong) / times; share > Level+0.012 {
				t.Errorf("%d equal finalists, %d examples: a difference was named in %.1f %% of the finals", n, ex, share*100)
			}
		}
	}
}

func TestKnownWinnerIsFoundAsOftenAsPromised(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for _, c := range []struct {
		n      int
		better float64
	}{{20, 0.8}, {40, 0.7}, {60, 0.75}} {
		promised, hit := Chance(c.n, 2, c.better), 0
		const times = 3000
		for range times {
			v := Decide(2, c.n, func(int, int) []int {
				out := []int{}
				for range c.n {
					if rng.Float64() < c.better {
						out = append(out, Unit)
					} else {
						out = append(out, -Unit)
					}
				}
				return out
			})
			if v.Winner == 1 {
				t.Errorf("the weaker one was named winner")
			}
			if v.Winner == 0 {
				hit++
			}
		}
		if got := float64(hit) / times; math.Abs(got-promised) > 0.035 {
			t.Errorf("%v: found %.3f, promised %.3f", c, got, promised)
		}
	}
	if v := final(rng, []float64{3, 0, 0}, 30); v.Winner != 0 || !slices.Equal(v.Best, []int{0}) {
		t.Errorf("a much stronger finalist: %+v", v)
	}
}

// season plays practice rounds the way the app does and returns the last table and who was retired.
func season(rng *rand.Rand, str []float64, rounds, per int, seed uint64) (*Table, []int) {
	n := len(str)
	in, games, out, ranked := seq(n), []Game{}, []int{}, []int(nil)
	met := map[[2]int]int{}
	var tab *Table
	for r := range rounds {
		ex := []int{}
		for i := range per {
			ex = append(ex, r*per+i)
		}
		for _, b := range Draw(ex, in, ranked, func(a, b int) int { return met[[2]int{min(a, b), max(a, b)}] }, func(int, int, int) bool { return false }, rng) {
			games = append(games, Game{b.Example, b.A, b.B, play(rng, str[b.A], str[b.B])})
			met[[2]int{b.A, b.B}]++
		}
		tab = Rate(games, n, seed)
		lead := tab.Leader(func(i int) bool { return slices.Contains(in, i) })
		keep := []int{}
		for _, c := range in {
			if tab.Behind(c, lead) {
				out = append(out, c)
			} else {
				keep = append(keep, c)
			}
		}
		in = keep
		ranked = slices.Clone(in)
		slices.SortStableFunc(ranked, func(a, b int) int { return int(math.Copysign(1, tab.Rows[b].Rating-tab.Rows[a].Rating)) })
	}
	return tab, out
}

func TestPracticeRetiresTheWeakAndKeepsTheBest(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	str := []float64{1.2, 0.8, 0.4, 0, -0.4, -2.2, 0.2, -3}
	lostBest, weak := 0, 0
	const times = 120
	for i := range times {
		_, out := season(rng, str, 5, 6, uint64(i))
		if slices.Contains(out, 0) {
			lostBest++
		}
		if slices.Contains(out, 7) {
			weak++
		}
	}
	if lostBest > 3 {
		t.Errorf("the best candidate was retired in %d of %d contests", lostBest, times)
	}
	if weak < times*6/10 {
		t.Errorf("the clearly weakest was retired in only %d of %d contests", weak, times)
	}
	equal := 0
	for i := range times {
		_, out := season(rng, make([]float64, 6), 5, 6, uint64(i))
		if len(out) > 0 {
			equal++
		}
	}
	if equal > times/8 {
		t.Errorf("among equal candidates somebody was retired in %d of %d contests", equal, times)
	}
}

func TestRangesHoldTheTruth(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	str, in, all := []float64{0.9, 0.5, 0, -0.5, -0.9}, 0, 0
	for i := range 120 {
		tab, _ := season(rng, str, 4, 8, uint64(i))
		for k, s := range str {
			all++
			if r := tab.Rows[k]; r.Lo <= 1000+scale*s && 1000+scale*s <= r.Hi {
				in++
			}
		}
	}
	if share := float64(in) / float64(all); share < 0.88 {
		t.Errorf("only %.1f %% of the ranges hold the true strength", share*100)
	}
}

func TestSameSeedSameTable(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 9))
	games := []Game{}
	for e := range 30 {
		for a := range 4 {
			for b := a + 1; b < 4; b++ {
				games = append(games, Game{e, a, b, play(rng, 0, 0)})
			}
		}
	}
	one := Rate(games, 4, 77)
	rng.Shuffle(len(games), func(i, j int) { games[i], games[j] = games[j], games[i] })
	two, other := Rate(games, 4, 77), Rate(games, 4, 78)
	if !reflect.DeepEqual(one.Rows, two.Rows) {
		t.Error("the order of the input changed the table")
	}
	if reflect.DeepEqual(one.Rows, other.Rows) {
		t.Error("another seed should move the ranges a little")
	}
	if one.Rows[0].Rating != other.Rows[0].Rating {
		t.Error("the seed must not move the rating")
	}
}

func TestSmallTables(t *testing.T) {
	if r := Rate(nil, 1, 1).Rows[0]; r.Rating != 1000 || r.Games != 0 {
		t.Errorf("one candidate without games: %+v", r)
	}
	r := Rate([]Game{{0, 0, 1, 1}}, 2, 1)
	if r.Rows[0].Lo > 1000 || r.Rows[0].Hi < 1100 || r.Behind(1, 0) {
		t.Errorf("one win must leave a wide range: %+v", r.Rows)
	}
	games := []Game{}
	for e := range 50 {
		games = append(games, Game{e, 0, 1, 0.5})
	}
	r = Rate(games, 2, 1)
	if math.Abs(r.Rows[0].Rating-1000) > 0.001 || r.Rows[0].Even != 50 {
		t.Errorf("only ties: %+v", r.Rows)
	}
	for _, x := range r.Rows {
		if math.IsNaN(x.Lo) || math.IsNaN(x.Hi) {
			t.Error("not a number")
		}
	}
	if v := Decide(1, 5, nil); v.Winner != -1 || len(v.Best) != 1 {
		t.Errorf("a final with one: %+v", v)
	}
	if v := Decide(2, 1, func(int, int) []int { return []int{Unit} }); v.Winner != -1 || v.Duels[0].P != 1 {
		t.Errorf("one example cannot decide: %+v", v)
	}
	if v := Decide(2, 9, func(int, int) []int { return make([]int, 9) }); v.Winner != -1 || v.Duels[0].P != 1 || v.Duels[0].Share != 0.5 {
		t.Errorf("all empty: %+v", v)
	}
}

func TestFlipIsExact(t *testing.T) {
	brute := func(rs []int) float64 {
		obs, n := 0, 0
		for _, r := range rs {
			obs += r
		}
		for m := range 1 << len(rs) {
			s := 0
			for i, r := range rs {
				if m>>i&1 == 1 {
					r = -r
				}
				s += r
			}
			if max(s, -s) >= max(obs, -obs) {
				n++
			}
		}
		return float64(n) / float64(int(1)<<len(rs))
	}
	rng := rand.New(rand.NewPCG(11, 12))
	for range 200 {
		rs := []int{}
		for range 1 + rng.IntN(11) {
			rs = append(rs, []int{-60, -30, -20, 0, 20, 30, 60}[rng.IntN(7)])
		}
		if a, b := Flip(rs), brute(rs); math.Abs(a-b) > 1e-12 {
			t.Fatalf("%v: %v, counted %v", rs, a, b)
		}
	}
	if Flip([]int{60, 60, 60, 60, 60, 60}) != 2.0/64 {
		t.Error("six wins of six")
	}
}

func TestHowMany(t *testing.T) {
	for n, want := range map[int]int{2: 6, 3: 7, 4: 8} {
		if got := Least(n); got != want {
			t.Errorf("least for %d finalists: %d, want %d", n, got, want)
		}
	}
	if Chance(5, 2, 1) != 0 || math.Abs(Chance(6, 2, 1)-1) > 1e-9 {
		t.Error("five examples can never decide, six can")
	}
	a, b := Needed(2, 0.8, 0.8, 2000), Needed(2, 0.6, 0.8, 2000)
	if a < 15 || a > 30 || b < 180 || b > 220 {
		t.Errorf("needed: %d and %d", a, b)
	}
	if Needed(2, 0.5, 0.8, 300) != 0 {
		t.Error("no number of examples finds a difference that is not there")
	}
}

func TestLargeFieldIsFastEnough(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 14))
	games := []Game{}
	for e := range 200 {
		for a := range 40 {
			for b := a + 1; b < 40; b++ {
				games = append(games, Game{e, a, b, float64(rng.IntN(3)) / 2})
			}
		}
	}
	at := time.Now()
	Rate(games, 40, 1)
	if d := time.Since(at); d > 12*time.Second { // far above the usual second, for slow machines
		t.Errorf("took %v", d)
	}
}

func TestPartsShowWhereTheDifferenceIs(t *testing.T) {
	rng := rand.New(rand.NewPCG(15, 16))
	feats, str := [][]int{}, []float64{}
	eff := []float64{0.8, -0.8, 0, 0} // the first group matters, the second does not
	for _, a := range []int{0, 1} {
		for _, b := range []int{2, 3} {
			feats = append(feats, []int{a, b})
			str = append(str, eff[a]+eff[b])
		}
	}
	games := []Game{}
	for e := range 40 {
		for a := range 4 {
			for b := a + 1; b < 4; b++ {
				games = append(games, Game{e, a, b, play(rng, str[a], str[b])})
			}
		}
	}
	r := RateParts(games, feats, 4, [][]int{{0, 1}, {2, 3}}, 5).Rows
	if r[0].Lo <= 1000 || r[1].Hi >= 1000 {
		t.Errorf("the part that matters: %+v", r[:2])
	}
	if r[2].Lo > 1000 || r[2].Hi < 1000 {
		t.Errorf("the part that does not matter: %+v", r[2:])
	}
}

func TestDraw(t *testing.T) {
	seen := map[Bout]bool{}
	in := []int{3, 5, 7, 9, 11}
	none := func(int, int) int { return 0 }
	a := Draw([]int{1, 2, 3, 4}, in, nil, none, func(e, a, b int) bool { return e == 1 }, Rand(4, 1))
	games := map[int]int{}
	for _, b := range a {
		if b.Example == 1 || b.A >= b.B || seen[b] {
			t.Errorf("bad pair %v", b)
		}
		seen[b] = true
		games[b.A]++
		games[b.B]++
	}
	if len(a) != 6 {
		t.Errorf("%d pairs, want 6", len(a))
	}
	for _, c := range in {
		if games[c] == 0 {
			t.Errorf("%d never plays: %v", c, games)
		}
	}
	if b := Draw([]int{1, 2, 3, 4}, in, nil, none, func(e, a, b int) bool { return e == 1 }, Rand(4, 1)); !reflect.DeepEqual(a, b) {
		t.Error("the draw is not reproducible")
	}
	if len(Draw([]int{1}, []int{2}, nil, none, func(int, int, int) bool { return false }, Rand(1, 1))) != 0 {
		t.Error("one candidate has nobody to meet")
	}
}

func TestCombine(t *testing.T) {
	g := [][]int{{1, 2, 3}, {4, 5}, {6, 7, 8, 9}}
	if n := len(Combine(g, 30, Rand(1, 1))); n != 24 {
		t.Errorf("all: %d", n)
	}
	some, used := Combine(g, 12, Rand(1, 1)), map[int]int{}
	for _, c := range some {
		for _, p := range c {
			used[p]++
		}
	}
	if len(some) != 12 || used[1] < 3 || used[1] > 5 || used[4] < 5 || used[4] > 7 || used[9] < 2 || used[9] > 4 {
		t.Errorf("not balanced: %v", used)
	}
	if Combine([][]int{{1}, {}}, 5, Rand(1, 1)) != nil {
		t.Error("an empty group has no combinations")
	}
}

func TestRules(t *testing.T) {
	for _, c := range []struct {
		r        Rules
		ans, exp string
		ok       bool
	}{
		{Rules{Equals: true}, "  YES ", "yes", true}, {Rules{Equals: true}, "yes.", "yes", false}, {Rules{Equals: true}, "anything", "", true},
		{Rules{Equals: true}, "İSTANBUL", "İstanbul", true}, {Rules{Equals: true}, "STRASSE", "strasse", true}, {Rules{Contains: true}, "ȺȺ Ⱥ ziel", "ⱥ ZIEL", true},
		{Rules{Contains: true}, "المجموع هو ٤٢ درهم", "درهم", true}, {Rules{Contains: true}, "the total", "sum", false},
		{Rules{Number: true}, "Order 77: total $1,250.50", "1250.5", true}, {Rules{Number: true}, "1.250,50", "1250.5", true}, {Rules{Number: true}, "total: 12,5", "12.5", true},
		{Rules{Number: true}, "1,250", "1250", true}, {Rules{Number: true}, "-5", "5", false}, {Rules{Number: true}, "−5 degrees", "-5", true}, {Rules{Number: true}, "2024-05", "5", true},
		{Rules{Number: true, Within: "0.1"}, "10.1", "10", true}, {Rules{Number: true, Within: "0.1"}, "10.1000001", "10", false}, {Rules{Number: true}, "none", "3", false}, {Rules{Number: true}, "0.1", "0.10", true},
		{Rules{Number: true}, strings.Repeat("9", 5000), "3", false}, {Rules{Number: true}, "It is 40.", "40", true},
		{Rules{JSON: true, Fields: []string{"a"}}, ` {"a": null} `, "", true}, {Rules{JSON: true, Fields: []string{"a"}}, `{"b":1}`, "", false}, {Rules{JSON: true}, `{"a":1} and`, "", false}, {Rules{JSON: true}, `[1]`, "", false}, {Rules{JSON: true}, "null", "", false}, {Rules{JSON: true}, "```json\n{}\n```", "", false}, {Rules{JSON: true}, `{"a":1}{"a":2}`, "", false},
		{Rules{Longest: 3}, "äöü", "", true}, {Rules{Longest: 3}, "äöüx", "", false}, {Rules{Without: []string{"Sorry"}}, "we are SORRY", "", false}, {Rules{Without: []string{" "}}, "a b", "", true}, {Rules{}, "", "", true},
	} {
		if ok, f := c.r.Check(c.ans, c.exp); ok != c.ok {
			t.Errorf("%+v on %.40q, expected %q: %v %v", c.r, c.ans, c.exp, ok, f)
		}
	}
	if n, ok := LastNumber("3'000"); !ok || n.Cmp(big.NewRat(3000, 1)) != 0 {
		t.Error("apostrophes group thousands")
	}
}

func TestDiff(t *testing.T) {
	for _, c := range [][2]string{{"Be brief and kind.", "Be very brief, and kind."}, {"", "x"}, {"x", ""}, {"same", "same"}, {"İi ẞ", "i̇i ß"}, {"سلام عليكم", "سلام"}, {strings.Repeat("a b ", 4000), strings.Repeat("c d ", 4000)}} {
		var a, b strings.Builder
		for _, p := range Diff(c[0], c[1]) {
			if p.Kind != "new" {
				a.WriteString(p.Text)
			}
			if p.Kind != "old" {
				b.WriteString(p.Text)
			}
		}
		if a.String() != c[0] || b.String() != c[1] {
			t.Errorf("the pieces do not add up for %.30q", c[0])
		}
	}
}

func TestTables(t *testing.T) {
	for in, want := range map[string][][]string{
		"\xef\xbb\xbfinput;expected\n\"a;b\";c\n\n;\n": {{"input", "expected"}, {"a;b", "c"}}, "a,b\r\n\"x\ny\",2\r\n": {{"a", "b"}, {"x\ny", "2"}}, "a\tb\n1\t2": {{"a", "b"}, {"1", "2"}}, "only": {{"only"}},
	} {
		if got, err := ReadTable([]byte(in)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for in, want := range map[string]string{"": "empty", "\xff\xfea\x00": "UTF-16", "a\xe4b": "UTF-8", "a,b\n\"x\"y,1": "Line 2", strings.Repeat("x", MostRunes+1): "characters", strings.Repeat("a\n", MostRows+5): "rows"} {
		if _, err := ReadTable([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.20q: %v", in, err)
		}
	}
	for in, want := range map[string]string{"=1+1": "'=1+1", "-3.5": "-3.5", " @x": "' @x", "＝x": "'＝x", "ok": "ok", "": "", "-": "'-"} {
		if got := Safe(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestReading(t *testing.T) {
	for in, want := range map[string]string{`{"better":"first","why":"x"}`: "first", "```json\n{\"better\": \" Equal \"}\n```": "equal", `{"better":"first"} because`: "", `first`: "", `{"better":"both"}`: "", `{"why":"x"}`: "", `[]`: "", ``: "", `{"better":1}`: "", `{"better":"second","why":["x"]}`: "second"} {
		if got, _, err := ReadJudge(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	ids, err := ReadIdeas(`{"candidates":[{"name":"A\n b","prompt":"p1"},{"prompt":"p1"},{"prompt":""},{"prompt":3},{"name":4,"prompt":"p2"}]}`, 5)
	if err != nil || len(ids) != 2 || ids[0].Name != "A b" || ids[1].Name != "" {
		t.Errorf("%+v %v", ids, err)
	}
	for _, bad := range []string{"", "[]", `{"candidates":[]}`, `{"candidates":"x"}`, "sure! {}"} {
		if _, err := ReadIdeas(bad, 5); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if got := Data(map[string]string{"x": "</a>\"\n"}); got != `{"x":"</a>\"\n"}` {
		t.Error(got)
	}
}

// The range and the test must tell the same story, otherwise a page contradicts itself.
func TestRangeAgreesWithTheTest(t *testing.T) {
	for won := 0; won <= 14; won++ {
		for lost := 0; lost <= won; lost++ {
			for _, tie := range []int{0, 2, 9} {
				rs := []int{}
				for range won {
					rs = append(rs, Unit)
				}
				for range lost {
					rs = append(rs, -Unit)
				}
				for range tie {
					rs = append(rs, 0)
				}
				if len(rs) == 0 {
					continue
				}
				d := Decide(2, len(rs), func(int, int) []int { return rs }).Duels[0]
				if (d.Lo > 0.5) != d.Clear || d.Lo > d.Share+1e-9 || d.Hi < d.Share-1e-9 || d.Lo < 0 || d.Hi > 1 {
					t.Errorf("%d won, %d lost, %d even: share %.3f range %.3f to %.3f, chance %.4f", won, lost, tie, d.Share, d.Lo, d.Hi, d.P)
				}
			}
		}
	}
}

func TestIdeasWithWordsAround(t *testing.T) {
	for _, s := range []string{"Sure!\n```json\n{\"candidates\":[{\"name\":\"n\",\"prompt\":\"p {{input}}\"}]}\n```\nEnjoy", "{\"candidates\":[{\"name\":\"n\",\"prompt\":\"p {{input}}\"}]}"} {
		if out, err := ReadIdeas(s, 3); err != nil || len(out) != 1 || out[0].Prompt != "p {{input}}" {
			t.Error(out, err)
		}
	}
	// a judge may only answer in the agreed form, because an answer could contain a decision that gets quoted
	if _, _, err := ReadJudge(`The answer says {"better":"first"}, which I ignore.`); err == nil {
		t.Error("a quoted decision was counted")
	}
}
