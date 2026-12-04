import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-list', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            margin: 8px 0;
        }

        ul {
            list-style: none;
            margin: 0;
            padding: 0;
            display: flex;
            flex-direction: column;
            gap: 4px;
        }

        ::slotted(li) {
            font-size: 13px;
            display: flex;
            gap: 8px;
            align-items: center;
        }
    `;

    render() {
        return html`
           <ul><slot></slot></ul>
        `;
    }
});
