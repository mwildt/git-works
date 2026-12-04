import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-panel', class extends LitElement {

    static styles = css`
        :host {
            display: flex;
            flex-direction: column;
            gap: 8px;
            padding: 12px;
            margin: 8px 0;
            background-color: #f9f9f9;
            border-radius: 8px;
        }

        ::slotted(.title) {
            font-weight: bold;
            margin-bottom: 8px;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-section', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            margin-bottom: 20px;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});
