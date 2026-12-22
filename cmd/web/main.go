package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
	"uuid"

	"gtihub.com/mwildt/git-works/pkg/actions"
	"gtihub.com/mwildt/git-works/pkg/auth"
	"gtihub.com/mwildt/git-works/pkg/config"
	"gtihub.com/mwildt/git-works/pkg/engine"
	"gtihub.com/mwildt/git-works/pkg/events"
	"gtihub.com/mwildt/git-works/pkg/git"
	"gtihub.com/mwildt/git-works/pkg/gitlab"
	"gtihub.com/mwildt/git-works/pkg/misc"
	"gtihub.com/mwildt/git-works/pkg/runtime"
	"gtihub.com/mwildt/git-works/pkg/user"
	workspaces "gtihub.com/mwildt/git-works/pkg/workspace"
	"gtihub.com/mwildt/git-works/pkg/workspace/opencode"
	"gtihub.com/mwildt/git-works/pkg/workspace/vscode"
)

type configuration struct {
	Host    string
	TLSCert string
	TLSKey  string
	UseTLS  bool
}

func assetVersion() string {
	if v := strings.TrimSpace(config.GetEnv("APP_VERSION", "")); v != "" {
		return v
	}
	if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			return v
		}
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

func registerWebUIRoutes(mux *http.ServeMux, version string) {
	cacheControl := func(v string) string {
		if v == version {
			return "public, max-age=31536000, immutable"
		}
		return "no-cache"
	}

	unversionedFS := http.StripPrefix("/static/", http.FileServer(http.Dir("./static/git-works")))
	mux.Handle("GET /static/{v}/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl(r.PathValue("v")))
		http.StripPrefix("/static/"+r.PathValue("v")+"/", http.FileServer(http.Dir("./static/git-works"))).ServeHTTP(w, r)
	}))

	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		unversionedFS.ServeHTTP(w, r)
	}))

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		index, err := os.ReadFile(path.Join("./static/git-works", "index.html"))
		if err != nil {
			http.Error(w, "index.html not found", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(bytes.Replace(index, []byte(`src="/static/index.js"`), []byte(`src="/static/`+version+`/index.js"`), 1))
	})
}

