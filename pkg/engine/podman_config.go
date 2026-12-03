package engine

import (
	"bytes"
	"fmt"
	"os"
	"text/template"

	"gopkg.in/yaml.v3"

	"gtihub.com/mwildt/git-works/pkg/config"
)

// podmanWorkloadConfig beschreibt pro Workload-Typ (opencode, vscode), wie
// der Container aussehen soll. Image/Command/Env duerfen text/template-Platz-
// halter mit den Workload-Params enthalten (z.B. {{.oc_port}}, {{.flavour}}).
type podmanWorkloadConfig struct {
	Image         string            `yaml:"image"`
	FallbackImage string            `yaml:"fallback_image"`
	FlavourImages map[string]string `yaml:"flavour_images"`
	ContainerPort int               `yaml:"container_port"`
	MountTarget   string            `yaml:"mount_target"`
	Command       []string          `yaml:"command"`
	Env           map[string]string `yaml:"env"`
}

type podmanEngineConfig struct {
	Workloads map[string]podmanWorkloadConfig `yaml:"workloads"`
}

// defaultPodmanConfig ist der eingebaute Fallback, wenn PODMAN_ENGINE_FILE
// nicht existiert. OPENCODE_IMAGE/VSCODE_IMAGE bleiben als Env-Override
// fuer das jeweilige Image wirksam.
func defaultPodmanConfig() podmanEngineConfig {
	return podmanEngineConfig{Workloads: map[string]podmanWorkloadConfig{
		"opencode": {
			Image:         config.GetEnv("OPENCODE_IMAGE", "ghcr.io/mwildt/git-works-opencode:latest"),
			ContainerPort: 4096,
			MountTarget:   "/workspace",
			Command:       []string{"serve", "--hostname", "0.0.0.0", "--port", "4096"},
			Env: map[string]string{
				"OPENCODE_SERVER_PASSWORD": "{{.oc_password}}",
				"OPENCODE_FLAVOUR":         "{{.oc_flavour}}",
				"GITLAB_TOKEN":             "{{.config_gitlab_token}}",
				"GW_MCP_KEY":               "{{.gw_mcp_key}}",
			},
		},
		"vscode": {
			Image:         config.GetEnv("VSCODE_IMAGE", "ghcr.io/mwildt/git-works-vscode:latest"),
			ContainerPort: 8080,
			MountTarget:   "/home/coder/project",
			Command:       []string{"--bind-addr", "0.0.0.0:8080", "/home/coder/project"},
			Env: map[string]string{
				"PASSWORD":     "{{.vscode_password}}",
				"GITLAB_TOKEN": "{{.config_gitlab_token}}",
			},
		},
	}}
}

// loadPodmanConfig laedt die YAML-Konfiguration. Existiert die Datei nicht,
// greift die eingebaute Default-Konfiguration.
func loadPodmanConfig(path string) (podmanEngineConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultPodmanConfig(), nil
		}
		return podmanEngineConfig{}, fmt.Errorf("podman engine config lesen: %w", err)
	}
	var cfg podmanEngineConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return podmanEngineConfig{}, fmt.Errorf("podman engine config parsen (%s): %w", path, err)
	}
	return cfg, nil
}

func renderTemplate(tpl string, vars map[string]string) (string, error) {
	t, err := template.New("").Option("missingkey=error").Parse(tpl)
	if err != nil {
		return "", fmt.Errorf("template parsen: %w", err)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, vars); err != nil {
		return "", fmt.Errorf("fehlende oder ungueltige Variable: %w", err)
	}
	return buf.String(), nil
}

// templateData stellt die Workload-Params plus Aliase (flavour, workload_id,
// workspace_id, port) fuer die Templates bereit.
func templateData(workload Workload) map[string]string {
	data := make(map[string]string, len(workload.Params)+4)
	for k, v := range workload.Params {
		data[k] = v
	}
	if v, ok := data["workloadId"]; ok && v != "" {
		data["workload_id"] = v
	}
	if v, ok := data["workspaceId"]; ok && v != "" {
		data["workspace_id"] = v
	}
	if v, ok := data["oc_port"]; ok && v != "" {
		data["port"] = v
	}
	// Aliase immer setzen (ggf. leer), damit Templates mit missingkey=error
	// gegen leere Werte rendern statt zu fehlschlagen.
	data["flavour"] = data["oc_flavour"]
	if _, ok := data["gw_mcp_key"]; !ok {
		data["gw_mcp_key"] = ""
	}
	if data["workload_id"] == "" {
		data["workload_id"] = workload.Id.String()
	}
	if data["workspace_id"] == "" {
		data["workspace_id"] = workload.WorkspaceId.String()
	}
	return data
}

// resolveImage bestimmt das Image: explizites Flavour-Image gewinnt, dann das
// Image-Template (Flavour landet z.B. im Tag via {{.flavour}}), dann das
// Fallback-Image (z.B. wenn der Flavour leer ist und der Tag leer wuerde).
func (wc podmanWorkloadConfig) resolveImage(data map[string]string) (string, error) {
	flavour := data["flavour"]
	if flavour != "" {
		if img, ok := wc.FlavourImages[flavour]; ok && img != "" {
			return img, nil
		}
	}
	if wc.Image != "" {
		img, err := renderTemplate(wc.Image, data)
		if err != nil {
			return "", err
		}
		if img != "" && img[len(img)-1] != ':' {
			return img, nil
		}
	}
	if wc.FallbackImage != "" {
		return renderTemplate(wc.FallbackImage, data)
	}
	return "", fmt.Errorf("kein image konfiguriert")
}

func (wc podmanWorkloadConfig) resolveCommand(data map[string]string) ([]string, error) {
	command := make([]string, 0, len(wc.Command))
	for _, part := range wc.Command {
		rendered, err := renderTemplate(part, data)
		if err != nil {
			return nil, err
		}
		command = append(command, rendered)
	}
	return command, nil
}

func (wc podmanWorkloadConfig) resolveEnv(data map[string]string) ([]string, error) {
	env := make([]string, 0, len(wc.Env))
	for key, tpl := range wc.Env {
		value, err := renderTemplate(tpl, data)
		if err != nil {
			return nil, fmt.Errorf("env %s: %w", key, err)
		}
		if value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env, nil
}

func (e *PodmanEngine) workloadConfig(workloadType string) (podmanWorkloadConfig, error) {
	if wc, ok := e.cfg.Workloads[workloadType]; ok {
		return wc, nil
	}
	return podmanWorkloadConfig{}, fmt.Errorf("unknown workload type %q", workloadType)
}

// containerPort liefert den Container-Port aus der Config, mit typweisem Fallback.
func (wc podmanWorkloadConfig) containerPort(workloadType string) (int, error) {
	if wc.ContainerPort > 0 {
		return wc.ContainerPort, nil
	}
	switch workloadType {
	case "opencode":
		return 4096, nil
	case "vscode":
		return 8080, nil
	}
	return 0, fmt.Errorf("unknown workload type %q", workloadType)
}

// mountTarget liefert das Mount-Ziel aus der Config, mit typweisem Fallback.
func (wc podmanWorkloadConfig) mountTarget(workloadType string) (string, error) {
	if wc.MountTarget != "" {
		return wc.MountTarget, nil
	}
	switch workloadType {
	case "opencode":
		return "/workspace", nil
	case "vscode":
		return "/home/coder/project", nil
	}
	return "", fmt.Errorf("unknown workload type %q", workloadType)
}
