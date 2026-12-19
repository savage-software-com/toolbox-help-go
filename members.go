package help

import (
	"context"
	"net/http"
)

// RequestCode mails a code of six digits to email, to sign in with
// (SignIn); it works a quarter of an hour. It is the API's message for
// the person, the same whether the address is a member's or not.
func (c *Client) RequestCode(ctx context.Context, email string) (string, error) {
	in := struct {
		Email string `json:"email"`
	}{email}

	var out struct {
		Message string `json:"message"`
	}

	err := c.do(ctx, call{method: http.MethodPost, path: "/members/code", body: in}, &out)

	return out.Message, err
}

// SignIn signs email in with the code of the mail. Give the Session to
// WithSession for the member's requests. Someone new is a member from now
// on (Session.New) and chooses a name (SetName). A wrong or expired code
// is CodeCode.
func (c *Client) SignIn(ctx context.Context, email, code string) (*Session, error) {
	in := struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}{email, code}

	var out Session

	err := c.do(ctx, call{method: http.MethodPost, path: "/members/session", body: in}, &out)

	return &out, err
}

// SignOut ends the member's session.
func (c *Client) SignOut(ctx context.Context) error {
	return c.do(ctx, call{method: http.MethodDelete, path: "/members/session", member: needMember}, nil)
}

// Me is the member signed in.
func (c *Client) Me(ctx context.Context) (*Member, error) {
	var out Member

	err := c.do(ctx, call{method: http.MethodGet, path: "/members/me", member: needMember}, &out)

	return &out, err
}

// SetName changes the name the member goes by, also on what they wrote.
func (c *Client) SetName(ctx context.Context, name string) (*Member, error) {
	in := struct {
		Name string `json:"name"`
	}{name}

	var out Member

	err := c.do(ctx, call{method: http.MethodPut, path: "/members/me", body: in, member: needMember}, &out)

	return &out, err
}
