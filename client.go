package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Client is an authenticated HTTP client for the Tangled appview API.
type Client struct {
	baseURL     string
	accessToken string
	handle      string
	http        *http.Client
}

// New creates a new Tangled API client.
func New(baseURL, accessToken, handle string) *Client {
	return &Client{
		baseURL:     strings.TrimRight(baseURL, "/"),
		accessToken: accessToken,
		handle:      handle,
		http:        &http.Client{},
	}
}

// do executes an authenticated HTTP request.
func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return c.http.Do(req)
}

// doForm executes an authenticated form POST request.
func (c *Client) doForm(ctx context.Context, path string, values url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+path, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return c.http.Do(req)
}

// ===== Repo types =====

// Repo represents a Tangled repository.
type Repo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	Knot        string `json:"knot"`
	// Additional fields returned by the API
	Owner     string `json:"owner,omitempty"`
	Stars     int    `json:"stars,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// CreateRepoRequest is the payload for creating a new repo.
type CreateRepoRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
	// Knot is the hostname of the knot server to use (e.g. "tangled.org").
	// Leave empty to use the default managed knot.
	Knot string `json:"knot,omitempty"`
	// Init creates an initial commit with a README when true.
	Init bool `json:"init,omitempty"`
}

// ===== API methods =====

// CreateRepo creates a new repository on the user's knot.
// POST /repo/new
func (c *Client) CreateRepo(ctx context.Context, req CreateRepoRequest) (*Repo, error) {
	resp, err := c.do(ctx, http.MethodPost, "/repo/new", req)
	if err != nil {
		return nil, fmt.Errorf("create repo: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("create repo failed (%d): %s", resp.StatusCode, body)
	}

	var repo Repo
	if err := json.Unmarshal(body, &repo); err != nil {
		// The appview might return a redirect or HTML on success.
		// If parsing fails but the status was success, return a minimal repo.
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
			return &Repo{Name: req.Name, Description: req.Description, Private: req.Private}, nil
		}
		return nil, fmt.Errorf("parse response: %w\nBody: %s", err, body)
	}
	return &repo, nil
}

// ListRepos returns repositories for a given user handle.
// GET /{handle}/repos or similar; falls back to profile page parsing.
func (c *Client) ListRepos(ctx context.Context, handle string) ([]Repo, error) {
	path := fmt.Sprintf("/%s/repos", url.PathEscape(handle))
	resp, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("list repos: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list repos failed (%d): %s", resp.StatusCode, body)
	}

	var repos []Repo
	if err := json.Unmarshal(body, &repos); err != nil {
		return nil, fmt.Errorf("parse repos response: %w\nBody: %s", err, body)
	}
	return repos, nil
}

// DeleteRepo deletes a repository.
// POST /{handle}/{repo}/delete  (Tangled uses form-based deletes, not DELETE method)
func (c *Client) DeleteRepo(ctx context.Context, handle, repoName string) error {
	path := fmt.Sprintf("/%s/%s/delete", url.PathEscape(handle), url.PathEscape(repoName))
	resp, err := c.doForm(ctx, path, url.Values{"confirm": {"true"}})
	if err != nil {
		return fmt.Errorf("delete repo: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("delete repo failed (%d): %s", resp.StatusCode, body)
	}
	return nil
}

// RenameRepo renames a repository.
func (c *Client) RenameRepo(ctx context.Context, handle, oldName, newName string) error {
	path := fmt.Sprintf("/%s/%s/settings", url.PathEscape(handle), url.PathEscape(oldName))
	resp, err := c.doForm(ctx, path, url.Values{
		"name": {newName},
	})
	if err != nil {
		return fmt.Errorf("rename repo: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("rename repo failed (%d): %s", resp.StatusCode, body)
	}
	return nil
}

// GetRepo fetches details about a single repo.
func (c *Client) GetRepo(ctx context.Context, handle, repoName string) (*Repo, error) {
	path := fmt.Sprintf("/%s/%s", url.PathEscape(handle), url.PathEscape(repoName))
	resp, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("get repo: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get repo failed (%d): %s", resp.StatusCode, body)
	}

	var repo Repo
	if err := json.Unmarshal(body, &repo); err != nil {
		return nil, fmt.Errorf("parse repo response: %w", err)
	}
	return &repo, nil
}

// ===== Knot types =====

// Knot represents a Tangled knot server.
type Knot struct {
	Hostname string `json:"hostname"`
	Owner    string `json:"owner,omitempty"`
}

// ListKnots returns the knot servers available to the authenticated user.
func (c *Client) ListKnots(ctx context.Context) ([]Knot, error) {
	resp, err := c.do(ctx, http.MethodGet, "/knots", nil)
	if err != nil {
		return nil, fmt.Errorf("list knots: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list knots failed (%d): %s", resp.StatusCode, body)
	}

	var knots []Knot
	if err := json.Unmarshal(body, &knots); err != nil {
		return nil, fmt.Errorf("parse knots response: %w", err)
	}
	return knots, nil
}
