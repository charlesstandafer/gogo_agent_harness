package schema

import (
	"encoding/json"
	"fmt"
)

// EnvVariable represents an environment variable name-value pair.
type EnvVariable struct {
	Name      string         `json:"name"`
	Value     string         `json:"value"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// McpServerStdio defines an MCP server launched via stdio process.
type McpServerStdio struct {
	Name      string         `json:"name"`
	Command   string         `json:"command"`
	Args      []string       `json:"args,omitempty"`
	Env       []EnvVariable  `json:"env,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// HttpMcpServer defines an MCP server reached via HTTP POST.
type HttpMcpServer struct {
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// SseMcpServer defines an MCP server reached via Server-Sent Events.
type SseMcpServer struct {
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	FieldMeta map[string]any    `json:"_meta,omitempty"`
}

// AcpMcpServer defines an MCP server routed through ACP.
type AcpMcpServer struct {
	Name      string         `json:"name"`
	ServerID  string         `json:"serverId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// AnyMcpServer holds any supported MCP server configuration.
type AnyMcpServer struct {
	Stdio *McpServerStdio
	HTTP  *HttpMcpServer
	SSE   *SseMcpServer
	ACP   *AcpMcpServer
}

func (s *AnyMcpServer) UnmarshalJSON(data []byte) error {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if _, ok := raw["command"]; ok {
		var stdio McpServerStdio
		if err := json.Unmarshal(data, &stdio); err != nil {
			return err
		}
		s.Stdio = &stdio
		return nil
	}
	if _, ok := raw["serverId"]; ok {
		var acp AcpMcpServer
		if err := json.Unmarshal(data, &acp); err != nil {
			return err
		}
		s.ACP = &acp
		return nil
	}
	if _, ok := raw["url"]; ok {
		var httpSrv HttpMcpServer
		if err := json.Unmarshal(data, &httpSrv); err != nil {
			return err
		}
		s.HTTP = &httpSrv
		return nil
	}
	var stdio McpServerStdio
	if err := json.Unmarshal(data, &stdio); err == nil {
		s.Stdio = &stdio
		return nil
	}
	return fmt.Errorf("unknown mcp server format: %s", string(data))
}

func (s AnyMcpServer) MarshalJSON() ([]byte, error) {
	if s.Stdio != nil {
		return json.Marshal(s.Stdio)
	}
	if s.HTTP != nil {
		return json.Marshal(s.HTTP)
	}
	if s.SSE != nil {
		return json.Marshal(s.SSE)
	}
	if s.ACP != nil {
		return json.Marshal(s.ACP)
	}
	return []byte("{}"), nil
}

// ConnectMcpRequest is the payload for the "mcp/connect" RPC request.
type ConnectMcpRequest struct {
	ServerID  string         `json:"serverId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ConnectMcpResponse is the response to "mcp/connect".
type ConnectMcpResponse struct {
	ConnectionID string         `json:"connectionId"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}

// DisconnectMcpRequest is the payload for the "mcp/disconnect" RPC request.
type DisconnectMcpRequest struct {
	ConnectionID string         `json:"connectionId"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}

// DisconnectMcpResponse is the response to "mcp/disconnect".
type DisconnectMcpResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// MessageMcpRequest is the payload for the "mcp/message" RPC request.
type MessageMcpRequest struct {
	ConnectionID string         `json:"connectionId"`
	Method       string         `json:"method"`
	Params       map[string]any `json:"params,omitempty"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}

// MessageMcpNotification is the payload for the "mcp/message" RPC notification.
type MessageMcpNotification struct {
	ConnectionID string         `json:"connectionId"`
	Method       string         `json:"method"`
	Params       map[string]any `json:"params,omitempty"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}
