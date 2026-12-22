import { LitElement, html, css } from "./lit.js";
import { apiJson } from "/.git-works/ui/git-api.js";
import "/.git-works/ui/components/atomic/modal.js";
import "/.git-works/ui/components/project-git.js";

export class GwMixin extends LitElement {
    static properties = {
        showGit: { type: Boolean },
        workspace: {},
        context: {},
        selectedProject: {},
        loading: { type: Boolean },
        error: { type: String }
    };

    static styles = css`
        :host {
            font-family: system-ui, sans-serif;
        }

        .actions {
            display: flex;
            align-items: center;
            gap: 12px;
        }

        a, button {
            color: #cdd6f4;
            font: inherit;
        }

        a {
            cursor: pointer;
        }

        button {
            border: 1px solid #45475a;
            border-radius: 6px;
            background: #313244;
            padding: 6px 10px;
            cursor: pointer;
        }

        button:hover:not(:disabled) {
            background: #45475a;
        }

        button:disabled {
            cursor: wait;
            opacity: 0.6;
        }

        gw-modal {
            position: relative;
            z-index: 2147483647;
            color: #222;
        }

        .project-list {
            display: grid;
            gap: 8px;
            max-height: 50vh;
            overflow-y: auto;
            margin: 16px 0;
        }

        .project-button {
            display: grid;
            gap: 4px;
            width: 100%;
            padding: 12px;
            color: #222;
            background: #f5f5f5;
            border-color: #e0e0e0;
            text-align: left;
        }

        .project-button:hover:not(:disabled) {
            background: #e8f5e8;
        }

        .project-button span {
            color: #666;
            font-size: 12px;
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
        }

        .dialog-actions {
            display: flex;
            justify-content: flex-end;
            gap: 8px;
            margin-top: 16px;
        }

        .dialog-actions button {
            color: #222;
            background: #f5f5f5;
        }

        .hint {
            color: #666;
        }
    `;

    constructor() {
        super();
        this.showGit = false;
        this.workspace = null;
        this.context = null;
        this.selectedProject = null;
        this.loading = false;
        this.error = '';
    }

    render() {
        return html`
        <drag-panel title="git-works">
            <div class="actions">
                <a href="/" @click=${async event => {
                    event.preventDefault();
                    const response = await fetch("/.git-works/session-mode", {method: 'PATCH'});
                    if (response.ok) {
                        const loc = await response.json();
                        window.location.href = loc?.location || "/";
                    } else {
                        window.location.href = "/";
                    }
                }}>Zurück</a>
                <button type="button" @click=${() => this.openGit()}>Git</button>
            </div>
        </drag-panel>
        ${this.showGit ? html`<gw-modal>${this.renderGitDialog()}</gw-modal>` : undefined}
    `;
    }

    renderGitDialog() {
        if (this.selectedProject && this.context) {
            return html`
                <gw-project-git
                    .workspaceId=${this.context.workspaceId}
                    .project=${this.selectedProject}
                    .apiPrefix=${'/.git-works'}
                    @gw-project-git::success=${() => this.closeGit()}
                    @gw-project-git::cancel=${() => this.closeGit()}
                ></gw-project-git>
            `;
        }

        return html`
            <h3>Git-Projekt auswählen</h3>
            ${this.error ? html`<div class="error" role="alert">${this.error}</div>` : undefined}
            ${this.loading ? html`<p>Workspace wird geladen…</p>` : undefined}
            ${this.workspace && !this.loading ? this.renderProjects() : undefined}
            <div class="dialog-actions">
                ${this.error && !this.loading ? html`<button type="button" @click=${() => this.loadWorkspace()}>Erneut versuchen</button>` : undefined}
                <button type="button" @click=${() => this.closeGit()}>Abbrechen</button>
            </div>
        `;
    }

    renderProjects() {
        const projects = this.workspace.projects || [];
        if (projects.length === 0) {
            return html`<p class="hint">Dieser Workspace enthält keine Projekte.</p>`;
        }
        return html`
            <div class="project-list">
                ${projects.map(project => html`
                    <button type="button" class="project-button" @click=${() => this.selectProject(project)}>
                        <strong>${project.path}</strong>
                        <span>${project.work_branch || project.branch || ''}</span>
                    </button>
                `)}
            </div>
        `;
    }

    async openGit() {
        this.showGit = true;
        this.selectedProject = null;
        this.error = '';
        await this.loadWorkspace();
    }

    async loadWorkspace() {
        this.loading = true;
        this.error = '';
        this.workspace = null;
        this.context = null;
        try {
            this.context = await apiJson('/.git-works/context');
            this.workspace = await apiJson(`/.git-works/api/workspace/${encodeURIComponent(this.context.workspaceId)}`);
        } catch (error) {
            this.error = error.message;
        } finally {
            this.loading = false;
        }
    }

    selectProject(project) {
        this.error = '';
        this.selectedProject = project;
    }

    closeGit() {
        this.showGit = false;
        this.selectedProject = null;
        this.error = '';
    }
}
customElements.define("gw-mixin", GwMixin);
