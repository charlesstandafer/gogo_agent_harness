package schema

// Position represents a line and character cursor position in a document (0-indexed).
type Position struct {
	Line      int            `json:"line"`
	Character int            `json:"character"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// Range represents a text range between start and end positions.
type Range struct {
	Start     Position       `json:"start"`
	End       Position       `json:"end"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// TextDocumentContentChangeEvent represents a text change in a document.
type TextDocumentContentChangeEvent struct {
	Range       *Range         `json:"range,omitempty"`
	RangeLength *int           `json:"rangeLength,omitempty"`
	Text        string         `json:"text"`
	FieldMeta   map[string]any `json:"_meta,omitempty"`
}

// DidOpenDocumentNotification is the payload for "document/didOpen".
type DidOpenDocumentNotification struct {
	SessionID  string         `json:"sessionId"`
	URI        string         `json:"uri"`
	LanguageID string         `json:"languageId"`
	Version    int            `json:"version"`
	Text       string         `json:"text"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// DidChangeDocumentNotification is the payload for "document/didChange".
type DidChangeDocumentNotification struct {
	SessionID      string                           `json:"sessionId"`
	URI            string                           `json:"uri"`
	Version        int                              `json:"version"`
	ContentChanges []TextDocumentContentChangeEvent `json:"contentChanges"`
	FieldMeta      map[string]any                   `json:"_meta,omitempty"`
}

// DidCloseDocumentNotification is the payload for "document/didClose".
type DidCloseDocumentNotification struct {
	SessionID string         `json:"sessionId"`
	URI       string         `json:"uri"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// DidSaveDocumentNotification is the payload for "document/didSave".
type DidSaveDocumentNotification struct {
	SessionID string         `json:"sessionId"`
	URI       string         `json:"uri"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// DidFocusDocumentNotification is the payload for "document/didFocus".
type DidFocusDocumentNotification struct {
	SessionID    string         `json:"sessionId"`
	URI          string         `json:"uri"`
	Version      int            `json:"version"`
	Position     Position       `json:"position"`
	VisibleRange Range          `json:"visibleRange"`
	FieldMeta    map[string]any `json:"_meta,omitempty"`
}
