package workload

import (
	"fmt"
	"strings"
	"uuid"
)

type ProxyMode string

const (
	ProxyModeRoot    ProxyMode = "root"
	ProxyModeSubPath ProxyMode = "subpath"
)

type WorkloadDefinition struct {
	Type              string
	Label             string
	StartAction       string
	StopAction        string
	HealthAction      string
	Mode              ProxyMode
	ProxyPath         string
	ProxyStaticDir    string
	HostEnv           string
	NamePattern       string
	TemplateEnv       string
	TemplateDefault   string
	ConfigFilePattern string
}

var definitions = []WorkloadDefinition{
	{
		Type:              "OpenCode",
		Label:             "opencode",
		StartAction:       "opencode.start",
		StopAction:        "opencode.stop",
		HealthAction:      "opencode.health",
		Mode:              ProxyModeRoot,
		ProxyPath:         "/",
		ProxyStaticDir:    "./static/opencode/",
		HostEnv:           "OPENCODE_REMOTE_HOST",
		NamePattern:       "OC_%s",
		TemplateEnv:       "OPENCODE_TEMPLATE_FILE",
		TemplateDefault:   "opencode.json",
		ConfigFilePattern: "opencode.%s.json",
	},
	{
		Type:              "VSCode",
		Label:             "vscode",
		StartAction:       "VSCODE_START",
		StopAction:        "VSCODE_STOP",
		HealthAction:      "vscode.health",
		Mode:              ProxyModeSubPath,
		ProxyPath:         "/-/workspace/{workspaceId}/workload/{workloadId}/vscode",
		HostEnv:           "VSCODE_REMOTE_HOST",
		NamePattern:       "VSCODE_%s",
		TemplateEnv:       "VSCODE_TEMPLATE_FILE",
		TemplateDefault:   "vscode.yml",
		ConfigFilePattern: "vscode.%s.yaml",
	},
	{
		Type:        "SSH",
		Label:       "ssh",
		StartAction: "SSH_START",
		StopAction:  "SSH_STOP",
		Mode:        ProxyModeSubPath,
		ProxyPath:   "/-/workspace/{workspaceId}/workload/{workloadId}/ssh",
		NamePattern: "SSH_%s",
	},
}

func Definitions() []WorkloadDefinition {
	return definitions
}

func DefinitionByType(workloadType string) (WorkloadDefinition, bool) {
	for _, def := range definitions {
		if def.Type == workloadType {
			return def, true
		}
	}
	return WorkloadDefinition{}, false
}

func DefinitionByLabel(label string) (WorkloadDefinition, bool) {
	for _, def := range definitions {
		if def.Label == label {
			return def, true
		}
	}
	return WorkloadDefinition{}, false
}

func (d WorkloadDefinition) ConfigFileName(workloadId uuid.UUID) string {
	return fmt.Sprintf(d.ConfigFilePattern, workloadId.String())
}

func (d WorkloadDefinition) ContainerName(workloadId uuid.UUID) string {
	return fmt.Sprintf(d.NamePattern, workloadId.String())
}

func (d WorkloadDefinition) RenderProxyPath(workspaceId, workloadId uuid.UUID) string {
	replacer := strings.NewReplacer(
		"{workspaceId}", workspaceId.String(),
		"{workloadId}", workloadId.String(),
	)
	return replacer.Replace(d.ProxyPath)
}
