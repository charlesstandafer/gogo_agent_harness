package schema_test

import (
	"encoding/json"
	"testing"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestProtocolVersionConstant(t *testing.T) {
	if schema.ProtocolVersion != 2 {
		t.Errorf("expected schema.ProtocolVersion to be 2, got %d", schema.ProtocolVersion)
	}
	if acp.ProtocolVersion != 2 {
		t.Errorf("expected acp.ProtocolVersion to be 2, got %d", acp.ProtocolVersion)
	}
	if acp.SchemaVersion != "refs/tags/schema-v2.0.0-alpha.5" {
		t.Errorf("expected acp.SchemaVersion to be refs/tags/schema-v2.0.0-alpha.5, got %s", acp.SchemaVersion)
	}
}

func TestInitializeRequestSerialization(t *testing.T) {
	req := schema.InitializeRequest{
		ProtocolVersion: schema.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "acp-go-client",
			Title:   "ACP Go Client",
			Version: "1.0.0",
			FieldMeta: map[string]any{
				"editor": "neovim",
			},
		},
		Capabilities: &schema.ClientCapabilities{
			PositionEncodings: []string{"utf-16", "utf-8"},
			Auth: &schema.ClientAuthCapabilities{
				Terminal: true,
			},
			Elicitation: &schema.ClientElicitationCapabilities{
				Form: &schema.ElicitationFormCapabilities{},
				URL:  &schema.ElicitationURLCapabilities{},
			},
		},
	}

	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("failed to marshal InitializeRequest: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	// Verify required wire fields
	if raw["protocolVersion"] != float64(2) {
		t.Errorf("expected protocolVersion 2, got %v", raw["protocolVersion"])
	}

	info, ok := raw["info"].(map[string]any)
	if !ok || info["name"] != "acp-go-client" {
		t.Errorf("expected info.name to be acp-go-client, got %v", raw["info"])
	}

	// Ensure legacy v1 fields are not present
	if _, exists := raw["clientInfo"]; exists {
		t.Errorf("legacy clientInfo field should not be present in v2 wire output")
	}
	if _, exists := raw["clientCapabilities"]; exists {
		t.Errorf("legacy clientCapabilities field should not be present in v2 wire output")
	}

	// Verify round trip
	var decoded schema.InitializeRequest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to round-trip InitializeRequest: %v", err)
	}

	if decoded.ProtocolVersion != 2 {
		t.Errorf("expected decoded protocolVersion 2, got %d", decoded.ProtocolVersion)
	}
	if decoded.Info.Name != "acp-go-client" || decoded.Info.Version != "1.0.0" {
		t.Errorf("unexpected decoded Info: %+v", decoded.Info)
	}
	if decoded.Capabilities == nil || len(decoded.Capabilities.PositionEncodings) != 2 {
		t.Errorf("unexpected decoded Capabilities: %+v", decoded.Capabilities)
	}
}

func TestInitializeResponseSerialization(t *testing.T) {
	posEnc := "utf-16"
	resp := schema.InitializeResponse{
		ProtocolVersion: schema.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "acp-go-agent",
			Title:   "ACP Go Agent",
			Version: "2.0.0",
		},
		Capabilities: &schema.AgentCapabilities{
			Session: &schema.SessionCapabilities{
				Prompt: &schema.PromptCapabilities{
					Image: &schema.PromptImageCapabilities{},
					Audio: &schema.PromptAudioCapabilities{},
				},
				Delete:                &schema.SessionDeleteCapabilities{},
				AdditionalDirectories: &schema.SessionAdditionalDirectoriesCapabilities{},
			},
			PositionEncoding: &posEnc,
		},
		AuthMethods: []schema.AuthMethod{
			{
				Type:        "agent",
				MethodID:    "oauth-google",
				Name:        "Google Sign-In",
				Description: "Authenticate via Google OAuth",
			},
			{
				Type:     "terminal",
				MethodID: "terminal-login",
				Name:     "Terminal Command",
				Args:     []string{"login", "--interactive"},
			},
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("failed to marshal InitializeResponse: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("failed to unmarshal JSON: %v", err)
	}

	// Verify required wire fields
	if raw["protocolVersion"] != float64(2) {
		t.Errorf("expected protocolVersion 2, got %v", raw["protocolVersion"])
	}

	info, ok := raw["info"].(map[string]any)
	if !ok || info["name"] != "acp-go-agent" {
		t.Errorf("expected info.name to be acp-go-agent, got %v", raw["info"])
	}

	// Ensure legacy v1 fields are not present
	if _, exists := raw["agentInfo"]; exists {
		t.Errorf("legacy agentInfo field should not be present in v2 wire output")
	}
	if _, exists := raw["agentCapabilities"]; exists {
		t.Errorf("legacy agentCapabilities field should not be present in v2 wire output")
	}

	// Verify round trip
	var decoded schema.InitializeResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to round-trip InitializeResponse: %v", err)
	}

	if decoded.ProtocolVersion != 2 {
		t.Errorf("expected decoded protocolVersion 2, got %d", decoded.ProtocolVersion)
	}
	if decoded.Info.Name != "acp-go-agent" {
		t.Errorf("unexpected decoded Info: %+v", decoded.Info)
	}
	if decoded.Capabilities == nil || decoded.Capabilities.Session == nil || decoded.Capabilities.Session.Prompt == nil {
		t.Fatalf("unexpected decoded Capabilities: %+v", decoded.Capabilities)
	}
	if decoded.Capabilities.Session.Prompt.Image == nil {
		t.Errorf("expected Prompt.Image capability to be present")
	}
	if len(decoded.AuthMethods) != 2 {
		t.Fatalf("expected 2 auth methods, got %d", len(decoded.AuthMethods))
	}
	if decoded.AuthMethods[0].Type != "agent" || decoded.AuthMethods[0].MethodID != "oauth-google" {
		t.Errorf("unexpected auth method 0: %+v", decoded.AuthMethods[0])
	}
	if decoded.AuthMethods[1].Type != "terminal" || len(decoded.AuthMethods[1].Args) != 2 {
		t.Errorf("unexpected auth method 1: %+v", decoded.AuthMethods[1])
	}
}

func TestAuthPayloads(t *testing.T) {
	loginReq := schema.LoginAuthRequest{
		MethodID: "oauth-google",
		FieldMeta: map[string]any{
			"trace": "test-trace",
		},
	}

	data, err := json.Marshal(loginReq)
	if err != nil {
		t.Fatalf("failed to marshal LoginAuthRequest: %v", err)
	}

	var decodedLogin schema.LoginAuthRequest
	if err := json.Unmarshal(data, &decodedLogin); err != nil {
		t.Fatalf("failed to unmarshal LoginAuthRequest: %v", err)
	}
	if decodedLogin.MethodID != "oauth-google" {
		t.Errorf("expected methodId oauth-google, got %s", decodedLogin.MethodID)
	}

	logoutReq := schema.LogoutAuthRequest{}
	logoutData, err := json.Marshal(logoutReq)
	if err != nil {
		t.Fatalf("failed to marshal LogoutAuthRequest: %v", err)
	}

	var decodedLogout schema.LogoutAuthRequest
	if err := json.Unmarshal(logoutData, &decodedLogout); err != nil {
		t.Fatalf("failed to unmarshal LogoutAuthRequest: %v", err)
	}
}
