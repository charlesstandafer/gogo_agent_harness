package task

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
)

// ErrSenderClosed is returned when attempting to send on a closed MessageSender.
var ErrSenderClosed = errors.New("message sender is closed")

type pendingSend struct {
	payload []byte
	reply   chan error
}

type flusher interface {
	Flush() error
}

// MessageSender implements a thread-safe, serialized message writer using
// the Go "Channels of Channels" pattern to prevent lock contention and wire corruption.
type MessageSender struct {
	writer    io.Writer
	queue     chan pendingSend
	done      chan struct{}
	closed    atomic.Bool
	closeOnce sync.Once
}

// NewMessageSender starts a MessageSender supervised by supervisor.
func NewMessageSender(w io.Writer, supervisor *TaskSupervisor, bufferSize ...int) (*MessageSender, error) {
	buf := 128
	if len(bufferSize) > 0 && bufferSize[0] > 0 {
		buf = bufferSize[0]
	}

	s := &MessageSender{
		writer: w,
		queue:  make(chan pendingSend, buf),
		done:   make(chan struct{}),
	}

	_, err := supervisor.Go(s.runLoop)
	if err != nil {
		return nil, err
	}

	return s, nil
}

func (s *MessageSender) runLoop(ctx context.Context) error {
	defer close(s.done)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-s.queue:
			if !ok {
				return nil
			}

			_, writeErr := s.writer.Write(item.payload)
			if writeErr == nil {
				if f, ok := s.writer.(flusher); ok {
					writeErr = f.Flush()
				}
			}

			item.reply <- writeErr
			close(item.reply)
		}
	}
}

// Send enqueues payload and blocks until it is written or ctx is cancelled.
func (s *MessageSender) Send(ctx context.Context, payload []byte) error {
	if s.closed.Load() {
		return ErrSenderClosed
	}

	reply := make(chan error, 1)
	item := pendingSend{
		payload: payload,
		reply:   reply,
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return ErrSenderClosed
	case s.queue <- item:
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return ErrSenderClosed
	case err := <-reply:
		return err
	}
}

// Close closes the queue and waits for remaining pending writes to drain.
func (s *MessageSender) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.queue)
	})
	<-s.done
	return nil
}
