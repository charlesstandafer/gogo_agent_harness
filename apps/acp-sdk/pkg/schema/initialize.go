package schema

// Implementation describes a client or agent implementation.
type Implementation struct {
	Name      string         `json:"name"`
	Title     string         `json:"title,omitempty"`
	Version   string         `json:"version,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ClientFileSystemCapabilities describes supported file system operations.
type ClientFileSystemCapabilities struct {
	ReadTextFile  bool `json:"readTextFile,omitempty"`
	WriteTextFile bool `json:"writeTextFile,omitempty"`
}

// ClientCapabilities represents capabilities advertised by the client during initialization.
type ClientCapabilities struct {
	Fs        *ClientFileSystemCapabilities `json:"fs,omitempty"`
	Terminal  bool                          `json:"terminal,omitempty"`
	FieldMeta map[string]any                `json:"_meta,omitempty"`
}

// PromptCapabilities describes modalities supported by the agent in prompts.
type PromptCapabilities struct {
	Image           bool `json:"image,omitempty"`
	Audio           bool `json:"audio,omitempty"`
	EmbeddedContext bool `json:"embeddedContext,omitempty"`
}

// AgentCapabilities represents capabilities advertised by the agent in response to initialize.
type AgentCapabilities struct {
	LoadSession         bool                `json:"loadSession,omitempty"`
	McpCapabilities     map[string]any      `json:"mcpCapabilities,omitempty"`
	PromptCapabilities  *PromptCapabilities `json:"promptCapabilities,omitempty"`
	SessionCapabilities map[string]any      `json:"sessionCapabilities,omitempty"`
}

// AuthMethod describes an authentication method supported by the agent.
type AuthMethod struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// InitializeRequest is the payload for the "initialize" RPC request.
type InitializeRequest struct {
	ProtocolVersion    int                 `json:"protocolVersion"`
	ClientCapabilities *ClientCapabilities `json:"clientCapabilities,omitempty"`
	ClientInfo         *Implementation     `json:"clientInfo,omitempty"`
	FieldMeta          map[string]any      `json:"_meta,omitempty"`
}

// InitializeResponse is the response to the "initialize" RPC request.
type InitializeResponse struct {
	ProtocolVersion   int                `json:"protocolVersion"`
	AgentCapabilities *AgentCapabilities `json:"agentCapabilities,omitempty"`
	AgentInfo         *Implementation    `json:"agentInfo,omitempty"`
	AuthMethods       []AuthMethod       `json:"authMethods,omitempty"`
	FieldMeta         map[string]any     `json:"_meta,omitempty"`
}

// AuthenticateRequest is the payload for the "authenticate" RPC request.
type AuthenticateRequest struct {
	MethodID  string         `json:"methodId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// AuthenticateResponse is the response to the "authenticate" RPC request.
type AuthenticateResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
