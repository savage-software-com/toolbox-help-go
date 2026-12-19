package help

import (
	"context"
	"net/http"
)

// toggle sends a mark of the member, and is whether it is on now.
func (c *Client) toggle(ctx context.Context, path string, body any) (bool, error) {
	var out toggled

	err := c.do(ctx, call{method: http.MethodPost, path: path, body: body, member: needMember}, &out)

	return out.On, err
}

// ToggleSame marks the question as the member's question too («I have
// the same question»), or not again; it reports whether the mark is on
// now. On the member's own question it is CodeForbidden.
func (c *Client) ToggleSame(ctx context.Context, number int) (bool, error) {
	return c.toggle(ctx, questionPath(number, "same"), nil)
}

// ToggleFollow has the member follow the question, or no longer; it
// reports whether the member follows it now.
func (c *Client) ToggleFollow(ctx context.Context, number int) (bool, error) {
	return c.toggle(ctx, questionPath(number, "follow"), nil)
}

// Accept marks answerID as the answer to the member's own question, or
// takes the mark away; it reports whether it is the answer now.
func (c *Client) Accept(ctx context.Context, number int, answerID string) (bool, error) {
	body := struct {
		Answer string `json:"answer"`
	}{answerID}

	return c.toggle(ctx, questionPath(number, "accept"), body)
}

// ToggleHelpful marks someone else's answer as helpful for the member, or
// not again; it reports whether the mark is on now.
func (c *Client) ToggleHelpful(ctx context.Context, number int, answerID string) (bool, error) {
	return c.toggle(ctx, questionPath(number, "answers", answerID, "helpful"), nil)
}

// Report reports the question, or its answer answerID ("" for the
// question itself), to the team, with what is wrong.
func (c *Client) Report(ctx context.Context, number int, answerID, reason string) error {
	body := struct {
		Answer string `json:"answer,omitempty"`
		Reason string `json:"reason"`
	}{answerID, reason}

	return c.do(ctx, call{method: http.MethodPost, path: questionPath(number, "report"), body: body, member: needMember}, nil)
}