func registerOpencodeGitRoutes(mux *http.ServeMux, api http.Handler, sessions *auth.Manager, uiDir string) {
	mux.Handle("GET /.git-works/context", sessions.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		session, ok := auth.ReadSession(request.Context())
		if !ok {
			http.Error(writer, "invalid session", http.StatusUnauthorized)
			return
		}
		if session.ActiveWorkload.WorkspaceId == uuid.Nil() || session.ActiveWorkload.WorkloadId == uuid.Nil() {
			http.Error(writer, "no active opencode workload", http.StatusConflict)
			return
		}
		misc.SendJson(writer, http.StatusOK, struct {
			WorkspaceId uuid.UUID `json:"workspaceId"`
			WorkloadId  uuid.UUID `json:"workloadId"`
		}{
			WorkspaceId: session.ActiveWorkload.WorkspaceId,
			WorkloadId:  session.ActiveWorkload.WorkloadId,
		})
	})))
	mux.Handle("/.git-works/api/", sessions.Authenticated(http.StripPrefix("/.git-works", api)))
	ui := http.StripPrefix("/.git-works/ui/", http.FileServer(http.Dir(uiDir)))
	mux.Handle("GET /.git-works/ui/", sessions.Authenticated(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Cache-Control", "no-store")
		ui.ServeHTTP(writer, request)
	})))
}

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	if err := config.LoadError(); err != nil {
		log.Fatal(err)
	}

	appConfig := &configuration{
		Host: config.GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"),
	}
	appConfig.TLSCert = config.GetEnv("TLS_CERT_FILE", "")
	appConfig.TLSKey = config.GetEnv("TLS_KEY_FILE", "")
	appConfig.UseTLS = appConfig.TLSCert != "" && appConfig.TLSKey != ""

	opencodeActions, err := actions.NewHttpActions(config.GetEnv("GITLAB_ACTIONS_FILE", "gitlab-http-actions.yml"))
	if err != nil {
		log.Fatal(err)
	}

	slog.Info("startup-info",
		"CONFIG_FILE", config.ConfigFilePath(),
		"SERVER_ADDRESS", config.GetEnv("SERVER_ADDRESS", "0.0.0.0:8080"),
		"DATA_DIR", config.GetEnv("DATA_DIR", "./data"),
		"GITLAB_ACTIONS_FILE", config.GetEnv("GITLAB_ACTIONS_FILE", "gitlab-http-actions.yml"),
		"GITLAB_BASE_URL", config.GetEnv("GITLAB_BASE_URL", "https://gitlab.com"),
		"SSH_ASKPASS", config.GetEnv("SSH_ASKPASS", "/usr/local/bin/git-askpass"),
		"WORKLOAD_HOST", config.GetEnv("WORKLOAD_HOST", "127.0.0.1"),
		"WORKLOAD_IDLE_TIMEOUT", config.GetEnv("WORKLOAD_IDLE_TIMEOUT", ""),
		"WORKLOAD_IDLE_CHECK_INTERVAL", config.GetEnv("WORKLOAD_IDLE_CHECK_INTERVAL", ""),
	)

	sessionManager := auth.NewSessionManager()

	rootHandler := http.NewServeMux()
	opencodeHandler := http.NewServeMux()

	dispatcher := events.NewDispatcher()
	gitClient := git.NewGit()

	portmanager := runtime.NewPortManager(config.GetEnvInt("WORKSPACE_START_PORT", 9000))
	//dispatcher.RegisterFunc(portmanager.Handle)

	// **********************************************************+
	// Gitlab Init
	// **********************************************************+
	gitlabBaseURL := config.GetEnv("GITLAB_BASE_URL", "https://gitlab.com")
	gitlabClient := gitlab.NewClient(gitlabBaseURL)

	// **********************************************************+
	// OIDC Init (optional, gegen die GitLab-Instanz als Provider)
	// **********************************************************+
	oidcConfig := auth.OIDCConfig{
		ClientID:      config.GetEnv("OIDC_CLIENT_ID", ""),
		ClientSecret:  config.GetEnv("OIDC_CLIENT_SECRET", ""),
		Scopes:        config.GetEnv("OIDC_SCOPES", auth.DefaultOIDCScopes),
		PublicBaseURL: config.GetEnv("PUBLIC_BASE_URL", ""),
		RedirectURI:   config.GetEnv("OIDC_REDIRECT_URI", ""),
	}
	if oidcConfig.RedirectURI == "" && oidcConfig.PublicBaseURL != "" {
		oidcConfig.RedirectURI = strings.TrimSuffix(oidcConfig.PublicBaseURL, "/") + "/api/auth/oidc/callback"
	}
	var oidcClient *auth.OIDCClient
	if oidcConfig.Enabled() {
		oidcClient = auth.NewOIDCClient(gitlabBaseURL, oidcConfig)
		slog.Default().Info("oidc login enabled", "issuer", gitlabBaseURL, "redirect_uri", oidcConfig.RedirectURI, "scopes", oidcConfig.Scopes)
	} else {
		slog.Default().Info("oidc login disabled (OIDC_CLIENT_ID, OIDC_CLIENT_SECRET und PUBLIC_BASE_URL/OIDC_REDIRECT_URI nicht vollstaendig gesetzt)")
	}
	tokenProvider := gitlab.NewTokenProvider(sessionManager, oidcClient)

	auth.NewController(sessionManager, oidcClient, appConfig.UseTLS).SetUp(rootHandler)
	gitlab.NewController(gitlabClient, sessionManager, tokenProvider).SetUp(rootHandler)

	// **********************************************************+
	// Workspace Init
	// **********************************************************+

	workloadEngine, err := engine.NewFromEnv(opencodeActions)
	if err != nil {
		log.Fatal(err)
	}
	slog.Default().Info("workload engine selected", "engine", config.GetEnv("WORKLOAD_ENGINE", "gitlab"))

	opencodeStore := opencode.NewStore()
	opencodeService := opencode.NewService(opencodeStore, portmanager, workloadEngine)
	opencodeProxyManager := opencode.NewProxyManager(opencodeStore, "./static/opencode/")

	vscodeStore := vscode.NewStore()
	vscodeService := vscode.NewService(vscodeStore, portmanager, workloadEngine)
	vscodeProxyManager := vscode.NewProxyManager(vscodeStore)

	var workspaceService *workspaces.Service
	workspaceRepo := func() (workspaceRepo *workspaces.Repository) {
		logFile := config.GetEnv("WORKSPACE_LOG", "./data/workspace.v2.log")

		workspaceRepo, err := workspaces.NewRepository(logFile, dispatcher)
		if err != nil {
			log.Fatal(err)
		}

		userRepo, err := user.NewRepository(workspaceRepo.Store())
		if err != nil {
			log.Fatal(err)
		}

		workspaceView := workspaces.NewUserWorkspacesView()
		dispatcher.RegisterFunc(workspaceView.Handle)

		workspaceInit := workspaces.NewWorkloadInitializer(workspaceRepo)
		dispatcher.RegisterFunc(workspaceInit.Handle)

		projectCreateListener := workspaces.NewProjectCreateListener(workspaceRepo, gitClient, tokenProvider)
		dispatcher.RegisterFunc(projectCreateListener.Handle)

		workspaceService = workspaces.NewService(workspaceRepo, userRepo, gitClient, tokenProvider, opencodeService, vscodeService)

		if workspaceController, err := workspaces.NewController(workspaceRepo, workspaceService, sessionManager, workspaceView); err != nil {
			log.Fatal(err)
		} else {
			workspaceController.SetUp(rootHandler)
		}

		return workspaceRepo
	}()

	registerOpencodeGitRoutes(opencodeHandler, rootHandler, sessionManager, "./static/git-works")

	// **********************************************************+
	// und jetzt das Replay ALLER Events starten
	// **********************************************************+
	if err = workspaceRepo.Replay(); err != nil {
		log.Fatal(err)
	}

	// **********************************************************+
	// Idle-Reaper: stoppt Workloads (opencode + vscode) nach
	// WORKLOAD_IDLE_TIMEOUT ohne letzten Touch (Start/Proxy)
	// **********************************************************+
	idleTimeout := workspaces.IdleTimeout()
	idleInterval := config.GetEnvDuration("WORKLOAD_IDLE_CHECK_INTERVAL", time.Minute)
	workloadReaper := workspaces.NewWorkloadReaper(idleTimeout, idleInterval,
		workspaces.IdleSource{
			Activities: opencodeStore.Activities,
			Stop: func(ctx context.Context, workloadId uuid.UUID) error {
				return opencodeService.StopWorkload(ctx, opencode.OpencodeCommand{WorkloadId: workloadId})
			},
			Remove: opencodeStore.Remove,
		},
		workspaces.IdleSource{
			Activities: vscodeStore.Activities,
			Stop: func(ctx context.Context, workloadId uuid.UUID) error {
				return vscodeService.StopWorkload(ctx, vscode.VscodeCommand{WorkloadId: workloadId})
			},
			Remove: vscodeStore.Remove,
		},
	)
	go workloadReaper.Run(context.Background())

	// **********************************************************+
	// VSCode laeuft nicht als aktivierter Workload auf "/", sondern
	// auf einem Proxy im Sub-Path der App: /-/workspace/.../workload/.../vscode/
	// (Route wird im vscode-Paket registriert)
	// **********************************************************+
	vscodeHandler := http.NewServeMux()
	vscodeProxyManager.SetUp(vscodeHandler, workspaceRepo)

	opencodeHandler.HandleFunc("PATCH /.git-works/session-mode", func(writer http.ResponseWriter, request *http.Request) {
		cookie, err := request.Cookie(auth.SessionCookieName)
		if err != nil {
			slog.Default().Warn("cookie not found")
			http.Error(writer, "invalid cookie", http.StatusUnauthorized)
			return
		}

		var location struct {
			Location string `json:"location"`
		}

		session, ok := auth.ReadSession(request.Context())
		if ok {
			location.Location = session.ActiveWorkload.Location
		}

		if err := sessionManager.ActivateWorkspace(cookie.Value, auth.WorkloadReference{}); err != nil {
			slog.Default().Warn("cookie not found")
			http.Error(writer, "invalid cookie", http.StatusBadRequest)
			return
		}

		misc.SendJson(writer, http.StatusAccepted, location)

	})

	opencodeHandler.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
		slog.Debug("proxy request", "PATH", request.URL.Path)

		session, ok := auth.ReadSession(request.Context())
		if !ok {
			http.Error(writer, "not found", http.StatusForbidden)
			return
		}

		workloadId := session.ActiveWorkload.WorkloadId
		proxy, ok := opencodeProxyManager.Proxy(request.Context(), workloadId)
		if !ok {
			sessionManager.ActivateWorkspace(session.Id, auth.NilWorkloadReference())
			http.Redirect(writer, request, "/", http.StatusFound)
			return
		}

		proxy.ServeHTTP(writer, request)
		return
	})

	rootHandler.HandleFunc("POST /api/auth/token", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		token := gitlab.Token{
			Value:     body.Token,
			TokenType: "PRIVATE-TOKEN",
		}
		user, err := gitlabClient.GetUser(token)
		if err != nil {
			slog.Default().Error("unable to get user", "error", err)
			http.Error(w, "unknown", http.StatusUnauthorized)
			return
		}
		session, err := sessionManager.CreateSession(user.Username, auth.AuthMethodToken)
		if err != nil {
			http.Error(w, "invalid JSON", http.StatusUnauthorized)
			return
		}
		sessionManager.PutValue(session.Id, gitlab.TokenKey, token)

		slog.Default().Info("token introspection success", "username", session.Username)
		http.SetCookie(w, &http.Cookie{
			Name:     auth.SessionCookieName,
			Value:    session.Id,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			MaxAge:   int(12 * time.Hour.Seconds()),
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	})

	rootHandler.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	version := assetVersion()
	slog.Default().Info("serving web UI", "assetVersion", version)
	registerWebUIRoutes(rootHandler, version)

	go func() {
		time.Sleep(1 * time.Second)
		if err := workloadEngine.List(context.Background(), func(workloads []engine.Workload) {
			workspaceService.ReconcileListedWorkloads(context.Background(), workloads)
		}); err != nil {
			slog.Default().Error("unable to list workloads", "error", err)
		}

	}()

	srv := &http.Server{
		Addr: appConfig.Host,
		Handler: withTraceLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			slog.Default().Debug("request", "path", r.URL.Path)
			if strings.HasPrefix(r.URL.Path, "/-/") {
				sessionManager.Authenticated(vscodeHandler).ServeHTTP(w, r)
				return
			}
			if cookie, err := r.Cookie(auth.SessionCookieName); err == http.ErrNoCookie {
				rootHandler.ServeHTTP(w, r)
			} else if session, err := sessionManager.Validate(cookie.Value); err != nil {
				rootHandler.ServeHTTP(w, r)
			} else if session.ActiveWorkload != auth.NilWorkloadReference() {
				// hier noch einen healthcheck ausführen ??
				sessionManager.Authenticated(opencodeHandler).ServeHTTP(w, r)
			} else {
				rootHandler.ServeHTTP(w, r)
			}
		})),
		DisableGeneralOptionsHandler: false,
		TLSConfig:                    nil,
		ReadTimeout:                  30 * time.Second,
		ReadHeaderTimeout:            10 * time.Second,
		IdleTimeout:                  120 * time.Second,
	}

	slog.Default().Info("starting server", slog.String("host", appConfig.Host), slog.Bool("tls", appConfig.UseTLS))
	var serverErr error
	if appConfig.UseTLS {
		serverErr = srv.ListenAndServeTLS(appConfig.TLSCert, appConfig.TLSKey)
	} else {
		serverErr = srv.ListenAndServe()
	}
	if serverErr != nil && serverErr != http.ErrServerClosed {
		slog.Default().Error("server error", "error", serverErr)
		os.Exit(1)
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status = status
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return h.Hijack()
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func withTraceLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		slog.Default().Info("http request", "method", r.Method, "path", r.URL.Path, "status", recorder.status, "duration", time.Since(start).String(), "remote", r.RemoteAddr)
	})
}
