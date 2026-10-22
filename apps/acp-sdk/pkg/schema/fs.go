package schema

// ReadTextFileRequest is the payload for the "fs/read_text_file" RPC request.
type ReadTextFileRequest struct {
	SessionID string         `json:"sessionId"`
	Path      string         `json:"path"`
	Line      *int           `json:"line,omitempty"`
	Limit     *int           `json:"limit,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ReadTextFileResponse is the response to "fs/read_text_file".
type ReadTextFileResponse struct {
	Content   string         `json:"content"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// WriteTextFileRequest is the payload for the "fs/write_text_file" RPC request.
type WriteTextFileRequest struct {
	SessionID string         `json:"sessionId"`
	Path      string         `json:"path"`
	Content   string         `json:"content"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// WriteTextFileResponse is the response to "fs/write_text_file".
type WriteTextFileResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
