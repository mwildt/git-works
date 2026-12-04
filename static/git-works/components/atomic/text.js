import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-hint', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            color: #666;
            font-size: 14px;
            margin-bottom: 8px;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-mono', class extends LitElement {

    static styles = css`
        :host {
            font-family: monospace;
            color: #555;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-error', class extends LitElement {

    static styles = css`
        :host {
            color: #c62828;
            font-size: 13px;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-dir', class extends LitElement {

    static properties = {
        indent: { type: Number, reflect: true }
    };

    static styles = css`
        :host {
            display: block;
            font-weight: 600;
            color: #555;
            margin-top: 16px;
        }
    `;

    constructor() {
        super();
        this.indent = 0;
    }

    updated() {
        this.style.marginLeft = this.indent > 0 ? `${this.indent * 24}px` : '';
    }

    render() {
        return html`
           <slot></slot>
        `;
    }
});
