package contest

import (
	"math/rand/v2"
	"slices"
)

// Rand returns the random numbers for one purpose of a contest. The same seed and purpose always give the same numbers.
func Rand(seed uint64, purpose uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, purpose)) }

// Bout is a planned comparison.
type Bout struct{ Example, A, B int }

// Draw plans one round. Candidates meet others of similar strength, because such pairs teach the most. ranked lists
// the candidates from strong to weak and is nil before the first round. met says how often two have met on any
// example, done whether they met on this one.
func Draw(examples, cands, ranked []int, met func(a, b int) int, done func(e, a, b int) bool, rng *rand.Rand) []Bout {
	out := []Bout{}
	count, games := map[[2]int]int{}, map[int]int{}
	key := func(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }
	for _, e := range examples {
		pos := map[int]float64{}
		for _, c := range cands {
			if i := slices.Index(ranked, c); i >= 0 {
				pos[c] = float64(i) + rng.Float64()*2.5
			} else {
				pos[c] = rng.Float64() * float64(len(cands))
			}
		}
		rest := slices.Clone(cands)
		slices.SortStableFunc(rest, func(a, b int) int {
			switch {
			case pos[a] < pos[b]:
				return -1
			case pos[a] > pos[b]:
				return 1
			}
			return 0
		})
		if len(rest)%2 == 1 { // whoever has had the most games sits out
			k := 0
			for i, c := range rest {
				if games[c] >= games[rest[k]] {
					k = i
				}
			}
			rest = slices.Delete(rest, k, k+1)
		}
		for len(rest) > 1 {
			a, pick := rest[0], -1
			for i := 1; i < len(rest) && i <= 4; i++ {
				b := rest[i]
				if done(e, a, b) {
					continue
				}
				if pick < 0 || met(a, b)+count[key(a, b)] < met(a, rest[pick])+count[key(a, rest[pick])] {
					pick = i
				}
			}
			if pick > 0 {
				b := rest[pick]
				out = append(out, Bout{e, min(a, b), max(a, b)})
				count[key(a, b)]++
				games[a]++
				games[b]++
				rest = slices.Delete(rest, pick, pick+1)
			}
			rest = rest[1:]
		}
	}
	return out
}

// Combine lists combinations of parts, one from each group. When there are more than most, a balanced choice is
// made in which every part appears about equally often.
func Combine(groups [][]int, most int, rng *rand.Rand) [][]int {
	total := 1
	for _, g := range groups {
		if len(g) == 0 {
			return nil
		}
		total *= len(g)
		if total > 1_000_000 {
			return nil
		}
	}
	at := func(n int) []int {
		c := make([]int, len(groups))
		for i, g := range groups {
			c[i] = g[n%len(g)]
			n /= len(g)
		}
		return c
	}
	out := [][]int{}
	if total <= most {
		for n := range total {
			out = append(out, at(n))
		}
		return out
	}
	used, seen := map[int]int{}, map[int]bool{}
	for len(out) < most {
		best, cost := -1, 0
		for range 200 {
			n := rng.IntN(total)
			if seen[n] {
				continue
			}
			sum := 0
			for _, p := range at(n) {
				sum += used[p] * used[p]
			}
			if best < 0 || sum < cost {
				best, cost = n, sum
			}
		}
		if best < 0 {
			break
		}
		seen[best] = true
		c := at(best)
		for _, p := range c {
			used[p]++
		}
		out = append(out, c)
	}
	return out
}
