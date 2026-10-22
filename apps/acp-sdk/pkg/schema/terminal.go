package schema

// CreateTerminalRequest is the payload for the "terminal/create" RPC request.
type CreateTerminalRequest struct {
	SessionID       string         `json:"sessionId"`
	Command         string         `json:"command"`
	Args            []string       `json:"args,omitempty"`
	Env             []EnvVariable  `json:"env,omitempty"`
	Cwd             string         `json:"cwd,omitempty"`
	OutputByteLimit *int           `json:"outputByteLimit,omitempty"`
	FieldMeta       map[string]any `json:"_meta,omitempty"`
}

// CreateTerminalResponse is the response to "terminal/create".
type CreateTerminalResponse struct {
	TerminalID string         `json:"terminalId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// TerminalOutputRequest is the payload for the "terminal/output" RPC request.
type TerminalOutputRequest struct {
	SessionID  string         `json:"sessionId"`
	TerminalID string         `json:"terminalId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// TerminalOutputResponse is the response to "terminal/output".
type TerminalOutputResponse struct {
	Output    string         `json:"output"`
	Truncated bool           `json:"truncated,omitempty"`
	ExitCode  *int           `json:"exitCode,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ReleaseTerminalRequest is the payload for the "terminal/release" RPC request.
type ReleaseTerminalRequest struct {
	SessionID  string         `json:"sessionId"`
	TerminalID string         `json:"terminalId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// ReleaseTerminalResponse is the response to "terminal/release".
type ReleaseTerminalResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// WaitForTerminalExitRequest is the payload for the "terminal/wait_for_exit" RPC request.
type WaitForTerminalExitRequest struct {
	SessionID  string         `json:"sessionId"`
	TerminalID string         `json:"terminalId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// WaitForTerminalExitResponse is the response to "terminal/wait_for_exit".
type WaitForTerminalExitResponse struct {
	ExitCode  int            `json:"exitCode"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// KillTerminalRequest is the payload for the "terminal/kill" RPC request.
type KillTerminalRequest struct {
	SessionID  string         `json:"sessionId"`
	TerminalID string         `json:"terminalId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// KillTerminalResponse is the response to "terminal/kill".
type KillTerminalResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
