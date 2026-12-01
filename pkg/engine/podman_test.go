package engine

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"uuid"
)

type fakePodman struct {
	mu         sync.Mutex
	containers map[string]fakeContainer
	lastSpec   createContainerRequest
}

type fakeContainer struct {
	spec    createContainerRequest
	running bool
}

func newFakePodman(t *testing.T) (*PodmanEngine, *fakePodman) {
	t.Helper()
	fake := &fakePodman{containers: map[string]fakeContainer{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v4.0.0/libpod/containers/create", func(w http.ResponseWriter, r *http.Request) {
		var spec createContainerRequest
		if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if _, exists := fake.containers[spec.Name]; exists {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "name already in use"})
			return
		}
		fake.containers[spec.Name] = fakeContainer{spec: spec}
		fake.lastSpec = spec
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"Id": spec.Name})
	})
	mux.HandleFunc("POST /v4.0.0/libpod/containers/{name}/start", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		c, ok := fake.containers[r.PathValue("name")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		c.running = true
		fake.containers[r.PathValue("name")] = c
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v4.0.0/libpod/containers/{name}/stop", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		c, ok := fake.containers[r.PathValue("name")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		c.running = false
		fake.containers[r.PathValue("name")] = c
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /v4.0.0/libpod/containers/{name}", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if _, ok := fake.containers[r.PathValue("name")]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(fake.containers, r.PathValue("name"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v4.0.0/libpod/containers/{name}/json", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		c, ok := fake.containers[r.PathValue("name")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"State": map[string]any{"Running": c.running, "Status": "running"}})
	})
	mux.HandleFunc("GET /v4.0.0/libpod/containers/json", func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		list := make([]map[string]any, 0, len(fake.containers))
		for name, c := range fake.containers {
			list = append(list, map[string]any{"Id": name, "Names": []string{"/" + name}, "Labels": c.spec.Labels, "State": "running"})
		}
		_ = json.NewEncoder(w).Encode(list)
	})

	socket := filepath.Join(t.TempDir(), "podman.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen unix socket: %v", err)
	}
	server := httptest.NewUnstartedServer(mux)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return newPodmanEngine(socket, "v4.0.0", defaultPodmanConfig()), fake
}

func testWorkload(workloadType string) Workload {
	return Workload{
		Id:          uuid.New(),
		WorkspaceId: uuid.New(),
		Type:        workloadType,
		Params: map[string]string{
			"workload_id":         "",
			"workspace_id":        "",
			"oc_host":             "127.0.0.1",
			"oc_port":             "9001",
			"oc_password":         "secret",
			"oc_flavour":          "go",
			"config_gitlab_token": "token",
			"port":                "9002",
			"vscode_password":     "vssecret",
		},
	}
}

func TestPodmanEngineStartHealthListStop(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	eng, fake := newFakePodman(t)
	workload := testWorkload("opencode")
	workload.Params["workload_id"] = workload.Id.String()
	workload.Params["workspace_id"] = workload.WorkspaceId.String()

	ctx := context.Background()
	if err := eng.Start(ctx, workload); err != nil {
		t.Fatalf("Start: %v", err)
	}

	fake.mu.Lock()
	spec := fake.lastSpec
	fake.mu.Unlock()
	if spec.Image == "" {
		t.Error("expected image in create spec")
	}
	if spec.Labels["workload.id"] != workload.Id.String() || spec.Labels["workload.type"] != "opencode" {
		t.Errorf("unexpected labels: %v", spec.Labels)
	}
	if len(spec.PortMappings) != 1 || spec.PortMappings[0].HostPort != 9001 || spec.PortMappings[0].ContainerPort != 4096 {
		t.Errorf("unexpected portmappings: %+v", spec.PortMappings)
	}
	if len(spec.Mounts) != 1 || spec.Mounts[0].Destination != "/workspace" {
		t.Errorf("unexpected mounts: %+v", spec.Mounts)
	}
	if !strings.HasPrefix(spec.Mounts[0].Source, dataDir) {
		t.Errorf("mount source %q not below DATA_DIR", spec.Mounts[0].Source)
	}

	up, err := eng.Health(ctx, workload)
	if err != nil || !up {
		t.Fatalf("Health after Start = %v, %v; want true, nil", up, err)
	}

	var listed []Workload
	if err := eng.List(ctx, func(w []Workload) { listed = w }); err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 1 || listed[0].Id != workload.Id || listed[0].Type != "opencode" {
		t.Fatalf("List = %+v", listed)
	}

	if err := eng.Stop(ctx, workload); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	up, err = eng.Health(ctx, workload)
	if err != nil || up {
		t.Fatalf("Health after Stop = %v, %v; want false, nil", up, err)
	}
	if err := eng.Stop(ctx, workload); err != nil {
		t.Fatalf("Stop must be idempotent: %v", err)
	}
}

