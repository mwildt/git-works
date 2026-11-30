package workload

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"text/template"
	"uuid"
)

type RuntimeConfig struct {
	Type        string
	WorkloadId  uuid.UUID
	WorkspaceId uuid.UUID
	Basedir     string
	Host        string
	Port        int
	Username    string
	Password    string
}

func (c RuntimeConfig) Definition() (WorkloadDefinition, bool) {
	return DefinitionByType(c.Type)
}

func (c RuntimeConfig) BasicAuth() string {
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", c.Username, c.Password)))
}

func (c RuntimeConfig) Cookie() string {
	sum := sha256.Sum256([]byte(c.Password))
	return "key=" + hex.EncodeToString(sum[:])
}

func (c RuntimeConfig) UpstreamUrl() string {
	return fmt.Sprintf("http://%s:%d", c.Host, c.Port)
}

type Store struct {
	mu   sync.Mutex
	data map[uuid.UUID]*RuntimeConfig
}

func NewStore() *Store {
	return &Store{data: make(map[uuid.UUID]*RuntimeConfig)}
}

func (s *Store) Get(id uuid.UUID) (*RuntimeConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.data[id]
	return value, ok
}

func (s *Store) Put(c *RuntimeConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[c.WorkloadId] = c
}

func (s *Store) Delete(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, id)
}

func RenderConfigTemplate(templateFile string, targetFile string, vars map[string]string) error {
	raw, err := os.ReadFile(templateFile)
	if err != nil {
		return err
	}
	tpl, err := template.New(filepath.Base(templateFile)).Option("missingkey=error").Parse(string(raw))
	if err != nil {
		return fmt.Errorf("parse config template %s: %w", templateFile, err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars); err != nil {
		return fmt.Errorf("render config template %s: %w", templateFile, err)
	}
	if err := os.MkdirAll(filepath.Dir(targetFile), 0o755); err != nil {
		return err
	}
	return os.WriteFile(targetFile, buf.Bytes(), 0o644)
}
