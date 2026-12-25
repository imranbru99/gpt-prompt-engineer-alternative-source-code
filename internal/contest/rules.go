package contest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Rules are exact checks of one answer. They need no judge and no model.
type Rules struct {
	Equals   bool     `json:"equals,omitempty"`   // the same text as expected, without regard to case and outer space
	Contains bool     `json:"contains,omitempty"` // the expected text occurs somewhere
	Number   bool     `json:"number,omitempty"`   // the last number is the expected one
	Within   string   `json:"within,omitempty"`   // allowed distance of the number
	JSON     bool     `json:"json,omitempty"`     // an object in JSON and nothing else
	Fields   []string `json:"fields,omitempty"`   // fields the object must have
	Longest  int      `json:"longest,omitempty"`  // characters
	Without  []string `json:"without,omitempty"`  // words that must not occur
}

// Any reports whether at least one rule is set.
func (r Rules) Any() bool {
	return r.Equals || r.Contains || r.Number || r.JSON || r.Longest > 0 || len(r.Without) > 0
}

// NeedsExpected reports whether a rule compares with the expected answer.
func (r Rules) NeedsExpected() bool { return r.Equals || r.Contains || r.Number }

// Words describes the rules for people.
func (r Rules) Words() []string {
	out := []string{}
	if r.Equals {
		out = append(out, "is the expected answer, without regard to capitals and outer spaces")
	}
	if r.Contains {
		out = append(out, "contains the expected text")
	}
	if r.Number {
		s := "ends on the expected number"
		if r.Within != "" && r.Within != "0" {
			s += ", give or take " + r.Within
		}
		out = append(out, s)
	}
	if r.JSON {
		s := "is a JSON object and nothing else"
		if len(r.Fields) > 0 {
			s += ", with " + strings.Join(r.Fields, ", ")
		}
		out = append(out, s)
	}
	if r.Longest > 0 {
		out = append(out, fmt.Sprintf("has at most %d characters", r.Longest))
	}
	if len(r.Without) > 0 {
		out = append(out, "does not contain "+strings.Join(r.Without, ", "))
	}
	return out
}

// Finding is the result of one rule.
type Finding struct {
	Text string
	OK   bool
}

func fold(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ToUpper(s))), " ")
}

// Check applies the rules to an answer. A rule that needs an expected answer is left out when there is none.
func (r Rules) Check(answer, expected string) (bool, []Finding) {
	out := []Finding{}
	add := func(ok bool, yes, no string) {
		if ok {
			out = append(out, Finding{yes, true})
		} else {
			out = append(out, Finding{no, false})
		}
	}
	has := strings.TrimSpace(expected) != ""
	if r.Equals && has {
		add(fold(answer) == fold(expected), "Is the expected answer", "Is not the expected answer")
	}
	if r.Contains && has {
		add(strings.Contains(fold(answer), fold(expected)), "Contains the expected text", "The expected text is missing")
	}
	if r.Number && has {
		want, ok := LastNumber(expected)
		got, found := LastNumber(answer)
		switch {
		case !ok:
			out = append(out, Finding{"The expected answer has no number", true})
		case !found:
			out = append(out, Finding{"No number in the answer", false})
		default:
			d := new(big.Rat).Sub(got, want)
			tol, okay := new(big.Rat).SetString(r.Within)
			if !okay {
				tol = new(big.Rat)
			}
			add(d.Abs(d).Cmp(tol.Abs(tol)) <= 0, "The number is right", "The number is "+strings.TrimSuffix(strings.TrimRight(got.FloatString(6), "0"), "."))
		}
	}
	if r.JSON {
		var m map[string]json.RawMessage
		dec := json.NewDecoder(strings.NewReader(answer))
		err := dec.Decode(&m)
		if err == nil && (m == nil || len(bytes.TrimSpace(rest(dec, answer))) > 0) {
			err = fmt.Errorf("more than one value")
		}
		add(err == nil, "Is a JSON object", "Is not a JSON object on its own")
		for _, f := range r.Fields {
			_, ok := m[f]
			add(err == nil && ok, "Has the field "+f, "The field "+f+" is missing")
		}
	}
	if r.Longest > 0 {
		n := utf8.RuneCountInString(answer)
		add(n <= r.Longest, "Is short enough", fmt.Sprintf("Has %d characters", n))
	}
	for _, w := range r.Without {
		if fold(w) != "" {
			add(!strings.Contains(fold(answer), fold(w)), "Does not contain “"+w+"”", "Contains “"+w+"”")
		}
	}
	for _, f := range out {
		if !f.OK {
			return false, out
		}
	}
	return true, out
}

func rest(d *json.Decoder, s string) []byte { return []byte(s[d.InputOffset():]) }

var number = regexp.MustCompile(`[-−]?\d[\d.,']*`)

// LastNumber finds the last number in a text. 1,250.50 and 1.250,50 and 1250.5 are the same number. With a single
// separator followed by exactly three digits, a comma groups thousands and a dot is a decimal point.
func LastNumber(s string) (*big.Rat, bool) {
	all := number.FindAllStringIndex(s, -1)
	if len(all) == 0 {
		return nil, false
	}
	at := all[len(all)-1]
	t := s[at[0]:at[1]]
	neg := false
	if t[0] == '-' || strings.HasPrefix(t, "−") {
		// a dash between two characters joins words or dates and is not a sign
		if at[0] == 0 || strings.ContainsAny(s[at[0]-1:at[0]], " \t\n(:=$") || s[at[0]-1] >= 0x80 {
			neg = true
		}
		t = strings.TrimPrefix(strings.TrimPrefix(t, "-"), "−")
	}
	t = strings.ReplaceAll(strings.TrimRight(t, ".,'"), "'", "")
	dot, comma := strings.LastIndex(t, "."), strings.LastIndex(t, ",")
	switch {
	case dot >= 0 && comma >= 0 && dot > comma:
		t = strings.ReplaceAll(t, ",", "")
	case dot >= 0 && comma >= 0:
		t = strings.Replace(strings.ReplaceAll(t, ".", ""), ",", ".", 1)
	case comma >= 0:
		if strings.Count(t, ",") == 1 && len(t)-comma-1 != 3 {
			t = strings.Replace(t, ",", ".", 1)
		} else {
			t = strings.ReplaceAll(t, ",", "")
		}
	case strings.Count(t, ".") > 1:
		t = strings.ReplaceAll(t, ".", "")
	}
	if len(t) > 60 {
		return nil, false
	}
	v, ok := new(big.Rat).SetString(t)
	if ok && neg {
		v.Neg(v)
	}
	return v, ok
}
