package transport

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
)

// MemoryTransport is an in-memory channel-backed Transport for tests and in-process bridges.
type MemoryTransport struct {
	in        <-chan []byte
	out       chan<- []byte
	closed    atomic.Bool
	closeOnce sync.Once
	done      chan struct{}
}

// NewMemoryTransportPair creates two linked in-memory transports.
// Anything sent on t1 is received on t2, and vice versa.
func NewMemoryTransportPair(bufferSize ...int) (Transport, Transport) {
	buf := 128
	if len(bufferSize) > 0 && bufferSize[0] > 0 {
		buf = bufferSize[0]
	}

	ch1 := make(chan []byte, buf)
	ch2 := make(chan []byte, buf)

	t1 := &MemoryTransport{
		in:   ch2,
		out:  ch1,
		done: make(chan struct{}),
	}

	t2 := &MemoryTransport{
		in:   ch1,
		out:  ch2,
		done: make(chan struct{}),
	}

	return t1, t2
}

// Send sends a message to the peer transport.
func (m *MemoryTransport) Send(ctx context.Context, message []byte) error {
	if m.closed.Load() {
		return ErrClosed
	}

	msgCopy := make([]byte, len(message))
	copy(msgCopy, message)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.done:
		return ErrClosed
	case m.out <- msgCopy:
		return nil
	}
}

// Receive receives the next message from the peer transport.
func (m *MemoryTransport) Receive(ctx context.Context) ([]byte, error) {
	if m.closed.Load() {
		return nil, ErrClosed
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-m.done:
		return nil, ErrClosed
	case msg, ok := <-m.in:
		if !ok {
			return nil, io.EOF
		}
		return msg, nil
	}
}

// Close closes the transport.
func (m *MemoryTransport) Close() error {
	m.closed.Store(true)
	m.closeOnce.Do(func() {
		close(m.done)
		close(m.out)
	})
	return nil
}
