package workspace

import (
	"context"
	"os"
	"path"
	"testing"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
)

func TestWorkloadInitializerCreatesOpencodeAndVscode(t *testing.T) {
	dir := t.TempDir()
	defer os.RemoveAll(dir)
	t.Setenv("DATA_DIR", dir)
	file := path.Join(dir, "log.file")
	dispatcher := events.NewDispatcher()
	repo, err := NewRepository(file, dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}
	dispatcher.RegisterFunc(NewWorkloadInitializer(repo).Handle)

	service := NewService(repo, nil, nil, nil, nil, nil)

	ctx := auth.WithSession(context.Background(), auth.Session{
		Id:             "my-session",
		Username:       "malte",
		ActiveWorkload: auth.WorkloadReference{},
	})

	ws, err := service.Create(ctx, CreateRequest{})
	if err != nil {
		t.Fatalf("Error creating workspace: %s", err)
	}

	loaded, err := repo.LoadById(ctx, ws.Id)
	if err != nil {
		t.Fatalf("Error loading workspace: %s", err)
	}

	types := map[string]int{}
	for _, workload := range loaded.Workloads {
		types[workload.Type]++
	}
	if types["OpenCode"] != 1 {
		t.Errorf("Expected exactly 1 OpenCode workload, found %d", types["OpenCode"])
	}
	if types["VSCode"] != 1 {
		t.Errorf("Expected exactly 1 VSCode workload, found %d", types["VSCode"])
	}
	if len(loaded.Workloads) != 2 {
		t.Errorf("Expected 2 workloads in total, found %d", len(loaded.Workloads))
	}
}
