package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/acp"
	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"
)

// MCPProxyRequest is the NDJSON request sent by `noharness mcp` over the
// session's private Unix-domain socket.
type MCPProxyRequest struct {
	Op     string         `json:"op"` // "list" or "call"
	Server string         `json:"server,omitempty"`
	Method string         `json:"method,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// MCPProxyResponse is the NDJSON response returned over the Unix socket.
type MCPProxyResponse struct {
	Servers []string `json:"servers,omitempty"`
	Result  any      `json:"result,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type stdioMCPClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	mu     sync.Mutex
	nextID atomic.Int64
}

func startStdioMCPClient(srv schema.McpServerStdio) (*stdioMCPClient, error) {
	//nolint:gosec // intentional launch of client-configured MCP stdio server
	cmd := exec.Command(srv.Command, srv.Args...)
	env := os.Environ()
	for _, kv := range srv.Env {
		env = append(env, kv.Name+"="+kv.Value)
	}
	cmd.Env = env

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp stdio stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("mcp stdio stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("start mcp stdio %q: %w", srv.Name, err)
	}

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	c := &stdioMCPClient{
		cmd:    cmd,
		stdin:  stdin,
		stdout: sc,
	}

	// Standard MCP initialize handshake.
	if _, err := c.call("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "noharness-mcp-proxy", "version": "0.1.0"},
	}); err != nil {
		_ = c.close()
		return nil, fmt.Errorf("mcp stdio initialize %q: %w", srv.Name, err)
	}
	_ = c.notify("notifications/initialized", map[string]any{})
	return c, nil
}

func (c *stdioMCPClient) notify(method string, params map[string]any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return err
	}
	_, err = c.stdin.Write(append(raw, '\n'))
	return err
}

