package contest

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of a table that is read at once.
const (
	MostRows  = 3000
	MostRunes = 20000 // in one cell
)

// ReadTable reads comma, semicolon or tab separated text. Errors are written for people.
func ReadTable(raw []byte) ([][]string, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if bytes.HasPrefix(raw, []byte("\xff\xfe")) || bytes.HasPrefix(raw, []byte("\xfe\xff")) {
		return nil, errors.New("The table is saved as UTF-16. Save it as “CSV UTF-8” and try again.")
	}
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, errors.New("The table is not in UTF-8. Save it as “CSV UTF-8” and try again.")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("The table is empty.")
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma, r.FieldsPerRecord = separator(raw), -1
	out := [][]string{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return nil, fmt.Errorf("Line %d cannot be read. A quotation mark inside a cell has to be doubled.", pe.Line)
		}
		if err != nil {
			return nil, err
		}
		line, _ := r.FieldPos(0)
		empty := true
		for i, c := range rec {
			if utf8.RuneCountInString(c) > MostRunes {
				return nil, fmt.Errorf("A cell in line %d has more than %d characters.", line, MostRunes)
			}
			rec[i] = strings.TrimSpace(c)
			empty = empty && rec[i] == ""
		}
		if empty {
			continue
		}
		if len(out) > MostRows {
			return nil, fmt.Errorf("The table has more than %d rows. Split it into parts.", MostRows)
		}
		out = append(out, rec)
	}
	return out, nil
}

// separator counts the candidates outside quotation marks in the first line.
func separator(raw []byte) rune {
	n, quoted := map[byte]int{}, false
	for _, c := range raw {
		if c == '"' {
			quoted = !quoted
		} else if !quoted {
			if c == '\n' {
				break
			}
			n[c]++
		}
	}
	best := byte(',')
	for _, c := range []byte{';', '\t'} {
		if n[c] > n[best] {
			best = c
		}
	}
	return rune(best)
}

// Columns finds named columns in the first row. names maps a wanted column to the headings that mean it.
func Columns(head []string, names map[string][]string) map[string]int {
	out := map[string]int{}
	for i, h := range head {
		h = strings.ToLower(strings.TrimSpace(h))
		for want, all := range names {
			if _, taken := out[want]; taken {
				continue
			}
			for _, a := range all {
				if h == a {
					out[want] = i
				}
			}
		}
	}
	return out
}

// Safe stops a spreadsheet program from running the text of a cell as a formula.
func Safe(s string) string {
	t := strings.TrimLeft(s, " \u00a0\u3000")
	if t == "" {
		return s
	}
	r, _ := utf8.DecodeRuneInString(t)
	if strings.ContainsRune("=+-@\t\r\n＝＋－＠", r) {
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return "'" + s
		}
	}
	return s
}
