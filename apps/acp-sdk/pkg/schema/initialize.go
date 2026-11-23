package schema

// Implementation describes a client or agent implementation.
type Implementation struct {
	Name      string         `json:"name"`
	Title     string         `json:"title,omitempty"`
	Version   string         `json:"version,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ClientAuthCapabilities describes authentication extension capabilities supported by the client.
type ClientAuthCapabilities struct {
	Terminal  bool           `json:"terminal,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ElicitationFormCapabilities describes form elicitation support.
type ElicitationFormCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ElicitationURLCapabilities describes URL elicitation support.
type ElicitationURLCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ClientElicitationCapabilities describes elicitation capabilities supported by the client.
type ClientElicitationCapabilities struct {
	Form      *ElicitationFormCapabilities `json:"form,omitempty"`
	URL       *ElicitationURLCapabilities  `json:"url,omitempty"`
	FieldMeta map[string]any               `json:"_meta,omitempty"`
}

// ClientNesCapabilities describes NES (Next Edit Suggestions) capabilities supported by the client.
type ClientNesCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ClientCapabilities represents capabilities advertised by the client during initialization in ACP v2.
type ClientCapabilities struct {
	Auth              *ClientAuthCapabilities        `json:"auth,omitempty"`
	Elicitation       *ClientElicitationCapabilities `json:"elicitation,omitempty"`
	Nes               *ClientNesCapabilities         `json:"nes,omitempty"`
	PositionEncodings []string                       `json:"positionEncodings,omitempty"`
	FieldMeta         map[string]any                 `json:"_meta,omitempty"`
}

// PromptImageCapabilities indicates agent supports image content in prompts.
type PromptImageCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// PromptAudioCapabilities indicates agent supports audio content in prompts.
type PromptAudioCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// PromptEmbeddedContextCapabilities indicates agent supports embedded context in prompts.
type PromptEmbeddedContextCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// PromptCapabilities describes modalities supported by the agent in prompts.
type PromptCapabilities struct {
	Image           *PromptImageCapabilities           `json:"image,omitempty"`
	Audio           *PromptAudioCapabilities           `json:"audio,omitempty"`
	EmbeddedContext *PromptEmbeddedContextCapabilities `json:"embeddedContext,omitempty"`
	FieldMeta       map[string]any                     `json:"_meta,omitempty"`
}

// McpCapabilities describes MCP server transport support for sessions.
type McpCapabilities struct {
	HTTP      bool           `json:"http,omitempty"`
	SSE       bool           `json:"sse,omitempty"`
	Stdio     bool           `json:"stdio,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SessionDeleteCapabilities indicates support for deleting sessions.
type SessionDeleteCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SessionAdditionalDirectoriesCapabilities indicates support for additional directories in sessions.
type SessionAdditionalDirectoriesCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SessionForkCapabilities indicates support for forking sessions.
type SessionForkCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SessionCapabilities represents session capabilities supported by the agent.
type SessionCapabilities struct {
	Prompt                *PromptCapabilities                       `json:"prompt,omitempty"`
	Mcp                   *McpCapabilities                          `json:"mcp,omitempty"`
	Delete                *SessionDeleteCapabilities                `json:"delete,omitempty"`
	AdditionalDirectories *SessionAdditionalDirectoriesCapabilities `json:"additionalDirectories,omitempty"`
	Fork                  *SessionForkCapabilities                  `json:"fork,omitempty"`
	FieldMeta             map[string]any                            `json:"_meta,omitempty"`
}

// AgentAuthCapabilities describes authentication extension capabilities supported by the agent.
type AgentAuthCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ProvidersCapabilities describes provider configuration capabilities supported by the agent.
type ProvidersCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// NesCapabilities describes NES capabilities supported by the agent.
type NesCapabilities struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// AgentCapabilities represents capabilities advertised by the agent in response to initialize in ACP v2.
type AgentCapabilities struct {
	Session          *SessionCapabilities   `json:"session,omitempty"`
	Auth             *AgentAuthCapabilities `json:"auth,omitempty"`
	Providers        *ProvidersCapabilities `json:"providers,omitempty"`
	Nes              *NesCapabilities       `json:"nes,omitempty"`
	PositionEncoding *string                `json:"positionEncoding,omitempty"`
	FieldMeta        map[string]any         `json:"_meta,omitempty"`
}

// AuthMethod describes an authentication method supported by the agent in ACP v2.
type AuthMethod struct {
	Type        string         `json:"type,omitempty"` // "terminal", "agent", or custom extension
	MethodID    string         `json:"methodId,omitempty"`
	ID          string         `json:"id,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Args        []string       `json:"args,omitempty"`
	Env         []EnvVariable  `json:"env,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// GetMethodID returns MethodID if populated, or falls back to ID (for v1/v2 compatibility).
func (m AuthMethod) GetMethodID() string {
	if m.MethodID != "" {
		return m.MethodID
	}
	return m.ID
}

// InitializeRequest is the payload for the "initialize" RPC request in ACP v2.
type InitializeRequest struct {
	ProtocolVersion int                 `json:"protocolVersion"`
	Info            Implementation      `json:"info"`
	Capabilities    *ClientCapabilities `json:"capabilities,omitempty"`
	FieldMeta       map[string]any      `json:"_meta,omitempty"`
}

// InitializeResponse is the response to the "initialize" RPC request in ACP v2.
type InitializeResponse struct {
	ProtocolVersion   int                `json:"protocolVersion"`
	Info              Implementation     `json:"info"`
	AgentInfo         *Implementation    `json:"agentInfo,omitempty"`
	Capabilities      *AgentCapabilities `json:"capabilities,omitempty"`
	AgentCapabilities map[string]any     `json:"agentCapabilities,omitempty"`
	AuthMethods       []AuthMethod       `json:"authMethods,omitempty"`
	FieldMeta         map[string]any     `json:"_meta,omitempty"`
}

// EffectiveInfo returns Info if populated, or falls back to AgentInfo.
func (r InitializeResponse) EffectiveInfo() Implementation {
	if r.Info.Name != "" || r.Info.Version != "" {
		return r.Info
	}
	if r.AgentInfo != nil {
		return *r.AgentInfo
	}
	return r.Info
}

// LoginAuthRequest is the payload for the "auth/login" RPC request in ACP v2.
type LoginAuthRequest struct {
	MethodID  string         `json:"methodId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LoginAuthResponse is the response to the "auth/login" RPC request in ACP v2.
type LoginAuthResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LogoutAuthRequest is the payload for the "auth/logout" RPC request in ACP v2.
type LogoutAuthRequest struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LogoutAuthResponse is the response to the "auth/logout" RPC request in ACP v2.
type LogoutAuthResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
