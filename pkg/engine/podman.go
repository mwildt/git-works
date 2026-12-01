package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/config"
)

// PodmanEngine implementiert Engine ueber die libpod-REST-API eines lokalen
// Podman-Sockets (Unix-Socket). Workloads laufen als Container auf dem Host,
// identifiziert ueber die Labels "workload.id"/"workload.type" (serverseitiger
// Abgleich siehe POST /api/workload/state).
type PodmanEngine struct {
	socketPath string
	apiVersion string
	client     *http.Client
}

func NewPodmanEngine() *PodmanEngine {
	return newPodmanEngine(
		config.GetEnv("PODMAN_SOCKET", defaultPodmanSocket()),
		config.GetEnv("PODMAN_API_VERSION", "v4.0.0"),
	)
}

func newPodmanEngine(socket, apiVersion string) *PodmanEngine {
	socketPath := strings.TrimPrefix(socket, "unix://")
	apiVersion = strings.Trim(apiVersion, "/")
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", socketPath)
		},
	}
	return &PodmanEngine{
		socketPath: socketPath,
		apiVersion: apiVersion,
		client:     &http.Client{Transport: transport, Timeout: 60 * time.Second},
	}
}

func defaultPodmanSocket() string {
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		return path.Join(runtimeDir, "podman", "podman.sock")
	}
	return "/run/podman/podman.sock"
}

func (e *PodmanEngine) url(path string) string {
	return fmt.Sprintf("http://podman/%s/libpod%s", e.apiVersion, path)
}

func (e *PodmanEngine) do(ctx context.Context, method, url string, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := e.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, data, nil
}

func apiError(status int, body []byte) error {
	var parsed struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Message != "" {
		return fmt.Errorf("podman api error (status %d): %s", status, parsed.Message)
	}
	return fmt.Errorf("podman api error (status %d): %s", status, strings.TrimSpace(string(body)))
}

func containerName(workload Workload) string {
	return fmt.Sprintf("gw-%s-%s", workload.Type, workload.Id.String())
}

func imageFor(workloadType string) (string, error) {
	switch workloadType {
	case "opencode":
		return config.GetEnv("OPENCODE_IMAGE", "ghcr.io/mwildt/git-works-opencode:latest"), nil
	case "vscode":
		return config.GetEnv("VSCODE_IMAGE", "ghcr.io/mwildt/git-works-vscode:latest"), nil
	}
	return "", fmt.Errorf("unknown workload type %q", workloadType)
}

// containerPort ist der Port, auf dem der Workload im Container horcht
// (opencode serve: 4096, code-server: 8080).
func containerPort(workloadType string) (int, error) {
	switch workloadType {
	case "opencode":
		return 4096, nil
	case "vscode":
		return 8080, nil
	}
	return 0, fmt.Errorf("unknown workload type %q", workloadType)
}

