// Package contest holds the parts of a tournament that need no database: ratings with a range, the test that decides
// a final, pairings, exact rules, word differences and reading of tables. Everything here is reproducible: the same
// input and the same seed give the same result.
package contest

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
)

// Game is one comparison of two candidates on one example. Share is what A got: 1 for a win, 0.5 for a tie, 0 for a loss.
type Game struct {
	Example, A, B int
	Share         float64
}

// Standing is the estimated strength of one candidate, or of one part, with a range that holds about nine times in ten.
type Standing struct {
	Rating, Lo, Hi float64 // 1000 is the average of the field
	Share          float64 // expected share of wins against an average candidate
	Games          int
	Examples       int
	Won, Even      float64 // points and number of ties
}

const (
	scale = 173.71779276130073 // rating points per unit of log odds, the usual 400 points for ten to one
	loose = 0.30               // pull towards the average, so that one lucky win does not become a certainty
	draws = 300
)

type cell struct {
	pair, example int
	share         float64
}

// field is a list of comparisons together with the features of each candidate.
type field struct {
	cells []cell
	pairs [][2]int
	feats [][]int // the features that are switched on, for each candidate
	p     int
}

// solve finds the strengths by Newton's method. weight says how often each example counts.
func (f *field) solve(weight []float64, start []float64) ([]float64, [][]float64) {
	th := slices.Clone(start)
	if th == nil {
		th = make([]float64, f.p)
	}
	h := make([][]float64, f.p)
	for i := range h {
		h[i] = make([]float64, f.p)
	}
	g := make([]float64, f.p)
	often, points := make([]float64, len(f.pairs)), make([]float64, len(f.pairs))
	for _, c := range f.cells {
		often[c.pair] += weight[c.example]
		points[c.pair] += weight[c.example] * c.share
	}
	for range 25 {
		for i := range h {
			clear(h[i])
			h[i][i] = loose
			g[i] = -loose * th[i]
		}
		for i, c := range f.pairs {
			if often[i] == 0 {
				continue
			}
			fa, fb := f.feats[c[0]], f.feats[c[1]]
			x := 0.0
			for _, k := range fa {
				x += th[k]
			}
			for _, k := range fb {
				x -= th[k]
			}
			p := 1 / (1 + math.Exp(-x))
			r, v := points[i]-often[i]*p, often[i]*p*(1-p)
			for _, k := range fa {
				g[k] += r
				for _, l := range fa {
					h[k][l] += v
				}
				for _, l := range fb {
					h[k][l] -= v
					h[l][k] -= v
				}
			}
			for _, k := range fb {
				g[k] -= r
				for _, l := range fb {
					h[k][l] += v
				}
			}
		}
		step := solveLinear(h, g)
		big := 0.0
		for i := range th {
			d := max(-2, min(2, step[i]))
			th[i] += d
			big = max(big, math.Abs(d))
		}
		if big < 1e-7 {
			break
		}
	}
	return th, h
}

func solveLinear(m [][]float64, v []float64) []float64 {
	n := len(v)
	a := make([][]float64, n)
	for i := range a {
		a[i] = append(slices.Clone(m[i]), v[i])
	}
	for i := range n {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(a[j][i]) > math.Abs(a[p][i]) {
				p = j
			}
		}
		a[i], a[p] = a[p], a[i]
		for j := i + 1; j < n; j++ {
			f := a[j][i] / a[i][i]
			if f == 0 {
				continue
			}
			for k := i; k <= n; k++ {
				a[j][k] -= f * a[i][k]
			}
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		x[i] = a[i][n]
		for k := i + 1; k < n; k++ {
			x[i] -= a[i][k] * x[k]
		}
		x[i] /= a[i][i]
	}
	return x
}

func inverse(m [][]float64) [][]float64 {
	n := len(m)
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, n)
	}
	for j := range n {
		e := make([]float64, n)
		e[j] = 1
		for i, v := range solveLinear(m, e) {
			out[i][j] = v
		}
	}
	return out
}

// Table is the result of rating a field.
type Table struct {
	Rows     []Standing
	Examples int
	theta    []float64
	cov      [][]float64
	boot     [][]float64
	seen     []int // examples per row
}

// Rate estimates the strength of n candidates from their comparisons. Examples are drawn again and again with the
// stored seed to see how much the table depends on the examples that happened to be in it.
func Rate(games []Game, n int, seed uint64) *Table {
	feats := make([][]int, n)
	for i := range feats {
		feats[i] = []int{i}
	}
	return rate(games, feats, n, [][]int{seq(n)}, seed)
}

