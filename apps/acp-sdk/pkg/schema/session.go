package schema

// NewSessionRequest is the payload for the "session/new" RPC request.
type NewSessionRequest struct {
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers,omitempty"`
	FieldMeta             map[string]any `json:"_meta,omitempty"`
}

// NewSessionResponse is the response to "session/new".
type NewSessionResponse struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LoadSessionRequest is the payload for the "session/load" RPC request.
type LoadSessionRequest struct {
	Cwd                   string         `json:"cwd"`
	SessionID             string         `json:"sessionId"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers,omitempty"`
	FieldMeta             map[string]any `json:"_meta,omitempty"`
}

// LoadSessionResponse is the response to "session/load".
type LoadSessionResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SessionInfo describes a session in "session/list".
type SessionInfo struct {
	SessionID string         `json:"sessionId"`
	Cwd       string         `json:"cwd,omitempty"`
	CreatedAt string         `json:"createdAt,omitempty"`
	UpdatedAt string         `json:"updatedAt,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ListSessionsRequest is the payload for the "session/list" RPC request.
type ListSessionsRequest struct {
	Cwd       string         `json:"cwd,omitempty"`
	Cursor    string         `json:"cursor,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ListSessionsResponse is the response to "session/list".
type ListSessionsResponse struct {
	Sessions   []SessionInfo  `json:"sessions"`
	NextCursor string         `json:"nextCursor,omitempty"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// ForkSessionRequest is the payload for the "session/fork" RPC request.
type ForkSessionRequest struct {
	SessionID             string         `json:"sessionId"`
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers,omitempty"`
	FieldMeta             map[string]any `json:"_meta,omitempty"`
}

// ForkSessionResponse is the response to "session/fork".
type ForkSessionResponse struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ResumeSessionRequest is the payload for the "session/resume" RPC request.
type ResumeSessionRequest struct {
	SessionID             string         `json:"sessionId"`
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers,omitempty"`
	FieldMeta             map[string]any `json:"_meta,omitempty"`
}

// ResumeSessionResponse is the response to "session/resume".
type ResumeSessionResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// CloseSessionRequest is the payload for the "session/close" RPC request.
type CloseSessionRequest struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// CloseSessionResponse is the response to "session/close".
type CloseSessionResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// DeleteSessionRequest is the payload for the "session/delete" RPC request.
type DeleteSessionRequest struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// DeleteSessionResponse is the response to "session/delete".
type DeleteSessionResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SetSessionModeRequest is the payload for the "session/set_mode" RPC request.
type SetSessionModeRequest struct {
	SessionID string         `json:"sessionId"`
	ModeID    string         `json:"modeId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SetSessionModeResponse is the response to "session/set_mode".
type SetSessionModeResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SelectOption represents an option in a select config item.
type SelectOption struct {
	Name        string         `json:"name"`
	Value       string         `json:"value,omitempty"`
	Description string         `json:"description,omitempty"`
	Group       string         `json:"group,omitempty"`
	Options     []SelectOption `json:"options,omitempty"`
}

// ConfigOption represents a session configurable setting.
type ConfigOption struct {
	Type         string         `json:"type"` // "select" or "boolean"
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	CurrentValue any            `json:"currentValue"`
	Options      []SelectOption `json:"options,omitempty"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}

// SetSessionConfigOptionRequest is the payload for "session/set_config_option".
type SetSessionConfigOptionRequest struct {
	SessionID string         `json:"sessionId"`
	ConfigID  string         `json:"configId"`
	Value     any            `json:"value"` // string or bool
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SetSessionConfigOptionResponse is the response to "session/set_config_option".
type SetSessionConfigOptionResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}
