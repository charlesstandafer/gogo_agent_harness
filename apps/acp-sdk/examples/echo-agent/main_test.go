package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

func TestEchoAgentStdioNDJSON(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()
	defer inReader.Close()
	defer outReader.Close()

	done := make(chan error, 1)
	go func() {
		done <- run(ctx, inReader, outWriter)
	}()

	scanner := bufio.NewScanner(outReader)
	readLine := func() map[string]any {
		t.Helper()
		if !scanner.Scan() {
			t.Fatalf("failed to read JSON-RPC line from stdout: %v", scanner.Err())
		}
		var msg map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			t.Fatalf("unmarshal stdout JSON-RPC line: %v", err)
		}
		return msg
	}

	writeLine := func(line string) {
		t.Helper()
		if _, err := io.WriteString(inWriter, line+"\n"); err != nil {
			t.Fatalf("write JSON-RPC line to stdin: %v", err)
		}
	}

	// 1. Send initialize request
	writeLine(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":2,"info":{"name":"test-client","version":"1.0.0"}}}`)
	initMsg := readLine()
	resMap, ok := initMsg["result"].(map[string]any)
	if !ok {
		t.Fatalf("expected initialize result object, got: %#v", initMsg)
	}
	if int(resMap["protocolVersion"].(float64)) != acp.ProtocolVersion {
		t.Errorf("expected protocolVersion %d, got %v", acp.ProtocolVersion, resMap["protocolVersion"])
	}
	infoMap := resMap["info"].(map[string]any)
	if infoMap["name"] != "go-echo-agent" {
		t.Errorf("expected agent info name 'go-echo-agent', got %v", infoMap["name"])
	}

	// 2. Send session/new request
	writeLine(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/workspace"}}`)
	sessMsg := readLine()
	sessRes := sessMsg["result"].(map[string]any)
	sessionID, _ := sessRes["sessionId"].(string)
	if !strings.HasPrefix(sessionID, "sess-") {
		t.Fatalf("expected sessionId prefix 'sess-', got %q", sessionID)
	}

	// 3. Send session/prompt request
	writeLine(`{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"` + sessionID + `","prompt":[{"type":"text","text":"Hello Echo"}]}}`)

	// Collect the 4 session/update notifications + 1 prompt response
	var updates []string
	var promptMessageID string
	for i := 0; i < 5; i++ {
		msg := readLine()
		if msg["method"] == schema.MethodSessionUpdate {
			params := msg["params"].(map[string]any)
			update := params["update"].(map[string]any)
			kind, _ := update["sessionUpdate"].(string)
			updates = append(updates, kind)
		} else if msg["id"] != nil {
			res := msg["result"].(map[string]any)
			promptMessageID, _ = res["messageId"].(string)
		}
	}

	if !strings.HasPrefix(promptMessageID, "msg-") {
		t.Errorf("expected prompt response messageId with 'msg-' prefix, got %q", promptMessageID)
	}

	expectedUpdates := []string{
		"state_update",
		"user_message",
		"agent_message_chunk",
		"state_update",
	}
	if len(updates) != len(expectedUpdates) {
		t.Fatalf("expected updates %v, got %v", expectedUpdates, updates)
	}
	for i, want := range expectedUpdates {
		if updates[i] != want {
			t.Errorf("update[%d]: want %q, got %q", i, want, updates[i])
		}
	}

	_ = inWriter.Close()
	_ = outWriter.Close()
	cancel()
	<-done
}

func TestEchoAgentBatchStdinPipe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	inputLines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":2,"info":{"name":"batch-client","version":"1.0.0"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/workspace"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"session/prompt","params":{"sessionId":"sess-batch","prompt":[{"type":"text","text":"Batch Hello"}]}}`,
	}, "\n") + "\n"

	var stdout bytes.Buffer
	if err := run(ctx, strings.NewReader(inputLines), &stdout); err != nil {
		t.Fatalf("run failed on batch stdin: %v", err)
	}

	rawLines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(rawLines) != 7 {
		t.Fatalf("expected 7 JSON-RPC output lines (init resp + session/new resp + 4 updates + prompt resp), got %d:\n%s", len(rawLines), stdout.String())
	}
}

