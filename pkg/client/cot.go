package client

import (
	"bytes"
	"context"
	"fmt"
)

// PublishCoT publishes a CoT XML event to the server.
func (c *Client) PublishCoT(ctx context.Context, eventXML []byte) error {
	return c.PublishCoTWithContentType(ctx, "application/xml", eventXML)
}

// PublishCoTWithContentType publishes a CoT event in any server-supported
// encoding: application/xml or application/json.
func (c *Client) PublishCoTWithContentType(ctx context.Context, contentType string, event []byte) error {
	if len(bytes.TrimSpace(event)) == 0 {
		return fmt.Errorf("CoT event payload is empty")
	}

	req, err := c.newRequest(ctx, "POST", c.cotEventsPath, contentType, event)
	if err != nil {
		return err
	}

	_, err = c.do(req)
	return err
}
