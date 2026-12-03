package workspace

import (
	"context"
	"os"
	"path"
	"testing"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

type EventCollector []events.Envelope

func (ec *EventCollector) Handle(_ context.Context, envelope events.Envelope) error {
	*ec = append(*ec, envelope)
	return nil
}

func TestServiceRepo(t *testing.T) {
	dir := t.TempDir()
	defer os.RemoveAll(dir)
	t.Setenv("DATA_DIR", dir)
	file := path.Join(dir, "log.file")
	dispatcher := events.NewDispatcher()
	repo, err := NewRepository(file, dispatcher)
	if err != nil {
		t.Fatalf("Error creating repository: %s", err)
	}

	service := NewService(repo, nil, nil, nil, nil, nil)

	ctx := auth.WithSession(context.Background(), auth.Session{
		Id:             "my-session",
		Username:       "malte",
		ActiveWorkload: auth.WorkloadReference{},
	})

	t.Run("create", func(t *testing.T) {
		res, err := service.Create(ctx, CreateRequest{})
		if err != nil {
			t.Fatalf("Error creating service: %s", err)
		}
		if res.Id == uuid.Nil() {
			t.Fatalf("Error creating service: id should not be nil")
		}
		if res.Name == "" {
			t.Fatalf("Error creating service: name should be random, but was empty")
		}
	})

	t.Run("create with name", func(t *testing.T) {
		res, err := service.Create(ctx, CreateRequest{Name: " mein-workspace "})
		if err != nil {
			t.Fatalf("Error creating service: %s", err)
		}
		if res.Name != "mein-workspace" {
			t.Fatalf("Expected name mein-workspace, but was %s", res.Name)
		}
	})

	t.Run("create with flavour", func(t *testing.T) {
		res, err := service.Create(ctx, CreateRequest{Flavour: "go"})
		if err != nil {
			t.Fatalf("Error creating service: %s", err)
		}
		if res.Flavour != "go" {
			t.Fatalf("Expected flavour go, but was %s", res.Flavour)
		}
	})

	t.Run("create defaults flavour to node", func(t *testing.T) {
		res, err := service.Create(ctx, CreateRequest{})
		if err != nil {
			t.Fatalf("Error creating service: %s", err)
		}
		if res.Flavour != "node" {
			t.Fatalf("Expected default flavour node, but was %s", res.Flavour)
		}
	})

	t.Run("create rejects unknown flavour", func(t *testing.T) {
		if _, err := service.Create(ctx, CreateRequest{Flavour: "rust"}); err == nil {
			t.Fatal("Expected error for unknown flavour")
		}
	})

	t.Run("flavour is set on opencode workload", func(t *testing.T) {
		ws := domain.NewWorkspace("malte", "flavour-ws", "python")
		if err := ws.CreateOpencodeWorkload(); err != nil {
			t.Fatalf("unable to create opencode workload: %s", err)
		}
		if len(ws.Workloads) != 1 {
			t.Fatalf("expected 1 workload, found %d", len(ws.Workloads))
		}
		config, ok := ws.Workloads[0].Data.(domain.OpencodeWorkloadConfiguration)
		if !ok {
			t.Fatalf("expected OpencodeWorkloadConfiguration, got %T", ws.Workloads[0].Data)
		}
		if config.Flavour != "python" {
			t.Errorf("expected flavour python on workload, got %q", config.Flavour)
		}
	})

}

func TestAggregateRepo(t *testing.T) {

	ctx := auth.WithSession(context.Background(), auth.Session{
		Id:             "my-session",
		Username:       "malte",
		ActiveWorkload: auth.WorkloadReference{},
	})

	t.Run("load on empty", func(t *testing.T) {
		dir := t.TempDir()
		defer os.RemoveAll(dir)
		file := path.Join(dir, "log.file")
		dispatcher := events.NewDispatcher()
		repo, err := NewRepository(file, dispatcher)
		if err != nil {
			t.Fatalf("Error creating repository: %s", err)
		}

		_, err = repo.LoadById(context.Background(), uuid.New())
		if err != NotFound {
			t.Fatalf("Error loading repository: %s", err)
		}
	})

	t.Run("save", func(t *testing.T) {

		createEvents := make(EventCollector, 0)

		dir := t.TempDir()
		defer os.RemoveAll(dir)
		file := path.Join(dir, "log.file")
		dispatcher := events.NewDispatcher(
			events.FilterName("created", &createEvents),
		)
		repo, err := NewRepository(file, dispatcher)
		if err != nil {
			t.Fatalf("Error creating repository: %s", err)
		}

		ws := domain.NewWorkspace("malte", "", "go")

		err = repo.Save(ctx, ws)
		if err != nil {
			t.Fatalf("Error saving workspace: %s", err)
		}

		loaded, err := repo.LoadById(context.Background(), ws.Id)
		if err != nil {
			t.Fatalf("Error loading workspace: %s", err)
		}

		if loaded.Owner != "malte" {
			t.Error("Expected malte workspace owner, but was", loaded.Owner)
		}

		if len(createEvents) != 1 {
			t.Error("Expected 1 event, found ", len(createEvents))
		} else if createEvents[0].EventType() != "created" {
			t.Error("Expected created event, found ", createEvents[0].EventType())
		} else if created, ok := createEvents[0].Event().(*WorkspaceCreated); !ok {
			t.Error("Expected created event, found ", created)
		}
	})

	t.Run("deleted events are not found", func(t *testing.T) {
		dir := t.TempDir()
		defer os.RemoveAll(dir)
		file := path.Join(dir, "log.file")
		dispatcher := events.NewDispatcher()
		repo, err := NewRepository(file, dispatcher)
		if err != nil {
			t.Fatalf("Error creating repository: %s", err)
		}
		ws := domain.NewWorkspace("malte", "", "")
		err = repo.Save(ctx, ws)
		if err != nil {
			t.Fatalf("Error saving workspace: %s", err)
		}

		if err = repo.Delete(ctx, ws.Id); err != nil {
			t.Error("unable to delete")
		}

		_, err = repo.LoadById(ctx, ws.Id)
		if err != NotFound {
			t.Fatalf("Error loading workspace: %s", err)
		}
	})

}