func hostPort(workload Workload) (int, error) {
	raw := workload.Params["port"]
	if workload.Type == "opencode" {
		raw = workload.Params["oc_port"]
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port <= 0 {
		return 0, fmt.Errorf("missing or invalid host port in workload params")
	}
	return port, nil
}

func hostIP(workload Workload) string {
	if ip := workload.Params["oc_host"]; ip != "" {
		return ip
	}
	return config.GetEnv("WORKLOAD_HOST", "127.0.0.1")
}

// workspaceMount ist das Host-Verzeichnis des Workspaces, das in den
// Container gemountet wird (DATA_DIR/<workspaceId>/workspace, analog zu
// Workspace.WorkspaceDir()).
func workspaceMount(workload Workload) (string, error) {
	workspaceId := workload.Params["workspace_id"]
	if workspaceId == "" {
		workspaceId = workload.Params["workspaceId"]
	}
	if workspaceId == "" {
		workspaceId = workload.WorkspaceId.String()
	}
	source := path.Join(config.GetEnv("DATA_DIR", "./data"), workspaceId, "workspace")
	abs, err := filepath.Abs(source)
	if err != nil {
		return "", err
	}
	return abs, nil
}

func workloadEnv(workload Workload) []string {
	env := []string{}
	add := func(key, value string) {
		if value != "" {
			env = append(env, key+"="+value)
		}
	}
	switch workload.Type {
	case "opencode":
		add("OPENCODE_SERVER_PASSWORD", workload.Params["oc_password"])
		add("OPENCODE_FLAVOUR", workload.Params["oc_flavour"])
	case "vscode":
		add("PASSWORD", workload.Params["vscode_password"])
	}
	add("GITLAB_TOKEN", workload.Params["config_gitlab_token"])
	return env
}

func workloadCommand(workload Workload) []string {
	switch workload.Type {
	case "opencode":
		return []string{"serve", "--hostname", "0.0.0.0", "--port", "4096"}
	case "vscode":
		return []string{"--bind-addr", "0.0.0.0:8080", "/home/coder/project"}
	}
	return nil
}

func workloadMountTarget(workloadType string) (string, error) {
	switch workloadType {
	case "opencode":
		return "/workspace", nil
	case "vscode":
		return "/home/coder/project", nil
	}
	return "", fmt.Errorf("unknown workload type %q", workloadType)
}

type portMapping struct {
	HostIP        string `json:"host_ip,omitempty"`
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
}

type mountSpec struct {
	Type        string   `json:"type"`
	Source      string   `json:"source"`
	Destination string   `json:"destination"`
	Options     []string `json:"options"`
}

type createContainerRequest struct {
	Name         string            `json:"name"`
	Image        string            `json:"image"`
	Env          []string          `json:"env,omitempty"`
	Labels       map[string]string `json:"labels"`
	PortMappings []portMapping     `json:"portmappings,omitempty"`
	Mounts       []mountSpec       `json:"mounts,omitempty"`
	Command      []string          `json:"command,omitempty"`
}

func (e *PodmanEngine) Start(ctx context.Context, workload Workload) error {
	image, err := imageFor(workload.Type)
	if err != nil {
		return err
	}
	cPort, err := containerPort(workload.Type)
	if err != nil {
		return err
	}
	hPort, err := hostPort(workload)
	if err != nil {
		return err
	}
	source, err := workspaceMount(workload)
	if err != nil {
		return err
	}
	target, err := workloadMountTarget(workload.Type)
	if err != nil {
		return err
	}
	spec := createContainerRequest{
		Name:  containerName(workload),
		Image: image,
		Env:   workloadEnv(workload),
		Labels: map[string]string{
			"git-works.managed": "true",
			"workload.id":       workload.Id.String(),
			"workload.type":     workload.Type,
			"workspace.id":      workload.WorkspaceId.String(),
		},
		PortMappings: []portMapping{{
			HostIP:        hostIP(workload),
			HostPort:      hPort,
			ContainerPort: cPort,
			Protocol:      "tcp",
		}},
		Mounts: []mountSpec{{
			Type:        "bind",
			Source:      source,
			Destination: target,
			Options:     []string{"bind", "rw"},
		}},
		Command: workloadCommand(workload),
	}
	status, body, err := e.do(ctx, http.MethodPost, e.url("/containers/create"), spec)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		if err := e.remove(ctx, containerName(workload)); err != nil {
			return err
		}
		status, body, err = e.do(ctx, http.MethodPost, e.url("/containers/create"), spec)
		if err != nil {
			return err
		}
	}
	if status < 200 || status >= 300 {
		return apiError(status, body)
	}
	status, body, err = e.do(ctx, http.MethodPost, e.url("/containers/"+containerName(workload)+"/start"), nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return apiError(status, body)
	}
	return nil
}

func (e *PodmanEngine) Stop(ctx context.Context, workload Workload) error {
	name := containerName(workload)
	status, body, err := e.do(ctx, http.MethodPost, e.url("/containers/"+name+"/stop?t=5"), nil)
	if err != nil {
		return err
	}
	if status != http.StatusNotFound && (status < 200 || status >= 300) {
		return apiError(status, body)
	}
	return e.remove(ctx, name)
}

func (e *PodmanEngine) remove(ctx context.Context, name string) error {
	status, body, err := e.do(ctx, http.MethodDelete, e.url("/containers/"+name+"?force=true&v=true"), nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return nil
	}
	if status < 200 || status >= 300 {
		return apiError(status, body)
	}
	return nil
}

func (e *PodmanEngine) Health(ctx context.Context, workload Workload) (bool, error) {
	status, body, err := e.do(ctx, http.MethodGet, e.url("/containers/"+containerName(workload)+"/json"), nil)
	if err != nil {
		return false, err
	}
	if status == http.StatusNotFound {
		return false, nil
	}
	if status < 200 || status >= 300 {
		return false, apiError(status, body)
	}
	var inspect struct {
		State struct {
			Running bool   `json:"Running"`
			Status  string `json:"Status"`
		} `json:"State"`
	}
	if err := json.Unmarshal(body, &inspect); err != nil {
		return false, err
	}
	return inspect.State.Running, nil
}

// List ist synchron: alle gemanagten Container werden direkt an onListed
// gemeldet, der Abgleich erfolgt serverseitig (ReconcileListedWorkloads).
func (e *PodmanEngine) List(ctx context.Context, onListed func([]Workload)) error {
	status, body, err := e.do(ctx, http.MethodGet, e.url("/containers/json?all=true"), nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return apiError(status, body)
	}
	var containers []struct {
		Id     string            `json:"Id"`
		Names  []string          `json:"Names"`
		Labels map[string]string `json:"Labels"`
		State  string            `json:"State"`
	}
	if err := json.Unmarshal(body, &containers); err != nil {
		return err
	}
	workloads := make([]Workload, 0, len(containers))
	for _, c := range containers {
		if c.Labels["git-works.managed"] != "true" {
			continue
		}
		workloadId, err := uuid.Parse(c.Labels["workload.id"])
		if err != nil {
			continue
		}
		workspaceId, _ := uuid.Parse(c.Labels["workspace.id"])
		workloads = append(workloads, Workload{
			Id:          workloadId,
			WorkspaceId: workspaceId,
			Type:        c.Labels["workload.type"],
		})
	}
	onListed(workloads)
	return nil
}
