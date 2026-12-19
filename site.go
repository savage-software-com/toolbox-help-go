package help

import (
	"context"
	"net/http"
)

// Site is the team's Help: its name, introduction, address on the team's
// site, categories and tags.
func (c *Client) Site(ctx context.Context) (*Site, error) {
	var out Site

	err := c.do(ctx, call{method: http.MethodGet, path: "/site"}, &out)

	return &out, err
}
