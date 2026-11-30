package workload

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"uuid"
)

func StaticDirsByType() map[string]string {
	dirs := make(map[string]string)
	for _, def := range definitions {
		if def.ProxyStaticDir != "" {
			dirs[def.Type] = def.ProxyStaticDir
		}
	}
	return dirs
}

type ProxyManager struct {
	store      *Store
	staticDirs map[string]string
	publisher  EventPublisher
}

func NewProxyManager(store *Store, staticDirs map[string]string) *ProxyManager {
	return &ProxyManager{store: store, staticDirs: staticDirs}
}

func (m *ProxyManager) SetPublisher(publisher EventPublisher) {
	m.publisher = publisher
}

func (m *ProxyManager) Config(workloadId uuid.UUID) (*RuntimeConfig, bool) {
	return m.store.Get(workloadId)
}

func newWorkloadProxy(cfg *RuntimeConfig, publisher EventPublisher) (*httputil.ReverseProxy, error) {
	target, err := url.Parse(cfg.UpstreamUrl())
	if err != nil {
		return nil, err
	}
	return &httputil.ReverseProxy{
		Rewrite: func(proxyRequest *httputil.ProxyRequest) {
			proxyRequest.SetURL(target)
			if cfg.Username != "" {
				proxyRequest.Out.SetBasicAuth(cfg.Username, cfg.Password)
			}
			proxyRequest.Out.Header.Set("Accept-Encoding", "identity")
			slog.Default().Debug("pass request to downstream host", "path", proxyRequest.In.URL.Path, "url", target.String())
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Default().Error("proxy error", "method", r.Method, "path", r.URL.Path, "error", err)
			if publisher != nil {
				if _, ok := errors.AsType[*net.OpError](err); ok {
					publisher.Publish(r.Context(), &WorkloadUpstreamFailedEvent{
						WorkloadId: cfg.WorkloadId,
						Url:        r.URL.String(),
					})
					http.RedirectHandler("/", http.StatusTemporaryRedirect).ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "workload unreachable", http.StatusBadGateway)
		},
	}, nil
}

// Handler erzeugt den http-Proxy für eine Workload-Instanz. Der Modus
// (root vs. subpath) ergibt sich dynamisch aus der Definition des Typs.
func (m *ProxyManager) Handler(ctx context.Context, workloadId uuid.UUID) (http.Handler, bool) {
	cfg, ok := m.store.Get(workloadId)
	if !ok {
		return nil, false
	}
	def, ok := cfg.Definition()
	if !ok {
		return nil, false
	}
	proxy, err := newWorkloadProxy(cfg, m.publisher)
	if err != nil {
		slog.Default().Warn("invalid workload target url", "error", err)
		return nil, false
	}
	if def.Mode == ProxyModeSubPath {
		prefix := def.RenderProxyPath(cfg.WorkspaceId, cfg.WorkloadId)
		slog.Default().Debug("subpath proxy", "prefix", prefix, "workloadId", workloadId)
		return http.StripPrefix(prefix, proxy), true
	}

	staticDir := m.staticDirs[cfg.Type]
	if staticDir == "" {
		return proxy, true
	}
	staticServer := http.FileServer(http.Dir(staticDir))
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path
		if path != "/" && request.Method == http.MethodGet {
			file, err := http.Dir(staticDir).Open(path)
			if err == nil {
				info, statErr := file.Stat()
				file.Close()
				if statErr == nil && !info.IsDir() {
					slog.Default().Debug("serve file from static ressource", "path", path)
					writer.Header().Set("Cache-Control", "no-store")
					staticServer.ServeHTTP(writer, request)
					return
				}
			}
		}
		proxy.ServeHTTP(writer, request)
	}), true
}
