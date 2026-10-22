package transport

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"sync"
	"sync/atomic"
)

// NDJSONOption configures an NDJSONTransport.
type NDJSONOption func(*NDJSONTransport)

// WithMaxBufferLimit sets the maximum size of a single newline-delimited frame in bytes.
func WithMaxBufferLimit(limit int) NDJSONOption {
	return func(t *NDJSONTransport) {
		if limit > 0 {
			t.maxBufferLimit = limit
		}
	}
}

// WithMaxBufferSize is an alias for WithMaxBufferLimit.
func WithMaxBufferSize(limit int) NDJSONOption {
	return WithMaxBufferLimit(limit)
}

// NDJSONTransport implements Transport over an io.Reader and io.Writer using
// newline-delimited JSON frames.
type NDJSONTransport struct {
	reader         *bufio.Reader
	writer         io.Writer
	closer         io.Closer
	writeMu        sync.Mutex
	readMu         sync.Mutex
	maxBufferLimit int
	closed         atomic.Bool
	closeOnce      sync.Once
}

// NewNDJSONTransport creates a new newline-delimited JSON transport over r and w.
func NewNDJSONTransport(r io.Reader, w io.Writer, opts ...NDJSONOption) *NDJSONTransport {
	t := &NDJSONTransport{
		reader:         bufio.NewReaderSize(r, 64*1024),
		writer:         w,
		maxBufferLimit: DefaultBufferLimitBytes,
	}

	if c, ok := r.(io.Closer); ok {
		t.closer = c
	} else if c, ok := w.(io.Closer); ok {
		t.closer = c
	}

	for _, opt := range opts {
		opt(t)
	}

	return t
}

// Send writes a message as a newline-terminated JSON line.
func (t *NDJSONTransport) Send(ctx context.Context, message []byte) error {
	if t.closed.Load() {
		return ErrClosed
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	if t.closed.Load() {
		return ErrClosed
	}

	trimmed := bytes.TrimRight(message, "\r\n")
	if len(trimmed) == 0 {
		return nil
	}

	buf := make([]byte, len(trimmed)+1)
	copy(buf, trimmed)
	buf[len(trimmed)] = '\n'

	if _, err := t.writer.Write(buf); err != nil {
		return err
	}

	type flusher interface {
		Flush() error
	}
	if f, ok := t.writer.(flusher); ok {
		return f.Flush()
	}

	return nil
}

// Receive reads the next non-empty newline-delimited message frame.
func (t *NDJSONTransport) Receive(ctx context.Context) ([]byte, error) {
	if t.closed.Load() {
		return nil, ErrClosed
	}

	t.readMu.Lock()
	defer t.readMu.Unlock()

	for {
		if t.closed.Load() {
			return nil, ErrClosed
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		line, err := t.readLine()
		if err != nil {
			if t.closed.Load() {
				return nil, ErrClosed
			}
			return nil, err
		}

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue // skip empty lines
		}

		return trimmed, nil
	}
}

func (t *NDJSONTransport) readLine() ([]byte, error) {
	var line []byte
	for {
		chunk, isPrefix, err := t.reader.ReadLine()
		if err != nil {
			return nil, err
		}

		if len(line)+len(chunk) > t.maxBufferLimit {
			return nil, ErrBufferLimitExceeded
		}

		line = append(line, chunk...)
		if !isPrefix {
			break
		}
	}
	return line, nil
}

// Close closes the transport and any underlying closer.
func (t *NDJSONTransport) Close() error {
	t.closed.Store(true)
	var err error
	t.closeOnce.Do(func() {
		if t.closer != nil {
			err = t.closer.Close()
		}
	})
	return err
}