func TestPodmanEngineVscodeSpec(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	eng, fake := newFakePodman(t)
	workload := testWorkload("vscode")

	ctx := context.Background()
	if err := eng.Start(ctx, workload); err != nil {
		t.Fatalf("Start: %v", err)
	}
	fake.mu.Lock()
	spec := fake.lastSpec
	fake.mu.Unlock()
	if len(spec.PortMappings) != 1 || spec.PortMappings[0].ContainerPort != 8080 || spec.PortMappings[0].HostPort != 9002 {
		t.Errorf("unexpected portmappings: %+v", spec.PortMappings)
	}
	if len(spec.Mounts) != 1 || spec.Mounts[0].Destination != "/home/coder/project" {
		t.Errorf("unexpected mounts: %+v", spec.Mounts)
	}
	foundPassword := false
	for _, e := range spec.Env {
		if e == "PASSWORD=vssecret" {
			foundPassword = true
		}
	}
	if !foundPassword {
		t.Errorf("expected PASSWORD env, got %v", spec.Env)
	}
}

func TestPodmanEngineYamlConfigFlavourImage(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	yamlFile := filepath.Join(t.TempDir(), "engine.yml")
	yamlContent := `
workloads:
  opencode:
    image: "registry.example/opencode:{{.flavour}}"
    fallback_image: "registry.example/opencode:latest"
    flavour_images:
      java: "registry.example/opencode-java:1.0"
    container_port: 4096
    mount_target: /workspace
    command: ["serve", "--flavour", "{{.flavour}}"]
    env:
      OPENCODE_SERVER_PASSWORD: "{{.oc_password}}"
      CUSTOM_LABEL: "wl-{{.workload_id}}"
`
	if err := os.WriteFile(yamlFile, []byte(yamlContent), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadPodmanConfig(yamlFile)
	if err != nil {
		t.Fatalf("loadPodmanConfig: %v", err)
	}
	eng, fake := newFakePodman(t)
	eng.cfg = cfg

	ctx := context.Background()
	workload := testWorkload("opencode")
	workload.Params["oc_flavour"] = "go"
	if err := eng.Start(ctx, workload); err != nil {
		t.Fatalf("Start: %v", err)
	}
	fake.mu.Lock()
	spec := fake.lastSpec
	fake.mu.Unlock()
	if spec.Image != "registry.example/opencode:go" {
		t.Errorf("image = %q, want flavour tag", spec.Image)
	}
	if len(spec.Command) != 3 || spec.Command[2] != "go" {
		t.Errorf("command = %v, want rendered flavour", spec.Command)
	}
	foundCustom := false
	for _, e := range spec.Env {
		if e == "CUSTOM_LABEL=wl-"+workload.Id.String() {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Errorf("expected rendered CUSTOM_LABEL env, got %v", spec.Env)
	}

	javaWorkload := testWorkload("opencode")
	javaWorkload.Params["oc_flavour"] = "java"
	if err := eng.Start(ctx, javaWorkload); err != nil {
		t.Fatalf("Start java: %v", err)
	}
	fake.mu.Lock()
	spec = fake.lastSpec
	fake.mu.Unlock()
	if spec.Image != "registry.example/opencode-java:1.0" {
		t.Errorf("flavour_images override = %q", spec.Image)
	}

	emptyFlavour := testWorkload("opencode")
	emptyFlavour.Params["oc_flavour"] = ""
	if err := eng.Start(ctx, emptyFlavour); err != nil {
		t.Fatalf("Start empty flavour: %v", err)
	}
	fake.mu.Lock()
	spec = fake.lastSpec
	fake.mu.Unlock()
	if spec.Image != "registry.example/opencode:latest" {
		t.Errorf("fallback image = %q", spec.Image)
	}
}

func TestPodmanEngineHealthUnknown(t *testing.T) {
	eng, _ := newFakePodman(t)
	up, err := eng.Health(context.Background(), testWorkload("opencode"))
	if err != nil || up {
		t.Fatalf("Health for unknown container = %v, %v; want false, nil", up, err)
	}
}