// RateParts estimates what each building block adds. feats lists the parts of each candidate, groups the parts that
// can replace each other. Ratings are relative to the average of the group.
func RateParts(games []Game, feats [][]int, parts int, groups [][]int, seed uint64) *Table {
	return rate(games, feats, parts, groups, seed)
}

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func rate(games []Game, feats [][]int, p int, groups [][]int, seed uint64) *Table {
	t := &Table{Rows: make([]Standing, p), seen: make([]int, p)}
	index, order := map[int]int{}, []int{}
	for _, g := range games {
		if _, ok := index[g.Example]; !ok {
			index[g.Example] = 0
			order = append(order, g.Example)
		}
	}
	sort.Ints(order)
	for i, e := range order {
		index[e] = i
	}
	t.Examples = len(order)
	games = slices.Clone(games)
	slices.SortFunc(games, func(x, y Game) int { // the order of the input must not matter, not even in the last digit
		for _, d := range []int{x.Example - y.Example, x.A - y.A, x.B - y.B} {
			if d != 0 {
				return d
			}
		}
		return 0
	})
	f := &field{feats: feats, p: p}
	pairOf := map[[2]int]int{}
	met := make([]map[int]bool, p)
	for i := range met {
		met[i] = map[int]bool{}
	}
	for _, g := range games {
		k, ok := pairOf[[2]int{g.A, g.B}]
		if !ok {
			k = len(f.pairs)
			pairOf[[2]int{g.A, g.B}] = k
			f.pairs = append(f.pairs, [2]int{g.A, g.B})
		}
		f.cells = append(f.cells, cell{k, index[g.Example], g.Share})
		for side, c := range []int{g.A, g.B} {
			got := g.Share
			if side == 1 {
				got = 1 - got
			}
			for _, k := range feats[c] {
				if side == 1 && slices.Contains(feats[g.A], k) || side == 0 && slices.Contains(feats[g.B], k) {
					continue // the same part on both sides says nothing
				}
				r := &t.Rows[k]
				r.Games++
				r.Won += got
				if got == 0.5 {
					r.Even++
				}
				met[k][g.Example] = true
			}
		}
	}
	center := func(th []float64) {
		for _, g := range groups {
			m := 0.0
			for _, k := range g {
				m += th[k]
			}
			m /= float64(max(1, len(g)))
			for _, k := range g {
				th[k] -= m
			}
		}
	}
	ones := make([]float64, len(order))
	for i := range ones {
		ones[i] = 1
	}
	raw, h := f.solve(ones, nil)
	t.cov = inverse(h)
	t.theta = slices.Clone(raw)
	center(t.theta)
	rng := rand.New(rand.NewPCG(seed, 0x7469_6c74))
	if len(order) > 1 {
		w := make([]float64, len(order))
		for range draws {
			clear(w)
			for range order {
				w[rng.IntN(len(order))]++
			}
			th, _ := f.solve(w, raw)
			center(th)
			t.boot = append(t.boot, th)
		}
	}
	for _, g := range groups {
		for _, k := range g {
			r := &t.Rows[k]
			sd := math.Sqrt(t.centered(g, k))
			lo, hi := t.theta[k]-1.645*sd, t.theta[k]+1.645*sd
			if len(t.boot) > 0 {
				v := make([]float64, len(t.boot))
				for i, b := range t.boot {
					v[i] = b[k]
				}
				sort.Float64s(v)
				lo, hi = min(lo, v[len(v)*5/100]), max(hi, v[len(v)*95/100])
			}
			r.Rating, r.Lo, r.Hi = 1000+scale*t.theta[k], 1000+scale*lo, 1000+scale*hi
			r.Share = 1 / (1 + math.Exp(-t.theta[k]))
			r.Examples = len(met[k])
			t.seen[k] = len(met[k])
		}
	}
	return t
}

// centered is the variance of a strength measured against the average of its group.
func (t *Table) centered(g []int, k int) float64 {
	n, v := float64(len(g)), t.cov[k][k]
	for _, i := range g {
		v -= 2 * t.cov[k][i] / n
		for _, j := range g {
			v += t.cov[i][j] / (n * n)
		}
	}
	return max(0, v)
}

// Fewest is the number of examples a candidate must have met before it can be retired.
const Fewest = 6