func (c *stdioMCPClient) call(method string, params map[string]any) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	id := c.nextID.Add(1)
	if params == nil {
		params = map[string]any{}
	}
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	if _, err := c.stdin.Write(append(raw, '\n')); err != nil {
		return nil, fmt.Errorf("write mcp stdio request: %w", err)
	}

	for c.stdout.Scan() {
		line := c.stdout.Bytes()
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Result any             `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}
		if len(msg.ID) == 0 || string(msg.ID) == "null" {
			// Async server notification; keep reading for our response ID.
			continue
		}
		var gotID int64
		if err := json.Unmarshal(msg.ID, &gotID); err != nil || gotID != id {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("mcp error (%d): %s", msg.Error.Code, msg.Error.Message)
		}
		return msg.Result, nil
	}
	if err := c.stdout.Err(); err != nil {
		return nil, fmt.Errorf("read mcp stdio response: %w", err)
	}
	return nil, errors.New("mcp stdio server closed before responding")
}

func (c *stdioMCPClient) close() error {
	_ = c.stdin.Close()
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	return c.cmd.Wait()
}

// MCPProxy exposes ACP client-supplied MCP servers (both ACP-tunneled and stdio)
// over a private, session-scoped Unix-domain socket so the model can call them
// on demand via bash without adding MCP tools to the LLM's tool schema.
type MCPProxy struct {
	sockPath     string
	conn         *acp.AgentSideConnection
	acpServers   map[string]schema.AcpMcpServer
	stdioServers map[string]schema.McpServerStdio
	listener     net.Listener

	mu           sync.Mutex
	connections  map[string]string          // serverName -> ACP connectionID
	stdioClients map[string]*stdioMCPClient // serverName -> running stdio client
	closed       bool
	wg           sync.WaitGroup
}

// NewMCPProxy binds a private Unix-domain socket at sockPath and starts
// serving MCP proxy requests for ACP-tunneled and/or stdio MCP servers.
func NewMCPProxy(sockPath string, conn *acp.AgentSideConnection, servers []schema.AnyMcpServer) (*MCPProxy, error) {
	acpMap := make(map[string]schema.AcpMcpServer)
	stdioMap := make(map[string]schema.McpServerStdio)
	for _, s := range servers {
		if s.ACP != nil && s.ACP.Name != "" {
			if conn == nil {
				return nil, errors.New("agent connection required for ACP-tunneled MCP servers")
			}
			acpMap[s.ACP.Name] = *s.ACP
		}
		if s.Stdio != nil && s.Stdio.Name != "" {
			stdioMap[s.Stdio.Name] = *s.Stdio
		}
	}
	if len(acpMap) == 0 && len(stdioMap) == 0 {
		return nil, errors.New("no supported MCP servers provided")
	}

	if err := os.MkdirAll(filepath.Dir(sockPath), 0o700); err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}
	_ = os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("listen unix socket %s: %w", sockPath, err)
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return nil, fmt.Errorf("chmod unix socket: %w", err)
	}

	p := &MCPProxy{
		sockPath:     sockPath,
		conn:         conn,
		acpServers:   acpMap,
		stdioServers: stdioMap,
		listener:     ln,
		connections:  make(map[string]string),
		stdioClients: make(map[string]*stdioMCPClient),
	}
	p.wg.Add(1)
	go p.acceptLoop()
	return p, nil
}

// SocketPath returns the path to the private Unix socket.
func (p *MCPProxy) SocketPath() string { return p.sockPath }

// Close stops the proxy, disconnects active ACP MCP connections, kills spawned
// stdio MCP servers, and removes the socket.
func (p *MCPProxy) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	conns := make(map[string]string, len(p.connections))
	for k, v := range p.connections {
		conns[k] = v
	}
	p.connections = map[string]string{}

	stdios := make([]*stdioMCPClient, 0, len(p.stdioClients))
	for _, sc := range p.stdioClients {
		stdios = append(stdios, sc)
	}
	p.stdioClients = map[string]*stdioMCPClient{}
	p.mu.Unlock()

	err := p.listener.Close()
	p.wg.Wait()
	_ = os.Remove(p.sockPath)

	for _, sc := range stdios {
		_ = sc.close()
	}
	if p.conn != nil {
		for _, connID := range conns {
			_, _ = p.conn.DisconnectMcp(context.Background(), schema.DisconnectMcpRequest{
				ConnectionID: connID,
			})
		}
	}
	return err
}

func (p *MCPProxy) acceptLoop() {
	defer p.wg.Done()
	for {
		c, err := p.listener.Accept()
		if err != nil {
			return
		}
		p.wg.Add(1)
		go func(nc net.Conn) {
			defer p.wg.Done()
			defer func() { _ = nc.Close() }()
			p.handleConn(nc)
		}(c)
	}
}

func (p *MCPProxy) handleConn(nc net.Conn) {
	sc := bufio.NewScanner(nc)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(nc)
	for sc.Scan() {
		var req MCPProxyRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(MCPProxyResponse{Error: fmt.Sprintf("invalid request: %v", err)})
			continue
		}
		resp := p.dispatch(context.Background(), req)
		_ = enc.Encode(resp)
	}
}

func (p *MCPProxy) dispatch(ctx context.Context, req MCPProxyRequest) MCPProxyResponse {
	switch req.Op {
	case "list":
		names := make([]string, 0, len(p.acpServers)+len(p.stdioServers))
		for name := range p.acpServers {
			names = append(names, name)
		}
		for name := range p.stdioServers {
			names = append(names, name)
		}
		sort.Strings(names)
		return MCPProxyResponse{Servers: names}
	case "call":
		if _, isStdio := p.stdioServers[req.Server]; isStdio {
			sc, err := p.ensureStdioClient(req.Server)
			if err != nil {
				return MCPProxyResponse{Error: err.Error()}
			}
			res, err := sc.call(req.Method, req.Params)
			if err != nil {
				return MCPProxyResponse{Error: err.Error()}
			}
			return MCPProxyResponse{Result: res}
		}
		connID, err := p.ensureACPConnected(ctx, req.Server)
		if err != nil {
			return MCPProxyResponse{Error: err.Error()}
		}
		res, err := p.conn.McpMessage(ctx, schema.MessageMcpRequest{
			ConnectionID: connID,
			Method:       req.Method,
			Params:       req.Params,
		})
		if err != nil {
			return MCPProxyResponse{Error: err.Error()}
		}
		return MCPProxyResponse{Result: res}
	default:
		return MCPProxyResponse{Error: fmt.Sprintf("unknown op %q", req.Op)}
	}
}

func (p *MCPProxy) ensureStdioClient(serverName string) (*stdioMCPClient, error) {
	srv, ok := p.stdioServers[serverName]
	if !ok {
		return nil, fmt.Errorf("unknown stdio mcp server %q", serverName)
	}
	p.mu.Lock()
	if sc, exists := p.stdioClients[serverName]; exists {
		p.mu.Unlock()
		return sc, nil
	}
	p.mu.Unlock()

	sc, err := startStdioMCPClient(srv)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.stdioClients[serverName] = sc
	p.mu.Unlock()
	return sc, nil
}

func (p *MCPProxy) ensureACPConnected(ctx context.Context, serverName string) (string, error) {
	srv, ok := p.acpServers[serverName]
	if !ok {
		return "", fmt.Errorf("unknown mcp server %q", serverName)
	}
	p.mu.Lock()
	if id, exists := p.connections[serverName]; exists {
		p.mu.Unlock()
		return id, nil
	}
	p.mu.Unlock()

	resp, err := p.conn.ConnectMcp(ctx, schema.ConnectMcpRequest{ServerID: srv.ServerID})
	if err != nil {
		return "", fmt.Errorf("connect mcp %q: %w", serverName, err)
	}
	p.mu.Lock()
	p.connections[serverName] = resp.ConnectionID
	p.mu.Unlock()
	return resp.ConnectionID, nil
}

// CallMCPUnixSocket sends a single MCPProxyRequest to a session's Unix socket.
// Used by `noharness mcp` when invoked from inside the model's bash tool.
func CallMCPUnixSocket(sockPath string, req MCPProxyRequest) (*MCPProxyResponse, error) {
	c, err := net.Dial("unix", sockPath)
	if err != nil {
		return nil, fmt.Errorf("dial mcp socket %s: %w", sockPath, err)
	}
	defer func() { _ = c.Close() }()

	if err := json.NewEncoder(c).Encode(req); err != nil {
		return nil, fmt.Errorf("send mcp request: %w", err)
	}
	var resp MCPProxyResponse
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		return nil, fmt.Errorf("decode mcp response: %w", err)
	}
	return &resp, nil
}
