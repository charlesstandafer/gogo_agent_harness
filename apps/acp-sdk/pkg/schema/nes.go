package schema

// WorkspaceFolder represents a folder in the client workspace.
type WorkspaceFolder struct {
	URI       string         `json:"uri"`
	Name      string         `json:"name,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// NesRepository describes a git repository for NES.
type NesRepository struct {
	RemoteURL string         `json:"remoteUrl,omitempty"`
	Branch    string         `json:"branch,omitempty"`
	Commit    string         `json:"commit,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// StartNesRequest is the payload for the "nes/start" RPC request.
type StartNesRequest struct {
	WorkspaceURI     string            `json:"workspaceUri,omitempty"`
	WorkspaceFolders []WorkspaceFolder `json:"workspaceFolders,omitempty"`
	Repository       *NesRepository    `json:"repository,omitempty"`
	FieldMeta        map[string]any    `json:"_meta,omitempty"`
}

// StartNesResponse is the response to "nes/start".
type StartNesResponse struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// NesSuggestContext describes context around an edit suggestion.
type NesSuggestContext struct {
	Diagnostics []any          `json:"diagnostics,omitempty"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// NesSuggestion represents a code edit suggestion.
type NesSuggestion struct {
	Range     Range          `json:"range"`
	NewText   string         `json:"newText"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SuggestNesRequest is the payload for the "nes/suggest" RPC request.
type SuggestNesRequest struct {
	SessionID   string             `json:"sessionId"`
	URI         string             `json:"uri"`
	Version     int                `json:"version"`
	Position    Position           `json:"position"`
	TriggerKind string             `json:"triggerKind"` // "automatic", "diagnostic", "manual"
	Selection   *Range             `json:"selection,omitempty"`
	Context     *NesSuggestContext `json:"context,omitempty"`
	FieldMeta   map[string]any     `json:"_meta,omitempty"`
}

// SuggestNesResponse is the response to "nes/suggest".
type SuggestNesResponse struct {
	ID          string          `json:"id"`
	Suggestions []NesSuggestion `json:"suggestions"`
	FieldMeta   map[string]any  `json:"_meta,omitempty"`
}

// CloseNesRequest is the payload for the "nes/close" RPC request.
type CloseNesRequest struct {
	SessionID string         `json:"sessionId"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// CloseNesResponse is the response to "nes/close".
type CloseNesResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// AcceptNesNotification is the payload for "nes/accept".
type AcceptNesNotification struct {
	SessionID string         `json:"sessionId"`
	ID        string         `json:"id"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// RejectNesNotification is the payload for "nes/reject".
type RejectNesNotification struct {
	SessionID string         `json:"sessionId"`
	ID        string         `json:"id"`
	Reason    string         `json:"reason,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
