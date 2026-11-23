package schema

import (
	"encoding/json"
	"errors"
)

// NewSessionRequest is the payload for the "session/new" RPC request.
type NewSessionRequest struct {
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers"`
	FieldMeta             map[string]any `json:"_meta,omitempty"`
}

func (r NewSessionRequest) MarshalJSON() ([]byte, error) {
	type Alias NewSessionRequest
	a := Alias(r)
	if a.McpServers == nil {
		a.McpServers = []AnyMcpServer{}
	}
	return json.Marshal(a)
}

// ModelInfo describes an available model advertised by an ACP session.
type ModelInfo struct {
	ID          string         `json:"id,omitempty"`
	ModelID     string         `json:"modelId,omitempty"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// GetID returns whichever model identifier field is populated (modelId or id).
func (m ModelInfo) GetID() string {
	if m.ModelID != "" {
		return m.ModelID
	}
	return m.ID
}

// SessionModels describes the models catalog returned on session instantiation.
type SessionModels struct {
	CurrentModelID  string         `json:"currentModelId,omitempty"`
	AvailableModels []ModelInfo    `json:"availableModels,omitempty"`
	FieldMeta       map[string]any `json:"_meta,omitempty"`
}

// ModeInfo describes an execution mode advertised by an ACP session.
type ModeInfo struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// SessionModes describes the available execution modes returned on session instantiation.
type SessionModes struct {
	CurrentModeID  string         `json:"currentModeId,omitempty"`
	AvailableModes []ModeInfo     `json:"availableModes,omitempty"`
	FieldMeta      map[string]any `json:"_meta,omitempty"`
}

// NewSessionResponse is the response to "session/new".
type NewSessionResponse struct {
	SessionID     string         `json:"sessionId"`
	ConfigOptions []ConfigOption `json:"configOptions,omitempty"`
	Models        *SessionModels `json:"models,omitempty"`
	Modes         *SessionModes  `json:"modes,omitempty"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}

// ConfigOptionByID looks up a session ConfigOption by its ID (e.g. "model", "thought_level", "mode").
func (r NewSessionResponse) ConfigOptionByID(id string) (ConfigOption, bool) {
	for _, opt := range r.ConfigOptions {
		if opt.ID == id {
			return opt, true
		}
	}
	return ConfigOption{}, false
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

// ReplayFrom describes where conversation replay should begin when resuming.
type ReplayFrom struct {
	Type      string         `json:"type"` // "start" or custom
	Cursor    string         `json:"cursor,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ResumeSessionRequest is the payload for the "session/resume" RPC request.
type ResumeSessionRequest struct {
	SessionID             string         `json:"sessionId"`
	Cwd                   string         `json:"cwd"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	McpServers            []AnyMcpServer `json:"mcpServers,omitempty"`
	ReplayFrom            *ReplayFrom    `json:"replayFrom,omitempty"`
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
	Category     string         `json:"category,omitempty"`
	Description  string         `json:"description,omitempty"`
	CurrentValue any            `json:"currentValue"`
	Options      []SelectOption `json:"options,omitempty"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}

// SetSessionConfigOptionRequest is the payload for "session/set_config_option".
type SetSessionConfigOptionRequest struct {
	SessionID string         `json:"sessionId"`
	ConfigID  string         `json:"configId"`
	Type      string         `json:"type,omitempty"` // "id", "boolean", or custom vendor string
	Value     any            `json:"value"`          // string for "id", bool for "boolean"
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// Validate checks that required fields are present.
func (r SetSessionConfigOptionRequest) Validate() error {
	if r.SessionID == "" {
		return errors.New("sessionId is required")
	}
	if r.ConfigID == "" {
		return errors.New("configId is required")
	}
	return nil
}

// SetSessionConfigOptionResponse is the response to "session/set_config_option".
type SetSessionConfigOptionResponse struct {
	ConfigOptions []ConfigOption `json:"configOptions"`
	FieldMeta     map[string]any `json:"_meta,omitempty"`
}
