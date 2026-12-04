import { LitElement, html } from '../lit.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/selectable.js';
import './atomic/actions.js';
import './atomic/list.js';
import './atomic/text.js';

customElements.define('gw-invite-reader', class extends LitElement {

    static properties = {
        workspaceId: {},
        readers: {},
        open: { type: Boolean },
        searchTerm: {},
        users: {},
        selectedUser: {},
        searchTimer: {},
        loading: { type: Boolean },
    };


    constructor() {
        super();
        this.readers = [];
        this.open = false;
        this.searchTerm = '';
        this.users = undefined;
        this.selectedUser = undefined;
        this.searchTimer = undefined;
        this.loading = false;
    }

    render() {
        return html`
            <gw-button small icon="user-plus" title="Lesenden Nutzer einladen" @click=${() => this.start()}></gw-button>
            ${this.open ? html`
                <gw-modal>
                    <h3>Lesende Nutzer einladen</h3>
                    <gw-hint>Mindestens 3 Zeichen eingeben, um in GitLab nach Nutzern zu suchen. Eingeladene Nutzer sehen den Workspace, k\u00f6nnen aber nichts \u00e4ndern.</gw-hint>
                    <gw-input
                        .value=${this.searchTerm}
                        placeholder="z.B. benutzername"
                        @input=${(e) => this.onSearchInput(e)}
                    >
                        <span slot="label">Nutzer suchen</span>
                    </gw-input>
                    ${this.users === undefined
                        ? undefined
                        : html`
                            <gw-selectable-list>
                                ${this.users.map(user => html`
                                    <gw-selectable
                                        ?selected=${this.selectedUser?.username === user.username}
                                        @click=${() => this.selectUser(user)}
                                    >
                                        <span slot="primary">${user.name} (@${user.username})</span>
                                        <span slot="secondary">${user.email}</span>
                                    </gw-selectable>
                                `)}
                                ${this.users.length === 0
                                    ? html`<gw-empty>Keine Nutzer gefunden</gw-empty>`
                                    : undefined}
                            </gw-selectable-list>
                        `}
                    ${this.selectedUser !== undefined ? html`
                        <gw-actions>
                            <gw-button primary icon="plus" @click=${() => this.invite()}>${this.selectedUser.username} einladen</gw-button>
                        </gw-actions>
                    ` : undefined}
                    <h4>Aktuelle lesende Nutzer</h4>
                    ${this.readers.length > 0 ? html`
                        <gw-list>
                            ${this.readers.map(reader => html`
                                <li>
                                    <span>${reader}</span>
                                    <gw-button small danger icon="trash" @click=${() => this.remove(reader)}>Entziehen</gw-button>
                                </li>
                            `)}
                        </gw-list>
                    ` : html`<gw-hint>Bisher hat niemand Lesezugriff.</gw-hint>`}
                    <gw-actions end>
                        <gw-button type="secondary" icon="xmark" @click=${() => this.close()}>Schlie\u00dfen</gw-button>
                    </gw-actions>
                </gw-modal>
            ` : undefined}
        `;
    }

    start() {
        this.open = true;
        this.searchTerm = '';
        this.users = undefined;
        this.selectedUser = undefined;
    }

    close() {
        this.open = false;
    }

    onSearchInput(e) {
        const value = e.detail?.value ?? e.target.value;
        this.searchTerm = value;
        if (this.searchTimer !== undefined) {
            clearTimeout(this.searchTimer);
        }
        if (value.trim().length < 3) {
            this.users = undefined;
            return;
        }
        this.searchTimer = setTimeout(() => this.searchUsers(), 300);
    }

    async searchUsers() {
        if (this.searchTerm.trim().length < 3) {
            return;
        }
        this.loading = true;
        const search = encodeURIComponent(this.searchTerm.trim());
        const response = await fetch(`/api/gitlab/user?search=${search}`);
        this.loading = false;
        if (!response.ok) {
            this.users = undefined;
            return;
        }
        const body = await response.json();
        const readers = new Set(this.readers ?? []);
        this.users = (body.users ?? []).filter(user => !readers.has(user.username));
    }

    selectUser(user) {
        this.selectedUser = user;
    }

    async invite() {
        if (this.selectedUser === undefined) {
            return;
        }
        const response = await fetch(`/api/workspace/${this.workspaceId}/reader`, {
            method: "POST",
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ username: this.selectedUser.username }),
        });
        if (!response.ok) {
            alert('Einladen fehlgeschlagen');
            throw new Error(`HTTP ${response.status}`);
        }
        const username = this.selectedUser.username;
        this.selectedUser = undefined;
        this.searchTerm = '';
        this.users = undefined;
        this.dispatchEvent(new CustomEvent('gw-invite-reader::success', {
            detail: { username },
            bubbles: true,
            composed: true,
        }));
    }

    async remove(reader) {
        const response = await fetch(`/api/workspace/${this.workspaceId}/reader/${encodeURIComponent(reader)}`, {
            method: "DELETE",
        });
        if (!response.ok) {
            alert('Entziehen fehlgeschlagen');
            throw new Error(`HTTP ${response.status}`);
        }
        this.dispatchEvent(new CustomEvent('gw-invite-reader::success', {
            detail: { removed: reader },
            bubbles: true,
            composed: true,
        }));
    }
});
