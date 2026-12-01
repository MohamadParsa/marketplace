package bootstrap_test

import (
	"context"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"testing"
)

type acceptedMessageSender struct{}

func (acceptedMessageSender) Deliver(context.Context, commerce.Message) backoffice.MessageResult {
	return backoffice.MessageResult{Outcome: "accepted", ProviderID: "fixture-7"}
}
func TestMessageQueuePostgresSurvivesRestart(t *testing.T) {
	repo, db := cachePostgres(t)
	ctx := context.Background()
	if e := repo.Update(ctx, func(w *backoffice.Workspace) error {
		*w = commerceSeed()
		w.Commerce.Messages = []commerce.Message{{ID: "durable-message", Status: "pending", Channel: "sms", Recipient: "09000000001", Text: "fixture"}}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	reopened, e := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if e != nil {
		t.Fatal(e)
	}
	s := backoffice.NewService(reopened, authmemory.Clock{}, authmemory.Random{})
	if n, e := s.RunMessageWorkerOnce(ctx, acceptedMessageSender{}); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	again, e := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if e != nil {
		t.Fatal(e)
	}
	w, e := again.Snapshot(ctx)
	if e != nil || w.Commerce.Messages[0].Status != "sent" || len(w.Commerce.Messages[0].History) != 1 {
		t.Fatal("queue state lost", e)
	}
}