// Behind reports whether a candidate is so clearly weaker than another that more examples are not worth their price.
// Both ways of measuring the doubt have to agree.
func (t *Table) Behind(k, leader int) bool {
	if k == leader || t.seen[k] < Fewest || t.seen[leader] < Fewest || len(t.boot) == 0 {
		return false
	}
	d := t.theta[leader] - t.theta[k]
	sd := math.Sqrt(max(0, t.cov[k][k]+t.cov[leader][leader]-2*t.cov[k][leader]))
	if d <= 2.576*sd {
		return false
	}
	over := 0
	for _, b := range t.boot {
		if b[k] >= b[leader] {
			over++
		}
	}
	return over*200 <= len(t.boot)
}

// Leader is the row with the highest rating among those allowed, or -1.
func (t *Table) Leader(in func(int) bool) int {
	best := -1
	for i := range t.Rows {
		if in(i) && (best < 0 || t.theta[i] > t.theta[best]) {
			best = i
		}
	}
	return best
}

// Unit is the finest step of a result on one example. Sixty can be divided by one to six judges.
const Unit = 60

// Flip gives the exact chance that two equally good candidates differ at least this much in total. Each entry is the
// result on one example, from -Unit to Unit. If both were equally good, each entry could as well have the other sign,
// so all combinations of signs are counted.
func Flip(results []int) float64 {
	step := 0 // the largest common step keeps the table of sums small
	for _, r := range results {
		for a, b := step, max(r, -r); ; a, b = b, a%b {
			if b == 0 {
				step = a
				break
			}
		}
	}
	if step == 0 {
		return 1
	}
	results = slices.Clone(results)
	total, reach := 0, 0
	for i := range results {
		results[i] /= step
		r := results[i]
		total += r
		if r < 0 {
			r = -r
		}
		reach += r
	}
	if total < 0 {
		total = -total
	}
	now, next := make([]float64, 2*reach+1), make([]float64, 2*reach+1)
	now[reach] = 1
	span := 0
	for _, r := range results {
		if r < 0 {
			r = -r
		}
		if r == 0 {
			continue
		}
		clear(next)
		for i := reach - span; i <= reach+span; i++ {
			if now[i] != 0 {
				next[i-r] += now[i] / 2
				next[i+r] += now[i] / 2
			}
		}
		span += r
		now, next = next, now
	}
	p := 0.0
	for i, v := range now {
		if d := i - reach; d >= total || -d >= total {
			p += v
		}
	}
	return min(1, p)
}

// Duel is the result of two finalists against each other.
type Duel struct {
	A, B           int     // positions in the list of finalists
	Won, Lost, Tie int     // examples, seen from A
	Share, Lo, Hi  float64 // points of A with a range for this pair alone, 95 in 100
	P              float64 // chance of such a difference if both were equally good, corrected for the number of duels
	Clear          bool
}

// Verdict is the outcome of a final.
type Verdict struct {
	Examples int
	Duels    []Duel
	Winner   int   // position of the clear winner, or -1
	Best     []int // the finalists that nobody clearly beats
}

// Level is the chance of naming any difference that is not there, for a whole final.
const Level = 0.05

// Decide compares finalists on the sealed examples. results[a][b] holds one entry for each example, seen from a.
func Decide(n, examples int, results func(a, b int) []int) Verdict {
	v := Verdict{Examples: examples, Winner: -1}
	for a := range n {
		for b := a + 1; b < n; b++ {
			d := Duel{A: a, B: b}
			rs := results(a, b)
			sum := 0
			for _, r := range rs {
				sum += r
				switch {
				case r > 0:
					d.Won++
				case r < 0:
					d.Lost++
				default:
					d.Tie++
				}
			}
			if len(rs) > 0 {
				d.Share = 0.5 + float64(sum)/float64(2*Unit*len(rs))
			} else {
				d.Share = 0.5
			}
			d.Lo, d.Hi = spread(rs)
			d.P = Flip(rs)
			switch { // the range is an approximation, the test is exact. In a borderline case the test has the last word.
			case d.P > Level:
				d.Lo, d.Hi = min(d.Lo, 0.5), max(d.Hi, 0.5)
			case d.Share > 0.5:
				d.Lo = max(d.Lo, 0.501)
			default:
				d.Hi = min(d.Hi, 0.499)
			}
			v.Duels = append(v.Duels, d)
		}
	}
	// the smallest chance is multiplied by the number of duels, the next one by one less, and so on (Holm)
	order := seq(len(v.Duels))
	slices.SortStableFunc(order, func(x, y int) int {
		switch {
		case v.Duels[x].P < v.Duels[y].P:
			return -1
		case v.Duels[x].P > v.Duels[y].P:
			return 1
		}
		return 0
	})
	last := 0.0
	for i, k := range order {
		last = min(1, max(last, v.Duels[k].P*float64(len(order)-i)))
		v.Duels[k].P = last
		v.Duels[k].Clear = last <= Level
	}
	beaten, wins := make([]bool, n), make([]int, n)
	for _, d := range v.Duels {
		if d.Clear && d.Share > 0.5 {
			beaten[d.B] = true
			wins[d.A]++
		} else if d.Clear {
			beaten[d.A] = true
			wins[d.B]++
		}
	}
	for i := range n {
		if n > 1 && wins[i] == n-1 {
			v.Winner = i
		}
		if !beaten[i] {
			v.Best = append(v.Best, i)
		}
	}
	return v
}

