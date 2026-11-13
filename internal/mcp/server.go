package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/version"
)

const serverInstructions = `Dyad is a local project task ledger.
Claim metadata is self-reported and advisory. It never blocks an update.
Use task IDs such as TSK-1. Use create_task, update_task, update_task_status,
and delete_task for one task, or create_tasks, update_tasks, and delete_tasks
for batches with per-item results. Use get_task_execution_bundle for prompt-ready
task context including parent, children, anchored or project-wide open questions, and attachments; decisions remain in the project log. Use raise_decision_request,
list_decisions, get_decision, update_decision_status, and supersede_decision
for architectural decision records. Use raise_open_question, list_questions,
get_question, and resolve_open_question for contextual open questions.
Use search for cross-project full-text search. Use get_project and update_project
for the project's Markdown cover, and attach_file with no task_id for
project-owned files. Attach files to tasks by passing task_id.
To change an attachment, call download_attachment, edit the returned file with
your own tools, then call update_attachment with that path.
Use declare_release to plan a milestone, cut_release to cut it after its critical
open questions are resolved, and get_release to inspect blockers. Assign tasks
and questions to releases with task/question release fields.`

// Server is Dyad's MCP adapter.
type Server struct {
	projectID   core.ProjectID
	projects    *project.Service
	tasks       *task.Service
	decisions   *decision.Service
	questions   *question.Service
	releases    *release.Service
	attachments *attachment.Service
	search      *search.Service
	sessionID   string
	sdk         *mcpgo.Server

	// downloadsDir holds materialized attachments. It is created on the first
	// download and removed when the server stops.
	downloadsMu  sync.Mutex
	downloadsDir string
}

