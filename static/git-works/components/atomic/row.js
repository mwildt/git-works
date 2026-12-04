import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-row', class extends LitElement {

    static properties = {
        indent: { type: Number, reflect: true }
    };

    static styles = css`
        :host {
            display: block;
            font-family: 'Segoe UI', Tahoma, Geneva, Verdana, sans-serif;
            margin: 20px auto;
            padding: 12px;
            border-radius: 12px;
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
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

customElements.define('gw-row-footer', class extends LitElement {

    static styles = css`
        :host {
            display: flex;
            justify-content: space-between;
            align-items: center;
            gap: 8px;
        }

        .line {
            display: flex;
            align-items: center;
            gap: 8px;
            flex-wrap: nowrap;
            min-width: 0;
            overflow: hidden;
        }

        .line ::slotted(.name) {
            font-weight: 600;
            white-space: nowrap;
            overflow: hidden;
            text-overflow: ellipsis;
        }

        .line ::slotted(h3) {
            margin: 0;
        }

        .actions {
            display: flex;
            align-items: center;
            gap: 6px;
            flex-shrink: 0;
        }
    `;

    constructor() {
        super();
    }

    render() {
        return html`
           <div class="line"><slot></slot></div>
           <div class="actions"><slot name="actions"></slot></div>
        `;
    }
});
