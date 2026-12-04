import { LitElement, html, css } from '../../lit.js';

customElements.define('gw-selectable', class extends LitElement {
    static properties = {
        selected: { type: Boolean, reflect: true }
    };

    static styles = css`
        :host {
            display: block;
            margin: 4px 0;
        }

        .selectable-item {
            padding: 12px 16px;
            border-radius: 8px;
            cursor: pointer;
            transition: all 0.2s ease;
            border: 2px solid transparent;
            background-color: white;
            display: flex;
            justify-content: space-between;
            align-items: center;
        }

        .selectable-item:hover {
            background-color: #f5f5f5;
            border-color: #e0e0e0;
        }

        .selectable-item.selected {
            background-color: #e8f5e8;
            border-color: #4CAF50;
            font-weight: 600;
        }

        .selectable-item span {
            color: #333;
        }

        .selectable-item.selected span:first-child {
            color: #2E7D32;
        }

        .url {
            font-size: 12px;
            color: #666;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
            max-width: 200px;
        }
    `;

    constructor() {
        super();
        this.selected = false;
    }

    handleClick() {
        this.dispatchEvent(new CustomEvent('click', {
            bubbles: true,
            composed: true
        }));
    }

    render() {
        return html`
            <div 
                class="selectable-item ${this.selected ? 'selected' : ''}"
                @click=${this.handleClick}
            >
                <span><slot name="primary"></slot></span>
                <span class="url"><slot name="secondary"></slot></span>
            </div>
        `;
    }
});

customElements.define('gw-selectable-list', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            max-height: 200px;
            overflow-y: auto;
            border: 1px solid #e0e0e0;
            border-radius: 8px;
            margin: 8px 0;
        }

        ::-webkit-scrollbar {
            width: 8px;
        }

        ::-webkit-scrollbar-track {
            background: #f1f1f1;
            border-radius: 4px;
        }

        ::-webkit-scrollbar-thumb {
            background: #c1c1c1;
            border-radius: 4px;
        }

        ::-webkit-scrollbar-thumb:hover {
            background: #a1a1a1;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});

customElements.define('gw-empty', class extends LitElement {

    static styles = css`
        :host {
            display: block;
            padding: 16px;
            color: #999;
            font-size: 14px;
            text-align: center;
        }
    `;

    render() {
        return html`
           <slot></slot>
        `;
    }
});