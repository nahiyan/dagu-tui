package dagu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nahiyan/dagu-tui/internal/config"
)

type Client struct {
	baseURL  string
	mode     string
	username string
	password string
	apiKey   string
	http     *http.Client
	mu       sync.Mutex
	token    string
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Dagu API returned %d: %s", e.Status, e.Message)
}

func NewClient(cfg config.Config) *Client {
	return &Client{baseURL: cfg.URL, mode: cfg.AuthMode, username: cfg.Username, password: cfg.Password, apiKey: cfg.APIKey, http: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) Initialize(ctx context.Context) error {
	if c.mode == "auto" {
		mode, err := c.discoverMode(ctx)
		if err != nil {
			return err
		}
		c.mode = mode
	}
	if c.apiKey != "" {
		c.token = c.apiKey
		return nil
	}
	if c.mode == "builtin" {
		if c.username == "" || c.password == "" {
			return errors.New("Dagu uses builtin authentication; set DAGU_TUI_API_KEY or DAGU_TUI_USERNAME and DAGU_TUI_PASSWORD")
		}
		return c.login(ctx)
	}
	if c.mode == "basic" && (c.username == "" || c.password == "") {
		return errors.New("Dagu uses basic authentication; set DAGU_TUI_USERNAME and DAGU_TUI_PASSWORD")
	}
	return nil
}

var authModePattern = regexp.MustCompile(`authMode:\s*"([^"]+)"`)

func (c *Client) discoverMode(ctx context.Context) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("connect to Dagu: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", fmt.Errorf("read Dagu server page: %w", err)
	}
	if m := authModePattern.FindSubmatch(b); len(m) == 2 {
		return string(m[1]), nil
	}
	return "none", nil
}

func (c *Client) login(ctx context.Context) error {
	var result struct {
		Token string `json:"token"`
	}
	err := c.do(ctx, http.MethodPost, "/auth/login", map[string]string{"username": c.username, "password": c.password}, &result, false)
	if err != nil {
		return fmt.Errorf("authenticate with Dagu: %w", err)
	}
	if result.Token == "" {
		return errors.New("authenticate with Dagu: response contained no token")
	}
	c.mu.Lock()
	c.token = result.Token
	c.mu.Unlock()
	return nil
}

func (c *Client) ListWorkflows(ctx context.Context) ([]Workflow, error) {
	var response struct {
		Workflows []Workflow `json:"dags"`
	}
	if err := c.do(ctx, http.MethodGet, "/dags?page=1&perPage=500", nil, &response, true); err != nil {
		return nil, err
	}
	for i := range response.Workflows {
		r := response.Workflows[i].LatestRun
		response.Workflows[i].LastActivity = ParseTime(r.StartedAt)
	}
	sort.SliceStable(response.Workflows, func(i, j int) bool {
		return response.Workflows[i].LastActivity.After(response.Workflows[j].LastActivity)
	})
	return response.Workflows, nil
}

func (c *Client) History(ctx context.Context, fileName string, limit int) ([]Run, error) {
	var response struct {
		Runs []Run `json:"dagRuns"`
	}
	if err := c.do(ctx, http.MethodGet, "/dags/"+url.PathEscape(fileName)+"/dag-runs", nil, &response, true); err != nil {
		return nil, err
	}
	if len(response.Runs) > limit {
		response.Runs = response.Runs[:limit]
	}
	return response.Runs, nil
}

func (c *Client) RunDetails(ctx context.Context, name, id string) (Run, error) {
	var response struct {
		Run Run `json:"dagRunDetails"`
	}
	err := c.do(ctx, http.MethodGet, "/dag-runs/"+url.PathEscape(name)+"/"+url.PathEscape(id), nil, &response, true)
	return response.Run, err
}

func (c *Client) Start(ctx context.Context, fileName string, params map[string]string) (string, error) {
	if params == nil {
		params = map[string]string{}
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	var response struct {
		ID string `json:"dagRunId"`
	}
	body := map[string]any{"params": string(encoded)}
	if err := c.do(ctx, http.MethodPost, "/dags/"+url.PathEscape(fileName)+"/start", body, &response, true); err != nil {
		return "", err
	}
	return response.ID, nil
}

func (c *Client) Stop(ctx context.Context, name, id string) error {
	return c.do(ctx, http.MethodPost, runPath(name, id)+"/stop", map[string]any{}, nil, true)
}

func (c *Client) Retry(ctx context.Context, name, id, step string) error {
	body := map[string]string{"dagRunId": id}
	if step != "" {
		body["stepName"] = step
	}
	return c.do(ctx, http.MethodPost, runPath(name, id)+"/retry", body, nil, true)
}

func (c *Client) Log(ctx context.Context, name, id, step string) (Log, error) {
	path := runPath(name, id)
	query := "?tail=500"
	if step != "" {
		path += "/steps/" + url.PathEscape(step)
		// Dagu 2.8.3 dereferences the optional stream value when it is absent.
		query += "&stream=stdout"
	}
	path += "/log" + query
	var result Log
	err := c.do(ctx, http.MethodGet, path, nil, &result, true)
	return result, err
}

func runPath(name, id string) string {
	return "/dag-runs/" + url.PathEscape(name) + "/" + url.PathEscape(id)
}

func (c *Client) do(ctx context.Context, method, path string, body, result any, authenticate bool) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+"/api/v1"+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authenticate {
		c.mu.Lock()
		token := c.token
		c.mu.Unlock()
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		} else if c.mode == "basic" {
			req.SetBasicAuth(c.username, c.password)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request Dagu API: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(b))
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(b, &apiErr) == nil && apiErr.Message != "" {
			message = apiErr.Message
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return &APIError{Status: resp.StatusCode, Message: message}
	}
	if result != nil && len(b) > 0 {
		if err := json.Unmarshal(b, result); err != nil {
			return fmt.Errorf("decode Dagu response: %w", err)
		}
	}
	return nil
}
