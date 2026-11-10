package connection

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Standard JSON-RPC 2.0 error codes.
const (
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603

	// ACP-specific error codes.
	CodeRequestCancelled = -32800
	CodeAuthRequired     = -32001
)

var (
	// ErrConnectionClosed is returned when an RPC call fails because the connection is closed.
	ErrConnectionClosed = errors.New("acp: connection closed")

	// ErrMethodNotFound is returned when an RPC method is not supported or not implemented.
	ErrMethodNotFound = errors.New("acp: method not found")

	// ErrRequestCancelled is returned when an RPC request is cancelled.
	ErrRequestCancelled = errors.New("acp: request cancelled")

	// ErrTimeout is returned when an RPC request times out.
	ErrTimeout = errors.New("acp: request timed out")
)

// RequestError represents a JSON-RPC 2.0 protocol error object.
type RequestError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RequestError) Error() string {
	if e.Data != nil {
		dataBytes, _ := json.Marshal(e.Data)
		return fmt.Sprintf("jsonrpc error: code=%d message=%s data=%s", e.Code, e.Message, string(dataBytes))
	}
	return fmt.Sprintf("jsonrpc error: code=%d message=%s", e.Code, e.Message)
}

// NewParseError returns a JSON-RPC -32700 Parse error.
func NewParseError(details ...any) *RequestError {
	var data any
	if len(details) > 0 {
		data = details[0]
	}
	return &RequestError{Code: CodeParseError, Message: "Parse error", Data: data}
}

// NewInvalidRequestError returns a JSON-RPC -32600 Invalid Request error.
func NewInvalidRequestError(details ...any) *RequestError {
	var data any
	if len(details) > 0 {
		data = details[0]
	}
	return &RequestError{Code: CodeInvalidRequest, Message: "Invalid Request", Data: data}
}

// NewMethodNotFoundError returns a JSON-RPC -32601 Method not found error.
func NewMethodNotFoundError(method string) *RequestError {
	return &RequestError{
		Code:    CodeMethodNotFound,
		Message: fmt.Sprintf("Method not found: %s", method),
		Data:    map[string]string{"method": method},
	}
}

// NewInvalidParamsError returns a JSON-RPC -32602 Invalid params error.
func NewInvalidParamsError(details any) *RequestError {
	return &RequestError{Code: CodeInvalidParams, Message: "Invalid params", Data: details}
}

// NewInternalError returns a JSON-RPC -32603 Internal error.
func NewInternalError(details any) *RequestError {
	return &RequestError{Code: CodeInternalError, Message: "Internal error", Data: details}
}

// NewRequestCancelledError returns an ACP -32000 Request cancelled error.
func NewRequestCancelledError() *RequestError {
	return &RequestError{Code: CodeRequestCancelled, Message: "Request cancelled"}
}

// NewAuthRequiredError returns an ACP -32001 Authentication required error.
func NewAuthRequiredError(methodID string) *RequestError {
	return &RequestError{
		Code:    CodeAuthRequired,
		Message: "Authentication required",
		Data:    map[string]string{"methodId": methodID},
	}
}
