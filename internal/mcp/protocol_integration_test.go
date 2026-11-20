package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerRunStreamProtocolAndTextFallback(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectRunClient(t, server)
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
