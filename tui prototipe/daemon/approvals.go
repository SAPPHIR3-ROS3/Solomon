package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type WebApproval struct {
	Kind       string
	Tool       string
	Arguments  json.RawMessage
	ToolCallID string
	ParentTool string
	Host       bool
	Command    string
	Intent     string
	Address    string
	ID         string
	Mode       string
	URL        string
	Query      string
	Method     string
	Reusable   bool
	Sections   []string
	Redirects  []struct {
		From   string
		To     string
		Status int
		Kind   string
	}
}

func (c *Client) WebApprovals(ctx context.Context, project, chat string) ([]WebApproval, error) {
	response, err := c.approvalRequest(ctx, http.MethodGet, "web-access/pending", project, chat, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	var pending []WebApproval
	err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&pending)
	return pending, err
}

func (c *Client) DecideWebApproval(ctx context.Context, project, chat, id, action, section string) error {
	response, err := c.approvalRequest(ctx, http.MethodPost, "web-access/pending", project, chat, map[string]string{
		"id": id, "action": action, "section": section,
	})
	if err != nil {
		return err
	}
	return response.Body.Close()
}

func (c *Client) approvalRequest(ctx context.Context, method, endpoint, project, chat string, body any) (*http.Response, error) {
	path := filepath.Join(c.home, "run", "server", "web-approval-token")
	token, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read daemon web approval credentials: %w", err)
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	query := url.Values{"project": {project}, "chat": {chat}}
	request, err := http.NewRequestWithContext(ctx, method, c.base+"/__solomon/"+endpoint+"?"+query.Encode(), reader)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		response.Body.Close()
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	return response, nil
}
