import { LitElement, html, css } from '../../lit.js';
import { icons } from '../../icons.js';

customElements.define('gw-icon', class extends LitElement {

    static properties = {
        name: { type: String }
    };

    static styles = css`
        :host {
            display: inline-flex;
            flex-shrink: 0;
        }
        svg {
            width: 1em;
            height: 1em;
            fill: currentColor;
        }
    `;

    render() {
        const icon = icons[this.name];
        if (!icon) {
            return html``;
        }
        const [width, height, path] = icon;
        return html`<svg viewBox="0 0 ${width} ${height}" aria-hidden="true"><path d=${path}></path></svg>`;
    }
});
