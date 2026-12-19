package help

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Questions is a page of the questions the visitor may see: the public
// ones, and with a session (WithSession) the member's own private ones
// too. q.Mine asks for only the member's own, and needs a session.
func (c *Client) Questions(ctx context.Context, q ListQuery) (*QuestionList, error) {
	query := url.Values{}
	member := mayMember

	for name, value := range map[string]string{"sort": q.Sort, "q": q.Query, "category": q.Category, "tag": q.Tag} {
		if value != "" {
			query.Set(name, value)
		}
	}

	if q.Page > 0 {
		query.Set("page", strconv.Itoa(q.Page))
	}

	if q.Mine {
		query.Set("mine", "1")

		member = needMember
	}

	var out QuestionList

	err := c.do(ctx, call{method: http.MethodGet, path: "/questions", query: query, member: member}, &out)

	return &out, err
}

// Question is the question number with its answers, the accepted one
// first; q is nil for the defaults. A private question is only its
// asker's: for anyone else it is CodeNotFound, whichever key asks.
func (c *Client) Question(ctx context.Context, number int, q *QuestionQuery) (*Question, error) {
	query := url.Values{}

	if q != nil && q.Answers != "" {
		query.Set("answers", q.Answers)
	}

	if q != nil && q.NoCount {
		query.Set("count", "0")
	}

	var out Question

	err := c.do(ctx, call{method: http.MethodGet, path: questionPath(number), query: query, member: mayMember}, &out)

	return &out, err
}

// Ask puts the member's question on the team's Help, in the language
// asked. It is private: only the member and the team see it, until the
// team makes it public. What is wrong with it is CodeInvalid with Fields.
func (c *Client) Ask(ctx context.Context, in NewQuestion) (*QuestionSummary, error) {
	var out QuestionSummary

	err := c.do(ctx, call{method: http.MethodPost, path: "/questions", body: in, member: needMember}, &out)

	return &out, err
}

// Answer puts the member's answer, in Markdown, under a public question
// or under their own.
func (c *Client) Answer(ctx context.Context, number int, body string) (*AnswerResult, error) {
	var out AnswerResult

	in := struct {
		Body string `json:"body"`
	}{body}

	err := c.do(ctx, call{method: http.MethodPost, path: questionPath(number, "answers"), body: in, member: needMember}, &out)

	return &out, err
}
