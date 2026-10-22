package schema

import (
	"encoding/json"
	"fmt"
)

// ContentBlock is an interface implemented by all content block types:
// TextContentBlock, ImageContentBlock, AudioContentBlock,
// ResourceLinkContentBlock, and EmbeddedResourceContentBlock.
type ContentBlock interface {
	ContentBlockType() string
}

// TextContentBlock represents a plain text block.
type TextContentBlock struct {
	Type      string         `json:"type"` // "text"
	Text      string         `json:"text"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (b TextContentBlock) ContentBlockType() string { return "text" }

// ImageContentBlock represents an inline base64 encoded image block.
type ImageContentBlock struct {
	Type      string         `json:"type"` // "image"
	MimeType  string         `json:"mimeType"`
	Data      string         `json:"data"` // base64 encoded
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (b ImageContentBlock) ContentBlockType() string { return "image" }

// AudioContentBlock represents an inline base64 encoded audio block.
type AudioContentBlock struct {
	Type      string         `json:"type"` // "audio"
	MimeType  string         `json:"mimeType"`
	Data      string         `json:"data"` // base64 encoded
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (b AudioContentBlock) ContentBlockType() string { return "audio" }

// ResourceLinkContentBlock represents a link to an external or workspace resource.
type ResourceLinkContentBlock struct {
	Type      string         `json:"type"` // "resource_link"
	URI       string         `json:"uri"`
	Name      string         `json:"name,omitempty"`
	MimeType  string         `json:"mimeType,omitempty"`
	Size      int64          `json:"size,omitempty"`
	FieldMeta map[string]any `json:"_meta,omitempty"`
}

func (b ResourceLinkContentBlock) ContentBlockType() string { return "resource_link" }

// TextResourceContents contains text content for an embedded resource.
type TextResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text"`
}

// BlobResourceContents contains base64-encoded binary content for an embedded resource.
type BlobResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Blob     string `json:"blob"` // base64 encoded
}

// EmbeddedResourceContents is either TextResourceContents or BlobResourceContents.
type EmbeddedResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// EmbeddedResourceContentBlock embeds full resource contents directly in the block.
type EmbeddedResourceContentBlock struct {
	Type      string                   `json:"type"` // "resource"
	Resource  EmbeddedResourceContents `json:"resource"`
	FieldMeta map[string]any           `json:"_meta,omitempty"`
}

func (b EmbeddedResourceContentBlock) ContentBlockType() string { return "resource" }

// UnmarshalContentBlock parses raw JSON into the appropriate ContentBlock implementation.
func UnmarshalContentBlock(data []byte) (ContentBlock, error) {
	var raw struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("unmarshal content block type: %w", err)
	}

	switch raw.Type {
	case "text":
		var b TextContentBlock
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		return b, nil
	case "image":
		var b ImageContentBlock
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		return b, nil
	case "audio":
		var b AudioContentBlock
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		return b, nil
	case "resource_link":
		var b ResourceLinkContentBlock
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		return b, nil
	case "resource":
		var b EmbeddedResourceContentBlock
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		return b, nil
	default:
		// Fallback to TextContentBlock if text is present
		var t TextContentBlock
		if err := json.Unmarshal(data, &t); err == nil && t.Text != "" {
			t.Type = "text"
			return t, nil
		}
		return nil, fmt.Errorf("unknown content block type: %q", raw.Type)
	}
}

// AnyContentBlock is a container that unmarshals into a concrete ContentBlock.
type AnyContentBlock struct {
	Block ContentBlock
}

func (a *AnyContentBlock) UnmarshalJSON(data []byte) error {
	block, err := UnmarshalContentBlock(data)
	if err != nil {
		return err
	}
	a.Block = block
	return nil
}

func (a AnyContentBlock) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Block)
}
