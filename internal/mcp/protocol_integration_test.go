package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerRunStreamProtocolAndTextFallback(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectRunClient(t, server)
	negotiated := session.InitializeResult()
	if negotiated == nil || negotiated.ProtocolVersion == "" {
		t.Fatalf("MCP initialize did not negotiate a protocol version: %+v", negotiated)
	}
	if negotiated.Capabilities == nil || negotiated.Capabilities.Tools == nil {
		t.Fatalf("MCP initialize did not advertise tool capability: %+v", negotiated.Capabilities)
	}
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools over stream: %v", err)
	}
	foundListTasks := false
	for _, tool := range tools.Tools {
		if tool.Name == "list_tasks" && tool.InputSchema != nil {
			foundListTasks = true
			break
		}
	}
	if !foundListTasks {
		t.Fatal("stream tool discovery did not advertise list_tasks with an input schema")
	}
	if _, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "not_a_tool", Arguments: map[string]any{}}); err == nil {
		t.Fatal("unknown tool did not return a protocol error")
	}
	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "search", Arguments: map[string]any{"query": "missing", "kind": "bad"}})
	if err != nil || !result.IsError || !json.Valid([]byte(toolText(t, result))) {
		t.Fatalf("validation error fallback = %+v, %v", result, err)
	}
	result, err = session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	if err != nil || result.IsError || !json.Valid([]byte(toolText(t, result))) {
		t.Fatalf("success fallback = %+v, %v", result, err)
	}
}

// connectRunClient exercises the server through Run and newline-delimited JSON
// over a stream, rather than calling Server.Connect through the in-memory
// transport used by most handler tests.
func connectRunClient(t *testing.T, server *Server) *mcpgo.ClientSession {
	t.Helper()

	serverConn, clientConn := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- server.Run(ctx, &mcpgo.IOTransport{Reader: serverConn, Writer: serverConn})
	}()

	client := mcpgo.NewClient(&mcpgo.Implementation{Name: "stream-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcpgo.IOTransport{Reader: clientConn, Writer: clientConn}, nil)
	if err != nil {
		cancel()
		_ = serverConn.Close()
		_ = clientConn.Close()
		t.Fatalf("connect stream client: %v", err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
		_ = clientConn.Close()
		_ = serverConn.Close()
		select {
		case <-runDone:
		case <-time.After(2 * time.Second):
			t.Error("server Run did not stop after stream shutdown")
		}
	})
	return session
}

func TestServerRunStreamHandlesConcurrentToolRequests(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectRunClient(t, server)

	const requests = 24
	var wg sync.WaitGroup
	errs := make(chan error, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
				Name:      "list_tasks",
				Arguments: map[string]any{"limit": 10},
			})
			if err != nil {
				errs <- err
				return
			}
			if result.IsError {
				errs <- errors.New("tool returned an error result")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent CallTool: %v", err)
	}
}

func TestServerRunStreamPropagatesRequestCancellation(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	started := make(chan struct{})
	cancelObserved := make(chan struct{})
	mcpgo.AddTool(server.SDK(), &mcpgo.Tool{Name: "wait_for_cancel"},
		func(ctx context.Context, _ *mcpgo.CallToolRequest, _ map[string]any) (*mcpgo.CallToolResult, any, error) {
			close(started)
			<-ctx.Done()
			close(cancelObserved)
			return nil, nil, ctx.Err()
		})
	session := connectRunClient(t, server)

	callCtx, cancelCall := context.WithCancel(context.Background())
	callDone := make(chan error, 1)
	go func() {
		_, err := session.CallTool(callCtx, &mcpgo.CallToolParams{
			Name:      "wait_for_cancel",
			Arguments: map[string]any{},
		})
		callDone <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not start")
	}
	cancelCall()

	select {
	case <-cancelObserved:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler context was not canceled")
	}
	select {
	case err := <-callDone:
		if err == nil {
			t.Fatal("CallTool returned nil error after cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CallTool did not return after cancellation")
	}
}

func TestServerRunStreamPropagatesRequestDeadline(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	started := make(chan struct{})
	deadlineObserved := make(chan error, 1)
	mcpgo.AddTool(server.SDK(), &mcpgo.Tool{Name: "wait_for_deadline"},
		func(ctx context.Context, _ *mcpgo.CallToolRequest, _ map[string]any) (*mcpgo.CallToolResult, any, error) {
			close(started)
			<-ctx.Done()
			deadlineObserved <- ctx.Err()
			return nil, nil, ctx.Err()
		})
	session := connectRunClient(t, server)

	callCtx, cancelCall := context.WithTimeout(context.Background(), time.Second)
	defer cancelCall()
	callDone := make(chan error, 1)
	go func() {
		_, err := session.CallTool(callCtx, &mcpgo.CallToolParams{Name: "wait_for_deadline", Arguments: map[string]any{}})
		callDone <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("deadline handler did not start")
	}
	select {
	case err := <-deadlineObserved:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("handler context error = %v, want cancellation propagated from the expired request", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request deadline was not propagated to the handler")
	}
	select {
	case err := <-callDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("CallTool error = %v, want deadline exceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CallTool did not return after the request deadline")
	}
}

func TestServerStdioSubprocessSmoke(t *testing.T) {
	isolated := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestMCPStdioSubprocessHelper$")
	cmd.Env = append(os.Environ(),
		"DYAD_MCP_STDIO_SUBPROCESS_HELPER=1",
		"HOME="+filepath.Join(isolated, "home"),
		"XDG_CONFIG_HOME="+filepath.Join(isolated, "xdg"),
		"TMPDIR="+isolated,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("create subprocess stdin: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("create subprocess stdout: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start stdio helper subprocess: %v", err)
	}
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	var session *mcpgo.ClientSession
	t.Cleanup(func() {
		if session != nil {
			_ = session.Close()
		} else {
			_ = stdin.Close()
		}
		select {
		case waitErr := <-waitDone:
			if waitErr != nil {
				t.Errorf("stdio helper process: %v; stderr: %s", waitErr, stderr.String())
			}
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-waitDone
			t.Error("stdio helper process did not exit after client shutdown")
		}
	})

	client := mcpgo.NewClient(&mcpgo.Implementation{Name: "stdio-smoke", Version: "1"}, nil)
	session, err = client.Connect(context.Background(), &mcpgo.IOTransport{Reader: stdout, Writer: stdin}, nil)
	if err != nil {
		t.Fatalf("connect to stdio helper: %v; stderr: %s", err, stderr.String())
	}
	if result := session.InitializeResult(); result == nil || result.ProtocolVersion == "" {
		t.Fatalf("subprocess did not negotiate an MCP protocol version: %+v", result)
	}
	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	if err != nil || result.IsError {
		t.Fatalf("list_tasks over subprocess stdio = %+v, %v; stderr: %s", result, err, stderr.String())
	}
}

// TestMCPStdioSubprocessHelper is selected by TestServerStdioSubprocessSmoke
// in a child copy of the package test binary. The test fixture uses a fresh
// SQLite database under TMPDIR and never opens the user's Dyad ledger.
func TestMCPStdioSubprocessHelper(t *testing.T) {
	if os.Getenv("DYAD_MCP_STDIO_SUBPROCESS_HELPER") != "1" {
		return
	}
	server, _ := newTestServerVersion(t, "2")
	err := server.Run(context.Background(), &mcpgo.IOTransport{Reader: os.Stdin, Writer: os.Stdout})
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// The child exits directly so the Go test runner's PASS text cannot be
	// appended to the MCP stdout stream after the client closes stdin.
	os.Exit(0)
}
