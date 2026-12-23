package help

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is where the API of Help lives.
const DefaultBaseURL = "https://help.savage-software.com/api/v1"

// Version is the version of this client, sent in its User-Agent.
const Version = "0.3.0"

// MemberHeader carries the session of a member signed in with a code.
const MemberHeader = "Help-Member"

// VisitorHeader carries the internet address of the visitor a site's server
// asks for.
const VisitorHeader = "Help-Visitor"

// The beginnings of a team's keys.
const (
	secretPrefix = "help_sk_"
	publicPrefix = "help_pk_"
)

// Client talks to the API of a team's Help with a key of the team. It is
// safe for use by several goroutines.
type Client struct {
	key      string
	baseURL  string
	http     *http.Client
	language string
	agent    string
}

// Option changes a Client made by New.
type Option func(*Client)

// WithBaseURL has the client talk to another Help, such as a local one:
// http://localhost:9960/api/v1.
func WithBaseURL(address string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(address, "/") }
}

// WithHTTPClient has the client send its requests with h.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// WithDefaultLanguage is the language of a request that does not ask for one
// (WithLanguage), such as da: questions and the names of categories and tags
// come in it when the team has it (chosen at Account), otherwise in the
// team's main language; Help's messages in nl, en or it, otherwise in Dutch.
func WithDefaultLanguage(lang string) Option {
	return func(c *Client) { c.language = lang }
}

// WithUserAgent puts the site's or app's name before the client's in the
// User-Agent header.
func WithUserAgent(agent string) Option {
	return func(c *Client) { c.agent = agent + " " + c.agent }
}

// New is a client with key, a key of the team: help_sk_… on a server,
// help_pk_… only from the team's own sites, in a browser.
func New(key string, options ...Option) (*Client, error) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, secretPrefix) && !strings.HasPrefix(key, publicPrefix) {
		return nil, errors.New("help: a key of a team begins with help_sk_ or help_pk_")
	}

	c := &Client{
		key: key, baseURL: DefaultBaseURL, http: &http.Client{Timeout: 30 * time.Second},
		agent: "toolbox-help-go/" + Version,
	}

	for _, o := range options {
		o(c)
	}

	return c, nil
}

// Secret reports whether the client has a secret key of the team.
func (c *Client) Secret() bool { return strings.HasPrefix(c.key, secretPrefix) }

type (
	languageKey struct{}
	sessionKey  struct{}
	visitorKey  struct{}
)

// WithLanguage asks for lang, such as da, for the requests made with ctx
// (see WithDefaultLanguage). A question asked with it is in that language.
func WithLanguage(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

// WithSession makes the requests made with ctx those of the member of
// session (Session.Session), sent in MemberHeader.
func WithSession(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// WithVisitor says for whom a server with a secret key makes the requests
// of ctx: the visitor's internet address, sent in VisitorHeader. Help then
// limits each visitor on their own, so that one of them cannot use up the
// limit of the whole site. Give the address of the connection, or the one
// the site's own proxy saw, never a header a visitor can write. Something
// that is no address is left out, as is a port.
func WithVisitor(ctx context.Context, address string) context.Context {
	if at, err := netip.ParseAddrPort(address); err == nil {
		address = at.Addr().String()
	}

	addr, err := netip.ParseAddr(address)
	if err != nil {
		return ctx
	}

	return context.WithValue(ctx, visitorKey{}, addr.Unmap().WithZone("").String())
}

// sessionOf is the member's session of ctx, or "".
func sessionOf(ctx context.Context) string {
	session, _ := ctx.Value(sessionKey{}).(string)

	return strings.TrimSpace(session)
}

// Whether a request goes with the member's session.
type membership int

const (
	// noMember: the session is not sent.
	noMember membership = iota
	// mayMember: the session is sent when there is one.
	mayMember
	// needMember: without a session the request is not sent (ErrNoSession).
	needMember
)

// call is one request: its method, path, query, body and whether it goes
// with the member's session.
type call struct {
	method string
	path   string
	query  url.Values
	// body is sent as JSON; raw as it is, as contentType.
	body        any
	raw         []byte
	contentType string
	member      membership
}

// do sends a request and decodes the JSON answer into out; out is nil for
// an answer without a body.
func (c *Client) do(ctx context.Context, req call, out any) error {
	session := sessionOf(ctx)
	if req.member == needMember && session == "" {
		return ErrNoSession
	}

	address := c.baseURL + req.path
	if len(req.query) > 0 {
		address += "?" + req.query.Encode()
	}

	var body io.Reader

	switch {
	case req.raw != nil:
		body = bytes.NewReader(req.raw)
	case req.body != nil:
		payload, err := json.Marshal(req.body)
		if err != nil {
			return fmt.Errorf("help: %w", err)
		}

		body, req.contentType = bytes.NewReader(payload), "application/json"
	}

	r, err := http.NewRequestWithContext(ctx, req.method, address, body)
	if err != nil {
		return fmt.Errorf("help: %w", err)
	}

	c.headers(ctx, r, req, session)

	resp, err := c.http.Do(r)
	if err != nil {
		return fmt.Errorf("help: %s %s: %w", req.method, req.path, err)
	}

	defer func() { _ = resp.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("help: %s %s: %w", req.method, req.path, err)
	}

	if resp.StatusCode >= http.StatusBadRequest {
		return apiError(resp, payload)
	}

	if out == nil {
		return nil
	}

	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("help: %s %s: the answer is no JSON of the API: %w", req.method, req.path, err)
	}

	return nil
}

func (c *Client) headers(ctx context.Context, r *http.Request, req call, session string) {
	r.Header.Set("Authorization", "Bearer "+c.key)
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", c.agent)

	if req.contentType != "" {
		r.Header.Set("Content-Type", req.contentType)
	}

	lang, _ := ctx.Value(languageKey{}).(string)
	if lang == "" {
		lang = c.language
	}

	if lang != "" {
		r.Header.Set("Accept-Language", lang)
	}

	if req.member != noMember && session != "" {
		r.Header.Set(MemberHeader, session)
	}

	if visitor, _ := ctx.Value(visitorKey{}).(string); visitor != "" && c.Secret() {
		r.Header.Set(VisitorHeader, visitor)
	}
}

// apiError is the Error of an answer with a status of 400 or more.
func apiError(resp *http.Response, payload []byte) error {
	e := &Error{Status: resp.StatusCode}

	if kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); kind != "application/json" ||
		json.Unmarshal(payload, e) != nil || e.Code == "" {
		e.Code, e.Message, e.Fields = "", strings.TrimSpace(string(payload)), nil
		if e.Message == "" {
			e.Message = resp.Status
		}
	}

	if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		e.RetryAfter = time.Duration(seconds) * time.Second
	}

	return e
}

// questionPath is the path of the question number, with more after it.
func questionPath(number int, more ...string) string {
	path := "/questions/" + strconv.Itoa(number)
	for _, part := range more {
		path += "/" + url.PathEscape(part)
	}

	return path
}

// toggled is the answer of a mark: on or off now.
type toggled struct {
	On bool `json:"on"`
}
