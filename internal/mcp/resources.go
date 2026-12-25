package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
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
// Access goes through rootMu because tests swap it while a watcher from a
// previous test may still be polling (tests never stop the real server).
var resourceRoot = func() string {
	root, err := os.Getwd()
	if err != nil {
		return "."
	}
	return root
}

var rootMu sync.RWMutex

func currentRoot() string {
	rootMu.RLock()
	defer rootMu.RUnlock()
	return resourceRoot()
}

func setResourceRoot(fn func() string) func() {
	rootMu.Lock()
	previous := resourceRoot
	resourceRoot = fn
	rootMu.Unlock()
	return func() {
		rootMu.Lock()
		resourceRoot = previous
		rootMu.Unlock()
	}
}

// resourceStore tracks subscriptions and last-known digests, and drives the
// filesystem watcher that emits notifications/resources/updated.
type resourceStore struct {
	// server is bound once by bindServer at NewServer construction, before
	// any session connects; afterwards it is only read. mu guards it anyway
	// so pollOnce never races the binding.
	serverMu sync.RWMutex
	server   *sdk.Server

	mu           sync.Mutex
	subscribed   map[string]struct{}
	digests      map[string]string
	watcherStop  chan struct{}
	watcherDone  chan struct{}
	watchStarted bool
}

func (s *resourceStore) bindServer(server *sdk.Server) {
	s.serverMu.Lock()
	s.server = server
	s.serverMu.Unlock()
}

func (s *resourceStore) serverRef() *sdk.Server {
	s.serverMu.RLock()
	defer s.serverMu.RUnlock()
	return s.server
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
	root := currentRoot()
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
	root := currentRoot()
	changed := s.changedURIs(root)
	if len(changed) == 0 {
		return
	}
	server := s.serverRef()
	if server == nil {
		return
	}
	ctx := context.Background()
	for _, uri := range changed {
		_ = server.ResourceUpdated(ctx, &sdk.ResourceUpdatedNotificationParams{URI: uri})
	}
}

// changedURIs digests each subscribed URI's source files from raw bytes —
// never from the served CLI projection, whose parsed fields hide body-only
// edits (the load-bearing gap: an appended question body left
// dyad://questions/open byte-identical). Digests are computed outside the
// lock; a failed read leaves the baseline untouched so a transient error can
// neither absorb a real change nor fabricate one.
func (s *resourceStore) changedURIs(root string) []string {
	s.mu.Lock()
	subscribed := make([]string, 0, len(s.subscribed))
	for uri := range s.subscribed {
		subscribed = append(subscribed, uri)
	}
	s.mu.Unlock()
	if len(subscribed) == 0 {
		return nil
	}
	type observation struct {
		uri    string
		digest string
		ok     bool
	}
	observed := make([]observation, 0, len(subscribed))
	for _, uri := range subscribed {
		digest, err := sourceDigest(root, uri)
		observed = append(observed, observation{uri: uri, digest: digest, ok: err == nil})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var changed []string
	for _, o := range observed {
		if !o.ok {
			continue // never let an error advance (or fabricate) the baseline
		}
		if previous, ok := s.digests[o.uri]; ok && previous != o.digest {
			changed = append(changed, o.uri)
		}
		s.digests[o.uri] = o.digest
	}
	return changed
}

// sourceDigest hashes the raw source files backing a resource URI: sorted
// root-relative paths, each with its own SHA-256, so any byte change in the
// source set — frontmatter, body, new or removed file — moves the digest.
func sourceDigest(root, uri string) (string, error) {
	files, err := sourceFiles(root, uri)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(h, "%s:%x\n", rel, sum)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func sourceFiles(root, uri string) ([]string, error) {
	switch {
	case uri == resourceQuestions:
		return markdownFilesRel(root, ".dyad/questions")
	case uri == resourceReady:
		return markdownFilesRel(root, ".dyad/tasks")
	case uri == resourceWorkspace:
		var files []string
		dyadDir := filepath.Join(root, ".dyad")
		err := filepath.WalkDir(dyadDir, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			name := entry.Name()
			if strings.HasSuffix(name, ".md") || name == "manifest.yaml" {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			if os.IsNotExist(err) {
				return nil, nil
			}
			return nil, err
		}
		sort.Strings(files)
		return files, nil
	case strings.HasPrefix(uri, resourceTaskPrefix):
		id := strings.TrimPrefix(uri, resourceTaskPrefix)
		path, err := taskPathByID(root, id)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, err
		}
		return []string{filepath.ToSlash(rel)}, nil
	default:
		return nil, sdk.ResourceNotFoundError(uri)
	}
}

// markdownFilesRel lists .md files under root/<relDir> as sorted
// root-relative slash paths.
func markdownFilesRel(root, relDir string) ([]string, error) {
	dir := filepath.Join(root, filepath.FromSlash(relDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		files = append(files, relDir+"/"+entry.Name())
	}
	sort.Strings(files)
	return files, nil
}
