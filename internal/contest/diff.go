package contest

import "unicode"

// Piece is a run of words that is in both texts, only in the first or only in the second.
type Piece struct{ Kind, Text string } // same, old, new

func words(s string) []string {
	out, cur := []string{}, []rune{}
	flush := func() {
		if len(cur) > 0 {
			out, cur = append(out, string(cur)), cur[:0]
		}
	}
	kind := 0
	for _, r := range s {
		k := 1
		if unicode.IsSpace(r) {
			k = 2
		} else if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			k = 3
		}
		if k != kind || k == 3 {
			flush()
		}
		cur, kind = append(cur, r), k
	}
	flush()
	return out
}

// Diff compares two texts word by word. Very long changes are shown as one replacement.
func Diff(a, b string) []Piece {
	x, y := words(a), words(b)
	out := []Piece{}
	add := func(kind string, ws []string) {
		for _, w := range ws {
			if n := len(out); n > 0 && out[n-1].Kind == kind {
				out[n-1].Text += w
			} else {
				out = append(out, Piece{kind, w})
			}
		}
	}
	i := 0
	for i < len(x) && i < len(y) && x[i] == y[i] {
		i++
	}
	j := 0
	for j < len(x)-i && j < len(y)-i && x[len(x)-1-j] == y[len(y)-1-j] {
		j++
	}
	add("same", x[:i])
	p, q := x[i:len(x)-j], y[i:len(y)-j]
	if len(p)*len(q) > 9_000_000 {
		add("old", p)
		add("new", q)
	} else {
		w := len(q) + 1
		t := make([]uint16, (len(p)+1)*w)
		for m := len(p) - 1; m >= 0; m-- {
			for n := len(q) - 1; n >= 0; n-- {
				if p[m] == q[n] {
					t[m*w+n] = t[(m+1)*w+n+1] + 1
				} else {
					t[m*w+n] = max(t[(m+1)*w+n], t[m*w+n+1])
				}
			}
		}
		m, n := 0, 0
		for m < len(p) && n < len(q) {
			switch {
			case p[m] == q[n]:
				add("same", p[m:m+1])
				m, n = m+1, n+1
			case t[(m+1)*w+n] >= t[m*w+n+1]:
				add("old", p[m:m+1])
				m++
			default:
				add("new", q[n:n+1])
				n++
			}
		}
		add("old", p[m:])
		add("new", q[n:])
	}
	add("same", x[len(x)-j:])
	return out
}
