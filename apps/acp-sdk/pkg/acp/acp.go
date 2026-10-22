package acp

import (
	"context"
	"io"
	"os"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/connection"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// DefaultStdioBufferLimitBytes matches the 50MB buffer limit used by ACP Python.
const DefaultStdioBufferLimitBytes = transport.DefaultMaxBufferSize

// Option configures RunAgent or ConnectToAgent.
type Option func(*runOptions)

type runOptions struct {
	connOpts []connection.ConnectionOption
}

// WithConnectionObserver adds a stream observer to the underlying connection.
func WithConnectionObserver(obs connection.StreamObserver) Option {
	return func(o *runOptions) {
		o.connOpts = append(o.connOpts, connection.WithObserver(obs))
	}
}

// RunAgent connects an Agent implementation to an input/output stream (defaults to os.Stdin/os.Stdout if nil)
// and blocks until the connection is closed or ctx is cancelled.
func RunAgent(ctx context.Context, agent Agent, in io.Reader, out io.Writer, opts ...Option) error {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}

	ro := &runOptions{}
	for _, opt := range opts {
		opt(ro)
	}

	tr := transport.NewNDJSONTransport(in, out, transport.WithMaxBufferSize(DefaultStdioBufferLimitBytes))
	conn := NewAgentSideConnection(agent, tr, ro.connOpts...)

	select {
	case <-ctx.Done():
		_ = conn.Close()
		return ctx.Err()
	case <-conn.Done():
		return nil
	}
}

// ConnectToAgent creates a ClientSideConnection connected to an ACP Agent via an input/output stream.
func ConnectToAgent(client Client, in io.Reader, out io.Writer, opts ...Option) *ClientSideConnection {
	ro := &runOptions{}
	for _, opt := range opts {
		opt(ro)
	}

	tr := transport.NewNDJSONTransport(in, out, transport.WithMaxBufferSize(DefaultStdioBufferLimitBytes))
	return NewClientSideConnection(client, tr, ro.connOpts...)
}

// ConnectToAgentWithTransport creates a ClientSideConnection using an explicit Transport.
func ConnectToAgentWithTransport(client Client, tr transport.Transport, opts ...Option) *ClientSideConnection {
	ro := &runOptions{}
	for _, opt := range opts {
		opt(ro)
	}
	return NewClientSideConnection(client, tr, ro.connOpts...)
}
