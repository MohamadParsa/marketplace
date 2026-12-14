package bootstrap_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type testScheduleSender struct{ sent atomic.Int32 }

func (s *testScheduleSender) Deliver(_ context.Context, _ commerce.Message) backoffice.MessageResult {
	s.sent.Add(1)
	return backoffice.MessageResult{Outcome: "accepted"}
}

func TestMessageScheduleAvoidsIdleWorkspaceLockAndPreservesDelivery(t *testing.T) {
	repo, pool := cachePostgres(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	later := now.Add(time.Minute)
	clock := &salesTestClock{now: now}
	s := backoffice.NewService(repo, clock, salesTestIDs{})
	sender := &testScheduleSender{}
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error {
		if w.Commerce == nil {
			w.Commerce = &commerce.State{}
		}
		w.Commerce.Messages = []commerce.Message{
			{ID: "scheduled", Status: "retry", Attempts: 1, DueAt: later},
			{ID: "lease", Status: "sending", LeaseUntil: later},
			{ID: "exhausted", Status: "pending", Attempts: backoffice.MessageMaxAttempts, DueAt: now},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	size := func() int64 {
		t.Helper()
		var result int64
		if err := pool.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace')").Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	initialSize := size()
	func() {
		lock, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback(ctx)
		if _, err := lock.Exec(ctx, "SELECT 1 FROM review_workspace WHERE singleton FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		idle, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if n, err := s.RunMessageWorkerOnce(idle, sender); n != 0 || err != nil {
			t.Fatalf("idle poll waited on the workspace lock: deliveries=%d err=%v", n, err)
		}
	}()
	if afterIdle := size(); afterIdle != initialSize {
		t.Fatalf("idle polling grew the workspace: %d → %d", initialSize, afterIdle)
	}
	t.Logf("workspace before and after idle polling: %d bytes", initialSize)

	clock.now = later
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if _, err := s.RunMessageWorkerOnce(ctx, sender); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	w, err := repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sender.sent.Load() != 1 || w.Commerce.Messages[0].Status != "sent" ||
		w.Commerce.Messages[1].Status != "unknown" || w.Commerce.Messages[2].Status != "pending" {
		t.Fatalf("unexpected queue state: sent=%d messages=%+v", sender.sent.Load(), w.Commerce.Messages)
	}
	if due, err := repo.MessageDeliveryDue(ctx, later.Add(time.Hour)); err != nil || due {
		t.Fatalf("terminal messages still wake workers: due=%t err=%v", due, err)
	}
}

func TestMessageWorkerSkipsIdleWriteDuringRollingMigration(t *testing.T) {
	_, pool := cachePostgres(t)
	ctx := context.Background()
	down, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "db", "migrations", "000025-workspace-sections.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(down)+"\nDROP TRIGGER review_workspace_message_due_at_trigger ON review_workspace; ALTER TABLE review_workspace DROP COLUMN next_message_at"); err != nil {
		t.Fatal(err)
	}
	repo, err := reviewpostgres.New(ctx, pool, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	workspaceVersion := func() string {
		t.Helper()
		var result string
		if err := pool.QueryRow(ctx, "SELECT xmin::text FROM review_workspace WHERE singleton").Scan(&result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	start := workspaceVersion()
	s := backoffice.NewService(repo, &salesTestClock{now: time.Now().UTC()}, salesTestIDs{})
	sender := &testScheduleSender{}
	if n, err := s.RunMessageWorkerOnce(ctx, sender); n != 0 || err != nil {
		t.Fatalf("idle fallback failed: deliveries=%d err=%v", n, err)
	}
	if workspaceVersion() != start {
		t.Fatal("idle fallback saved workspace before the schedule migration")
	}
}
