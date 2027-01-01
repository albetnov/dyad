package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/workspace"
)

func TestPreviewCoordinationBootstrapClaimAcceptRevisionAndComplete(t *testing.T) {
	root := initGitRepo(t)
	state := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("XDG_STATE_HOME", state)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("workspace init exit=%d stderr=%q", code, errOut.String())
	}
	taskID := "0190a219-7c00-7000-8000-000000000091"
	taskPath := writeCLITask(t, root, "coordination.md", taskID, "Guarded coordination", "Keep the body while the task moves.")

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"coord", "init", root, "--json"}, &out, &errOut); code != 1 {
		t.Fatalf("unacknowledged non-interactive init exit=%d stderr=%q", code, errOut.String())
	}
	var failure coordination.Failure
	if err := json.Unmarshal(out.Bytes(), &failure); err != nil || failure.Code != "acknowledgement_required" {
		t.Fatalf("unexpected unacknowledged bootstrap error: %v %#v %q", err, failure, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "dyad")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unacknowledged init mutated repository identity: %v", err)
	}
	if _, err := os.Stat(filepath.Join(state, "dyad", "new")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unacknowledged init created XDG coordinator state: %v", err)
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"ready", root, "--json"}, &out, &errOut); code != 1 {
		t.Fatalf("ready before bootstrap exit=%d stderr=%q", code, errOut.String())
	}
	failure = coordination.Failure{}
	if err := json.Unmarshal(out.Bytes(), &failure); err != nil || failure.Code != "coordination_unavailable" {
		t.Fatalf("unexpected pre-bootstrap error: %v %#v %q", err, failure, out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"coord", "init", root, "--confirm-no-prior-workers", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("coordinator init exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var identity coordination.LocalIdentity
	if err := json.Unmarshal(out.Bytes(), &identity); err != nil || identity.CoordinatorID == "" || identity.WorktreeID == "" {
		t.Fatalf("unexpected coordinator identity: %v %+v %q", err, identity, out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"task", "claim", taskID, "--path", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("task claim exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var lease coordination.Lease
	if err := json.Unmarshal(out.Bytes(), &lease); err != nil || lease.TaskID != taskID || lease.LeaseID == "" || lease.TaskDigest == "" {
		t.Fatalf("unexpected claim result: %v %+v %q", err, lease, out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"task", "complete", taskID, "--path", root, "--lease", lease.LeaseID, "--json"}, &out, &errOut); code != 1 {
		t.Fatalf("incomplete task completion exit=%d stderr=%q", code, errOut.String())
	}
	if err := json.Unmarshal(out.Bytes(), &failure); err != nil || failure.Code != "task_not_ready" {
		t.Fatalf("unexpected completion failure: %v %#v %q", err, failure, out.String())
	}

	content, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.Replace(content, []byte("satisfied: false"), []byte("satisfied: true"), 1)
	if bytes.Equal(updated, content) {
		t.Fatal("task fixture did not contain an unsatisfied criterion")
	}
	if err := os.WriteFile(taskPath, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"ready", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("ready after direct edit exit=%d stderr=%q", code, errOut.String())
	}
	var readiness coordination.Readiness
	if err := json.Unmarshal(out.Bytes(), &readiness); err != nil || len(readiness.Tasks) != 1 {
		t.Fatalf("unexpected readiness output: %v %#v", err, readiness)
	}
	digest := readiness.Tasks[0].TaskDigest
	if digest == lease.TaskDigest {
		t.Fatal("readiness did not detect the external revision")
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"task", "accept-revision", taskID, "--path", root, "--lease", lease.LeaseID, "--digest", digest, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("accept revision exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"task", "complete", taskID, "--path", root, "--lease", lease.LeaseID, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("guarded completion exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var completed operationResult
	if err := json.Unmarshal(out.Bytes(), &completed); err != nil || completed.Status != "done" || !completed.Done {
		t.Fatalf("unexpected completion output: %v %+v", err, completed)
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"validate", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("post-completion validation exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var report workspace.Report
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || !report.Valid {
		t.Fatalf("completion produced invalid durable docs: %v %#v", err, report)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"ready", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("ready after completion exit=%d stderr=%q", code, errOut.String())
	}
	var terminalState coordination.Readiness
	if err := json.Unmarshal(out.Bytes(), &terminalState); err != nil || len(terminalState.Tasks) != 1 {
		t.Fatalf("unexpected terminal readiness output: %v %#v", err, terminalState)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"task", "reopen", taskID, "--path", root, "--digest", terminalState.Tasks[0].TaskDigest, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("task reopen exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var reopened operationResult
	if err := json.Unmarshal(out.Bytes(), &reopened); err != nil || reopened.Status != "unassigned" || !reopened.Done {
		t.Fatalf("unexpected reopen output: %v %+v", err, reopened)
	}
	if _, err := os.Stat(filepath.Join(state, "dyad", "new", "registry.sqlite")); err != nil {
		t.Fatalf("independent coordinator registry missing: %v", err)
	}
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && (filepath.Ext(path) == ".sqlite" || filepath.Ext(path) == ".db") {
			t.Errorf("repository contains local coordination database %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyCriterionAndCancelCommands(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "xdg-state"))
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("coord", "init", root, "--confirm-no-prior-workers"); code != 0 {
		t.Fatalf("coord init exit=%d stderr=%q", code, errOut.String())
	}
	const taskID = "0190a219-7c00-7000-8000-0000000000d1"
	taskPath := writeCLITask(t, root, "verified.md", taskID, "Verify before completion", "Body.")
	if code := run("task", "claim", taskID, "--path", root, "--json"); code != 0 {
		t.Fatalf("claim exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("task", "set-scopes", taskID, "--path", root, "--scope", "./integration_test/balance_split_flow_test.dart", "--scope", "lib/**", "--json"); code != 0 {
		t.Fatalf("set-scopes exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	var scoped coordination.ScopeResult
	if err := json.Unmarshal(out.Bytes(), &scoped); err != nil || scoped.Digest == "" || len(scoped.PathScopes) != 2 || scoped.PathScopes[0] != "integration_test/balance_split_flow_test.dart" || scoped.PathScopes[1] != "lib/**" {
		t.Fatalf("set-scopes json = %v %+v %q", err, scoped, out.String())
	}
	if code := run("task", "set-scopes", taskID, "--path", root, "--scope", "../escape", "--json"); code == 0 {
		t.Fatal("set-scopes accepted an escaping scope")
	}
	if code := run("task", "verify-criterion", taskID, "--path", root, "--criterion", "Complete the task.", "--json"); code != 0 {
		t.Fatalf("verify-criterion exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	var verified coordination.CriterionResult
	if err := json.Unmarshal(out.Bytes(), &verified); err != nil || !verified.Satisfied || verified.Digest == "" || verified.Criterion != "Complete the task." {
		t.Fatalf("verify-criterion json = %v %+v %q", err, verified, out.String())
	}
	contents, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "satisfied: true") {
		t.Fatalf("criterion was not persisted: %s", contents)
	}
	if strings.Contains(string(contents), `updated_at: "2026-12-06T00:00:00Z"`) {
		t.Fatalf("updated_at was not advanced by the tool: %s", contents)
	}
	if code := run("task", "complete", taskID, "--path", root, "--json"); code != 0 {
		t.Fatalf("complete after verify exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	// Cancel works for an unassigned task and for a claimed task (ending the lease).
	const unassignedID = "0190a219-7c00-7000-8000-0000000000d2"
	writeCLITask(t, root, "unassigned-cancel.md", unassignedID, "Cancel unassigned", "Body.")
	if code := run("task", "cancel", unassignedID, "--path", root, "--json"); code != 0 {
		t.Fatalf("cancel unassigned exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	var cancelled operationResult
	if err := json.Unmarshal(out.Bytes(), &cancelled); err != nil || cancelled.Status != "cancelled" || !cancelled.Done {
		t.Fatalf("cancel unassigned json = %v %+v %q", err, cancelled, out.String())
	}
	if code := run("task", "cancel", unassignedID, "--path", root); code == 0 {
		t.Fatal("cancelling a cancelled task succeeded")
	}

	const claimedID = "0190a219-7c00-7000-8000-0000000000d3"
	writeCLITask(t, root, "claimed-cancel.md", claimedID, "Cancel claimed", "Body.")
	if code := run("task", "claim", claimedID, "--path", root); code != 0 {
		t.Fatalf("second claim exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("task", "cancel", claimedID, "--path", root, "--json"); code != 0 {
		t.Fatalf("cancel claimed exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if code := run("validate", root); code != 0 {
		t.Fatalf("validate exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func TestLinkedWorktreeProcessesShareOneTaskClaim(t *testing.T) {
	root := initGitRepo(t)
	state := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("XDG_STATE_HOME", state)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("workspace init exit=%d stderr=%q", code, errOut.String())
	}
	taskID := "0190a219-7c00-7000-8000-000000000092"
	writeCLITask(t, root, "shared.md", taskID, "Shared worktree claim", "One task has one owner.")
	if err := git(root, "add", ".dyad"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "add coordination task"); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if output, err := exec.Command("git", "-C", root, "worktree", "add", "--quiet", "-b", "linked", linked).CombinedOutput(); err != nil {
		t.Fatalf("create linked worktree: %v: %s", err, output)
	}

	for _, args := range [][]string{
		{"coord", "init", root, "--confirm-no-prior-workers"},
		{"coord", "init", linked},
	} {
		out.Reset()
		errOut.Reset()
		if code := Execute(t.Context(), args, &out, &errOut); code != 0 {
			t.Fatalf("coord init %v exit=%d stderr=%q stdout=%q", args, code, errOut.String(), out.String())
		}
	}

	first, err := openCoordination(t.Context(), gitCLI{}, root)
	if err != nil {
		t.Fatal(err)
	}
	defer first.store.Close()
	second, err := openCoordination(t.Context(), gitCLI{}, linked)
	if err != nil {
		t.Fatal(err)
	}
	defer second.store.Close()
	if first.identity.CoordinatorID != second.identity.CoordinatorID || first.identity.WorktreeID == second.identity.WorktreeID {
		t.Fatalf("worktree identities did not share coordinator: first=%+v second=%+v", first.identity, second.identity)
	}

	start := make(chan struct{})
	results := make([]error, 2)
	var wg sync.WaitGroup
	for index, handle := range []*coordinationHandle{first, second} {
		wg.Add(1)
		go func(index int, handle *coordinationHandle) {
			defer wg.Done()
			<-start
			_, results[index] = handle.service.Claim(t.Context(), handle.root, taskID, handle.identity.WorktreeID, "session", time.Minute)
		}(index, handle)
	}
	close(start)
	wg.Wait()
	successes, conflicts := 0, 0
	for _, err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, coordination.ErrConflict) || errors.Is(err, coordination.ErrNotReady) {
			conflicts++
		} else {
			t.Fatalf("unexpected competing worktree claim error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("claim results=%v", results)
	}
	leases, err := first.store.Leases(t.Context())
	if err != nil || len(leases) != 1 {
		t.Fatalf("shared coordinator leases=%v err=%v", leases, err)
	}
	lease, ok := leases[taskID]
	if !ok || (lease.WorktreeID != first.identity.WorktreeID && lease.WorktreeID != second.identity.WorktreeID) {
		t.Fatalf("unexpected shared lease: %+v", lease)
	}
}

func TestFiveClonesHaveIndependentDomainsAndLinkedWorktreesShareClaims(t *testing.T) {
	source := initGitRepo(t)
	state := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("XDG_STATE_HOME", state)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", source}, &out, &errOut); code != 0 {
		t.Fatalf("workspace init exit=%d stderr=%q", code, errOut.String())
	}
	const cloneCount = 5
	taskIDs := make([]string, cloneCount)
	for i := range taskIDs {
		taskIDs[i] = fmt.Sprintf("0190a219-7c00-7000-8000-%012d", 100+i)
		writeCLITask(t, source, fmt.Sprintf("task-%d.md", i), taskIDs[i], fmt.Sprintf("Assigned task %d", i), "Assigned by the external tracker.")
	}
	if err := git(source, "add", ".dyad"); err != nil {
		t.Fatal(err)
	}
	if err := git(source, "commit", "-m", "add shared workspace tasks"); err != nil {
		t.Fatal(err)
	}

	type clonePair struct {
		name   string
		root   string
		linked string
		first  *coordinationHandle
		second *coordinationHandle
	}
	pairs := make([]clonePair, 0, cloneCount)
	coordinators := make(map[string]string, cloneCount)
	trackerAssignments := make(map[string]string, cloneCount)
	for i := 0; i < cloneCount; i++ {
		name := fmt.Sprintf("clone-%d", i)
		cloneRoot := filepath.Join(t.TempDir(), name)
		if output, err := exec.Command("git", "clone", "--quiet", source, cloneRoot).CombinedOutput(); err != nil {
			t.Fatalf("clone %s: %v: %s", name, err, output)
		}
		linked := filepath.Join(t.TempDir(), name+"-linked")
		if output, err := exec.Command("git", "-C", cloneRoot, "worktree", "add", "--quiet", "-b", "linked", linked).CombinedOutput(); err != nil {
			t.Fatalf("create linked worktree for %s: %v: %s", name, err, output)
		}
		for _, args := range [][]string{
			{"coord", "init", cloneRoot, "--confirm-no-prior-workers"},
			{"coord", "init", linked},
		} {
			out.Reset()
			errOut.Reset()
			if code := Execute(t.Context(), args, &out, &errOut); code != 0 {
				t.Fatalf("initialize %s %v: exit=%d stderr=%q stdout=%q", name, args, code, errOut.String(), out.String())
			}
		}
		first, err := openCoordination(t.Context(), gitCLI{}, cloneRoot)
		if err != nil {
			t.Fatalf("open %s primary worktree: %v", name, err)
		}
		second, err := openCoordination(t.Context(), gitCLI{}, linked)
		if err != nil {
			_ = first.store.Close()
			t.Fatalf("open %s linked worktree: %v", name, err)
		}
		t.Cleanup(func() {
			_ = first.store.Close()
			_ = second.store.Close()
		})
		if first.identity.CoordinatorID != second.identity.CoordinatorID || first.identity.WorktreeID == second.identity.WorktreeID {
			t.Fatalf("%s linked identities do not share a coordinator: primary=%+v linked=%+v", name, first.identity, second.identity)
		}
		if prior, duplicate := coordinators[first.identity.CoordinatorID]; duplicate {
			t.Fatalf("independent clones %s and %s share coordinator %s", prior, name, first.identity.CoordinatorID)
		}
		coordinators[first.identity.CoordinatorID] = name
		trackerAssignments[name] = taskIDs[i]
		pairs = append(pairs, clonePair{name: name, root: cloneRoot, linked: linked, first: first, second: second})
	}

	assigned := make(map[string]string, cloneCount)
	for _, pair := range pairs {
		taskID := trackerAssignments[pair.name]
		if prior, duplicate := assigned[taskID]; duplicate {
			t.Fatalf("external tracker assigned %s to both %s and %s", taskID, prior, pair.name)
		}
		assigned[taskID] = pair.name
		if _, err := pair.first.service.Claim(t.Context(), pair.root, taskID, pair.first.identity.WorktreeID, "tracker-assigned-worker", time.Minute); err != nil {
			t.Fatalf("clone %s claim tracker task %s: %v", pair.name, taskID, err)
		}
		if _, err := pair.second.service.Claim(t.Context(), pair.linked, taskID, pair.second.identity.WorktreeID, "competing-linked-worker", time.Minute); !errors.Is(err, coordination.ErrConflict) && !errors.Is(err, coordination.ErrNotReady) {
			t.Fatalf("clone %s linked worktree competing claim error=%v, want conflict or not-ready", pair.name, err)
		}
		leases, err := pair.first.store.Leases(t.Context())
		if err != nil || len(leases) != 1 {
			t.Fatalf("clone %s lease set=%v err=%v", pair.name, leases, err)
		}
	}
}

func TestTokenlessSameWorktreeLeaseFlow(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "xdg-state"))
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	taskID := "0190a219-7c00-7000-8000-000000000092"
	taskPath := writeCLITask(t, root, "tokenless.md", taskID, "Tokenless lease flow", "Body.")
	if code := run("coord", "init", root, "--confirm-no-prior-workers", "--json"); code != 0 {
		t.Fatalf("coord init exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("task", "claim", taskID, "--path", root, "--json"); code != 0 {
		t.Fatalf("claim exit=%d stderr=%q", code, errOut.String())
	}
	var lease coordination.Lease
	if err := json.Unmarshal(out.Bytes(), &lease); err != nil || lease.LeaseID == "" {
		t.Fatalf("claim output %q err=%v", out.String(), err)
	}
	// Default session is the persisted per-worktree identity.
	persisted, err := app.WorktreeSessionID(t.Context(), gitCLI{}, root)
	if err != nil || persisted == "" || lease.SessionID != persisted {
		t.Fatalf("claim session=%q persisted=%q err=%v", lease.SessionID, persisted, err)
	}

	// Heartbeat and completion work without --lease in the owning worktree.
	if code := run("task", "heartbeat", taskID, "--path", root); code != 0 {
		t.Fatalf("tokenless heartbeat exit=%d stderr=%q", code, errOut.String())
	}

	// Flip criteria (the completion trap): strict heartbeat conflicts and
	// names the remedy; --accept-revision rebinds; tokenless complete works.
	content, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.Replace(content, []byte("satisfied: false"), []byte("satisfied: true"), 1)
	if bytes.Equal(updated, content) {
		t.Fatal("fixture missing unsatisfied criterion")
	}
	if err := os.WriteFile(taskPath, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run("task", "heartbeat", taskID, "--path", root); code == 0 {
		t.Fatalf("strict tokenless heartbeat after edit unexpectedly succeeded")
	}
	if both := out.String() + errOut.String(); !strings.Contains(both, "accept-revision") {
		t.Fatalf("conflict output should name accept-revision remedy, got %q", both)
	}
	if code := run("task", "heartbeat", taskID, "--path", root, "--accept-revision"); code != 0 {
		t.Fatalf("heartbeat --accept-revision exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("task", "complete", taskID, "--path", root); code != 0 {
		t.Fatalf("tokenless complete exit=%d stderr=%q", code, errOut.String())
	}
}