// New constructs the MCP server, registers its tools, and advertises the
// attachments already stored for the project as resources.
func New(ctx context.Context, projectID core.ProjectID, projects *project.Service, tasks *task.Service, decisions *decision.Service, questions *question.Service, releases *release.Service, attachments *attachment.Service, searching *search.Service, logger *slog.Logger) *Server {
	s := &Server{
		projectID:   projectID,
		projects:    projects,
		tasks:       tasks,
		decisions:   decisions,
		questions:   questions,
		releases:    releases,
		attachments: attachments,
		search:      searching,
		sessionID:   newSessionID(),
	}

	s.sdk = mcpgo.NewServer(
		&mcpgo.Implementation{
			Name:    "dyad",
			Version: version.Current().Version,
		},
		&mcpgo.ServerOptions{
			Instructions: serverInstructions,
			Logger:       logger,
		},
	)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_project",
		Description: "Return the current project's identity and Markdown cover description.",
	}, s.getProject)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_project",
		Description: "Replace the current project's Markdown cover description. An empty description clears it.",
	}, s.updateProject)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "create_task",
		Description: "Create an unassigned task in the current Dyad project. Optionally attach it to a parent task.",
	}, s.createTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "create_tasks",
		Description: "Create multiple tasks in the current Dyad project. Returns one result per input item and allows partial success.",
	}, s.createTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_tasks",
		Description: "List tasks in the current Dyad project. Optionally filter by status, release (including unreleased), claim owner, or acceptance criteria.",
	}, s.listTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_task_execution_bundle",
		Description: "Return a prompt-ready execution bundle for a task, including metadata, path scopes, acceptance criteria, claim data, parent, direct children, task or release anchored questions, project-wide questions, and attachments. Project decisions remain in the project log and are not included.",
	}, s.getTaskExecutionBundle)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "claim_task",
		Description: "Record self-reported claim metadata for a task. Duplicate claims are allowed and never block updates.",
	}, s.claimTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_task",
		Description: "Update a task's title, description, or parent. Status and claim metadata are unchanged; use update_task_status for lifecycle transitions.",
	}, s.updateTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_tasks",
		Description: "Update metadata for multiple tasks. Returns one result per input item and allows partial success.",
	}, s.updateTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_task_status",
		Description: "Update a task's status. Claim metadata is not an authorization gate.",
	}, s.updateTaskStatus)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "delete_task",
		Description: "Delete a task that has no child tasks. Reparent or delete children first.",
	}, s.deleteTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "delete_tasks",
		Description: "Delete multiple leaf tasks in input order. Returns one result per input item and allows partial success.",
	}, s.deleteTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "raise_decision_request",
		Description: "Create a proposed architectural decision record with context, considered options, consequences, and path scopes.",
	}, s.raiseDecisionRequest)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_decisions",
		Description: "List decision records in the current project, optionally filtered by lifecycle status.",
	}, s.listDecisions)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_decision",
		Description: "Return one decision record by identifier.",
	}, s.getDecision)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_decision_status",
		Description: "Accept or reject a proposed decision. Accepted decisions can only be superseded.",
	}, s.updateDecisionStatus)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "supersede_decision",
		Description: "Mark an accepted decision as superseded by another accepted decision.",
	}, s.supersedeDecision)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "raise_open_question",
		Description: "Create an open question anchored to a task or path scopes with priority and context.",
	}, s.raiseOpenQuestion)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_questions",
		Description: "List open questions in the current project, optionally filtered by status.",
	}, s.listQuestions)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_question",
		Description: "Return one open question by identifier.",
	}, s.getQuestion)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "resolve_open_question",
		Description: "Resolve an open question into an accepted architectural decision and link both records.",
	}, s.resolveOpenQuestion)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "search",
		Description: "Search tasks, decisions, questions, and attachments across all registered projects with SQLite FTS5.",
	}, s.searchRecords)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "attach_file",
		Description: "Add a new attachment: copy a file into Dyad's central attachment store, link it to a task or the project, and index its text or caption. To revise an existing attachment, call download_attachment and then update_attachment.",
	}, s.attachFile)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_attachments",
		Description: "List attachments in the current project, optionally limited to one task.",
	}, s.listAttachments)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_attachment",
		Description: "Read one attachment by ID or dyad:// URI. Markdown media returns a section table of contents by default; use read_in_ranges to fetch line ranges or a Markdown section by id/title. Text media returns UTF-8 content, binary media returns base64 data, and raster images return image content. offset/limit page bytes.",
	}, s.getAttachment)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "download_attachment",
		Description: "Write one attachment revision to a local file and return its path. Edit the file with your own tools, then pass that path to update_attachment. The file is removed when the server exits.",
	}, s.downloadAttachment)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_attachment",
		Description: "Store a new revision of an attachment and supersede the previous one. The file keeps its attachment filename and media type. Text revisions are stored as a delta when that is smaller than a full copy.",
	}, s.updateAttachment)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "supersede_attachment",
		Description: "Mark an attachment as replaced by a newer revision without storing new bytes.",
	}, s.supersedeAttachment)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "delete_attachment",
		Description: "Permanently delete an attachment. A text attachment is stored as delta revisions, so deleting it removes the whole revision chain; a non-text attachment deletes only the given revision and relinks the chain. The bytes are removed and the ID stops resolving.",
	}, s.deleteAttachment)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "declare_release",
		Description: "Declare a planned release milestone with passive Git metadata. Tasks and questions can then be assigned to it.",
	}, s.declareRelease)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_releases",
		Description: "List release milestones in the current project, optionally filtered by status.",
	}, s.listReleases)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_release",
		Description: "Return one release milestone with its passive Git metadata and open critical question blockers.",
	}, s.getRelease)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "cut_release",
		Description: "Cut a planned release. Open critical questions tagged to the release or its tasks block the cut unless force is set.",
	}, s.cutRelease)

	s.sdk.AddResourceTemplate(&mcpgo.ResourceTemplate{
		Name:        "attachment",
		Title:       "Dyad attachment",
		URITemplate: "dyad://attachment/{id}",
		Description: "Content of one stored attachment. Text media returns text; binary media returns base64.",
	}, s.readAttachmentResource)

	if ctx == nil {
		ctx = context.Background()
	}
	listed, err := attachments.List(ctx, attachment.ListInput{ProjectID: projectID})
	if err != nil && logger != nil {
		logger.Warn("list attachments for MCP resources", "error", err)
	}
	for _, item := range listed {
		s.registerAttachmentResource(item)
	}

	return s
}

