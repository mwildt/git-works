import { LitElement, html, css } from '../lit.js';
import { fetchDownload } from '../download.js';
import './atomic/badge.js';
import './atomic/button.js';
import './atomic/icon.js';
import './atomic/error-message.js';
import './atomic/input.js';
import './commit-form.js';

customElements.define('gw-workspace-project', class extends LitElement {

    static properties = {
        status: {},
        project: {},
        commit: {},
        workspaceId: {},
        readOnly: { type: Boolean },
        committing: {},
        showCommits: { type: Boolean },
        showGit: { type: Boolean },
        confirmDelete: { type: Boolean },
        showDownload: { type: Boolean },
        waiting: { type: Boolean }
    };

    static styles = css`
        .commits {
            margin: 8px 0;
            padding: 12px;
            background-color: #f9f9f9;
            border-radius: 8px;
        }
        .commits-title {
            font-weight: bold;
            margin-bottom: 8px;
        }
        .commit-list {
            list-style: none;
            margin: 0;
            padding: 0;
            display: flex;
            flex-direction: column;
            gap: 4px;
        }
        .commit-item {
            font-size: 13px;
            display: flex;
            gap: 8px;
        }
        .commit-short {
            font-family: monospace;
            color: #555;
        }
        .badges {
            display: flex;
            gap: 6px;
            flex-wrap: wrap;
            align-items: center;
        }
        .project-line {
            display: flex;
            align-items: center;
            gap: 6px;
            flex-wrap: nowrap;
            min-width: 0;
            overflow: hidden;
        }
        .project-name {
            font-weight: 600;
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
        }
        .project-actions {
            display: flex;
            align-items: center;
            flex-shrink: 0;
        }
        .download {
            position: relative;
            display: inline-block;
        }
        .download-menu {
            position: absolute;
            right: 0;
            top: calc(100% + 2px);
            z-index: 20;
            display: flex;
            flex-direction: column;
            min-width: 210px;
            padding: 4px;
            background: #fff;
            border: 1px solid #ddd;
            border-radius: 8px;
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
        }
        .download-item {
            background: none;
            border: none;
            text-align: left;
            padding: 8px 10px;
            font-size: 13px;
            border-radius: 6px;
            cursor: pointer;
            color: #333;
            white-space: nowrap;
        }
        .download-item:hover {
            background-color: #f0f0f0;
        }
        .confirm-actions {
            display: flex;
            gap: 8px;
            justify-content: flex-end;
            margin-top: 16px;
        }
        .worktrees {
            margin: 8px 0;
            padding: 12px;
            background-color: #f9f9f9;
            border-radius: 8px;
        }
        .worktrees-title {
            font-weight: bold;
            margin-bottom: 8px;
        }
        .worktree-list {
            list-style: none;
            margin: 0;
            padding: 0;
            display: flex;
            flex-direction: column;
            gap: 4px;
        }
        .worktree-item {
            font-size: 13px;
            display: flex;
            gap: 8px;
            align-items: center;
        }
        .worktree-path {
            font-family: monospace;
            color: #555;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
        }
        .worktree-commit {
            font-family: monospace;
            color: #555;
        }
    `;

    constructor() {
        super();
        this.commit = undefined;
        this.status = {};
        this.committing = false;
        this.showCommits = false;
        this.showGit = false;
        this.gitWorktree = '';
        this.confirmDelete = false;
        this.showDownload = false;
        this.downloadWorktree = '';
        this.waiting = false;
    }

    async connectedCallback() {
        super.connectedCallback()
        this.loadStatus();
        this._closeDownload = () => {
            this.showDownload = false;
            this.downloadWorktree = '';
        };
        document.addEventListener('click', this._closeDownload);
    }

    disconnectedCallback() {
        super.disconnectedCallback()
        clearInterval(this._waitTimer);
        document.removeEventListener('click', this._closeDownload);
    }


    render() {

        const name = this.project.path
            ? this.project.path.split('/').filter(part => part.length > 0).pop()
            : this.project.git_url;
        const hasLocalChanges = this.status.has_changes
            || (this.status.commits && this.status.commits.length > 0);
        return html`
            <gw-row-footer>
                <div class="project-line">
                    <span class="project-name" title=${this.project.git_url}>${name}</span>
                    <gw-badge>${this.project.branch}</gw-badge>
                    ${(this.status.status === 'initializing' && !this.status.initialized) || this.waiting
                            ? html`<gw-badge warn>Initialisierung läuft…</gw-badge>`
                            : this.status.initialized
                                    ? html`<gw-badge ok>Initialisiert</gw-badge>`
                                    : html`<gw-badge warn>Nicht initialisiert</span>`}
                    ${this.status.status === 'error'
                            ? html`<gw-badge error>Initialisierung fehlgeschlagen</gw-badge>`
                            : undefined}
                    ${this.status.initialized
                            ? (this.status.has_changes
                                    ? html`<gw-badge warn>Änderungen vorhanden</span>`
                                    : html`<gw-badge ok>Keine Änderungen</gw-badge >`)
                            : undefined}
                </div>

                <div slot="actions" class="project-actions">
                    ${!this.readOnly && !this.waiting ? html`<gw-button small icon="arrows-rotate" @click=${() => this.init()}>Init</gw-button>` : undefined}
                    ${this.status.initialized ? html`
                        <div class="download">
                            <gw-button small icon="download" @click=${(e) => this.toggleDownload(e)}>Download&nbsp;<gw-icon name="angle-down"></gw-icon></gw-button>
                            ${this.showDownload ? html`
                                <div class="download-menu">
                                    <button class="download-item" @click=${() => this.download('zip')}>Als ZIP herunterladen</button>
                                    ${hasLocalChanges ? html`
                                        <button class="download-item" @click=${() => this.download('patch')}>Git-Patch (Commits + Arbeitsstand)</button>`
                                    : undefined}
                                </div>` : undefined}
                        </div>` : undefined}
                    <gw-button small icon="code-branch" @click=${() => this.openGit('')}>Git</gw-button>
                    ${!this.readOnly ? html`<gw-button small danger icon="trash" @click=${() => this.confirmDelete = true}>Löschen</gw-button>` : undefined}
                </div>
            </gw-row-footer>

            ${(() => {
                const additional = (this.status.worktrees || []).filter(w => (w.relative || '.') !== '.');
                return additional.length > 0 ? html`
                <div class="worktrees">
                    <div class="worktrees-title">Worktrees</div>
                    <ul class="worktree-list">
                        ${additional.map(worktree => html`
                            <li class="worktree-item">
                                <span class="worktree-path" title=${worktree.path}>${worktree.relative || worktree.path}</span>
                                ${worktree.branch ? html`<gw-badge>${worktree.branch}</gw-badge>` : undefined}
                                ${worktree.commit ? html`<span class="worktree-commit">${worktree.commit.substring(0, 7)}</span>` : undefined}
                                <span class="project-actions">
                                    <span class="download">
                                        <gw-button small icon="download" @click=${(e) => this.toggleDownload(e, worktree.relative || '')}>Download&nbsp;<gw-icon name="angle-down"></gw-icon></gw-button>
                                        ${this.showDownload && this.downloadWorktree === (worktree.relative || '') ? html`
                                            <div class="download-menu">
                                                <button class="download-item" @click=${() => this.download('zip', worktree.relative || '')}>Als ZIP herunterladen</button>
                                                <button class="download-item" @click=${() => this.download('patch', worktree.relative || '')}>Git-Patch (Commits + Arbeitsstand)</button>
                                            </div>` : undefined}
                                    </span>
                                    <gw-button small icon="code-branch" @click=${() => this.openGit(worktree.relative || '')}>Git</gw-button>
                                </span>
                            </li>`)}
                    </ul>
                </div>` : undefined;
            })()}

            ${this.showGit ? html `<gw-modal>
                <gw-project-git .workspaceId=${this.workspaceId} .project=${this.project} .commitBranch=${''} .worktree=${this.gitWorktree}
                        @gw-project-git::success=${() => {
                            this.loadStatus();
                            this.showGit = false
                        }}
                        @gw-project-git::cancel=${() => this.showGit = false}
                        ></gw-project-git>
                </gw-modal>`
            : undefined }

            ${this.confirmDelete ? html`<gw-modal>
                <h3>Projekt wirklich löschen?</h3>
                <p>Das Projekt <strong>${name}</strong> wird dauerhaft aus dem Workspace entfernt, inklusive aller lokalen Änderungen.</p>
                <div class="confirm-actions">
                    <gw-button danger icon="trash" @click=${() => this.removeProject()}>Löschen</gw-button>
                    <gw-button type="secondary" icon="xmark" @click=${() => this.confirmDelete = false}>Abbrechen</gw-button>
                </div>
            </gw-modal>` : undefined}
        `
    }

    toggleDownload(event, worktree = '') {
        event.stopPropagation();
        if (this.showDownload && this.downloadWorktree === worktree) {
            this.showDownload = false;
            this.downloadWorktree = '';
        } else {
            this.showDownload = true;
            this.downloadWorktree = worktree;
        }
    }

    openGit(worktree = '') {
        this.gitWorktree = worktree;
        this.showGit = true;
    }

    async download(format, worktree = '') {
        this.showDownload = false;
        this.downloadWorktree = '';
        const worktreeParam = worktree ? `?worktree=${encodeURIComponent(worktree)}` : '';
        await fetchDownload(
            `/api/workspace/${this.workspaceId}/project/${this.project.id}/download/${format}${worktreeParam}`,
            `project.${format}`
        );
    }

    async loadStatus() {
        if (!this.project) {
            return
        }
        const response = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}/status`);
        if (!response.ok) {
            alert('Status fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        this.status = await response.json();
        if (this.status.status === 'initializing' && !this.status.initialized) {
            setTimeout(() => this.loadStatus(), 2000);
        }
    }

    async init() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}/init`, {
            method: "POST"
        });
        if (!response.ok) {
            alert('Init fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }

        this.dispatchEvent(new CustomEvent('gw-workspace-project::init-success', {
            detail: this.workload,
            bubbles: true,
            composed: true,
        }));
        this.waitUntilInitialized();
    }

    async waitUntilInitialized() {
        clearInterval(this._waitTimer);
        this.waiting = true;
        this.loadStatus();
        let tries = 0;
        this._waitTimer = setInterval(async () => {
            tries++;
            try {
                await this.loadStatus();
            } catch {
            }
            const done = this.status.initialized
                || this.status.status === 'ready'
                || this.status.status === 'error';
            if (done || tries >= 60) {
                clearInterval(this._waitTimer);
                this._waitTimer = null;
                this.waiting = false;
            }
        }, 2000);
    }

    async removeProject(project) {
        this.confirmDelete = false;
        const delResponse = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}`, {
            method: "DELETE"
        });
        if (!delResponse.ok) {
            alert('Entfernen fehlgeschlagen')
            throw new Error(`HTTP ${delResponse.status}`);
        }

        this.dispatchEvent(new CustomEvent('gw-workspace-project::delete-success', {
            detail: this.project,
            bubbles: true,
            composed: true,
        }));
    }

})

customElements.define('gw-workspace-workload', class extends LitElement {

    static styles = css`
        .badges {
            display: flex;
            gap: 6px;
            flex-wrap: wrap;
            align-items: center;
        }
    `;

    static properties = {
        status: {},
        workload: {},
        workspaceId: {},
        now: {},
        waiting: { type: Boolean }
    };

    constructor() {
        super();
        this.status = {}
        this.now = Date.now();
        this.statusLoadedAt = 0;
        this.waiting = false;
    }

    async connectedCallback() {
        super.connectedCallback()
        this.loadStatus();
        this._timer = setInterval(() => {
            this.now = Date.now();
        }, 1000);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this._timer);
        clearInterval(this._waitTimer);
    }

    renderActions(workload, status) {
        if (!workload) {
            return
        }
        const statusKey = status ? status.state : undefined
        return html`
            <gw-button icon="arrows-rotate" @click=${() => this.loadStatus()}>Status</gw-button>

            ${!this.readOnly && status && status.idle_timeout_seconds
                    ? html`<gw-button icon="rotate-right" @click=${() => this.reset()}>Reset</gw-button>`
                    : undefined}

            ${!this.readOnly && statusKey === "up"
                    ? html`<gw-button danger icon="stop" @click=${() => this.stop()}>Stop</gw-button>`
                    : undefined}

            ${!this.readOnly && workload.type === "OpenCode" && statusKey === "up"
                ? html`<gw-button primary icon="power-off" @click=${() => this.activate()}>Activate</gw-button>`
                : undefined}

            ${workload.type === "VSCode" && statusKey === "up"
                    ? html`<gw-button primary icon="up-right-from-square" @click=${() => this.open()}>Open</gw-button>`
                    : undefined}

            ${!this.readOnly && statusKey != "up" && !this.waiting
                ? html`<gw-button icon="play" @click=${() => this.run()}>Start</gw-button>`
                : undefined}
        `
    }

    renderIdleBadge() {
        const remaining = this.remainingSeconds();
        if (remaining === null) {
            return undefined;
        }
        return html`<gw-badge ?warn=${remaining <= 60}>Timeout in ${this.formatDuration(remaining)}</gw-badge>`;
    }

    remainingSeconds() {
        if (!this.status
                || this.status.idle_timeout_seconds === undefined
                || this.status.idle_remaining_seconds === undefined) {
            return null;
        }
        const elapsed = (this.now - this.statusLoadedAt) / 1000;
        return Math.max(0, Math.round(this.status.idle_remaining_seconds - elapsed));
    }

    formatDuration(totalSeconds) {
        const s = Math.max(0, Math.floor(totalSeconds));
        const h = Math.floor(s / 3600);
        const m = Math.floor((s % 3600) / 60);
        const sec = s % 60;
        if (h > 0) {
            return `${h}h ${m}m`;
        }
        if (m > 0) {
            return `${m}m ${sec}s`;
        }
        return `${sec}s`;
    }

    render() {
        return html`
            <h4>${this.workload.type}</h4>
            <gw-row-footer>
                <div class="badges">
                    ${this.status && this.status.state == "up"
                            ? html`<gw-badge ok>UP</gw-badge>`
                            : this.status.state == "down"
                                    ? html`<gw-badge warn>Down</gw-badge>`
                                    : html`<gw-badge error>Unknown</gw-badge>`}
                    ${this.waiting ? html`<gw-badge warn>Startet…</gw-badge>` : undefined}
                    ${this.renderIdleBadge()}
                </div>
                <div slot="actions">
                    ${this.renderActions(this.workload, this.status)}
                </div>
            </gw-row-footer>
        `
    }


    async loadStatus() {
        if (!this.workload) {
            return
        }
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}/status`);
        if (!response.ok) {
            alert('Status fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        this.status = await response.json();
        this.statusLoadedAt = Date.now();
    }

    async reset() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}/reset`, {
            method: "POST"
        });
        if (!response.ok) {
            alert('Reset fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        this.loadStatus();
    }

    async remove() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}`, {
            method: "DELETE"
        });
        if (!response.ok) {
            alert('Delete fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }

        this.dispatchEvent(new CustomEvent('gw-workspace-workload::delete-success', {
            detail: this.workload,
            bubbles: true,
            composed: true,
        }));
    }

    async run() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}/run`, {
            method: "POST"
        });
        if (!response.ok) {
            alert('Run fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }

        this.dispatchEvent(new CustomEvent('gw-workspace-workload::run-success', {
            detail: this.workload,
            bubbles: true,
            composed: true,
        }));
        this.waitUntilUp();
    }

    async waitUntilUp() {
        clearInterval(this._waitTimer);
        this.waiting = true;
        this.loadStatus();
        let tries = 0;
        this._waitTimer = setInterval(async () => {
            tries++;
            try {
                await this.loadStatus();
            } catch {
            }
            if ((this.status && this.status.state === "up") || tries >= 60) {
                clearInterval(this._waitTimer);
                this._waitTimer = null;
                this.waiting = false;
            }
        }, 2000);
    }

    async stop() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}/stop`, {
            method: "POST"
        });
        if (!response.ok) {
            alert('Stop fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }

        this.dispatchEvent(new CustomEvent('gw-workspace-workload::stop-success', {
            detail: this.workload,
            bubbles: true,
            composed: true,
        }));
        this.loadStatus();
    }

    async activate() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/workload/${this.workload.id}/activate`, {
            method: "POST",
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                location: window.location.href.replace(window.location.origin, '')
            })
        });
        if (!response.ok) {
            alert('Activate fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        location.reload()
    }


    async open() {
        window.open(`/-/workspace/${this.workspaceId}/workload/${this.workload.id}/vscode/`, '_blank', 'noopener,noreferrer');
    }

})

customElements.define('gw-workspace', class extends LitElement {
    static styles = css`
        .dir {
            font-weight: 600;
            color: #555;
            margin-top: 16px;
        }
        .workspace-header {
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 8px;
        }
        .workspace-header h2 {
            margin: 0;
        }
        .readers {
            margin-top: 16px;
        }
        .reader-row {
            display: flex;
            align-items: center;
            gap: 8px;
        }
        .reader-add {
            display: flex;
            align-items: center;
            gap: 8px;
            margin-top: 8px;
        }
    `;

    static properties = {
        workspaceId: {},
        workspace: {},
        state: {},
        newReader: {}
    };

    constructor() {
        super();
        this.state = "loading"
        this.newReader = '';
        this.addEventListener('gw-add-project::success', async () => {
            await this.reload();
        });
        this.addEventListener('gw-workspace-project::delete-success', async () => {
            await this.reload();
        });
    }

    willUpdate(changed) {
        if (changed.has('workspaceId') && changed["workspaceId"]!== this.workspaceId) {
            this.reload();
        }
    }

    render() {
        if (this.state === "loading") {
            return html`<h1>...loading</h1>`
        }

        if (this.state === "notFound") {
            return html`<h1>Der gesuchte workspace scheint leider nicht zu existieren</h1>`
        }

        if (this.state === "error") {
            return html`<h1>Beim Laden ist leider in Fehler aufgetreten.</h1>`
        }

        const readOnly = this.workspace.access === 'read';
        const isOwner = this.workspace.access !== 'read';
        const readers = this.workspace.readers || [];

        return html`
            <div class="workspace-header">
                <h2>${this.workspace.name} ${readOnly ? html`<gw-badge warn>Nur Lesezugriff</gw-badge>` : undefined}</h2>
                <gw-button small icon="download" @click=${() => this.downloadZip()}>Workspace als ZIP</gw-button>
            </div>

            <div>
                Owner ${this.workspace.owner}, am: ${this.workspace.created}
            </div>

            ${isOwner ? html`
            <div class="readers">
                <h3>Leser (Nur-Lese-Zugriff)</h3>
                ${readers.length > 0
                        ? readers.map(reader => html`
                            <div class="reader-row">
                                <span>${reader}</span>
                                <gw-button small danger icon="trash" @click=${() => this.removeReader(reader)}>Entziehen</gw-button>
                            </div>`)
                        : html`<a>Bisher hat niemand Lesezugriff.</a>`}
                <div class="reader-add">
                    <gw-input .value=${this.newReader} placeholder="GitLab-Username" @input=${(e) => this.newReader = e.target.value}>
                        <span slot="label">User freigeben</span>
                    </gw-input>
                    <gw-button small icon="plus" @click=${() => this.addReader()}>Freigeben</gw-button>
                </div>
            </div>` : undefined}

            <div>
                <h3>Workloads</h3>
                ${this.workspace.workloads.length > 0
                        ? this.workspace.workloads.map(workload => html`<gw-row>
                            <gw-workspace-workload .workspaceId=${this.workspace.id} .workload=${workload} .readOnly=${readOnly}></gw-workspace-workload>
                        </gw-row>`)
                        : html`<a>Bisher sind keine Workloads definiert.</a>`}
            </div>
            <div>
                <h3>Projekte</h3>
                ${isOwner ? html`<gw-add-project .workspaceId=${this.workspace.id}></gw-add-project>` : undefined}
                ${this.workspace.projects.length > 0
                    ? this.renderProjectTree(this.buildProjectTree(this.workspace.projects), 0)
                    : html`<a>Bisher sind keine Projekte vorhanden.</a>`}
            </div>
        `;
    }

    async addReader() {
        const username = (this.newReader || '').trim();
        if (!username) {
            return;
        }
        const response = await fetch(`/api/workspace/${this.workspaceId}/reader`, {
            method: "POST",
            body: JSON.stringify({ username })
        });
        if (!response.ok) {
            alert('Freigeben fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        this.newReader = '';
        await this.reload();
    }

    async removeReader(username) {
        const response = await fetch(`/api/workspace/${this.workspaceId}/reader/${encodeURIComponent(username)}`, {
            method: "DELETE"
        });
        if (!response.ok) {
            alert('Entziehen fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        await this.reload();
    }

    closeCommitForm() {
        this.commitProject = null;
    }

    buildProjectTree(projects) {
        const root = { name: '', project: undefined, children: [] };
        const sorted = [...projects].sort((a, b) => a.path.localeCompare(b.path));
        for (const project of sorted) {
            const parts = project.path.split('/').filter(part => part.length > 0);
            let node = root;
            for (const part of parts) {
                let child = node.children.find(c => c.name === part);
                if (!child) {
                    child = { name: part, project: undefined, children: [] };
                    node.children.push(child);
                }
                node = child;
            }
            node.project = project;
        }
        return root;
    }

    renderProjectTree(node, depth) {
        return node.children.map(child => html`
            ${child.project !== undefined
                ? html`<gw-row style="margin-left: ${depth * 24}px">
                        <gw-workspace-project .workspaceId=${this.workspace.id} .project=${child.project} .readOnly=${this.workspace.access === 'read'}></gw-workspace-project>
                    </gw-row>`
                : undefined}
            ${child.children.length > 0
                ? html`${child.project === undefined
                        ? html`<div class="dir" style="margin-left: ${depth * 24}px">${child.name}/</div>`
                        : undefined}
                    ${this.renderProjectTree(child, depth + 1)}`
                : undefined}
        `);
    }

    async downloadZip() {
        await fetchDownload(`/api/workspace/${this.workspaceId}/download/zip`, 'workspace.zip');
    }

    async reload() {
        if (this.workspaceId) {
            const response = await fetch(`/api/workspace/${this.workspaceId}`);
            if (response.status === 404) {
                this.state = 'notFound';
                return;
            }
            if (!response.ok) {
                this.state = 'error';
                return;
            }
            this.workspace = await response.json();
            this.state = 'loaded';

        }
    }

});