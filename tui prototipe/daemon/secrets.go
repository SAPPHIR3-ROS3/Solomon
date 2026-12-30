package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
)

type SecretRequest struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Reason string `json:"reason"`
}

func (c *Client) SecretRequests(ctx context.Context, project, chat string) ([]SecretRequest, error) {
	response, err := c.approvalRequest(ctx, http.MethodGet, "secret-requests", project, chat, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var pending []SecretRequest
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&pending)
	return pending, err
}

func (c *Client) SendSecret(ctx context.Context, project, chat, id string, value []byte) error {
	return c.answerSecret(ctx, project, chat, map[string]any{"id": id, "value": string(value)})
}

func (c *Client) DeclineSecret(ctx context.Context, project, chat, id string) error {
	return c.answerSecret(ctx, project, chat, map[string]any{"id": id, "decline": true})
}

func (c *Client) answerSecret(ctx context.Context, project, chat string, answer map[string]any) error {
	response, err := c.approvalRequest(ctx, http.MethodPost, "secret-requests", project, chat, answer)
	if err != nil {
		return err
	}
	return response.Body.Close()
}
