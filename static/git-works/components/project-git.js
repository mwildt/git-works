import { LitElement, html } from '../lit.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/error-message.js';
import './atomic/actions.js';
import './atomic/list.js';
import './atomic/text.js';

customElements.define('gw-project-git', class extends LitElement {

    static properties = {
        project: { },
        status: { },
        workspaceId: {},
        worktree: {},
        committing: { },
        commitMessage: { },
        commitBranch: {},
        commitError: { }
    };


    constructor() {
        super();
        this.project = null;
        this.status = undefined
        this.worktree = '';
        this.commitMessage = '';
        this.commitBranch = '';
        this.error = null;
    }

    async connectedCallback() {
        super.connectedCallback()
        this.loadStatus();
    }

    render() {
        if (!this.project) return undefined;

        const commits = this.status.commits || [];
        const showMessage = this.status.has_changes
        const showBranch = this.status.has_changes || commits.length > 0

        return html`
            
            <h4>${this.project.path}</h4>

            ${this.error
                    ? html`<gw-error>${this.error}</gw-error>`
                    : undefined}

            <div>

                ${showMessage ? html`<gw-input
                        placeholder="Commit Message" .value=${this.commitMessage}
                        @change=${e => this.commitMessage = e.detail.value}
                ></gw-input>` : undefined }
                
                ${commits.length > 0 
                    ? html`
                        <h4>Vorhandene Commits</h4>
                        <gw-list>
                            ${commits.map(commit => html`<li>
                                <gw-mono>${commit.short}</gw-mono>
                                <span>${commit.author}</span>
                                <span>${commit.message}</span>
                            </li>`)}
                        </gw-list>
                    `
                    : undefined}
                
                <h4>Ziel Branch auswählen</h4>
                
                ${showBranch ? html`<gw-input
                        placeholder="Zielbranch (optional, Default: HEAD = Work-Branch)"  .value=${this.commitBranch}
                        @change=${e => this.commitBranch = e.detail.value}
                ></gw-input>` : undefined}

            </div>
            
            <gw-actions end>

                ${commits.length > 0 ? html`<gw-button primary icon="upload" @click=${() => this.handlePush()}>Push</gw-button>` : undefined}
                ${this.commitMessage.length > 0 ? html`<gw-button primary icon="check" @click=${() => this.handleCommit()}>Commit</gw-button>` : undefined}
                ${this.commitMessage.length > 0 && this.commitBranch.length > 0 ? html`<gw-button primary icon="paper-plane" @click=${() => this.handleCommitPush()}>Commit & Push</gw-button>` : undefined}
                
                <gw-button type="secondary" icon="xmark" @click=${() => this.cancel()}>Abbrechen</gw-button>
                
            </gw-actions>
        `;
    }

    cancel() {
        this.dispatchEvent(new CustomEvent('gw-project-git::cancel', {
            bubbles: true,
            composed: true
        }));
    }

    success() {
        this.dispatchEvent(new CustomEvent('gw-project-git::success', {
            bubbles: true,
            composed: true
        }));
    }

    async loadStatus() {
        if (!this.project) {
            return
        }
        const worktreeParam = this.worktree ? `?worktree=${encodeURIComponent(this.worktree)}` : '';
        const response = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}/status${worktreeParam}`);
        if (!response.ok) {
            alert('Status fehlgeschlagen')
            throw new Error(`HTTP ${response.status}`);
        }
        this.status = await response.json();
    }

    async handleCommitPush() {
        try {
            await this.handleCommit();
            await this.handlePush();
            this.success();
        } catch (error) {
            this.error = error.message;
        }
    }

    async handleCommit() {
        try {
            const response = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}/commit`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    message: this.commitMessage,
                    branch: this.commitBranch,
                    worktree: this.worktree || undefined
                })
            });
            if (!response.ok) {
                throw new Error(`HTTP ${response.status}`);
            }
            this.commit = undefined
            this.commitMessage = '';
        } catch (error) {
            this.error = error.message
            throw error
        }
    }

    async handlePush() {
        try {
            const response = await fetch(`/api/workspace/${this.workspaceId}/project/${this.project.id}/push`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    branch: this.commitBranch,
                    worktree: this.worktree || undefined
                })
            });

            if (!response.ok) {
                throw new Error(`HTTP ${response.status}`);
            }
        } catch (error) {
            this.error = error.message
            throw error
        }
    }

});
