package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/transport"
)

// ExampleClient is an ACP v2 client implementation that renders streaming
// agent messages, thoughts, tool calls, and elicitation requests to the console.
type ExampleClient struct {
	acp.UnimplementedClient
	out io.Writer
}

var _ acp.Client = (*ExampleClient)(nil)

// NewExampleClient creates a new ExampleClient writing to out (defaults to os.Stdout).
func NewExampleClient(out io.Writer) *ExampleClient {
	if out == nil {
		out = os.Stdout
	}
	return &ExampleClient{out: out}
}

// SessionUpdate formats and displays streaming session updates received from the agent.
func (c *ExampleClient) SessionUpdate(ctx context.Context, notif schema.UpdateSessionNotification) error {
	switch u := notif.Update.Update.(type) {
	case schema.AgentMessageChunk:
		fmt.Fprintf(c.out, "| Agent: %s\n", contentBlockToText(u.Content.Block))
	case *schema.AgentMessageChunk:
		fmt.Fprintf(c.out, "| Agent: %s\n", contentBlockToText(u.Content.Block))
	case schema.AgentMessageUpdate:
		for _, block := range u.Content {
			fmt.Fprintf(c.out, "| Agent: %s\n", contentBlockToText(block.Block))
		}
	case *schema.AgentMessageUpdate:
		for _, block := range u.Content {
			fmt.Fprintf(c.out, "| Agent: %s\n", contentBlockToText(block.Block))
		}
	case schema.AgentThoughtChunk:
		fmt.Fprintf(c.out, "| Thought: %s\n", contentBlockToText(u.Content.Block))
	case *schema.AgentThoughtChunk:
		fmt.Fprintf(c.out, "| Thought: %s\n", contentBlockToText(u.Content.Block))
	case schema.AgentThoughtUpdate:
		for _, block := range u.Content {
			fmt.Fprintf(c.out, "| Thought: %s\n", contentBlockToText(block.Block))
		}
	case *schema.AgentThoughtUpdate:
		for _, block := range u.Content {
			fmt.Fprintf(c.out, "| Thought: %s\n", contentBlockToText(block.Block))
		}
	case schema.ToolCallStart:
		fmt.Fprintf(c.out, "| Tool Call [%s]: %s\n", u.ToolCallID, u.Title)
	case *schema.ToolCallStart:
		fmt.Fprintf(c.out, "| Tool Call [%s]: %s\n", u.ToolCallID, u.Title)
	case schema.ToolCallProgress:
		c.renderToolCallProgress(u)
	case *schema.ToolCallProgress:
		c.renderToolCallProgress(*u)
	case schema.ToolCallContentChunkUpdate:
		if text := toolCallContentToText(u.Content.Content); text != "" {
			fmt.Fprintf(c.out, "| Tool Output [%s]: %s\n", u.ToolCallID, text)
		}
	case *schema.ToolCallContentChunkUpdate:
		if text := toolCallContentToText(u.Content.Content); text != "" {
			fmt.Fprintf(c.out, "| Tool Output [%s]: %s\n", u.ToolCallID, text)
		}
	case schema.SessionNotice:
		fmt.Fprintf(c.out, "| Notice [%s]: %s - %s\n", u.Severity, u.Title, u.Description)
	case *schema.SessionNotice:
		fmt.Fprintf(c.out, "| Notice [%s]: %s - %s\n", u.Severity, u.Title, u.Description)
	}
	return nil
}

func (c *ExampleClient) renderToolCallProgress(u schema.ToolCallProgress) {
	name := u.Title
	if name == "" {
		name = u.Name
	}
	if u.Status != "" {
		fmt.Fprintf(c.out, "| Tool Call [%s] %s: status=%s\n", u.ToolCallID, name, u.Status)
	} else if name != "" {
		fmt.Fprintf(c.out, "| Tool Call [%s]: %s\n", u.ToolCallID, name)
	}
	for _, cnt := range u.Content {
		if text := toolCallContentToText(cnt.Content); text != "" {
			fmt.Fprintf(c.out, "| Tool Output [%s]: %s\n", u.ToolCallID, text)
		}
	}
}

// CreateElicitation handles agent requests for user input, declining by default.
func (c *ExampleClient) CreateElicitation(ctx context.Context, req schema.CreateElicitationRequest) (*schema.CreateElicitationResponse, error) {
	fmt.Fprintf(c.out, "| Agent requested input: %s (%s)\n", req.Message, req.Mode)
	return &schema.CreateElicitationResponse{
		Action: schema.ElicitationActionDecline,
	}, nil
}

// CompleteElicitation handles notification that an elicitation has finished.
func (c *ExampleClient) CompleteElicitation(ctx context.Context, notif schema.CompleteElicitationNotification) error {
	fmt.Fprintf(c.out, "| Agent completed elicitation: %s\n", notif.ElicitationID)
	return nil
}

