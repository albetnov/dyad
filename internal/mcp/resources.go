package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/albetnov/dyad/internal/cli"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	resourceWorkspace  = "dyad://workspace"
	resourceReady      = "dyad://ready"
	resourceQuestions  = "dyad://questions/open"
	resourceTaskPrefix = "dyad://tasks/"

	jsonMIME = "application/json"
)

// resourceRoot resolves the workspace root for resource reads and watching.
// It defaults to the server working directory, matching the typed tools.
var resourceRoot = func() string {
	root, err := os.Getwd()
	if err != nil {
		return "."
	}
	return root
}

// resourceStore tracks subscriptions and last-known digests, and drives the
// filesystem watcher that emits notifications/resources/updated.
type resourceStore struct {
	server *sdk.Server

	mu           sync.Mutex
	subscribed   map[string]struct{}
	digests      map[string]string
	watcherStop  chan struct{}
	watcherDone  chan struct{}
	watchStarted bool
}

func newResourceStore(server *sdk.Server) *resourceStore {
	return &resourceStore{
		server:     server,
		subscribed: make(map[string]struct{}),
		digests:    make(map[string]string),
	}
}

func knownResourceURI(uri string) bool {
	switch uri {
	case resourceWorkspace, resourceReady, resourceQuestions:
		return true
	}
	if strings.HasPrefix(uri, resourceTaskPrefix) {
		id := strings.TrimPrefix(uri, resourceTaskPrefix)
		return checkID(id, "task_id") == nil && !strings.Contains(id, "/")
	}
	return false
}

func subscribeHandler(store *resourceStore) func(context.Context, *sdk.SubscribeRequest) error {
	return func(_ context.Context, req *sdk.SubscribeRequest) error {
		uri := req.Params.URI
		if !knownResourceURI(uri) {
			if _, err := url.Parse(uri); err != nil {
				return fmt.Errorf("invalid resource URI %q: %w", uri, err)
			}
			return sdk.ResourceNotFoundError(uri)
		}
		store.mu.Lock()
		store.subscribed[uri] = struct{}{}
		store.mu.Unlock()
		store.ensureWatcher()
		return nil
	}
}

func unsubscribeHandler(store *resourceStore) func(context.Context, *sdk.UnsubscribeRequest) error {
	return func(_ context.Context, req *sdk.UnsubscribeRequest) error {
		store.mu.Lock()
		delete(store.subscribed, req.Params.URI)
		store.mu.Unlock()
		return nil
	}
}

func registerResources(server *sdk.Server, store *resourceStore) {
	// Subscribe/unsubscribe handlers are wired at server construction in
	// NewServer (the SDK advertises subscriptions only then); this adds the
	// resource set bound to that store.
	server.AddResource(&sdk.Resource{URI: resourceWorkspace, Name: "workspace", Description: "Workspace identity, validity report, and index state.", MIMEType: jsonMIME},
		func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return readResource(ctx, req.Params.URI)
		})
	server.AddResource(&sdk.Resource{URI: resourceReady, Name: "ready", Description: "Every task with derived readiness from current workspace files.", MIMEType: jsonMIME},
		func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return readResource(ctx, req.Params.URI)
		})
	server.AddResource(&sdk.Resource{URI: resourceQuestions, Name: "questions/open", Description: "Open questions with full text, open first then priority.", MIMEType: jsonMIME},
		func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return readResource(ctx, req.Params.URI)
		})
	server.AddResourceTemplate(&sdk.ResourceTemplate{URITemplate: resourceTaskPrefix + "{id}", Name: "task", Description: "One task document by canonical UUIDv7, with its SHA-256 digest.", MIMEType: "text/markdown"},
		func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return readResource(ctx, req.Params.URI)
		})
}

