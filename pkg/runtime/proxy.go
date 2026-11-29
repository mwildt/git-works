package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"uuid"
)

type ProxyOptions struct {
	StaticDir string
	InjectTag string
}

func ProxyOptionsByType() map[string]ProxyOptions {
	options := make(map[string]ProxyOptions)
	for _, def := range definitions {
		options[def.Type] = ProxyOptions{
			StaticDir: def.ProxyStaticDir,
			InjectTag: def.ProxyInjectTag,
		}
	}
	return options
}

type ProxyManager struct {
	store     *Store
	options   map[string]ProxyOptions
	publisher EventPublisher
}

func NewProxyManager(store *Store, options map[string]ProxyOptions) *ProxyManager {
	return &ProxyManager{store: store, options: options}
}

func (m *ProxyManager) SetPublisher(publisher EventPublisher) {
	m.publisher = publisher
}

func (m *ProxyManager) Config(workloadId uuid.UUID) (*RuntimeConfig, bool) {
	return m.store.Get(workloadId)
}

func (m *ProxyManager) Proxy(ctx context.Context, workloadId uuid.UUID) (http.HandlerFunc, bool) {
	cfg, ok := m.store.Get(workloadId)
	if !ok {
		return nil, false
	}
	options := m.options[cfg.Type]
	staticDir := options.StaticDir
	var staticServer http.Handler
	if staticDir != "" {
		staticServer = http.FileServer(http.Dir(staticDir))
	}
	return func(writer http.ResponseWriter, request *http.Request) {
		path := request.URL.Path

		if staticServer != nil && path != "/" && request.Method == http.MethodGet {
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

		target, err := url.Parse(cfg.UpstreamUrl())
		if err != nil {
			slog.Default().Warn("invalid workload target url", "error", err)
			http.Error(writer, "invalid workload target url", http.StatusBadGateway)
			return
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(proxyRequest *httputil.ProxyRequest) {
				proxyRequest.SetURL(target)
				if cfg.Username != "" {
					proxyRequest.Out.SetBasicAuth(cfg.Username, cfg.Password)
				}
				proxyRequest.Out.Header.Set("Accept-Encoding", "identity")
				slog.Default().Debug("pass request to downstream host", "path", path, "url", target.String())
			},
			FlushInterval: -1,
			ModifyResponse: func(resp *http.Response) error {
				resp.Header.Set("Cache-Control", "no-store")

				if options.InjectTag == "" || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
					return nil
				}

				body, err := io.ReadAll(resp.Body)
				if err != nil {
					resp.Body.Close()
					return fmt.Errorf("read upstream body: %w", err)
				}
				resp.Body.Close()

				idx := bytes.LastIndex(bytes.ToLower(body), []byte("</body>"))
				if idx == -1 {
					resp.Body = io.NopCloser(bytes.NewReader(body))
					resp.ContentLength = int64(len(body))
					resp.Header.Set("Content-Length", fmt.Sprint(len(body)))
					return nil
				}
				var out bytes.Buffer
				out.Write(body[:idx])
				out.WriteString(options.InjectTag)
				out.Write(body[idx:])

				resp.Body = io.NopCloser(&out)
				resp.ContentLength = int64(out.Len())
				resp.Header.Set("Content-Length", fmt.Sprint(out.Len()))
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				slog.Default().Error("proxy error", "method", r.Method, "path", r.URL.Path, "error", err)
				if m.publisher != nil {
					if _, ok := errors.AsType[*net.OpError](err); ok {
						m.publisher.Publish(r.Context(), &WorkloadUpstreamFailedEvent{
							WorkloadId: workloadId,
							Url:        r.URL.String(),
						})
						http.RedirectHandler("/", http.StatusTemporaryRedirect).ServeHTTP(w, r)
						return
					}
				}
				http.Error(w, "workload unreachable", http.StatusBadGateway)
			},
		}

		proxy.ServeHTTP(writer, request)
	}, true
}

func (m *ProxyManager) SubPathProxy(prefix string, workloadId uuid.UUID) (http.Handler, bool) {
	cfg, ok := m.store.Get(workloadId)
	if !ok {
		return nil, false
	}
	target, err := url.Parse(cfg.UpstreamUrl())
	if err != nil {
		return nil, false
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	return http.StripPrefix(prefix, proxy), true
}
