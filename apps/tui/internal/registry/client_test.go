package registry_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestClient_Fetch_EndpointSuccess(t *testing.T) {
	mockJSON := `{
		"version": "1.0.0",
		"agents": [
			{
				"id": "mock-agent",
				"name": "Mock Agent",
				"version": "0.1.0",
				"description": "A test agent",
				"authors": ["Tester"],
				"license": "MIT",
				"distribution": {
					"npx": {
						"package": "@mock/agent@0.1.0",
						"args": ["--acp"]
					}
				}
			}
		]
	}`

	hc := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(bytes.NewReader([]byte(mockJSON))),
			}, nil
		}),
	}

	client := registry.NewClient(
		registry.WithURL("https://example.test/registry.json"),
		registry.WithHTTPClient(hc),
	)

	ctx := context.Background()
	reg, err := client.Fetch(ctx)
	if err != nil {
		t.Fatalf("fetch error: %v", err)
	}
	if len(reg.Agents) != 1 || reg.Agents[0].ID != "mock-agent" {
		t.Fatalf("unexpected agents: %+v", reg.Agents)
	}

	agent := reg.Agents[0]
	if !agent.MatchesFilter("mock") {
		t.Errorf("expected agent to match filter 'mock'")
	}
	if agent.RunCommandHint() != "npx -y @mock/agent@0.1.0 --acp" {
		t.Errorf("unexpected run command: %q", agent.RunCommandHint())
	}
}

func TestClient_Fetch_EndpointError(t *testing.T) {
	// 1. Connection error
	client := registry.NewClient(
		registry.WithURL("https://example.test/registry.json"),
		registry.WithHTTPClient(&http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			}),
		}),
	)

	ctx := context.Background()
	_, err := client.Fetch(ctx)
	if err == nil {
		t.Fatal("expected error connecting to unreachable endpoint, got nil")
	}

	// 2. HTTP 404 error
	client404 := registry.NewClient(
		registry.WithURL("https://example.test/registry.json"),
		registry.WithHTTPClient(&http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(bytes.NewReader(nil)),
				}, nil
			}),
		}),
	)
	_, err = client404.Fetch(ctx)
	if err == nil {
		t.Fatal("expected error on HTTP 404, got nil")
	}
}