func readResource(ctx context.Context, uri string) (*sdk.ReadResourceResult, error) {
	root := resourceRoot()
	switch {
	case uri == resourceWorkspace:
		report, err := runCLIJSON[map[string]any](ctx, []string{"validate", "--json", "--", root})
		if err != nil {
			return nil, err
		}
		if state, serr := runCLIJSON[map[string]any](ctx, []string{"index", "status", "--json", root}); serr == nil {
			report["index"] = state
		}
		body, _ := json.Marshal(report)
		return textResult(uri, jsonMIME, string(body)), nil
	case uri == resourceReady:
		body, err := runCLIBytes(ctx, []string{"ready", "--json", "--path=" + root})
		if err != nil {
			return nil, err
		}
		return textResult(uri, jsonMIME, string(body)), nil
	case uri == resourceQuestions:
		body, err := runCLIBytes(ctx, []string{"question", "list", "--json", "--status=open", "--path=" + root})
		if err != nil {
			return nil, err
		}
		return textResult(uri, jsonMIME, string(body)), nil
	case strings.HasPrefix(uri, resourceTaskPrefix):
		id := strings.TrimPrefix(uri, resourceTaskPrefix)
		if strings.Contains(id, "/") || checkID(id, "task_id") != nil {
			return nil, sdk.ResourceNotFoundError(uri)
		}
		path, err := taskPathByID(root, id)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, sdk.ResourceNotFoundError(uri)
			}
			return nil, err
		}
		return textResult(uri, "text/markdown", string(data)), nil
	default:
		return nil, sdk.ResourceNotFoundError(uri)
	}
}

func textResult(uri, mime, text string) *sdk.ReadResourceResult {
	return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{
		URI: uri, MIMEType: mime, Text: text,
	}}}
}

func taskPathByID(root, id string) (string, error) {
	dir := filepath.Join(root, ".dyad", "tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", sdk.ResourceNotFoundError(resourceTaskPrefix + id)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(string(data), "id: "+id) {
			return path, nil
		}
	}
	return "", sdk.ResourceNotFoundError(resourceTaskPrefix + id)
}

func runCLIJSON[T any](ctx context.Context, args []string) (T, error) {
	_, v, err := runTyped[T](ctx, args)
	return v, err
}

func runCLIBytes(ctx context.Context, args []string) ([]byte, error) {
	out, _, err := runCLI(ctx, args)
	return out, err
}

func runCLI(ctx context.Context, args []string) ([]byte, string, error) {
	var out, errOut strings.Builder
	command := cli.NewRootCommand(&out, &errOut)
	command.SetIn(strings.NewReader(""))
	command.SetArgs(args)
	if err := command.ExecuteContext(ctx); err != nil {
		message := strings.TrimSpace(out.String())
		if message == "" {
			message = strings.TrimSpace(errOut.String())
		}
		if message == "" {
			message = err.Error()
		}
		return nil, message, fmt.Errorf("%s", message)
	}
	return []byte(out.String()), "", nil
}

func (s *resourceStore) ensureWatcher() {
	s.mu.Lock()
	if s.watchStarted {
		s.mu.Unlock()
		return
	}
	s.watchStarted = true
	s.watcherStop = make(chan struct{})
	s.watcherDone = make(chan struct{})
	stop := s.watcherStop
	done := s.watcherDone
	s.mu.Unlock()

	go func() {
		defer close(done)
		s.watchLoop(stop)
	}()
}

func (s *resourceStore) stopWatcher() {
	s.mu.Lock()
	if !s.watchStarted {
		s.mu.Unlock()
		return
	}
	close(s.watcherStop)
	done := s.watcherDone
	s.mu.Unlock()
	<-done
	s.mu.Lock()
	s.watchStarted = false
	s.mu.Unlock()
}

// watchLoop polls .dyad/** digests and emits debounced
// notifications/resources/updated for subscribed URIs. Polling is deliberate:
// the repo adds no fsnotify dependency without a recorded reason (see the
// resources task), and the index is already generation-counted on demand.
func (s *resourceStore) watchLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s.pollOnce()
		}
	}
}

func (s *resourceStore) pollOnce() {
	root := resourceRoot()
	changed := s.changedURIs(root)
	if len(changed) == 0 {
		return
	}
	ctx := context.Background()
	for _, uri := range changed {
		_ = s.server.ResourceUpdated(ctx, &sdk.ResourceUpdatedNotificationParams{URI: uri})
	}
}

func (s *resourceStore) changedURIs(root string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.subscribed) == 0 {
		return nil
	}
	var changed []string
	for uri := range s.subscribed {
		digest := resourceDigest(root, uri)
		if previous, ok := s.digests[uri]; ok && previous != digest {
			changed = append(changed, uri)
		}
		s.digests[uri] = digest
	}
	return changed
}

func resourceDigest(root, uri string) string {
	body, err := readResourceBytes(root, uri)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(body)
	return fmt.Sprintf("%x", sum)
}

func readResourceBytes(root, uri string) ([]byte, error) {
	ctx := context.Background()
	result, err := readResource(ctx, uri)
	if err != nil {
		return nil, err
	}
	if len(result.Contents) == 0 {
		return nil, fmt.Errorf("empty resource %s", uri)
	}
	return []byte(result.Contents[0].Text), nil
}
