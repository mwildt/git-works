import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-card', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            max-width: 400px;
            margin: 48px auto 0 auto;
            padding: 32px;
            background-color: white;
            border-radius: 12px;
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
        }

        ::slotted(h3) {
            color: #2E7D32;
            font-size: 20px;
            font-weight: 600;
            margin: 0 0 8px 0;
        }

        ::slotted(p) {
            color: #666;
            font-size: 14px;
            margin-bottom: 20px;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});
