# git-works

Web-Server und Proxy für [opencode](https://opencode.ai) – verwaltet Workspaces und Workloads
in isolierten Containern und stellt sie über GitLab-Tokens authentifiziert bereit.

## Überblick

- **Workspace-Verwaltung**: Projekte aus GitLab klonen, committen und pushen
- **Workload-Proxy**: Opencode-Instanzen (Container) werden pro Workspace gestartet und über den Server proxied
- **Authentifizierung**: wahlweise GitLab Personal Access Token (validiert gegen die GitLab-API) oder GitLab-OIDC (Authorization Code + PKCE, Refresh-Token serverseitig in der Session); Session via HttpOnly-Cookie (`gw_session`)
- **TLS**: Optional über Env-Variablen (siehe unten)

## Build & Start

```bash
go build -o git-works ./cmd/web
./git-works
```

Docker:

```bash
docker build -t git-works .
docker run -p 8080:8080 -v git-works-data:/data git-works
```

Der Opencode-Container wird über `opencode.containerfile` gebaut.

## Environment-Variablen

### Server

| Variable | Default | Beschreibung |
|---|---|---|
| `SERVER_ADDRESS` | `0.0.0.0:8080` | Listen-Adresse des Web-Servers |
| `TLS_CERT_FILE` | – | Pfad zum TLS-Zertifikat (PEM). Wenn gesetzt (zusammen mit `TLS_KEY_FILE`), startet der Server mit HTTPS |
| `TLS_KEY_FILE` | – | Pfad zum privaten TLS-Key (PEM) |
| `DATA_DIR` | `./data` | Basisverzeichnis für Workspace-Daten |
| `WORKSPACE_LOG` | `./data/workspace.v2.log` | Datei für das Workspace-Event-Log |

### GitLab

| Variable | Default | Beschreibung |
|---|---|---|
| `GITLAB_BASE_URL` | `https://gitlab.com` | Basis-URL der GitLab-Instanz (API-URL) |
| `GITLAB_ACTIONS_FILE` | `gitlab-http-actions.yml` | Konfiguration der verfügbaren GitLab-HTTP-Aktionen |
| `GITLAB_TOKEN` | – | Optionales server-seitiges GitLab-Token; wird als `config_gitlab_token` an die Workload-Aktionen übergeben |

### OIDC-Login (optional)

Ist nur aktiv, wenn `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` und eine Redirect-URI gesetzt sind. Als OIDC-Provider dient die GitLab-Instanz aus `GITLAB_BASE_URL` (Discovery über `/.well-known/openid-configuration`). In GitLab muss eine "Doorkeeper"-Anwendung mit der Redirect-URI registriert werden.

| Variable | Default | Beschreibung |
|---|---|---|
| `OIDC_CLIENT_ID` | – | Client-ID der GitLab-OIDC-Anwendung |
| `OIDC_CLIENT_SECRET` | – | Client-Secret der GitLab-OIDC-Anwendung (nur serverseitig) |
| `OIDC_SCOPES` | `openid profile email api offline_access` | Angeforderte Scopes; `offline_access` ist nötig für den Refresh-Token |
| `PUBLIC_BASE_URL` | – | Öffentliche Basis-URL des Servers, z.B. `https://works.example.com`; daraus wird die Redirect-URI abgeleitet |
| `OIDC_REDIRECT_URI` | `PUBLIC_BASE_URL + /api/auth/oidc/callback` | Redirect-URI der GitLab-Anwendung (override) |

### Git

| Variable | Default | Beschreibung |
|---|---|---|
| `SSH_ASKPASS` | `/usr/local/bin/git-askpass` | Pfad zum git-askpass-Helper (liefert den Token für git push) |
| `GIT_TOKEN` | – | GitLab-Token, der vom git-askpass-Helper gelesen wird |

### Workloads

Workload-Typen sind zentral in `pkg/workload/definition.go` registriert (Typ, Container-Label `workload.type`, Start/Stop/Health-Action, Proxy-Modus, Config-Template, Host-Env, Container-Name). Start/Stop/Health, Config-Rendering und Proxy-Erzeugung (`pkg/workload`) hängen nur vom Typ (Definition) und der Instanz (Workload-ID/Workspace-ID) ab – es gibt keine pro-Typ-Services mehr. Jeder Typ hat einen Proxy-Modus:

- `root` (OpenCode): Bei aktiver Session wird der komplette Pfad `/` an den Workload-Upstream geproxied (inkl. Static-Overlay). Nur Root-Workloads können über `/activate` in der Session aktiviert werden.
- `subpath` (VSCode, SSH): Der typ-spezifische Pfad `/-/workspace/{workspaceId}/workload/{workloadId}/{label}/` wird geproxied, das Präfix wird gestrippt. Subpath-Workloads werden nicht aktiviert, sondern direkt über ihren Pfad geöffnet. Diese Pfade sind immer erreichbar, auch wenn ein Root-Workload aktiv ist.

Beim Start wird pro Workload eine Config-Datei aus einem Template gerendert (`text/template`, `missingkey=error`) und in das Workspace-Verzeichnis geschrieben:

| Variable | Default | Beschreibung |
|---|---|---|
| `OPENCODE_REMOTE_HOST` | `127.0.0.1` | Host, unter dem die Opencode-/VSCode-Workloads erreichbar sind |
| `VSCODE_REMOTE_HOST` | `OPENCODE_REMOTE_HOST` | Host für VSCode-Workloads (Override möglich) |
| `WORKSPACE_START_PORT` | `9000` | Startport für die Portvergabe der Workloads |
| `OPENCODE_TEMPLATE_FILE` | `opencode.json` | Template für die Opencode-Konfiguration pro Workload (`opencode.<workloadId>.json`, z. B. mit `mcp`-Block) |
| `VSCODE_TEMPLATE_FILE` | `vscode.yml` | Template für die VSCode-/code-server-Konfiguration pro Workload (`vscode.<workloadId>.yaml`) |

Verfügbare Template-Variablen: `workloadId`, `workspaceId`, `host`, `port`, `username`, `password`.

### Mock-Server (`cmd/mock`)

| Variable | Default | Beschreibung |
|---|---|---|
| `SERVICE_ADRESS` | `:8999` | Listen-Adresse des Mock-Servers (Schreibweise im Code: `ADRESS`) |

Der Mock-Server stellt zusätzlich `GET /api/v4/user` (Token-Login) sowie einen kompletten OIDC-Provider (`/.well-known/openid-configuration`, `/oauth/authorize`, `/oauth/token`, `/oauth/userinfo`, `/oauth/revoke`) bereit. Lokal testbar mit `GITLAB_BASE_URL=http://localhost:8999`, `OIDC_CLIENT_ID=mock`, `OIDC_CLIENT_SECRET=mock` und `PUBLIC_BASE_URL=http://localhost:8080`. |

Hinweis: Der `Containerfile` setzt zusätzlich `PORT`, `WORKSPACE_BASE_DIR` und `STATIC_DIR` – diese werden vom Go-Code nicht gelesen. Bitte stattdessen `SERVER_ADDRESS` bzw. `DATA_DIR` setzen.

## HTTP-Endpunkte

| Methode & Pfad | Beschreibung |
|---|---|
| `GET /health` | Healthcheck |
| `POST /api/auth/token` | Login mit GitLab-Token, setzt Session-Cookie |
| `GET /api/auth/methods` | Verfügbare Login-Methoden (`token`, `oidc`) – steuert den Umschalter auf der Loginseite |
| `GET /api/auth/oidc/login` | Startet den OIDC-Flow (Redirect zu GitLab, PKCE + State-Cookies) |
| `GET /api/auth/oidc/callback` | OIDC-Callback: Code gegen Tokens tauschen, Session anlegen, Redirect auf `/` |
| `GET /api/auth/logout` | Session löschen; bei OIDC-Sessions werden Access-/Refresh-Token bei GitLab revoked |
| `GET /api/user` | Aktueller Benutzer |
| `GET /api/gitlab/project` | GitLab-Projekte suchen |
| `GET /api/gitlab/project/{projectid}/branches` | Branches eines Projekts |
| `GET /` | Web-UI (statisch aus `static/git-works`) |
| `GET /static/*` | Statische Assets |

| `PATCH /.git-works/session-mode` | Workspace-Mode der Session aktivieren/deaktivieren |
| `/` (mit aktiver Session + Root-Workload, z. B. OpenCode) | Proxy zum aktiven Workload am Root-Pfad |
| `/-/workspace/{workspaceId}/workload/{workloadId}/{label}/` | Subpath-Proxy zum Workload (Präfix wird gestrippt, z. B. `vscode`) |
| `POST /api/workload/state` | Meldung laufender Container (Label `workload.type`/`workload.id`); unbekannte Workloads werden gestoppt |

Workspace-/Projekt-/Workload-API (authentifiziert):

| Methode & Pfad | Beschreibung |
|---|---|
| `GET /api/workspace` | Workspaces auflisten |
| `POST /api/workspace` | Workspace anlegen |
| `GET /api/workspace/{workspaceId}` | Workspace-Detail |
| `DELETE /api/workspace/{workspaceId}` | Workspace löschen |
| `POST /api/workspace/{workspaceId}/init` | Workspace initialisieren |
| `POST /api/workspace/{workspaceId}/project` | Projekt (GitLab-Repo) hinzufügen |
| `DELETE /api/workspace/{workspaceId}/project/{projectId}` | Projekt entfernen |
| `GET /api/workspace/{workspaceId}/project/{projectId}/status` | Projekt-Status (git) |
| `POST /api/workspace/{workspaceId}/project/{projectId}/init` | Projekt klonen/init |
| `POST /api/workspace/{workspaceId}/project/{projectId}/commit` | Änderungen committen |
| `POST /api/workspace/{workspaceId}/project/{projectId}/push` | Branch pushen |
| `GET /api/workspace/{workspaceId}/workload/{workloadId}/status` | Workload-Status |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/init` | Workload initialisieren |
| `POST /api/workspace/{workspaceId}/{label}` | Workload eines Typs anlegen (z. B. `vscode`) |
| `GET /api/workspace/{workspaceId}/{label}` | Workload eines Typs inkl. Host/Port (aus dem Runtime-Store) |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/run` | Workload starten |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/stop` | Workload stoppen |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/activate` | Root-Workload (z. B. OpenCode) für die Session aktivieren; Subpath-Workloads (z. B. VSCode) werden abgelehnt |

## Entwicklung

```bash
go build ./...
go vet ./...
```

Struktur:

- `cmd/web` – der eigentliche Web-Server/Proxy
- `cmd/git-askpass` – git-askpass-Helper (liefert `GIT_TOKEN` an git)
- `cmd/mock` – Mock-Server für Entwicklung
- `pkg/actions` – GitLab-HTTP-Aktionen (`gitlab-http-actions.yml`)
- `pkg/auth` – Session-Management (Cookie-basiert)
- `pkg/git` – git-Wrapper (clone, commit, push)
- `pkg/gitlab` – GitLab-API-Client
- `pkg/runtime` – PortManager (Portvergabe der Workloads)
- `pkg/workload` – Workload-Definitionen (Registry), generischer Service (Start/Stop/Health über Actions, Config-Template-Rendering), Store, ProxyManager (root/subpath)
- `pkg/workspace` – Workspaces, Projekte, Workloads (Domain, Service, Repository, Controller)
