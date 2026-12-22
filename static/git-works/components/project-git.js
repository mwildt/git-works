import { LitElement, html, css } from '../lit.js';
import { apiFetch, postJson } from '../git-api.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/error-message.js';
import './atomic/actions.js';
import './atomic/list.js';
import './atomic/text.js';

customElements.define('gw-project-git', class extends LitElement {
    static properties = {
        project: {},
        status: {},
        workspaceId: { type: String },
        worktree: { type: String },
        apiPrefix: { type: String },
        action: { type: String },
        busy: { type: Boolean },
        error: { type: String },
        commitMessage: { type: String },
        commitBranch: { type: String }
    };

    static styles = css`
        :host {
            display: block;
            color: #222;
        }

        h3, h4 {
            margin: 0 0 12px;
        }

        p {
            line-height: 1.45;
        }

        .project {
            font-weight: 600;
            overflow-wrap: anywhere;
        }

        .meta, .hint {
            color: #666;
            font-size: 13px;
        }

        .mono {
            font-family: monospace;
            overflow-wrap: anywhere;
        }

        .error {
            background: #ffebee;
            color: #c62828;
            border-left: 4px solid #f44336;
            border-radius: 6px;
            padding: 10px 12px;
            margin: 12px 0;
            white-space: pre-wrap;
            overflow-wrap: anywhere;
            max-height: 14rem;
            overflow-y: auto;
        }

        .field {
            display: grid;
            gap: 6px;
            margin: 12px 0;
            font-size: 14px;
            font-weight: 600;
        }

        select {
            width: 100%;
            box-sizing: border-box;
            padding: 10px 12px;
            border: 2px solid #e0e0e0;
            border-radius: 8px;
            background: white;
            font: inherit;
            font-weight: 400;
        }

        gw-actions {
            flex-wrap: wrap;
        }
    `;

    constructor() {
        super();
        this.project = null;
        this.status = null;
        this.workspaceId = '';
        this.worktree = '';
        this.apiPrefix = '';
        this.action = 'overview';
        this.busy = false;
        this.error = '';
        this.commitMessage = '';
        this.commitBranch = '';
    }

    updated(changed) {
        if ((changed.has('project') || changed.has('workspaceId') || changed.has('worktree') || changed.has('apiPrefix'))
            && this.project && this.workspaceId && !this.busy) {
            this.loadStatus();
        }
    }

    render() {
        if (!this.project) return undefined;

        const commits = this.status?.commits || [];
        const worktrees = (this.status?.worktrees || []).filter(worktree => {
            const relative = worktree.relative || '.';
            return relative !== '.' && relative !== '';
        });

        return html`
            <h3>Git</h3>
            <div class="project">${this.project.path}</div>
            ${this.error ? html`<div class="error" role="alert">${this.error}</div>` : undefined}
            ${this.busy ? html`<p role="status">Aktion läuft…</p>` : undefined}
            ${this.renderWorktreeSelector(worktrees)}
            ${this.action === 'overview'
                ? this.renderOverview(commits)
                : this.renderAction(commits)}
        `;
    }

    renderWorktreeSelector(worktrees) {
        if (!this.status) return undefined;
        if (worktrees.length === 0) {
            return this.worktree
                ? html`<p class="meta">Worktree: <span class="mono">${this.worktree}</span></p>`
                : undefined;
        }
        return html`
            <label class="field">
                Worktree
                <select .value=${this.worktree} ?disabled=${this.busy} @change=${event => this.changeWorktree(event)}>
                    <option value="">Haupt-Worktree</option>
                    ${worktrees.map(worktree => html`
                        <option value=${worktree.relative} ?selected=${this.worktree === worktree.relative}>
                            ${worktree.relative}${worktree.branch ? ` (${worktree.branch})` : ''}
                        </option>
                    `)}
                </select>
            </label>
        `;
    }

    renderOverview(commits) {
        if (!this.status) {
            return html`
                <p>${this.error ? 'Status konnte nicht geladen werden.' : 'Status wird geladen…'}</p>
                <gw-actions end>
                    ${this.error ? html`<gw-button type="secondary" icon="arrows-rotate" @click=${() => this.loadStatus()}>Erneut versuchen</gw-button>` : undefined}
                    <gw-button type="secondary" icon="xmark" @click=${() => this.cancel()}>Abbrechen</gw-button>
                </gw-actions>
            `;
        }

        return html`
            <p class="meta">
                Branch: <span class="mono">${this.status.current_branch || 'unbekannt'}</span><br>
                Upstream: <span class="mono">${this.status.upstream || 'nicht konfiguriert'}</span>
            </p>
            <p class="meta">${this.status.has_changes ? 'Lokale Änderungen vorhanden' : 'Keine lokalen Änderungen'}</p>
            ${commits.length > 0 ? html`
                <h4>Vorhandene Commits</h4>
                <gw-list>
                    ${commits.map(commit => html`<li>
                        <gw-mono>${commit.short}</gw-mono>
                        <span>${commit.author}</span>
                        <span>${commit.message}</span>
                    </li>`)}
                </gw-list>
            ` : undefined}
            <gw-actions>
                <gw-button icon="arrows-rotate" ?disabled=${this.busy} @click=${() => this.openAction('fetch')}>Fetch</gw-button>
                <gw-button icon="code-branch" ?disabled=${this.busy} @click=${() => this.openAction('pull-rebase')}>Pull --rebase</gw-button>
                ${this.status.has_changes ? html`
                    <gw-button icon="check" ?disabled=${this.busy} @click=${() => this.openAction('commit')}>Commit</gw-button>
                ` : undefined}
                ${commits.length > 0 ? html`
                    <gw-button icon="upload" ?disabled=${this.busy} @click=${() => this.openAction('push')}>Push</gw-button>
                ` : undefined}
                ${this.status.has_changes || commits.length > 0 ? html`
                    <gw-button icon="paper-plane" ?disabled=${this.busy} @click=${() => this.openAction('commit-push')}>Commit &amp; Push</gw-button>
                ` : undefined}
            </gw-actions>
            <gw-actions end>
                <gw-button type="secondary" icon="xmark" ?disabled=${this.busy} @click=${() => this.cancel()}>Schließen</gw-button>
            </gw-actions>
        `;
    }

    renderAction(commits) {
        switch (this.action) {
            case 'fetch':
                return html`
                    <h4>Fetch ausführen?</h4>
                    <p>Die Remote-Refs von <span class="mono">origin</span> werden aktualisiert. Lokale Dateien und Commits bleiben unverändert.</p>
                    ${this.renderActionButtons('Fetch', 'fetch')}
                `;
            case 'pull-rebase':
                return html`
                    <h4>Pull --rebase ausführen?</h4>
                    <p>
                        Branch: <span class="mono">${this.status?.current_branch || 'unbekannt'}</span><br>
                        Upstream: <span class="mono">${this.status?.upstream || 'nicht konfiguriert'}</span>
                    </p>
                    <p class="hint">Lokale Commits werden auf den Remote-Stand aufgesetzt. Konflikte werden nicht automatisch gelöst und als Fehler angezeigt.</p>
                    ${this.renderActionButtons('Pull --rebase', 'pull-rebase')}
                `;
            case 'commit':
                return html`
                    <h4>Änderungen committen</h4>
                    ${this.renderCommitMessage()}
                    ${this.renderActionButtons('Commit', 'commit')}
                `;
            case 'push':
                return html`
                    <h4>${commits.length} Commit${commits.length === 1 ? '' : 's'} pushen</h4>
                    ${this.renderCommitBranch()}
                    ${this.renderActionButtons('Push', 'push')}
                `;
            case 'commit-push':
                return html`
                    <h4>Committen und pushen</h4>
                    ${this.renderCommitMessage()}
                    ${this.renderCommitBranch()}
                    ${this.renderActionButtons('Commit & Push', 'commit-push')}
                `;
            default:
                return this.renderOverview(commits);
        }
    }

    renderCommitMessage() {
        return html`
            <gw-input
                placeholder="Commit Message"
                .value=${this.commitMessage}
                ?disabled=${this.busy}
                @input=${event => this.commitMessage = event.detail?.value ?? event.target.value}
            ></gw-input>
        `;
    }

    renderCommitBranch() {
        return html`
            <gw-input
                placeholder="Zielbranch (optional, Default: HEAD)"
                .value=${this.commitBranch}
                ?disabled=${this.busy}
                @input=${event => this.commitBranch = event.detail?.value ?? event.target.value}
            ></gw-input>
        `;
    }

    renderActionButtons(label, action) {
        const missingMessage = (action === 'commit' || action === 'commit-push') && this.commitMessage.trim().length === 0;
        return html`
            <gw-actions end>
                <gw-button primary ?disabled=${this.busy || missingMessage} @click=${() => this.runAction(action)}>${label}</gw-button>
                <gw-button type="secondary" ?disabled=${this.busy} @click=${() => this.back()}>Zurück</gw-button>
                <gw-button type="secondary" icon="xmark" ?disabled=${this.busy} @click=${() => this.cancel()}>Abbrechen</gw-button>
            </gw-actions>
        `;
    }

    openAction(action) {
        this.error = '';
        this.action = action;
    }

    back() {
        this.error = '';
        this.action = 'overview';
    }

    changeWorktree(event) {
        this.worktree = event.target.value;
        this.status = null;
        this.error = '';
        this.action = 'overview';
    }

    cancel() {
        if (this.busy) return;
        this.dispatchEvent(new CustomEvent('gw-project-git::cancel', {
            bubbles: true,
            composed: true
        }));
    }

    success(action) {
        this.dispatchEvent(new CustomEvent('gw-project-git::success', {
            detail: { action },
            bubbles: true,
            composed: true
        }));
    }

    url(suffix) {
        return `${this.apiPrefix}/api/workspace/${encodeURIComponent(this.workspaceId)}/project/${encodeURIComponent(this.project.id)}${suffix}`;
    }

    worktreeQuery() {
        return this.worktree ? `?worktree=${encodeURIComponent(this.worktree)}` : '';
    }

    async loadStatus() {
        if (!this.project || !this.workspaceId) return;
        this.error = '';
        try {
            const response = await apiFetch(this.url(`/status${this.worktreeQuery()}`));
            this.status = await response.json();
        } catch (error) {
            this.status = null;
            this.error = error.message;
        }
    }

    async post(action, body = {}) {
        await postJson(this.url(`/${action}`), {
            ...body,
            worktree: this.worktree || undefined
        });
    }

    async runAction(action) {
        if (this.busy) return;
        this.busy = true;
        this.error = '';
        try {
            switch (action) {
                case 'fetch':
                case 'pull-rebase':
                    await this.post(action);
                    break;
                case 'commit':
                    await this.post('commit', { message: this.commitMessage });
                    break;
                case 'push':
                    await this.post('push', { branch: this.commitBranch });
                    break;
                case 'commit-push':
                    await this.post('commit', { message: this.commitMessage });
                    await this.post('push', { branch: this.commitBranch });
                    break;
                default:
                    throw new Error(`Unbekannte Git-Aktion: ${action}`);
            }
        } catch (error) {
            this.error = error.message;
            this.busy = false;
            return;
        }
        this.busy = false;
        this.success(action);
    }
});
