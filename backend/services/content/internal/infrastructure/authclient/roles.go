package authclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mnglib/content/internal/app"
)

type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

func New(baseURL, token string, httpClient *http.Client) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || token == "" {
		return nil, errors.New("invalid Auth service role-check configuration")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 3 * time.Second}
	}
	return &Client{endpoint: strings.TrimRight(baseURL, "/") + "/internal/roles/check",
		token: token, http: httpClient}, nil
}

func (c *Client) HasRole(ctx context.Context, userID string, role app.Role) (bool, error) {
	if userID == "" || (role != app.RolePublisher && role != app.RoleAdmin) {
		return false, errors.New("invalid role check")
	}
	body, err := json.Marshal(struct {
		UserID string   `json:"userId"`
		Role   app.Role `json:"role"`
	}{UserID: userID, Role: role})
	if err != nil {
		return false, fmt.Errorf("encode role check: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return false, fmt.Errorf("create role check: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return false, fmt.Errorf("request role check: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("role check unavailable (status %d)", response.StatusCode)
	}
	var result struct {
		Allowed *bool `json:"allowed"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&result); err != nil || result.Allowed == nil {
		return false, errors.New("invalid role check response")
	}
	return *result.Allowed, nil
}
