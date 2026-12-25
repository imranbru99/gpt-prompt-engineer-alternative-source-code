package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// Reply is one complete answer of a model.
type Reply struct {
	Text    string
	In, Out int64
	Counted bool // the service reported the tokens
	Cut     bool // the answer stopped at the longest allowed length
}

// Ask sends one question and returns the answer with the tokens the service counted. Nothing is repeated here:
// a request that got no answer may have been paid for, so the caller decides.
func (m Model) Ask(ctx context.Context, msgs []Message, wait time.Duration) (Reply, error) {
	body := map[string]any{"model": m.Name, "messages": msgs}
	if m.Temperature != nil {
		body["temperature"] = *m.Temperature
	}
	if m.MaxTokens > 0 {
		body["max_tokens"] = m.MaxTokens
	}
	b, err := json.Marshal(body)
	if err != nil {
		return Reply{}, err
	}
	rq, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(m.Base, "/")+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return Reply{}, &Failure{Status: 400, text: "the address of the model service is not valid"}
	}
	rq.Header.Set("Content-Type", "application/json")
	if m.Key != "" {
		rq.Header.Set("Authorization", "Bearer "+m.Key)
	}
	cl := Client(m.AllowPrivate, wait)
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse } // a key goes to one address only
	defer cl.CloseIdleConnections()
	rs, err := cl.Do(rq)
	if err != nil {
		return Reply{}, unreachable(err)
	}
	defer rs.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(rs.Body, 8<<20))
	if err != nil {
		return Reply{}, unreachable(err)
	}
	if rs.StatusCode != 200 {
		return Reply{}, refused(rs.StatusCode, raw)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content *string `json:"content"`
			} `json:"message"`
			Finish string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			In  int64 `json:"prompt_tokens"`
			Out int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &out) != nil || len(out.Choices) == 0 || out.Choices[0].Message.Content == nil {
		return Reply{}, unreadable()
	}
	r := Reply{Text: strings.ReplaceAll(strings.ToValidUTF8(*out.Choices[0].Message.Content, "\uFFFD"), "\x00", ""), In: out.Usage.In, Out: out.Usage.Out, Cut: out.Choices[0].Finish == "length"}
	const most = 100_000_000
	r.Counted = r.In > 0 && r.Out >= 0 && r.In < most && r.Out < most
	return r, nil
}

// Private reports whether the request was stopped before it left, because the address is not allowed.
func (f *Failure) Private() bool { return isPrivate(f.cause) }
