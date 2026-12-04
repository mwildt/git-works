import { LitElement, html } from '../lit.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/error-message.js';
import './atomic/panel.js';
import './atomic/actions.js';
import './atomic/text.js';

customElements.define('gw-commit-form', class extends LitElement {

    static properties = {
        project: { },
        committing: { },
        commitMessage: { },
        commitBranch: {},
        commitError: { }
    };


    constructor() {
        super();
        this.project = null;
        this.committing = false;
        this.commitMessage = '';
        this.commitBranch = '';
        this.commitError = null;
    }

    render() {
        if (!this.project) return undefined;

        return html`
            <gw-panel>
                <gw-input
                    placeholder="Commit Message" .value=${this.commitMessage}
                    @change=${e => this.commitMessage = e.detail.value}
                ></gw-input>
                <gw-input
                    placeholder="Zielbranch (optional, Default: HEAD)"  .value=${this.commitBranch}
                    @change=${e => this.commitBranch = e.detail.value}
                ></gw-input>
                ${this.commitError
                    ? html`<gw-error>${this.commitError}</gw-error>`
                    : undefined}
                <gw-actions end>
                    <gw-button
                        icon="check"
                        .disabled=${this.committing || !this.commitMessage}
                        @click=${() => this.dispatchCommit()}
                    >${this.committing ? 'Commite...' : 'Commit'}</gw-button>
                    <gw-button
                        icon="upload"
                        .disabled=${this.committing}
                        @click=${() => this.dispatchPush()}
                    >${this.committing ? 'Pushe...' : 'Push'}</gw-button>
                    <gw-button type="secondary" icon="xmark" @click=${() => this.dispatchCancel()}>Abbrechen</gw-button>
                </gw-actions>
            </gw-panel>
        `;
    }

    dispatchCommit() {
        this.dispatchEvent(new CustomEvent('gw-commit-form::commit', {
            detail: {
                message: this.commitMessage
            },
            bubbles: true,
            composed: true
        }));
    }

    dispatchPush() {
        this.dispatchEvent(new CustomEvent('gw-commit-form::push', {
            detail: {
                branch: this.commitBranch
            },
            bubbles: true,
            composed: true
        }));
    }

    dispatchCancel() {
        this.dispatchEvent(new CustomEvent('gw-commit-form::cancel', {
            bubbles: true,
            composed: true
        }));
    }

    reset() {
        this.commitMessage = '';
        this.commitBranch = '';
        this.commitError = null;
        this.committing = false;
    }
});
