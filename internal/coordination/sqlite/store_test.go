package sqlite

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/coordination"
)

func TestJournalCommitAndLeaseLifecycle(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "coordinator.sqlite")
	store, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	lease := coordination.Lease{
		TaskID: "task-1", LeaseID: "lease-1", WorktreeID: "worktree-1", SessionID: "session-1",
		TaskDigest: "new-digest", AcquiredAt: now, Heartbeat: now, ExpiresAt: now.Add(time.Minute),
	}
	op := coordination.Operation{ID: "op-1", TaskID: lease.TaskID, Path: ".dyad/tasks/task.md", BaseDigest: "base-digest", NewDigest: "new-digest", LeaseAfter: &lease, CreatedAt: now}
	if err := store.BeginOperation(ctx, op); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Lease(ctx, lease.TaskID); err != nil || ok {
		t.Fatalf("pending journal must not expose an uncommitted lease: ok=%t err=%v", ok, err)
	}
	if err := store.CommitOperation(ctx, op.ID); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Lease(ctx, lease.TaskID)
	if err != nil || !ok || got != lease {
		t.Fatalf("lease = %+v, ok=%t, err=%v", got, ok, err)
	}
	if got, err = store.Heartbeat(ctx, lease.LeaseID, lease.TaskDigest, now.Add(30*time.Second), now.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got.ExpiresAt != now.Add(90*time.Second) {
		t.Fatalf("heartbeat expiry = %s", got.ExpiresAt)
	}
	if _, err := store.Heartbeat(ctx, lease.LeaseID, lease.TaskDigest, now.Add(2*time.Minute), now.Add(3*time.Minute)); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("expired heartbeat error = %v, want conflict", err)
	}
	transferred, err := store.Transfer(ctx, lease.LeaseID, "lease-2", "worktree-2", "session-2", lease.TaskDigest, now.Add(2*time.Minute), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if transferred.LeaseID != "lease-2" || transferred.WorktreeID != "worktree-2" || transferred.SessionID != "session-2" {
		t.Fatalf("transferred lease = %+v", transferred)
	}
	if err := store.ReleaseLease(ctx, "lease-1"); !errors.Is(err, coordination.ErrLeaseRequired) {
		t.Fatalf("old lease release error = %v, want lease required", err)
	}
}

func TestConcurrentConnectionsReserveOnePendingOperationPerTask(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "coordinator.sqlite")
	first, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	now := time.Now().UTC()
	start := make(chan struct{})
	stores := []*Store{first, second}
	errs := make([]error, len(stores))
	var wg sync.WaitGroup
	for index, store := range stores {
		wg.Add(1)
		go func(index int, store *Store) {
			defer wg.Done()
			<-start
			lease := &coordination.Lease{TaskID: "shared-task", LeaseID: fmt.Sprintf("lease-%d", index), TaskDigest: "new", AcquiredAt: now, Heartbeat: now, ExpiresAt: now.Add(time.Minute)}
			errs[index] = store.BeginOperation(ctx, coordination.Operation{
				ID: fmt.Sprintf("op-%d", index), TaskID: "shared-task", Path: ".dyad/tasks/shared.md",
				BaseDigest: "base", NewDigest: "new", LeaseAfter: lease, CreatedAt: now,
			})
		}(index, store)
	}
	close(start)
	wg.Wait()
	successes, conflicts := 0, 0
	for _, err := range errs {
		if err == nil {
			successes++
		} else if errors.Is(err, coordination.ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("unexpected concurrent begin error: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d errors=%v", successes, conflicts, errs)
	}
}

func TestSeparateProcessesReserveOnePendingOperationPerTask(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "coordinator.sqlite")
	store, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Close()

	type child struct {
		cmd    *exec.Cmd
		input  io.WriteCloser
		scan   *bufio.Scanner
		output []string
	}
	children := make([]child, 2)
	for index := range children {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCoordinatorReservationProcessHelper$")
		cmd.Env = append(os.Environ(),
			"DYAD_COORDINATION_HELPER_DB="+path,
			fmt.Sprintf("DYAD_COORDINATION_HELPER_INDEX=%d", index),
		)
		input, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		output, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		children[index] = child{cmd: cmd, input: input, scan: bufio.NewScanner(output)}
		for children[index].scan.Scan() {
			line := children[index].scan.Text()
			children[index].output = append(children[index].output, line)
			if line == "READY" {
				break
			}
		}
		if err := children[index].scan.Err(); err != nil {
			t.Fatalf("read process %d readiness: %v; stderr=%s", index, err, stderr.String())
		}
		if len(children[index].output) == 0 || children[index].output[len(children[index].output)-1] != "READY" {
			t.Fatalf("process %d exited before barrier: stdout=%v stderr=%s", index, children[index].output, stderr.String())
		}
	}
	for index := range children {
		if _, err := fmt.Fprintln(children[index].input, "GO"); err != nil {
			t.Fatal(err)
		}
		_ = children[index].input.Close()
	}
	results := make([]string, 0, len(children))
	for index := range children {
		for children[index].scan.Scan() {
			line := children[index].scan.Text()
			children[index].output = append(children[index].output, line)
			if strings.HasPrefix(line, "RESULT=") {
				results = append(results, strings.TrimPrefix(line, "RESULT="))
				break
			}
		}
		if err := children[index].scan.Err(); err != nil {
			t.Fatalf("read process %d result: %v", index, err)
		}
		if err := children[index].cmd.Wait(); err != nil {
			t.Fatalf("process %d failed: %v; stdout=%v", index, err, children[index].output)
		}
	}
	winners, conflicts := 0, 0
	for _, result := range results {
		switch result {
		case "winner":
			winners++
		case "conflict":
			conflicts++
		default:
			t.Fatalf("unexpected process result %q", result)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatalf("process race results=%v", results)
	}

	store, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	operations, err := store.PendingOperations(ctx)
	if err != nil || len(operations) != 1 {
		t.Fatalf("pending operations=%d err=%v", len(operations), err)
	}
	if err := store.AbortOperation(ctx, operations[0].ID); err != nil {
		t.Fatal(err)
	}
}

func TestCoordinatorReservationProcessHelper(t *testing.T) {
	path := os.Getenv("DYAD_COORDINATION_HELPER_DB")
	if path == "" {
		return
	}
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open coordinator: %v", err)
	}
	defer store.Close()
	fmt.Fprintln(os.Stdout, "READY")
	if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
		t.Fatalf("wait for race barrier: %v", err)
	}
	index := os.Getenv("DYAD_COORDINATION_HELPER_INDEX")
	now := time.Now().UTC()
	lease := &coordination.Lease{TaskID: "process-race", LeaseID: "lease-" + index, TaskDigest: "new", AcquiredAt: now, Heartbeat: now, ExpiresAt: now.Add(time.Minute)}
	err = store.BeginOperation(context.Background(), coordination.Operation{
		ID: "operation-" + index, TaskID: lease.TaskID, Path: ".dyad/tasks/process.md",
		BaseDigest: "base", NewDigest: "new", LeaseAfter: lease, CreatedAt: now,
	})
	if errors.Is(err, coordination.ErrConflict) {
		fmt.Fprintln(os.Stdout, "RESULT=conflict")
		return
	}
	if err != nil {
		t.Fatalf("reserve task: %v", err)
	}
	fmt.Fprintln(os.Stdout, "RESULT=winner")
}
