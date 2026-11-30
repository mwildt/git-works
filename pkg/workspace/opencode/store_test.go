package opencode

import (
	"context"
	"testing"
	"time"
	"uuid"
)

func TestStoreActivityLifecycle(t *testing.T) {
	store := NewStore()
	id := uuid.New()

	beforePut := time.Now()
	store.Put(&OpenCodeRuntimeConfig{Command: StartOpencodeCommand{WorkloadId: id}})

	activities := store.Activities()
	if len(activities) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(activities))
	}
	if activities[0].WorkloadId != id {
		t.Error("expected activity for workload id")
	}
	if activities[0].LastActivity.Before(beforePut) {
		t.Error("expected Put to set last activity to now")
	}

	time.Sleep(2 * time.Millisecond)
	store.Touch(context.Background(), id)
	touched := store.Activities()[0].LastActivity
	if !touched.After(activities[0].LastActivity) {
		t.Error("expected Touch to update last activity")
	}

	store.Touch(context.Background(), uuid.New())

	store.Remove(id)
	if _, ok := store.Get(context.Background(), id); ok {
		t.Error("expected entry to be removed")
	}
	if len(store.Activities()) != 0 {
		t.Error("expected no activities after remove")
	}
}
