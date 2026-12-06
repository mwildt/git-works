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

## Konfigurationsdatei (`config.yml`)

Alternativ (oder ergänzend) zu den Umgebungsvariablen kann die Konfiguration in einer YAML-Datei gepflegt werden. Der Pfad wird über `CONFIG_FILE` gesetzt (Default: `config.yml` im Arbeitsverzeichnis). Fehlt die Datei, greifen nur Env-Variablen und Defaults; ist sie vorhanden, aber fehlerhaft, beendet sich der Server mit einer Fehlermeldung.

Die Datei ist ein flaches Mapping der Env-Variablennamen auf Werte (Strings oder Skalare):

```yaml
SERVER_ADDRESS: "0.0.0.0:8080"
DATA_DIR: /data
WORKSPACE_START_PORT: 9000
WORKLOAD_IDLE_TIMEOUT: 90m
GITLAB_BASE_URL: https://gitlab.example.com
OIDC_REDIRECT_URI: "${PUBLIC_BASE_URL}/api/auth/oidc/callback"
```

**Rangfolge:** Umgebungsvariable > `config.yml` > eingebauter Default. Eine gesetzte (nicht leere) Env-Variable überschreibt also immer den Wert aus der Datei.

**Variablen:** Sowohl Env- als auch config.yml-Werte dürfen `$VAR` bzw. `${VAR}` enthalten. Die Auflösung erfolgt gegen die Prozessumgebung zuerst, danach gegen die Werte der config.yml; nicht gesetzte Variablen werden zu einem leeren String aufgelöst.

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

### Workloads / Opencode

| Variable | Default | Beschreibung |
|---|---|---|
| `WORKLOAD_HOST` | `127.0.0.1` | Host, unter dem die Workloads (Opencode/VSCode) erreichbar sind |
| `WORKSPACE_START_PORT` | `9000` | Startport für die Portvergabe der Workloads |
| `WORKLOAD_ENGINE` | `gitlab` | Engine zum Starten/Stoppen der Workloads: `gitlab` (GitLab-CI-Pipelines) oder `podman`/`socket` (lokale Container via Podman-Socket, siehe unten) |
| `OPENCODE_TEMPLATE_FILE` | `opencode.json` | Template-Datei für die Opencode-Konfiguration pro Workload |
| `OPENCODE_FLAVOURS` | `node,go,python,java` | Erlaubte Opencode-Flavours; pro Workspace wählbar, wird als `oc_flavour` an den Workload-Start übergeben |
| `VSCODE_TEMPLATE_FILE` | `vscode.json` | Template-Datei für die VSCode-Konfiguration pro Workload |

### Socket-Engine (`WORKLOAD_ENGINE=podman` bzw. `socket`)

Bei `WORKLOAD_ENGINE=podman` (Alias `socket`) werden Opencode-/VSCode-Workloads als lokale Container über die libpod-REST-API eines Podman-Unix-Sockets gestartet (Container-Name `gw-<typ>-<workloadId>`, Labels `workload.id`/`workload.type` für den serverseitigen Abgleich). Das Workspace-Verzeichnis (`DATA_DIR/<workspaceId>/workspace`) wird in den Container gemountet.

Image, Command, Env-Variablen, Container-Port und Mount-Ziel sind pro Workload-Typ in einer YAML-Datei konfigurierbar (`podman-engine.yml`, siehe `PODMAN_ENGINE_FILE`). Alle Werte dürfen `text/template`-Platzhalter mit den Workload-Params enthalten (z.B. `{{.oc_port}}`, `{{.workload_id}}`, `{{.flavour}}`). Der Opencode-Flavour landet per Default im Image-Tag (`image: "...-opencode:{{.flavour}}"`); alternativ kann `flavour_images` pro Flavour ein komplettes eigenes Image definieren. `fallback_image` greift, wenn der Flavour leer ist.

