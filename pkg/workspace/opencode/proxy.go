package opencode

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

	"gtihub.com/mwildt/git-works/pkg/runtime"
)

type ProxyManager struct {
	store        *Store
	staticFS     http.Dir
	staticServer http.Handler
	publisher    runtime.EventPublisher
}

func NewProxyManager(store *Store, dir string) *ProxyManager {
	fs := http.Dir(dir)
	return &ProxyManager{
		store:        store,
		staticFS:     fs,
		staticServer: http.FileServer(fs),
	}
}

func (m *ProxyManager) Proxy(ctx context.Context, workloadId uuid.UUID) (http.HandlerFunc, bool) {
	runtimeConfig, ok := m.store.Get(ctx, workloadId)
	if !ok {
		return nil, false
	}

	return func(writer http.ResponseWriter, request *http.Request) {
		m.store.Touch(ctx, workloadId)

		// Zuerst lokale Dateien prüfen
		path := request.URL.Path

		if path != "/" && request.Method == "GET" {

			file, err := m.staticFS.Open(path)
			if err == nil {

				info, statErr := file.Stat()
				file.Close()

				if statErr == nil && !info.IsDir() {
					slog.Default().Debug("serve file from static ressource", "path", path)
					writer.Header().Set("Cache-Control", "no-store")
					m.staticServer.ServeHTTP(writer, request)
					return
				}
			}
		}

		target, err := url.Parse(runtimeConfig.UpstreamUrl())
		if err != nil {
			slog.Default().Warn("invalid workload target url", "error", err)
			http.Error(writer, "invalid workload target url", http.StatusBadGateway)
			return
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(proxyRequest *httputil.ProxyRequest) {
				proxyRequest.SetURL(target)
				proxyRequest.Out.Host = proxyRequest.In.Host
				proxyRequest.SetXForwarded()
				proxyRequest.Out.SetBasicAuth(runtimeConfig.Username, runtimeConfig.Password)
				proxyRequest.Out.Header.Set("Accept-Encoding", "identity")
				slog.Default().Debug("pass reqeuest to downstream host", "path", path, "url", target.String())
			},
			FlushInterval: -1,
			ModifyResponse: func(resp *http.Response) error {
				contentType := resp.Header.Get("Content-Type")
				resp.Header.Set("Cache-Control", "no-store")

				if !strings.Contains(contentType, "text/html") {
					return nil
				}

				body, err := io.ReadAll(resp.Body)
				if err != nil {
					resp.Body.Close()
					return fmt.Errorf("read upstream body: %w", err)
				}
				resp.Body.Close()

				lower := bytes.ToLower(body)
				idx := bytes.LastIndex(lower, []byte("</body>"))
				if idx == -1 {
					resp.Body = io.NopCloser(bytes.NewReader(body))
					resp.ContentLength = int64(len(body))
					resp.Header.Set("Content-Length", fmt.Sprint(len(body)))
					return nil
				}
				const injectTag = "<script type=\"module\" crossorigin src=\"/.gw-mixin/index.js\" defer></script>"
				var out bytes.Buffer
				out.Write(body[:idx])
				out.WriteString(injectTag)
				out.Write(body[idx:])

				resp.Body = io.NopCloser(&out)
				resp.ContentLength = int64(out.Len())
				resp.Header.Set("Content-Length", fmt.Sprint(out.Len()))
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				slog.Default().Error("proxy error", "method", r.Method, "path", r.URL.Path, "error", err)
				if _, ok := errors.AsType[*net.OpError](err); ok {
					m.publisher.Publish(request.Context(), &WorkloadUpstreamFailedEvent{
						WorkloadId: workloadId,
						Url:        r.URL.String(),
					})
					http.RedirectHandler("/", http.StatusTemporaryRedirect)
				} else {
					http.Error(w, "workload unreachable", http.StatusBadGateway)
				}
			},
		}

		proxy.ServeHTTP(writer, request)

	}, true

}
