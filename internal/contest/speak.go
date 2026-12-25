package contest

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// Data writes a value as JSON for a model. Texts of people travel only in this form, so that quotation marks and line
// breaks in them cannot end the place where they stand.
func Data(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if e.Encode(v) != nil {
		return "{}"
	}
	return strings.TrimSpace(b.String())
}

// Unfence removes a code fence around a whole answer.
func Unfence(s string) string {
	s = strings.TrimSpace(s)
	if t, ok := strings.CutPrefix(s, "```"); ok {
		if t, ok = strings.CutSuffix(t, "```"); ok {
			if _, body, ok := strings.Cut(t, "\n"); ok {
				return strings.TrimSpace(body)
			}
		}
	}
	return s
}

var errForm = errors.New("wrong form")

// ReadJudge reads the decision of a judging model: first, second or equal. Anything else is refused.
func ReadJudge(s string) (string, string, error) {
	var v struct {
		Better *string `json:"better"`
		Why    any     `json:"why"`
	}
	if json.Unmarshal([]byte(Unfence(s)), &v) != nil || v.Better == nil {
		return "", "", errForm
	}
	b := strings.ToLower(strings.TrimSpace(*v.Better))
	if b != "first" && b != "second" && b != "equal" {
		return "", "", errForm
	}
	why, _ := v.Why.(string)
	return b, Short(why, 400), nil
}

// Idea is a candidate proposed by a model.
type Idea struct{ Name, Prompt, Why string }

// ReadIdeas reads proposed candidates. Empty and repeated ones are dropped.
func ReadIdeas(s string, most int) ([]Idea, error) {
	var v struct {
		Candidates []struct {
			Name, Prompt, Why any
		} `json:"candidates"`
	}
	if a, b := strings.Index(s, "{"), strings.LastIndex(s, "}"); a >= 0 && a < b { // people read proposals, so words around them do no harm
		s = s[a : b+1]
	}
	if json.Unmarshal([]byte(s), &v) != nil {
		return nil, errForm
	}
	out, seen := []Idea{}, map[string]bool{}
	for _, c := range v.Candidates {
		p, _ := c.Prompt.(string)
		n, _ := c.Name.(string)
		w, _ := c.Why.(string)
		p = strings.TrimSpace(p)
		if p == "" || utf8.RuneCountInString(p) > MostRunes || seen[p] || len(out) == most {
			continue
		}
		seen[p] = true
		out = append(out, Idea{Short(strings.Join(strings.Fields(n), " "), 60), p, Short(why(w), 400)})
	}
	if len(out) == 0 {
		return nil, errForm
	}
	return out, nil
}

func why(s string) string { return strings.TrimSpace(s) }

// Short cuts a text to a number of characters.
func Short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}
