package provider

import (
	"context"
	"errors"
	"sync"
)

// ScriptedTurn is one canned step executed by FakeProvider.
type ScriptedTurn struct {
	Deltas   []Delta
	Response *Response
	Err      error
	Hook     func(ctx context.Context, req Request) (*Response, error)
}

// FakeProvider is a deterministic, thread-safe Provider for offline unit and
// end-to-end tests.
type FakeProvider struct {
	mu       sync.Mutex
	turns    []ScriptedTurn
	requests []Request
}

var _ Provider = (*FakeProvider)(nil)

// NewFakeProvider creates a FakeProvider with the given sequence of turns.
func NewFakeProvider(turns ...ScriptedTurn) *FakeProvider {
	cp := make([]ScriptedTurn, len(turns))
	copy(cp, turns)
	return &FakeProvider{turns: cp}
}

// Requests returns a copy of all Requests observed by this FakeProvider.
func (f *FakeProvider) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Request, len(f.requests))
	copy(out, f.requests)
	return out
}

// Generate replays the next scripted turn.
func (f *FakeProvider) Generate(ctx context.Context, req Request, onDelta func(Delta)) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	f.mu.Lock()
	f.requests = append(f.requests, req)
	if len(f.turns) == 0 {
		f.mu.Unlock()
		return nil, errors.New("fake provider exhausted")
	}
	turn := f.turns[0]
	f.turns = f.turns[1:]
	f.mu.Unlock()

	for _, d := range turn.Deltas {
		if onDelta != nil {
			onDelta(d)
		}
	}
	if turn.Hook != nil {
		return turn.Hook(ctx, req)
	}
	if turn.Err != nil {
		return nil, turn.Err
	}
	if turn.Response == nil {
		return &Response{}, nil
	}
	return turn.Response, nil
}
