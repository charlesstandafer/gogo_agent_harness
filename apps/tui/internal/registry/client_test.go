package registry_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/tui/internal/registry"
)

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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(mockJSON))
	}))
	defer server.Close()

	client := registry.NewClient(
		registry.WithURL(server.URL),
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
	// 1. Connection error (unreachable port)
	client := registry.NewClient(
		registry.WithURL("http://127.0.0.1:59999/registry.json"),
		registry.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}),
	)

	ctx := context.Background()
	_, err := client.Fetch(ctx)
	if err == nil {
		t.Fatal("expected error connecting to unreachable endpoint, got nil")
	}

	// 2. HTTP 404 error
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	client404 := registry.NewClient(registry.WithURL(server.URL))
	_, err = client404.Fetch(ctx)
	if err == nil {
		t.Fatal("expected error on HTTP 404, got nil")
	}
}
