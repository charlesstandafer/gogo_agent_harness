package transport_test

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

func TestNDJSONTransport(t *testing.T) {
	t.Run("SendAndReceive", func(t *testing.T) {
		buf := &bytes.Buffer{}
		tr := transport.NewNDJSONTransport(buf, buf)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		msg := []byte(`{"jsonrpc":"2.0","method":"test"}`)
		if err := tr.Send(ctx, msg); err != nil {
			t.Fatalf("send: %v", err)
		}

		received, err := tr.Receive(ctx)
		if err != nil {
			t.Fatalf("receive: %v", err)
		}

		if !bytes.Equal(received, msg) {
			t.Fatalf("expected %s, got %s", msg, received)
		}
	})

	t.Run("BufferLimitExceeded", func(t *testing.T) {
		largeMsg := bytes.Repeat([]byte("a"), 200)
		largeMsg = append(largeMsg, '\n')
		tr := transport.NewNDJSONTransport(bytes.NewReader(largeMsg), io.Discard, transport.WithMaxBufferLimit(100))

		ctx := context.Background()
		_, err := tr.Receive(ctx)
		if err != transport.ErrBufferLimitExceeded {
			t.Fatalf("expected ErrBufferLimitExceeded, got %v", err)
		}
	})
}

func TestMemoryTransport(t *testing.T) {
	t.Run("Bidirectional", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair()
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		m1 := []byte(`{"msg":"from t1"}`)
		m2 := []byte(`{"msg":"from t2"}`)

		if err := t1.Send(ctx, m1); err != nil {
			t.Fatalf("t1.Send: %v", err)
		}
		if err := t2.Send(ctx, m2); err != nil {
			t.Fatalf("t2.Send: %v", err)
		}

		r2, err := t2.Receive(ctx)
		if err != nil {
			t.Fatalf("t2.Receive: %v", err)
		}
		if !bytes.Equal(r2, m1) {
			t.Fatalf("expected %s, got %s", m1, r2)
		}

		r1, err := t1.Receive(ctx)
		if err != nil {
			t.Fatalf("t1.Receive: %v", err)
		}
		if !bytes.Equal(r1, m2) {
			t.Fatalf("expected %s, got %s", m2, r1)
		}
	})

	t.Run("ConcurrentStress", func(t *testing.T) {
		t1, t2 := transport.NewMemoryTransportPair(100)
		defer func() {
			_ = t1.Close()
			_ = t2.Close()
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		const count = 50
		var wg sync.WaitGroup
		wg.Add(2)

		go func() {
			defer wg.Done()
			for i := 0; i < count; i++ {
				if err := t1.Send(ctx, []byte(`ping`)); err != nil {
					return
				}
			}
		}()

		go func() {
			defer wg.Done()
			for i := 0; i < count; i++ {
				rec, err := t2.Receive(ctx)
				if err != nil || string(rec) != "ping" {
					return
				}
			}
		}()

		wg.Wait()
	})
}
