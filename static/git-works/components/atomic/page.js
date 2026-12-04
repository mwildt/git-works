import { LitElement, html, css } from '../../lit.js';
import {router} from '../router.js'

customElements.define('gw-page', class extends LitElement {

    static styles = css`
        header {
            display: block;
            background: linear-gradient(135deg, #4CAF50 0%, #2E7D32 100%);
            color: white;
            padding: 24px 0;
            box-shadow: 0 4px 12px rgba(0, 0, 0, 0.1);
            margin-bottom: 32px;
        }
        .content {
            max-width: 1200px;
            margin: 0 auto;
            padding: 0 24px;
        }

        .header {
            display: flex;
            justify-content: flex-start;
            gap: 1rem;
            align-items: center;
        }
    `;

    render() {
        return html`
            <header>
                <div class="content header">
                    <action @click=${(e) => {
                        e.preventDefault();
                        router.go('/');
                    }}><strong>WhatTheGit.AI</strong></action>
                    <slot name="header"></slot>
                </div>
            </header>
            <main>
                <div class="content">
                    <slot></slot>
                </div>
            </main>
        `
    }

});