// spread is the range for the share of points in one duel. How often the two differ at all, and who wins when they
// do, are looked at apart. So the range leaves out one half in the same cases in which the exact test finds a difference.
func spread(results []int) (float64, float64) {
	won, all, square := 0.0, 0.0, 0.0
	for _, r := range results {
		v := math.Abs(float64(r)) / Unit
		all += v
		square += v * v
		if r > 0 {
			won += v
		}
	}
	n := float64(len(results))
	if n == 0 {
		return 0, 1
	}
	seldom, often := wilson(all/n, n)
	lo, hi := 0.0, 1.0
	if all > 0 {
		lo, hi = wilson(won/all, all*all/square)
	}
	at := func(q, near, far float64) float64 {
		if near > 0 {
			return 0.5 + (q-0.5)*seldom
		}
		return 0.5 + (q-0.5)*far
	}
	return at(lo, lo-0.5, often), at(hi, 0.5-hi, often)
}

// wilson is a range for a share that stays honest for few examples and for shares near 0 and 1.
func wilson(p, m float64) (float64, float64) {
	const z = 1.959964
	side := func(p, sign float64) float64 {
		p = max(0, min(1, p+sign/(2*m))) // counts are whole numbers, so half a step is added
		return (p+z*z/(2*m))/(1+z*z/m) + sign*z/(1+z*z/m)*math.Sqrt(p*(1-p)/m+z*z/(4*m*m))
	}
	lo, hi := max(0, side(p, -1)), min(1, side(p, 1))
	if p <= 0 {
		lo = 0
	}
	if p >= 1 {
		hi = 1
	}
	return lo, hi
}

// Chance is the probability that a final names a candidate clear winner of one duel, if it is better in the given
// share of the examples without ties and the final has this many finalists.
func Chance(examples, finalists int, better float64) float64 {
	m := float64(finalists * (finalists - 1) / 2)
	if examples < 1 || m < 1 {
		return 0
	}
	tail, need := 0.0, examples+1
	for k := examples; 2*k > examples; k-- {
		tail += binom(examples, k, 0.5)
		if 2*tail*m > Level {
			break
		}
		need = k
	}
	sum := 0.0
	for k := need; k <= examples; k++ {
		sum += binom(examples, k, better)
	}
	return min(1, sum)
}

func binom(n, k int, p float64) float64 {
	if p <= 0 || p >= 1 {
		if p <= 0 && k == 0 || p >= 1 && k == n {
			return 1
		}
		return 0
	}
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return math.Exp(a - b - c + float64(k)*math.Log(p) + float64(n-k)*math.Log(1-p))
}

// Needed is the smallest number of examples from which on a difference is found in at least the wanted share of
// finals, or 0 when even most examples are not enough.
func Needed(finalists int, better, wanted float64, most int) int {
	found := 0
	for n := 1; n <= most; n++ {
		if Chance(n, finalists, better) >= wanted {
			if found == 0 {
				found = n
			}
			if n-found >= 12 { // the chance moves in small saw teeth, so it has to stay above
				return found
			}
		} else {
			found = 0
		}
	}
	return found
}

// Least is the smallest number of examples that can lead to a clear result at all.
func Least(finalists int) int {
	for n := 1; ; n++ {
		if Chance(n, finalists, 1) > 0 {
			return n
		}
	}
}
