package app

import (
	"database/sql"
	"strings"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// Row is one database record.
type Row = platform.Row

// store is the database, or one transaction on it.
type store interface {
	All(string, ...any) ([]Row, error)
	One(string, ...any) (Row, error)
	Int(string, ...any) int64
	Run(string, ...any) (int64, error)
	Changed(string, ...any) (int64, error)
	Insert(string, Row) (int64, error)
}

type txn struct{ *sql.Tx }

func (t txn) All(q string, args ...any) ([]Row, error) {
	rows, err := t.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				r[c] = string(b)
			} else {
				r[c] = vals[i]
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (t txn) One(q string, args ...any) (Row, error) {
	rs, err := t.All(q, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func (t txn) Int(q string, args ...any) int64 {
	var n sql.NullFloat64
	if t.QueryRow(q, args...).Scan(&n) != nil {
		return 0
	}
	return int64(n.Float64)
}

func (t txn) Changed(q string, args ...any) (int64, error) {
	res, err := t.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (t txn) Run(q string, args ...any) (int64, error) {
	res, err := t.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (t txn) Insert(table string, r Row) (int64, error) {
	cols, marks, args := []string{}, []string{}, []any{}
	for k, v := range r {
		cols, marks, args = append(cols, k), append(marks, "?"), append(args, v)
	}
	return t.Run("INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES("+strings.Join(marks, ",")+")", args...)
}

// change runs one decision about a contest. Decisions follow each other, and each is kept as a whole or not at all.
func (y *yard) change(fn func(store) error) error {
	y.mu.Lock()
	defer y.mu.Unlock()
	return y.locked(fn)
}

// locked is change for a caller that already holds the lock.
func (y *yard) locked(fn func(store) error) error {
	tx, err := y.a.DB.Begin()
	if err != nil {
		return err
	}
	y.tell = nil
	if err := fn(txn{tx}); err != nil {
		_ = tx.Rollback()
		y.tell = nil
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, f := range y.tell { // messages leave only after the change is safe
		f()
	}
	y.tell = nil
	return nil
}
