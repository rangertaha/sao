package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// HealthStatus is returned by the health endpoint.
type HealthStatus struct {
	Status string `json:"status"`
}

// ReadyStatus is returned by the readiness endpoint.
type ReadyStatus struct {
	Ready  bool            `json:"ready"`
	Checks map[string]bool `json:"checks"`
}

// Health requests server health.
func (c *Client) Health(ctx context.Context) (*HealthStatus, error) {
	req, err := c.newRequest(ctx, "GET", c.healthPath, "", nil)
	if err != nil {
		return nil, err
	}

	payload, err := c.do(req)
	if err != nil {
		return nil, err
	}

	var out HealthStatus
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decode health response: %w", err)
	}

	return &out, nil
}

// Ready requests server readiness. A 503 with a readiness payload is a
// valid "not ready" answer, not an error: the caller gets the parsed
// checks with Ready=false.
func (c *Client) Ready(ctx context.Context) (*ReadyStatus, error) {
	req, err := c.newRequest(ctx, "GET", c.readyPath, "", nil)
	if err != nil {
		return nil, err
	}

	payload, err := c.do(req)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusServiceUnavailable {
			var out ReadyStatus
			if jsonErr := json.Unmarshal(apiErr.Body, &out); jsonErr == nil {
				return &out, nil
			}
		}
		return nil, err
	}

	var out ReadyStatus
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decode ready response: %w", err)
	}

	return &out, nil
}
