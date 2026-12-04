import { LitElement, html } from '../lit.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/card.js';
import './atomic/tabs.js';
import './atomic/actions.js';
import './atomic/error-message.js';

customElements.define('gw-login', class extends LitElement {
    static properties = {
        error: { type: String },
        loading: { type: Boolean },
        mode: { type: String },
        methods: { state: true },
    };


    constructor() {
        super();
        this.error = '';
        this.loading = false;
        this.mode = 'token';
        this.methods = { token: true, oidc: false };
    }

    async connectedCallback() {
        super.connectedCallback();
        try {
            const response = await fetch('/api/auth/methods');
            if (response.ok) {
                this.methods = await response.json();
                if (!this.methods.token && this.methods.oidc) {
                    this.mode = 'oidc';
                }
            }
        } catch (e) {
            // ohne /api/auth/methods bleibt der Token-Login sichtbar
        }
    }

    render() {
        const showModes = this.methods.oidc && this.methods.token;
        return html`
            <gw-card>
                <h3>Anmeldung erforderlich</h3>
                ${showModes ? html`
                    <gw-tabs .value=${this.mode} @change=${(e) => this.mode = e.detail.value}>
                        <gw-tab value="token" ?active=${this.mode === 'token'}>Access Token</gw-tab>
                        <gw-tab value="oidc" ?active=${this.mode === 'oidc'}>GitLab SSO</gw-tab>
                    </gw-tabs>
                ` : undefined}
                ${this.error ? html`<gw-alert>${this.error}</gw-alert>` : undefined}
                ${this.mode === 'oidc' && this.methods.oidc ? html`
                    <p>Melde dich mit deinem GitLab-Account an. Du wirst zu GitLab weitergeleitet.</p>
                    <gw-actions end>
                        <gw-button icon="key" ?disabled=${this.loading} @click=${this.sso}>
                            ${this.loading ? 'Weiterleitung...' : 'Mit GitLab anmelden'}
                        </gw-button>
                    </gw-actions>
                ` : html`
                    <p>Bitte gib deinen Access-Token ein, um fortzufahren.</p>
                    <gw-input type="password" name="password" autocomplete="current-password" .value=${this.token || ''} @input=${(e) => this.token = e.target.value} @keydown=${(e) => e.key === 'Enter' && this.submit(e)}>
                        <span slot="label">Access Token</span>
                    </gw-input>
                    <gw-actions end>
                        <gw-button icon="right-to-bracket" ?disabled=${this.loading} @click=${this.submit}>
                            ${this.loading ? 'Anmelden...' : 'Anmelden'}
                        </gw-button>
                    </gw-actions>
                `}
            </gw-card>
        `;
    }

    sso(event) {
        if (event) event.preventDefault();
        this.loading = true;
        this.error = '';
        location.href = '/api/auth/oidc/login';
    }

    async submit(event) {
        if (event) event.preventDefault();
        this.loading = true;
        this.error = '';
        try {
            const response = await fetch('/api/auth/token', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ token: this.token }),
            });
            if (!response.ok) {
                this.error = 'Anmeldung fehlgeschlagen. Bitte Token prüfen.';
                return;
            }
            this.dispatchEvent(new CustomEvent('gw-login::success', { bubbles: true, composed: true }));
        } catch (e) {
            this.error = 'Netzwerkfehler: ' + e.message;
        } finally {
            this.loading = false;
        }
    }
});
