package help

import (
	"context"
	"net/http"
	"net/url"
)

// UploadImage sends an image of the member for a question or answer: PNG,
// JPEG, WebP or GIF, as contentType says ("" to have the client tell it
// from data). name is its name in the text. Put the Image's Markdown in
// the text; until that text is sent, only the member sees the image.
func (c *Client) UploadImage(ctx context.Context, name, contentType string, data []byte) (*Image, error) {
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	query := url.Values{}
	if name != "" {
		query.Set("name", name)
	}

	if data == nil {
		data = []byte{}
	}

	var out Image

	err := c.do(ctx, call{
		method: http.MethodPost, path: "/images", query: query, raw: data, contentType: contentType, member: needMember,
	}, &out)

	return &out, err
}
