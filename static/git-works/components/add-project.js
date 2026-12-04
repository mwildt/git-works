import { LitElement, html } from '../lit.js';
import './atomic/button.js';
import './atomic/input.js';
import './atomic/selectable.js';
import './atomic/panel.js';
import './atomic/actions.js';
import './atomic/text.js';

customElements.define('gw-add-project', class extends LitElement {

    static properties = {
        workspaceId: {},
        model: {},
        projects: {},
        branches: {},
        searchTerm: {},
        nextPage: { type: Number },
        searchTimer: {},
        loading: { type: Boolean },
    };


    constructor() {
        super();
        this.searchTerm = '';
        this.nextPage = 0;
        this.searchTimer = undefined;
        this.loading = false;
    }

    async connectedCallback() {
        super.connectedCallback();
    }

    render() {
        if (this.model === undefined) {
            return html`<gw-button icon="plus" @click=${() => this.start()}>Projekt hinzufüegen</gw-button>`
        }

        return html`
            <gw-modal>
                <h3>Git-Projekt hinzufügen</h3>
                
                <gw-section>
                    <h4>Gitlab Repository auswählen</h4>
                    <gw-hint>Mindestens 3 Zeichen eingeben, um in Gitlab zu suchen</gw-hint>
                    <gw-input 
                        .value=${this.searchTerm}
                        placeholder="z.B. my-project"
                        @input=${(e) => this.onSearchInput(e)}
                    >
                        <span slot="label">Suche</span>
                    </gw-input>
                    ${this.projects === undefined
                        ? undefined
                        : html`
                            <gw-selectable-list>
                                ${this.projects.map(project => html`
                                    <gw-selectable 
                                        ?selected=${project.id === this.model.project?.id}
                                        @click=${() => this.selectProject(project)}
                                    >
                                        <span slot="primary">${project.name}</span>
                                        <span slot="secondary">${project.web_url}</span>
                                    </gw-selectable>
                                `)}
                                ${this.projects.length === 0
                                    ? html`<gw-empty>Keine Projekte gefunden</gw-empty>`
                                    : undefined}
                            </gw-selectable-list>
                            ${this.nextPage > 0
                                ? html`<gw-button type="secondary" icon="angle-down" ?disabled=${this.loading} @click=${() => this.loadMore()}>Mehr laden</gw-button>`
                                : undefined}
                        `}
                </gw-section>

                ${this.model.project !== undefined
                    ? html`
                        <h4>Source-Branch auswählen</h4>
                        <gw-selectable-list>
                            ${this.branches && this.branches.map(branch => html`
                                <gw-selectable 
                                    ?selected=${branch.name === this.model.branch?.name}
                                    @click=${() => this.selectBranch(branch)}
                                >
                                    <span slot="primary">${branch.name}</span>
                                </gw-selectable>
                            `)}
                        </gw-selectable-list>

                        ${this.model.branch !== undefined
                            ? html`
                        <gw-section>
                            <h4>Work-Branch festlegen</h4>
                            <gw-hint>Der Work-Branch wird nach dem Auschecken auf Basis von ${this.model.branch.name} neu angelegt; Pushes landen standardmäßig auf diesem Branch</gw-hint>
                            <gw-input .value=${this.model.work_branch || ''} @input=${(e) => this.model = { ...this.model, work_branch: e.target.value }} >
                                <span slot="label">Work-Branch</span>
                            </gw-input>
                        </gw-section>`
                            : undefined}

                        <gw-section>
                            <h4>Zielpfad festlegen</h4>
                            <gw-hint>Hier wird das Projekt ausgecheckt</gw-hint>
                            <gw-input .value=${this.model.path || ''} @input=${(e) => this.model = { ...this.model, path: e.target.value }} >
                                <span slot="label">Pfad</span>
                            </gw-input>
                        </gw-section>`
                        : undefined}
                <gw-actions>
                    <gw-button type="secondary" icon="xmark" @click=${() => this.model = undefined}>Abbrechen</gw-button>
                    ${this.valid() ? html`<gw-button primary icon="plus" @click=${() => this.submit()}>Hinzufügen</gw-button>` : undefined}
                </gw-actions>
            </gw-modal>
        `;
    }

    valid() {
        return this.model
        && !this.empty(this.model.path)
        && this.model.branch != undefined
        && !this.empty(this.model.work_branch)
        && this.model.project != undefined
    }

    empty(v) {
        return v === undefined || v.length == 0
    }
    async selectBranch(branch) {
        this.model = {
            ...this.model,
            branch,
            work_branch: this.empty(this.model?.work_branch) ? `${branch.name}-work` : this.model.work_branch,
        };
    }

    onSearchInput(e) {
        const value = e.detail?.value ?? e.target.value;
        this.searchTerm = value;
        if (this.searchTimer !== undefined) {
            clearTimeout(this.searchTimer);
        }
        if (value.trim().length < 3) {
            this.projects = undefined;
            this.nextPage = 0;
            return;
        }
        this.searchTimer = setTimeout(() => this.searchProjects(), 300);
    }

    async searchProjects() {
        if (this.searchTerm.trim().length < 3) {
            return;
        }
        this.loading = true;
        this.projects = undefined;
        this.nextPage = 0;
        if (this.model.project !== undefined) {
            this.model = { ...this.model, project: undefined };
            this.branches = undefined;
        }
        const result = await this.fetchProjects(1);
        this.loading = false;
        if (result) {
            this.projects = result.projects ?? [];
            this.nextPage = result.next_page ?? 0;
        }
    }

    async loadMore() {
        if (this.nextPage < 1) {
            return;
        }
        this.loading = true;
        const page = this.nextPage;
        const result = await this.fetchProjects(page);
        this.loading = false;
        if (result) {
            const existing = this.projects ?? [];
            const existingIds = new Set(existing.map(p => p.id));
            this.projects = [...existing, ...(result.projects ?? []).filter(p => !existingIds.has(p.id))];
            this.nextPage = result.next_page ?? 0;
        }
    }

    async fetchProjects(page) {
        const search = encodeURIComponent(this.searchTerm.trim());
        const response = await fetch(`/api/gitlab/project?search=${search}&page=${page}`);
        if (!response.ok) {
            return undefined;
        }
        return await response.json();
    }

    async selectProject(project) {
        this.model = { ...this.model, project, path: project.path_with_namespace };
        this.branches = undefined;
        const response = await fetch(`/api/gitlab/project/${project.id}/branches`);
        this.branches = await response.json();
    }

    async start() {
        this.model = {};
        this.searchTerm = '';
        this.projects = undefined;
        this.nextPage = 0;
    }

    async submit() {
        const response = await fetch(`/api/workspace/${this.workspaceId}/project`, {
            method: "POST",
            body: JSON.stringify(this.model),
        });
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        this.dispatchEvent(new CustomEvent('gw-add-project::success', {
            detail: this.model,
            bubbles: true,
            composed: true,
        }));

        this.model = undefined;
    }
});