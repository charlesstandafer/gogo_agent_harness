package transport

import (
	"context"
	"errors"
)

var (
	// ErrClosed is returned when an operation is attempted on a closed transport.
	ErrClosed = errors.New("transport closed")

	// ErrBufferLimitExceeded is returned when an incoming message exceeds the configured limit.
	ErrBufferLimitExceeded = errors.New("buffer limit exceeded")
)

// DefaultBufferLimitBytes is 50MB, matching ACP standard for multi-modal payloads.
const DefaultBufferLimitBytes = 50 * 1024 * 1024

// DefaultMaxBufferSize is an alias for DefaultBufferLimitBytes.
const DefaultMaxBufferSize = DefaultBufferLimitBytes

// Transport defines the bidirectional message stream contract.
type Transport interface {
	// Send delivers a serialized JSON message frame to the peer.
	Send(ctx context.Context, message []byte) error

	// Receive waits for and returns the next serialized JSON message frame.
	// Returns io.EOF or ErrClosed when the stream has terminated.
	Receive(ctx context.Context) ([]byte, error)

	// Close terminates the transport and frees underlying resources.
	Close() error
}