| Variable | Default | Beschreibung |
|---|---|---|
| `PODMAN_SOCKET` | `$XDG_RUNTIME_DIR/podman/podman.sock` (rootless) bzw. `/run/podman/podman.sock` | Pfad zum Podman-Socket; `unix://`-Präfix wird entfernt |
| `PODMAN_API_VERSION` | `v4.0.0` | libpod-API-Version für die REST-Pfade |
| `PODMAN_ENGINE_FILE` | `podman-engine.yml` | YAML-Konfiguration der Socket-Engine (Image/Command/Env/Port/Mount pro Workload-Typ); fehlt die Datei, greifen eingebaute Defaults |
| `OPENCODE_IMAGE` | `ghcr.io/mwildt/git-works-opencode:latest` | Image-Default für Opencode, falls keine YAML-Datei existiert |
| `VSCODE_IMAGE` | `ghcr.io/mwildt/git-works-vscode:latest` | Image-Default für VSCode, falls keine YAML-Datei existiert |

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
| `GET /api/gitlab/user` | GitLab-Nutzer suchen (`?search=...`) – Typeahead beim Einladen lesender Nutzer |
| `GET /` | Web-UI (statisch aus `static/git-works`) |
| `GET /static/*` | Statische Assets |

| `PATCH /.git-works/session-mode` | Workspace-Mode der Session aktivieren/deaktivieren |
| `/` (mit aktiver Session + Workload) | Proxy zum aktiven Opencode-Workload |
| `/-/workspace/{workspaceId}/workload/{workloadId}/vscode/` (mit Session) | Proxy zum VSCode-Workload im Sub-Path der App (VSCode kann nicht als aktiver Workload aktiviert werden) |

Workspace-/Projekt-/Workload-API (authentifiziert):

| Methode & Pfad | Beschreibung |
|---|---|
| `GET /api/workspace` | Workspaces auflisten |
| `GET /api/workload/running` | Anzahl laufender Workloads des aktuellen Nutzers, aus den nicht-persistenten Runtime-Events (`workload.started`/`workload.stopped`) in der User View abgeleitet – wird in der Kopfzeile angezeigt |
| `POST /api/workspace` | Workspace anlegen (optional `{"name": "..."}` im Body, ohne Name wird ein zufälliger erzeugt); dabei werden automatisch ein OpenCode- und ein VSCode-Workload erzeugt |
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
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/run` | Workload (Opencode-/VSCode-Container) starten |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/stop` | Workload stoppen |
| `POST /api/workspace/{workspaceId}/workload/{workloadId}/activate` | Workload für die Session aktivieren (nur OpenCode) |
| `POST /api/workspace/{workspaceId}/vscode` | VSCode-Workload anlegen |
| `GET /api/workspace/{workspaceId}/vscode` | VSCode-Workload-Konfiguration abrufen |
| `POST /api/mcp` | MCP-Server (Streamable HTTP / JSON-RPC) f&uuml;r Workloads, siehe unten |

## MCP-Server (`POST /api/mcp`)

git-works stellt einen [MCP](https://modelcontextprotocol.io)-Server bereit, den opencode im Workload-Container nutzen kann &ndash; damit ben&ouml;tigt opencode **keine Git-Credentials** mehr (kein `GITLAB_TOKEN` im Container n&ouml;tig).

- **Transport**: MCP Streamable HTTP (JSON-RPC 2.0, `POST /api/mcp`, Antworten als `application/json`)
- **Authentifizierung**: `Authorization: Bearer <workload-key>` &ndash; der Key des OpenCode-Workloads wird beim Start als Env-Variable `GW_MCP_KEY` in den Container gegeben (Template-Param `{{.gw_mcp_key}}`). Serverseitig wird dar&uuml;ber die aktive Session des Nutzers aufgel&ouml;st, sodass das GitLab-Token der Session verwendet wird.
- **Opencode-Konfiguration** (z.B. in `opencode.json`, `OPENCODE_TEMPLATE_FILE`):

```json
"mcp": {
  "git-works": {
    "type": "remote",
    "url": "http://host.containers.internal:8080/api/mcp",
    "headers": {
      "Authorization": "Bearer <GW_MCP_KEY>"
    }
  }
}
```

### Tools

| Tool | Beschreibung | Argumente |
|---|---|---|
| `git-fetch` | L&auml;dt neue &Auml;nderungen vom Git-Remote in das lokale Repository des Workspaces (`git fetch`, ohne Merge). Authentifizierung am Remote &uuml;bernimmt git-works serverseitig. | `path` (relativer Projekt-Pfad im Workspace, Default `"."`), `remote` (Default `"origin"`), `branch` (optional; ohne Angabe werden alle Refs gefetcht) |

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
- `pkg/git` – git-Wrapper (clone, fetch, commit, push)
- `pkg/gitlab` – GitLab-API-Client
- `pkg/mcp` – MCP-Server (Streamable HTTP) mit Workload-Tools (z.B. `git-fetch`)
- `pkg/workspace` – Workspaces, Projekte, Workloads (Domain, Service, Repository, Controller)