// registerAttachmentResource advertises one stored file in resources/list. It
// is called at boot and whenever this server stores a new file; the URI
// template covers files added by other processes.
func (s *Server) registerAttachmentResource(item attachment.Attachment) {
	s.sdk.AddResource(&mcpgo.Resource{
		URI:         item.URI(),
		Name:        item.ID.String(),
		Title:       item.Filename,
		Description: attachmentResourceDescription(item),
		MIMEType:    item.MediaType,
		Size:        item.Size,
	}, s.readAttachmentResource)
}

// unregisterAttachmentResource drops a superseded revision from resources/list.
// Its URI still resolves through the template.
func (s *Server) unregisterAttachmentResource(id core.AttachmentID) {
	s.sdk.RemoveResources(attachment.Attachment{ID: id}.URI())
}

// readAttachmentResource serves the dyad://attachment/{id} URI published in
// bundles, CLI output, and exports.
func (s *Server) readAttachmentResource(ctx context.Context, req *mcpgo.ReadResourceRequest) (*mcpgo.ReadResourceResult, error) {
	uri := req.Params.URI
	id, err := attachment.ParseReference(uri)
	if err != nil {
		return nil, mcpgo.ResourceNotFoundError(uri)
	}

	content, err := s.attachments.Read(ctx, attachment.ReadInput{ID: id, Limit: attachment.MaxReadLimit})
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return nil, mcpgo.ResourceNotFoundError(uri)
		}
		return nil, fmt.Errorf("read attachment %s: %w", id, err)
	}
	if content.Truncated {
		return nil, fmt.Errorf("attachment %s exceeds %d bytes; read it with get_attachment", id, attachment.MaxReadLimit)
	}

	contents := &mcpgo.ResourceContents{URI: content.Attachment.URI(), MIMEType: content.Attachment.MediaType}
	if attachment.IsTextMedia(content.Attachment.MediaType) {
		contents.Text = string(content.Data)
	} else {
		contents.Blob = content.Data
	}
	return &mcpgo.ReadResourceResult{Contents: []*mcpgo.ResourceContents{contents}}, nil
}

func attachmentResourceDescription(item attachment.Attachment) string {
	if item.Caption != "" {
		return item.Caption
	}
	return fmt.Sprintf("%s attachment %s", item.ID, item.Filename)
}

// SDK exposes the underlying MCP server for clients, tests, and transports.
func (s *Server) SDK() *mcpgo.Server {
	return s.sdk
}

// Run serves MCP over the supplied transport.
func (s *Server) Run(ctx context.Context, transport mcpgo.Transport) error {
	defer s.cleanupDownloads()
	return s.sdk.Run(ctx, transport)
}

// downloadDir returns the session's materialization directory, creating it on
// first use.
func (s *Server) downloadDir() (string, error) {
	s.downloadsMu.Lock()
	defer s.downloadsMu.Unlock()
	if s.downloadsDir != "" {
		return s.downloadsDir, nil
	}
	dir, err := os.MkdirTemp("", "dyad-attachments-*")
	if err != nil {
		return "", fmt.Errorf("create download directory: %w", err)
	}
	s.downloadsDir = dir
	return dir, nil
}

func (s *Server) cleanupDownloads() {
	s.downloadsMu.Lock()
	defer s.downloadsMu.Unlock()
	if s.downloadsDir == "" {
		return
	}
	_ = os.RemoveAll(s.downloadsDir)
	s.downloadsDir = ""
}

func (s *Server) sessionIDFor(req *mcpgo.CallToolRequest) string {
	if req != nil && req.Session != nil {
		if id := req.Session.ID(); id != "" {
			return id
		}
	}
	return s.sessionID
}

func newSessionID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return "sess_" + hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("sess_%d", time.Now().UTC().UnixNano())
}
