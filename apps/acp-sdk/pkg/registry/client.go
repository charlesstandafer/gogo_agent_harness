package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// DefaultCacheTTL is the default duration a cached registry JSON file remains fresh.
const DefaultCacheTTL = 1 * time.Hour

// Client fetches and parses the ACP agent registry from a remote CDN endpoint.
type Client struct {
	url        string
	httpClient *http.Client
	cacheDir   string
	cacheTTL   time.Duration
}

// ClientOption configures a registry Client.
type ClientOption func(*Client)

// WithURL overrides the default registry URL.
func WithURL(url string) ClientOption {
	return func(c *Client) {
		if url != "" {
			c.url = url
		}
	}
}

// WithHTTPClient overrides the underlying http.Client.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithCacheDir enables local disk caching of the fetched registry JSON in dir.
func WithCacheDir(dir string) ClientOption {
	return func(c *Client) {
		c.cacheDir = dir
	}
}

// WithCacheTTL sets the freshness lifetime for the local registry cache file.
func WithCacheTTL(ttl time.Duration) ClientOption {
	return func(c *Client) {
		if ttl > 0 {
			c.cacheTTL = ttl
		}
	}
}

// NewClient returns an initialized registry Client.
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		url: DefaultRegistryURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		cacheTTL: DefaultCacheTTL,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// URL returns the configured registry URL.
func (c *Client) URL() string {
	return c.url
}

// Fetch loads the ACP registry from the configured endpoint, utilizing the local cache if configured and fresh.
func (c *Client) Fetch(ctx context.Context) (*Registry, error) {
	var cacheFile string
	if c.cacheDir != "" {
		_ = os.MkdirAll(c.cacheDir, 0o755)
		cacheFile = filepath.Join(c.cacheDir, "acp_registry.json")
		if info, err := os.Stat(cacheFile); err == nil {
			if time.Since(info.ModTime()) < c.cacheTTL {
				if data, err := os.ReadFile(cacheFile); err == nil {
					var reg Registry
					if err := json.Unmarshal(data, &reg); err == nil && len(reg.Agents) > 0 {
						return &reg, nil
					}
				}
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "gogo-agent-harness/1.0 (ACP Go SDK)")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if cacheFile != "" {
			if data, readErr := os.ReadFile(cacheFile); readErr == nil {
				var reg Registry
				if jsonErr := json.Unmarshal(data, &reg); jsonErr == nil && len(reg.Agents) > 0 {
					return &reg, nil
				}
			}
		}
		return nil, fmt.Errorf("fetch %s: %w", c.url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned HTTP %d for %s", resp.StatusCode, c.url)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	var reg Registry
	if err := json.Unmarshal(body, &reg); err != nil {
		return nil, fmt.Errorf("unmarshal registry JSON: %w", err)
	}

	if cacheFile != "" {
		_ = os.WriteFile(cacheFile, body, 0o644)
	}

	return &reg, nil
}