func contentBlockToText(block schema.ContentBlock) string {
	if block == nil {
		return ""
	}
	switch b := block.(type) {
	case schema.TextContentBlock:
		return b.Text
	case *schema.TextContentBlock:
		return b.Text
	case schema.ImageContentBlock, *schema.ImageContentBlock:
		return "<image>"
	case schema.AudioContentBlock, *schema.AudioContentBlock:
		return "<audio>"
	case schema.ResourceLinkContentBlock:
		if b.URI != "" {
			return b.URI
		}
		return "<resource>"
	case *schema.ResourceLinkContentBlock:
		if b.URI != "" {
			return b.URI
		}
		return "<resource>"
	case schema.EmbeddedResourceContentBlock, *schema.EmbeddedResourceContentBlock:
		return "<resource>"
	default:
		return "<content>"
	}
}

func toolCallContentToText(tc schema.ToolCallContent) string {
	if tc == nil {
		return ""
	}
	switch c := tc.(type) {
	case schema.ContentToolCallContent:
		return contentBlockToText(c.Content.Block)
	case *schema.ContentToolCallContent:
		return contentBlockToText(c.Content.Block)
	case schema.FileEditToolCallContent:
		return fmt.Sprintf("diff on %s", c.Path)
	case *schema.FileEditToolCallContent:
		return fmt.Sprintf("diff on %s", c.Path)
	case schema.TerminalToolCallContent:
		return fmt.Sprintf("terminal %s", c.TerminalID)
	case *schema.TerminalToolCallContent:
		return fmt.Sprintf("terminal %s", c.TerminalID)
	default:
		return fmt.Sprintf("%v", tc)
	}
}

func resolveAgentCommand(program string, args []string) (string, []string, []transport.ProcessOption) {
	spawnProgram := program
	spawnArgs := args
	var opts []transport.ProcessOption

	fi, err := os.Stat(program)
	isPythonScript := strings.HasSuffix(program, ".py") || (err == nil && !fi.IsDir() && fi.Mode().Perm()&0111 == 0)

	if isPythonScript {
		pythonBin := "python3"
		if p, err := exec.LookPath("python3"); err == nil {
			pythonBin = p
		} else if p, err := exec.LookPath("python"); err == nil {
			pythonBin = p
		}
		spawnProgram = pythonBin
		spawnArgs = append([]string{program}, args...)

		if pyPath := findPythonSDKPath(program); pyPath != "" {
			existing := os.Getenv("PYTHONPATH")
			newPath := pyPath
			if existing != "" {
				newPath = pyPath + ":" + existing
			}
			opts = append(opts, transport.WithEnv([]string{"PYTHONPATH=" + newPath}))
		}
	}

	opts = append(opts, transport.WithStderr(os.Stderr))
	return spawnProgram, spawnArgs, opts
}

func findPythonSDKPath(program string) string {
	// Search upwards from program path
	if absProg, err := filepath.Abs(program); err == nil {
		dir := filepath.Dir(absProg)
		for i := 0; i < 5; i++ {
			candidate := filepath.Join(dir, "python-sdk", "src")
			if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	// Search upwards from current directory
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for i := 0; i < 5; i++ {
			candidate := filepath.Join(dir, "python-sdk", "src")
			if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

func runInteractiveLoop(ctx context.Context, conn *acp.ClientSideConnection, sessionID string, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		fmt.Fprint(out, "> ")
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}
			return nil
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		req := schema.PromptRequest{
			SessionID: sessionID,
			Prompt: []schema.AnyContentBlock{
				{
					Block: schema.TextContentBlock{
						Type: "text",
						Text: line,
					},
				},
			},
		}

		if _, err := conn.Prompt(ctx, req); err != nil {
			slog.Error("Prompt failed", "err", err)
		}
	}
}

// RunClient spawns the target agent program, connects via ACP v2, initializes the session,
// and starts the interactive read-eval loop.
func RunClient(ctx context.Context, program string, args []string, in io.Reader, out io.Writer) error {
	spawnProgram, spawnArgs, procOpts := resolveAgentCommand(program, args)

	procTransport, err := transport.SpawnProcess(ctx, spawnProgram, spawnArgs, procOpts...)
	if err != nil {
		return fmt.Errorf("spawn agent process: %w", err)
	}
	defer func() {
		_ = procTransport.Close()
	}()

	clientImpl := NewExampleClient(out)
	conn := acp.ConnectToAgentWithTransport(clientImpl, procTransport)
	defer func() {
		_ = conn.Close()
	}()

	initResp, err := conn.Initialize(ctx, schema.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersion,
		Info: schema.Implementation{
			Name:    "example-client",
			Title:   "Example Client",
			Version: acp.Version,
		},
		Capabilities: &schema.ClientCapabilities{},
	})
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}
	slog.Info("Connected to agent", "name", initResp.Info.Name, "version", initResp.Info.Version, "protocol_version", initResp.ProtocolVersion)

	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	session, err := conn.NewSession(ctx, schema.NewSessionRequest{
		Cwd: cwd,
	})
	if err != nil {
		return fmt.Errorf("create session failed: %w", err)
	}
	slog.Info("Session created", "session_id", session.SessionID)

	return runInteractiveLoop(ctx, conn, session.SessionID, in, out)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s AGENT_PROGRAM [ARGS...]\n", os.Args[0])
		os.Exit(2)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	program := os.Args[1]
	args := os.Args[2:]

	if err := RunClient(ctx, program, args, os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("Client encountered an error", "err", err)
		os.Exit(1)
	}
}
