package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// DefaultConfigFile ist der Default-Pfad der YAML-Konfigurationsdatei.
const DefaultConfigFile = "config.yml"

var (
	once       sync.Once
	fileValues map[string]string
	loadErr    error
)

// ConfigFilePath liefert den Pfad der Konfigurationsdatei: Umgebungsvariable
// CONFIG_FILE, sonst DefaultConfigFile.
func ConfigFilePath() string {
	if v := os.Getenv("CONFIG_FILE"); v != "" {
		return v
	}
	return DefaultConfigFile
}

func ensureLoaded() {
	once.Do(func() {
		path := ConfigFilePath()
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				loadErr = fmt.Errorf("Konfigurationsdatei %s lesen: %w", path, err)
			}
			return
		}
		var raw map[string]any
		if err := yaml.Unmarshal(data, &raw); err != nil {
			loadErr = fmt.Errorf("Konfigurationsdatei %s parsen: %w", path, err)
			return
		}
		fileValues = make(map[string]string, len(raw))
		for k, v := range raw {
			fileValues[k] = stringify(v)
		}
	})
}

// LoadError gibt den Fehler beim Laden der Konfigurationsdatei zurueck
// (nil, wenn die Datei fehlt oder fehlerfrei geladen wurde).
func LoadError() error {
	ensureLoaded()
	return loadErr
}

func stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprintf("%v", t)
	}
}

// lookupVar loest Variablennamen auf: zuerst die Prozessumgebung, danach die
// Werte aus der Konfigurationsdatei.
func lookupVar(name string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok {
		return v, true
	}
	ensureLoaded()
	v, ok := fileValues[name]
	return v, ok
}

// expand ersetzt $VAR und ${VAR} in s. Nicht gesetzte Variablen werden durch
// den leeren String ersetzt.
func expand(s string) string {
	if !strings.Contains(s, "$") {
		return s
	}
	return os.Expand(s, func(name string) string {
		v, _ := lookupVar(name)
		return v
	})
}

// get liefert den effektiven Wert: Umgebungsvariable hat Vorrang vor der
// Konfigurationsdatei, diese vor dem Default. Das Ergebnis wird expandiert.
func get(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return expand(v)
	}
	ensureLoaded()
	if v, ok := fileValues[key]; ok && v != "" {
		return expand(v)
	}
	return expand(def)
}

func GetEnv(key, def string) string {
	return get(key, def)
}

func GetEnvInt(key string, def int) int {
	if n, err := strconv.Atoi(get(key, strconv.Itoa(def))); err == nil {
		return n
	}
	return def
}

func GetEnvBool(key string, def bool) bool {
	if b, err := strconv.ParseBool(get(key, strconv.FormatBool(def))); err == nil {
		return b
	}
	return def
}

func GetEnvDuration(key string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(get(key, def.String())); err == nil {
		return d
	}
	return def
}
