import { LitElement, html, css } from '../lit.js';
import './atomic/button.js';
import './atomic/error-message.js';
import './atomic/input.js';
import './atomic/selectable.js';
import './commit-form.js';
import {router} from './router.js'


customElements.define('gw-create-workspace', class extends LitElement {
    static properties = {
        model: {},
        flavours: {},
    };

    constructor() {
        super();
        this.flavours = [];
    }

    render() {
        if (this.model === undefined) {
            return html`<gw-button icon="plus" @click=${() => this.start()}>Workspace anlegen</gw-button>`
        }
        return html`
            <gw-dialog>
                <h4>Neuen Workspace anlegen</h4>
                <gw-input
                    .value=${this.model.name || ''}
                    placeholder="z.B. mein-projekt"
                    @input=${(e) => this.model = { ...this.model, name: e.target.value }}
                >
                    <span slot="label">Name (optional)</span>
                </gw-input>
                <p>Ohne Angabe wird ein zufälliger Name erzeugt.</p>
                <h4>OpenCode-Flavour wählen</h4>
                <div class="selectable-list">
                    ${this.flavours.map(flavour => html`
                        <gw-selectable
                            ?selected=${flavour === this.model.flavour}
                            @click=${() => this.model = { ...this.model, flavour }}
                        >
                            <span slot="primary">${flavour}</span>
                        </gw-selectable>
                    `)}
                </div>
                <div class="actions">
                    <gw-button icon="plus" @click=${() => this.submit()}>Hinzufügen</gw-button>
                    <gw-button type="secondary" icon="xmark" @click=${() => this.model = undefined}>Abbrechen</gw-button>
                </div>
            </gw-dialog>
        `;
    }

    async start() {
        this.model = {};
        await this.loadFlavours();
    }

    async loadFlavours() {
        const response = await fetch('/api/opencode/flavours');
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        const body = await response.json();
        this.flavours = body.flavours || [];
        if (this.flavours.length > 0 && !this.model.flavour) {
            this.model = { ...this.model, flavour: this.flavours[0] };
        }
    }

    async submit() {
        const response = await fetch(`/api/workspace`, {
            method: "POST",
            body: JSON.stringify(this.model),
        });
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        this.dispatchEvent(new CustomEvent('gw-create-workspace::success', {
            detail: this.model,
            bubbles: true,
            composed: true,
        }));
        this.model = undefined;
    }

})

customElements.define('gw-workspaces', class extends LitElement {
    static properties = {
        workspaces: {},
        confirmDelete: {}
    };

    static styles = css`
        .workspace-line {
            display: flex;
            align-items: center;
            gap: 8px;
            flex-wrap: nowrap;
            min-width: 0;
            overflow: hidden;
        }
        .workspace-line h3 {
            margin: 0;
            font-weight: 600;
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
        }
        .workspace-actions {
            display: flex;
            align-items: center;
            gap: 6px;
            flex-shrink: 0;
        }
        .confirm-actions {
            display: flex;
            gap: 8px;
            justify-content: flex-end;
            margin-top: 16px;
        }
    `;

    constructor() {
        super();
        this.workspaces = []
        this.confirmDelete = null;
        this.addEventListener('gw-create-workspace::success', async () => {
            await this.reload();
        });
    }

    async connectedCallback() {
        super.connectedCallback();
        await this.reload();
    }

    render() {
        return html`
            <h4>Deine Arbeitsbereiche</h4>
            <gw-create-workspace></gw-create-workspace>
            <div>
                ${this.workspaces.map(workspace => html`
                    <gw-row>
                        <gw-row-footer>
                            <div class="workspace-line">
                                <h3><a href='#/workspace?workspaceId=${workspace.id}' @click=${()=> {
                                        router.go('/user/workspace', {workspaceId: workspace.id});
                                }}>${workspace.name}</a></h3>
                                <small>Erstellt von ${workspace.owner} | erstellt am ${workspace.created} | ${workspace.id}</small>
                                ${workspace.access === 'read' ? html`<gw-badge warn>Nur Lesezugriff</gw-badge>` : undefined}
                            </div>
                            <div slot="actions" class="workspace-actions">
                                <gw-button small icon="code-branch" @click=${() => this.fork(workspace)}>Fork</gw-button>
                                ${workspace.access === 'read' ? undefined : html`<gw-button small danger icon="trash" @click=${() => this.confirmDelete = workspace}>Löschen</gw-button>`}
                            </div>
                        </gw-row-footer>
                    </gw-row>
                `)}
            </div>
            ${this.confirmDelete ? html`<gw-modal>
                <h3>Workspace wirklich löschen?</h3>
                <p>Der Workspace <strong>${this.confirmDelete.name}</strong> wird dauerhaft entfernt, inklusive aller Projekte und Workloads.</p>
                <div class="confirm-actions">
                    <gw-button danger icon="trash" @click=${() => this.delete(this.confirmDelete)}>Löschen</gw-button>
                    <gw-button type="secondary" icon="xmark" @click=${() => this.confirmDelete = null}>Abbrechen</gw-button>
                </div>
            </gw-modal>` : undefined}
        `;
    }

    async reload() {
        const response = await fetch('/api/workspace');
        this.workspaces = await response.json();
    }

    async delete(workspace) {
        this.confirmDelete = null;
        const delResponse = await fetch(`/api/workspace/${workspace.id}`, {
            method: "DELETE"
        });
        if (!delResponse.ok) {
            throw new Error(`HTTP ${delResponse.status}`);
        }
        await this.reload();
    }

    async fork(workspace) {
        const name = prompt('Name für den Fork (leer = "' + workspace.name + '-fork"):');
        if (name === null) {
            return;
        }
        const response = await fetch(`/api/workspace/${workspace.id}/fork`, {
            method: "POST",
            body: JSON.stringify({ name: name.trim() })
        });
        if (!response.ok) {
            alert('Fork fehlgeschlagen: HTTP ' + response.status);
            throw new Error(`HTTP ${response.status}`);
        }
        await this.reload();
    }
});