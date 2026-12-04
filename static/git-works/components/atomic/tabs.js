import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-tabs', class extends LitElement {

    static properties = {
        value: { type: String }
    };

    static styles = css`
        :host {
            display: flex;
            gap: 8px;
            margin-bottom: 20px;
            background-color: #f5f5f5;
            border-radius: 8px;
            padding: 4px;
        }

        ::slotted(gw-tab) {
            flex: 1;
        }
    `;

    constructor() {
        super();
        this.value = '';
        this.addEventListener('gw-tab::select', (e) => {
            this.value = e.detail.value;
            this.dispatchEvent(new CustomEvent('change', {
                detail: { value: this.value },
                bubbles: true,
                composed: true
            }));
        });
    }

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-tab', class extends LitElement {

    static properties = {
        value: { type: String },
        active: { type: Boolean, reflect: true }
    };

    static styles = css`
        :host {
            display: block;
        }

        button {
            width: 100%;
            border: none;
            background: transparent;
            padding: 8px 12px;
            border-radius: 6px;
            font-size: 14px;
            cursor: pointer;
            color: #666;
        }

        :host([active]) button {
            background-color: white;
            color: #2E7D32;
            font-weight: 600;
            box-shadow: 0 1px 3px rgba(0, 0, 0, 0.1);
        }
    `;

    constructor() {
        super();
        this.value = '';
        this.active = false;
    }

    render() {
        return html`
           <button @click=${() => this.dispatchEvent(new CustomEvent('gw-tab::select', {
               detail: { value: this.value },
               bubbles: true,
               composed: true
           }))}><slot></slot></button>
        `;
    }
});
