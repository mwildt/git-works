import { LitElement, html, css } from '../lit.js';
import './atomic/badge.js';

customElements.define('gw-running-workloads', class extends LitElement {

    static properties = {
        count: { type: Number },
    };

    static styles = css`
        :host {
            display: inline-flex;
            align-items: center;
            gap: 6px;
            font-weight: 600;
        }
    `;

    constructor() {
        super();
        this.count = null;
    }

    connectedCallback() {
        super.connectedCallback();
        this.load();
        this._timer = setInterval(() => this.load(), 30000);
    }

    disconnectedCallback() {
        super.disconnectedCallback();
        clearInterval(this._timer);
    }

    async load() {
        try {
            const response = await fetch('/api/workload/running');
            if (!response.ok) {
                return;
            }
            const body = await response.json();
            this.count = body.count ?? 0;
        } catch (e) {
            // keep previous count on transient errors
        }
    }

    render() {
        if (this.count === null) {
            return html``;
        }
        return html`
            <span>Workloads</span>
            <gw-badge ?ok=${this.count > 0}>${this.count} aktiv</gw-badge>
        `;
    }
});
