package vscode

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/workspace/domain"
)

type ProxyManager struct {
	store *Store
}

func NewProxyManager(store *Store) *ProxyManager {
	return &ProxyManager{
		store: store,
	}
}

type WorkloadLookup interface {
	WorkloadById(ctx context.Context, workspaceId uuid.UUID, workloadId uuid.UUID) (*domain.Workspace, domain.Workload, error)
}

// SetUp registriert den Sub-Path-Proxy des VSCode-Workloads. Im Gegensatz zu
// opencode wird VSCode nicht als aktiver Workload auf "/" aktiviert, sondern
// laeuft hinter einem Sub-Path der App ("/-/...").
func (m *ProxyManager) SetUp(api *http.ServeMux, lookup WorkloadLookup) {
	api.HandleFunc("/-/workspace/{workspaceId}/workload/{workloadId}/vscode/", func(writer http.ResponseWriter, request *http.Request) {
		workspaceId, err := uuid.Parse(request.PathValue("workspaceId"))
		if err != nil {
			http.Error(writer, "invalid workspaceId", http.StatusBadRequest)
			return
		}

		workloadId, err := uuid.Parse(request.PathValue("workloadId"))
		if err != nil {
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}

		_, workload, err := lookup.WorkloadById(request.Context(), workspaceId, workloadId)
		if err != nil {
			http.Error(writer, "invalid workloadId", http.StatusBadRequest)
			return
		}
		if workload.Type != "VSCode" {
			http.Error(writer, "not a vscode workload", http.StatusBadRequest)
			return
		}

		prefix := fmt.Sprintf(
			"/-/workspace/%s/workload/%s/vscode",
			workspaceId.String(),
			workloadId.String(),
		)

		proxy, ok := m.Proxy(request.Context(), workloadId, prefix)
		if !ok {
			http.Error(writer, "vscode workload is not running", http.StatusBadGateway)
			return
		}
		proxy.ServeHTTP(writer, request)
	})
}

// Proxy liefert einen Handler fuer den Sub-Path des Workloads (prefix).
func (m *ProxyManager) Proxy(ctx context.Context, workloadId uuid.UUID, prefix string) (http.HandlerFunc, bool) {
	runtimeConfig, ok := m.store.Get(ctx, workloadId)
	if !ok {
		return nil, false
	}

	return func(writer http.ResponseWriter, request *http.Request) {
		m.store.Touch(ctx, workloadId)

		target, err := url.Parse(runtimeConfig.UpstreamUrl())
		if err != nil {
			slog.Default().Warn("invalid vscode workload target url", "error", err)
			http.Error(writer, "invalid workload target url", http.StatusBadGateway)
			return
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(proxyRequest *httputil.ProxyRequest) {
				out := proxyRequest.Out
				out.URL.Path = strings.TrimPrefix(out.URL.Path, prefix)
				if out.URL.Path == "" {
					out.URL.Path = "/"
				}
				out.URL.RawPath = ""
				proxyRequest.SetURL(target)
				proxyRequest.SetXForwarded()
				out.Header.Set("Accept-Encoding", "identity")
				out.Header.Set("X-Forwarded-Prefix", prefix)
				slog.Default().Debug("pass request to downstream host", "path", out.URL.Path, "url", target.String())
			},
			FlushInterval: -1,
			ModifyResponse: func(resp *http.Response) error {
				resp.Header.Set("Cache-Control", "no-store")

				if location := resp.Header.Get("Location"); strings.HasPrefix(location, "/") && !strings.HasPrefix(location, prefix+"/") {
					resp.Header.Set("Location", prefix+location)
				}

				contentType := resp.Header.Get("Content-Type")
				if !strings.Contains(contentType, "text/html") && !strings.Contains(contentType, "text/css") {
					return nil
				}

				body, err := io.ReadAll(resp.Body)
				if err != nil {
					resp.Body.Close()
					return fmt.Errorf("read upstream body: %w", err)
				}
				resp.Body.Close()

				body = prefixRootRelativePaths(body, prefix)

				resp.Body = io.NopCloser(bytes.NewReader(body))
				resp.ContentLength = int64(len(body))
				resp.Header.Set("Content-Length", fmt.Sprint(len(body)))
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				slog.Default().Error("vscode proxy error", "method", r.Method, "path", r.URL.Path, "error", err)
				http.Error(w, "workload unreachable", http.StatusBadGateway)
			},
		}

		proxy.ServeHTTP(writer, request)

	}, true

}

// prefixRootRelativePaths haengt den Sub-Path an root-absolute URLs
// (href="/...", src="/...", url("/...")), damit Assets ueber den Proxy
// geladen werden. Protokoll-relative URLs ("//...") bleiben unveraendert.
func prefixRootRelativePaths(body []byte, prefix string) []byte {
	markers := []string{"href=\"", "src=\"", "action=\"", "url(\"", "url('"}
	var out bytes.Buffer
	i := 0
	for i < len(body) {
		matched := false
		for _, marker := range markers {
			if bytes.HasPrefix(body[i:], []byte(marker)) && i+len(marker) < len(body) && body[i+len(marker)] == '/' && body[i+len(marker)+1] != '/' {
				out.WriteString(marker)
				out.WriteString(prefix)
				i += len(marker)
				matched = true
				break
			}
		}
		if !matched {
			out.WriteByte(body[i])
			i++
		}
	}
	return out.Bytes()
}
