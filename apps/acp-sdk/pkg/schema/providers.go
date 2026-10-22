package schema

// ProviderInfo describes an AI model provider.
type ProviderInfo struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	APIType   string         `json:"apiType,omitempty"`
	BaseURL   string         `json:"baseUrl,omitempty"`
	Disabled  bool           `json:"disabled,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ListProvidersRequest is the payload for the "providers/list" RPC request.
type ListProvidersRequest struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// ListProvidersResponse is the response to "providers/list".
type ListProvidersResponse struct {
	Providers []ProviderInfo `json:"providers"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// SetProviderRequest is the payload for the "providers/set" RPC request.
type SetProviderRequest struct {
	ProviderID string            `json:"providerId"`
	APIType    string            `json:"apiType"`
	BaseURL    string            `json:"baseUrl"`
	Headers    map[string]string `json:"headers,omitempty"`
	FieldMeta  map[string]any    `json:"_meta,omitempty"`
}

// SetProviderResponse is the response to "providers/set".
type SetProviderResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// DisableProviderRequest is the payload for the "providers/disable" RPC request.
type DisableProviderRequest struct {
	ProviderID string         `json:"providerId"`
	FieldMeta  map[string]any `json:"_meta,omitempty"`
}

// DisableProviderResponse is the response to "providers/disable".
type DisableProviderResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LogoutRequest is the payload for the "logout" RPC request.
type LogoutRequest struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

// LogoutResponse is the response to "logout".
type LogoutResponse struct {
	FieldMeta map[string]any `json:"_meta,omitempty"`
}
