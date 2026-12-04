import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-actions', class extends LitElement {

    static properties = {
        end: { type: Boolean, reflect: true }
    };

    static styles = css`
        :host {
            display: flex;
            gap: 8px;
            align-items: center;
            margin-top: 16px;
        }

        :host([end]) {
            justify-content: flex-end;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});
