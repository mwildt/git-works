import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-menu', class extends LitElement {

    static properties = {
        open: { type: Boolean, reflect: true }
    };

    static styles = css`
        :host {
            position: relative;
            display: inline-block;
        }

        .menu {
            display: none;
            position: absolute;
            right: 0;
            top: calc(100% + 2px);
            z-index: 20;
            flex-direction: column;
            min-width: 210px;
            padding: 4px;
            background: #fff;
            border: 1px solid #ddd;
            border-radius: 8px;
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.15);
        }

        :host([open]) .menu {
            display: flex;
        }
    `;

    constructor() {
        super();
        this.open = false;
    }

    render() {
        return html`
           <slot></slot>
           <div class="menu"><slot name="menu"></slot></div>
        `;
    }
});

customElements.define('gw-menu-item', class extends LitElement {

    static styles = css`
        :host {
            display: block;
        }

        button {
            background: none;
            border: none;
            text-align: left;
            padding: 8px 10px;
            font-size: 13px;
            border-radius: 6px;
            cursor: pointer;
            color: #333;
            white-space: nowrap;
            width: 100%;
        }

        button:hover {
            background-color: #f0f0f0;
        }
    `;

    render() {
        return html`
           <button @click=${(e) => this.dispatchEvent(new CustomEvent('click', { bubbles: true, composed: true }))}><slot></slot></button>
        `;
    }
});
