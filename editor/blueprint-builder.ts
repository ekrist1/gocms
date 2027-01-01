import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { styleMap } from 'lit/directives/style-map.js'
import { token } from './api.ts'
import { ask } from './dialog.ts'
import { EditorElement, message, openDialog } from './element.ts'
import {
  allTypes,
  pickFieldType,
  type CustomType,
  type TypeSetting,
} from './field-types.ts'
import { choices, type FieldConfig } from './fields.ts'

// A field, or the fields of a fieldset. field can also name a fieldset's field.
interface FieldRow {
  handle?: string
  field?: FieldConfig | string
  import?: string
  prefix?: string
}
interface Section {
  display?: string
  instructions?: string
  fields: FieldRow[]
}
interface Tab {
  display?: string
  sections: Section[]
  fields?: FieldRow[]
}
interface Data {
  title?: string
  tabs?: Record<string, Tab>
  sections?: Section[]
  fields?: FieldRow[]
  [key: string]: unknown
}
type Kind = 'Blueprint' | 'Fieldset'
// The capitals come from the Go struct.
interface Definition {
  ID: number
  Kind: Kind
  Namespace: string
  Handle: string
  Title: string
  Data: Data
}

const validHandle = /^[a-zA-Z0-9_-]+$/

const newSection = (): Section => ({ display: 'Content', fields: [] })
const newTab = (display: string): Tab => ({ display, sections: [newSection()] })
// Letters that don't take apart into a plain letter and an accent.
const letters: Record<string, string> = {
  æ: 'ae',
  ø: 'o',
  å: 'a',
  ß: 'ss',
  œ: 'oe',
  đ: 'd',
  ł: 'l',
}
export const slug = (text: string) =>
  text
    .toLowerCase()
    .replace(/[æøåßœđł]/g, (c) => letters[c])
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
const config = (row: FieldRow) =>
  typeof row.field === 'object' ? row.field : undefined
const typed = (e: Event) => (e.target as HTMLInputElement).value

const rules = (field: FieldConfig) =>
  Array.isArray(field.validate) ? field.validate : splitRules(field.validate)
const splitRules = (text = '') => text.split('|').filter(Boolean)

const optionLines = (field: FieldConfig) =>
  choices(field)
    .map(([key, label]) => key + '=' + label)
    .join('\n')
const parseOptions = (text: string) =>
  Object.fromEntries(
    text
      .split('\n')
      .filter(Boolean)
      .map((line) => {
        const [key, ...label] = line.split('=')
        return [key.trim(), label.join('=').trim() || key.trim()]
      }),
  )

/** Lists blueprints or fieldsets, and edits their tabs, sections and fields. */
@customElement('cms-blueprint-builder')
export class BlueprintBuilder extends EditorElement {
  @property() heading = ''
  @property() kind: Kind = 'Blueprint'
  @property({ type: Array }) catalog: Definition[] = []
  /** Asset containers that a field can be limited to, as handle and title. */
  @property({ type: Array }) containers: { handle: string; title: string }[] =
    []
  /** Field types from other packages. */
  @property({ type: Array }) types: CustomType[] = []
  /** Where definitions are saved. */
  @property() action = ''

  @state() private query = ''
  // The definition being edited. Its data is changed in place, then drawn again.
  @state() private item: Definition | null = null
  @state() private tab = 'main'
  @state() private raw: string | null = null
  @state() private error = ''
  @state() private section: { index: number; draft: Section } | null = null
  @state() private field: {
    index: number
    section: Section
    draft: FieldRow
    /** The handle follows the name until it is typed. */
    follows: boolean
  } | null = null
  @state() private fieldError = ''
  // Whether to choose the next field's type after adding this one.
  private another = false
  private dragged: { section: Section; index: number } | null = null

  private fieldIcon(row: FieldRow) {
    if (row.import) return 'Link2'
    const type = config(row)?.type ?? ''
    return this.type(type)?.icon || 'FileText'
  }
  private type(handle = 'text') {
    return allTypes(this.types).find((t) => t.handle === handle)
  }
  private get isSet() {
    return this.item?.Kind === 'Fieldset'
  }
  private get tabs() {
    return this.item?.Data.tabs || {}
  }
  private get sections(): Section[] {
    if (!this.item) return []
    return this.isSet
      ? [this.item.Data as Section]
      : this.tabs[this.tab]?.sections || []
  }
  // Every list of fields in the definition.
  private groups(data: Data): Section[] {
    return this.isSet
      ? [data as Section]
      : Object.values(data.tabs || {}).flatMap((t) => t.sections)
  }
  private get fieldsets() {
    return this.catalog.filter(
      (i) => i.Kind === 'Fieldset' && i.Handle !== this.item?.Handle,
    )
  }

  private open(item: Definition) {
    this.item = structuredClone(item)
    const data = (this.item.Data ??= {})
    this.raw = null
    this.error = ''
    this.dirty = false
    if (this.isSet) {
      data.fields ??= []
      return
    }
    if (!data.tabs || !Object.keys(data.tabs).length) {
      data.tabs = {
        main: {
          display: 'Main',
          sections: data.sections || [
            { display: 'Content', fields: data.fields || [] },
          ],
        },
      }
      delete data.sections
      delete data.fields
    }
    for (const t of Object.values(data.tabs)) {
      if (!t.sections) {
        t.sections = [{ fields: t.fields || [] }]
        delete t.fields
      }
      for (const s of t.sections) s.fields ??= []
    }
    this.tab = Object.keys(data.tabs).sort((a, b) =>
      a === 'main' ? -1 : b === 'main' ? 1 : a.localeCompare(b),
    )[0]
  }
  private create() {
    const main = newTab('Main')
    main.sections[0].fields.push(
      {
        handle: 'title',
        field: { display: 'Title', type: 'text', validate: ['required'] },
      },
      { handle: 'content', field: { display: 'Content', type: 'bard' } },
    )
    this.open({
      Kind: this.kind,
      ID: 0,
      Title: '',
      Handle: '',
      Namespace: '',
      Data: this.kind === 'Fieldset' ? { fields: [] } : { tabs: { main } },
    })
  }
  private async close() {
    if (
      this.dirty &&
      !(await ask({
        title: 'Discard changes?',
        description: 'Your edits to this form will be lost.',
        action: 'Discard',
        destructive: true,
      }))
    )
      return
    this.item = null
    this.dirty = false
  }
  private toggleJSON() {
    if (!this.item) return
    if (this.raw === null) {
      this.raw = JSON.stringify(this.item.Data, null, 2)
      return
    }
    try {
      this.open({ ...this.item, Data: JSON.parse(this.raw) })
      this.dirty = true
    } catch (e) {
      this.error = message(e)
    }
  }

  private async editTab(rename = false) {
    const { tabs } = this
    const name = await ask({
      title: rename ? 'Rename tab' : 'Add tab',
      label: 'Tab name',
      value: rename ? tabs[this.tab].display || this.tab : '',
      action: rename ? 'Rename' : 'Add tab',
      validate: (value) => {
        if (!value) return 'Enter a tab name.'
        const taken = Object.entries(tabs).some(
          ([key, t]) =>
            (!rename || key !== this.tab) &&
            (t.display || key).toLowerCase() === value.toLowerCase(),
        )
        return taken || (!rename && slug(value) in tabs)
          ? 'Choose a unique tab name.'
          : ''
      },
    })
    if (!name) return
    if (rename) tabs[this.tab].display = name
    else {
      this.tab = slug(name)
      tabs[this.tab] = newTab(name)
    }
    this.changed()
  }
  private async removeTab() {
    const ok = await ask({
      title: 'Remove this tab?',
      description:
        'All sections and fields on this tab will be removed from the form. Existing entry data will be kept.',
      action: 'Remove tab',
      destructive: true,
    })
    if (!ok) return
    const old = this.tab
    this.tab = Object.keys(this.tabs).find((k) => k !== old)!
    delete this.tabs[old]
    this.changed()
  }

  private async editSection(index = -1) {
    const draft =
      index < 0 ? newSection() : structuredClone(this.sections[index])
    this.section = { index, draft }
    await openDialog(this, '.section-editor')
  }
  private applySection(event: Event) {
    event.preventDefault()
    if (!this.section) return
    const { index, draft } = this.section
    if (index < 0) this.sections.push(draft)
    else this.sections[index] = draft
    this.changed()
    this.closeDialogs()
  }

  private async editField(
    section: Section,
    index = -1,
    draft: FieldRow = structuredClone(section.fields[index]),
    follows = false,
  ) {
    this.field = { index, section, draft, follows }
    this.fieldError = ''
    await openDialog(this, '.field-editor')
  }
  // A new field starts with a name and handle from its type, so that it can be
  // added as it is. The name is selected, so typing replaces it.
  private async addField(section: Section) {
    const type = await pickFieldType(allTypes(this.types))
    if (!type) return
    const name = this.freeName(this.type(type)?.label ?? type)
    await this.editField(
      section,
      -1,
      { handle: slug(name), field: { type, display: name, width: 100 } },
      true,
    )
    this.find<HTMLInputElement>('.field-editor [name=display]').select()
  }
  private freeName(label: string) {
    const taken = new Set(
      this.groups(this.item!.Data).flatMap((s) => s.fields.map((f) => f.handle)),
    )
    let name = label
    for (let n = 2; taken.has(slug(name)); n++) name = label + ' ' + n
    return name
  }
  private async changeType() {
    const { draft, follows } = this.field!
    const field = config(draft)!
    const before = this.type(field.type)?.label
    const type = await pickFieldType(allTypes(this.types), field.type ?? 'text')
    if (!type) return
    field.type = type
    // A name that only says the old type follows too.
    if (follows && before && field.display?.replace(/ \d+$/, '') === before) {
      field.display = this.freeName(this.type(type)?.label ?? type)
      draft.handle = slug(field.display)
    }
    this.requestUpdate()
  }
  private applyField(event: Event) {
    event.preventDefault()
    if (!this.item || !this.field) return
    const { index, section, draft } = this.field
    if (!draft.import) {
      const handle =
        draft.handle?.trim() || slug(config(draft)?.display || '')
      if (!validHandle.test(handle)) {
        this.fieldError =
          'Use letters, digits, underscores or hyphens for the handle.'
        return
      }
      const taken = this.groups(this.item.Data).some((s) =>
        s.fields.some(
          (other, i) =>
            other.handle === handle && (s !== section || i !== index),
        ),
      )
      if (taken) {
        this.fieldError = 'This handle is already in use.'
        return
      }
      draft.handle = handle
    }
    if (index < 0) section.fields.push(draft)
    else section.fields[index] = draft
    this.changed()
    this.closeDialogs()
    if (this.another) void this.addField(section)
  }
  private duplicate(section: Section, index: number) {
    const copy = structuredClone(section.fields[index])
    const field = config(copy)
    if (field) field.display = (field.display || copy.handle) + ' copy'
    copy.handle += '_copy'
    void this.editField(section, -1, copy)
  }
  private closeDialogs = () =>
    this.renderRoot
      .querySelectorAll<HTMLDialogElement>('dialog[open]')
      .forEach((d) => d.close())

  private move(list: unknown[], from: number, to: number) {
    if (to < 0 || to >= list.length || from === to) return
    list.splice(to, 0, ...list.splice(from, 1))
    this.changed()
  }
  // Keeps the focus on the field that moves, so the keys can be pressed again.
  private async moveByKey(event: KeyboardEvent, section: Section, i: number) {
    const to = { ArrowUp: i - 1, ArrowDown: i + 1 }[event.key]
    if (to === undefined) return
    event.preventDefault()
    const grid = (event.currentTarget as Element).closest('.field-grid')
    this.move(section.fields, i, to)
    await this.updateComplete
    grid?.querySelectorAll<HTMLElement>('.grip')[to]?.focus()
  }
  private async removeFrom(list: unknown[], index: number, type: string) {
    const ok = await ask({
      title: 'Remove this ' + type + '?',
      description: 'Existing entry data will be kept.',
      action: 'Remove ' + type,
      destructive: true,
    })
    if (!ok) return
    list.splice(index, 1)
    this.changed()
  }

  private async save(event: Event) {
    event.preventDefault()
    if (!this.item) return
    this.error = ''
    try {
      const data: Data =
        this.raw === null ? this.item.Data : JSON.parse(this.raw)
      const groups = this.groups(data)
      if (!groups.length) throw Error('Add a section before saving.')
      const seen = new Set<string>()
      for (const group of groups)
        for (const { import: fieldset, handle = '' } of group.fields) {
          if (fieldset) continue
          if (!validHandle.test(handle) || seen.has(handle))
            throw Error(
              'Each field needs a unique handle using letters, digits, underscores or hyphens.',
            )
          seen.add(handle)
        }
      const { Kind, ID, Handle, Namespace } = this.item
      const response = await fetch(this.action, {
        method: 'POST',
        body: new URLSearchParams({
          _token: token(),
          kind: Kind,
          id: String(ID),
          handle: Handle,
          namespace: Namespace,
          data_json: JSON.stringify(data),
        }),
      })
      if (!response.ok || response.url.endsWith('/login'))
        throw Error(
          'Could not save. Check your access, handles and fieldset imports.',
        )
      this.dirty = false
      location.assign(this.action + (this.isSet ? '?kind=fieldset' : ''))
    } catch (e) {
      this.error = message(e)
    }
  }

  protected override render() {
    return this.item ? this.editor(this.item) : this.list()
  }

  private list() {
    const query = this.query.trim().toLowerCase()
    const groups = new Map<string, (Definition & { owner: string })[]>()
    for (const row of this.catalog) {
      const words = [row.Title, row.Namespace, row.Handle].join(' ')
      if (row.Kind !== this.kind || !words.toLowerCase().includes(query))
        continue
      const [type, ...rest] = row.Namespace.split('.')
      const name = type || 'Fieldsets'
      if (!groups.has(name)) groups.set(name, [])
      groups.get(name)!.push({ ...row, owner: rest.join('.') || row.Handle })
    }
    const set = this.kind === 'Fieldset'
    const owner = (group: string) =>
      set
        ? 'Handle'
        : ({ collections: 'Collection', taxonomies: 'Taxonomy' }[group] ??
          'Owner')
    return html`<div class="page-heading">
        <h1>
          <cms-icon name=${set ? 'ListTree' : 'Columns3'}></cms-icon
          >${this.heading}
        </h1>
        <button type="button" class="primary" @click=${() => this.create()}>
          <cms-icon name="Plus"></cms-icon
          ><span>Create ${this.kind.toLowerCase()}</span>
        </button>
      </div>
      <div class="filter-bar">
        <label class="search-box"
          ><cms-icon name="Search"></cms-icon
          ><input
            type="search"
            placeholder="Search by name or handle"
            aria-label="Search by name or handle"
            .value=${this.query}
            @input=${(e: Event) => (this.query = typed(e))}
        /></label>
      </div>
      ${[...groups].map(
        ([name, rows]) =>
          html`<section class="catalog-group">
            <h2>${name}</h2>
            <div class="list-shell">
              <div class="catalog-head">
                <span>${this.kind}</span><span>${owner(name)}</span>
              </div>
              <div class="catalog-body">
                ${rows.map(
                  (row) =>
                    html`<button
                      type="button"
                      class="catalog-row"
                      @click=${() => this.open(row)}
                    >
                      <cms-icon
                        name=${set ? 'ListTree' : 'PanelsTopLeft'}
                      ></cms-icon>
                      <span class="dot ${row.ID ? '' : 'built-in'}"></span>
                      <span>${row.Title}</span>
                      ${row.ID
                        ? nothing
                        : html`<small class="hint">Built-in</small>`}
                      <code>${row.owner}</code
                      ><cms-icon name="ChevronRight"></cms-icon>
                    </button>`,
                )}
              </div>
            </div>
          </section>`,
      )}
      ${groups.size
        ? nothing
        : html`<div class="empty-list list-shell">
            <p>
              ${this.query
                ? 'No matches. Try a different search.'
                : set
                  ? 'Create a fieldset to reuse fields across blueprints.'
                  : 'Create a blueprint to define your first form.'}
            </p>
          </div>`}`
  }

  private editor(item: Definition) {
    const raw = this.raw !== null
    return html`<div class="page-heading">
        <button
          type="button"
          class="icon-action"
          aria-label="Back to list"
          @click=${() => this.close()}
        >
          <cms-icon name="ArrowLeft"></cms-icon>
        </button>
        <h1>
          <cms-icon name=${this.isSet ? 'ListTree' : 'Columns3'}></cms-icon
          ><span
            >${item.Title ? 'Edit' : 'Create'} ${item.Kind.toLowerCase()}</span
          >
        </h1>
        <button
          type="button"
          class="secondary"
          @click=${() => this.toggleJSON()}
        >
          <cms-icon name="CodeXml"></cms-icon
          ><span>${raw ? 'Visual editor' : 'JSON'}</span>
        </button>
        <button class="primary" form="definition" type="submit">
          Save changes
        </button>
      </div>
      ${this.error
        ? html`<p class="notice failure" role="alert">${this.error}</p>`
        : nothing}
      ${this.settings(item, raw)}
      ${raw
        ? html`<textarea
            class="control font-mono"
            aria-label="Definition JSON"
            rows="24"
            .value=${this.raw ?? ''}
            @input=${(e: Event) => {
              this.raw = typed(e)
              this.dirty = true
            }}
          ></textarea>`
        : this.fields()}
      <dialog
        class="cp-modal section-editor"
        aria-label="Section settings"
        @close=${() => (this.section = null)}
      >
        ${this.section ? this.sectionForm(this.section) : nothing}
      </dialog>
      <dialog
        class="cp-modal field-modal field-editor"
        aria-label="Field settings"
        @close=${() => (this.field = null)}
      >
        ${this.field ? this.fieldForm(this.field) : nothing}
      </dialog>`
  }

  private settings(item: Definition, raw: boolean) {
    return html`<form
      id="definition"
      class="setting-group"
      @submit=${this.save}
      @input=${() => this.changed()}
    >
      <h2>Settings</h2>
      <label class="setting"
        ><span
          >Title<small>Use a singular name like Article or Product.</small></span
        ><input
          class="control"
          placeholder=${item.Title || 'Article'}
          ?readonly=${raw}
          .value=${item.Data.title ?? ''}
          @input=${(e: Event) => (item.Data.title = typed(e))}
      /></label>
      <label class="setting"
        ><span>Handle<small>Used in templates and API requests.</small></span
        ><input
          class="control font-mono"
          required
          pattern="[a-zA-Z0-9_\\-]+"
          name="handle"
          placeholder="article"
          ?readonly=${!!item.ID}
          .value=${item.Handle}
          @input=${(e: Event) => (item.Handle = typed(e))}
      /></label>
      ${this.isSet
        ? nothing
        : html`<label class="setting"
            ><span
              >Namespace<small
                >Choose the content this blueprint belongs to.</small
              ></span
            ><input
              class="control font-mono"
              required
              list="namespaces"
              name="namespace"
              placeholder="collections.blog"
              ?readonly=${!!item.ID}
              .value=${item.Namespace}
              @input=${(e: Event) => (item.Namespace = typed(e))}
          /></label>`}
    </form>`
  }

  private fields() {
    const keys = Object.keys(this.tabs)
    return html`${this.isSet
      ? nothing
      : html`<div class="builder-tabs">
          ${keys.map(
            (key) =>
              html`<button
                type="button"
                class=${key === this.tab ? 'active' : ''}
                @click=${() => (this.tab = key)}
              >
                ${this.tabs[key].display || key}
              </button>`,
          )}
          <button
            type="button"
            class="icon-action"
            aria-label="Rename tab"
            title="Rename tab"
            @click=${() => this.editTab(true)}
          >
            <cms-icon name="Pencil"></cms-icon>
          </button>
          ${keys.length > 1
            ? html`<button
                type="button"
                class="icon-action destructive"
                aria-label="Remove tab"
                title="Remove tab"
                @click=${() => this.removeTab()}
              >
                <cms-icon name="Trash2"></cms-icon>
              </button>`
            : nothing}
          <button
            type="button"
            class="icon-action add-tab"
            aria-label="Add tab"
            title="Add tab"
            @click=${() => this.editTab()}
          >
            <cms-icon name="Plus"></cms-icon>
          </button>
        </div>`}
    ${this.sections.map((s, n) => this.sectionCard(s, n))}
    ${this.isSet
      ? nothing
      : html`<button
          type="button"
          class="secondary"
          @click=${() => this.editSection()}
        >
          <cms-icon name="Plus"></cms-icon>Add section
        </button>`}`
  }

  private sectionCard(s: Section, n: number) {
    const { sections, fieldsets } = this
    const action = (
      title: string,
      icon: string,
      run: () => unknown,
      kind = '',
    ) =>
      html`<button
        type="button"
        class="icon-action ${kind}"
        title=${title}
        @click=${run}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    return html`<section class="builder-section">
      <header>
        <h2>${this.isSet ? 'Fields' : s.display || 'Section'}</h2>
        ${this.isSet
          ? nothing
          : html`<div class="row-actions">
              ${n > 0
                ? action('Move section up', 'ArrowUp', () =>
                    this.move(sections, n, n - 1),
                  )
                : nothing}
              ${n + 1 < sections.length
                ? action('Move section down', 'ArrowDown', () =>
                    this.move(sections, n, n + 1),
                  )
                : nothing}
              ${action('Edit section', 'Pencil', () => this.editSection(n))}
              ${sections.length > 1
                ? action(
                    'Remove section',
                    'Trash2',
                    () => this.removeFrom(sections, n, 'section'),
                    'destructive',
                  )
                : nothing}
            </div>`}
      </header>
      ${s.instructions ? html`<p class="hint">${s.instructions}</p>` : nothing}
      <div class="field-grid">
        ${s.fields.map((f, i) => this.fieldTile(s, f, i))}
      </div>
      <div class="builder-tools">
        <button type="button" @click=${() => this.addField(s)}>
          <cms-icon name="Plus"></cms-icon>Add field
        </button>
        ${fieldsets.length && !this.isSet
          ? html`<button
              type="button"
              @click=${() =>
                this.editField(s, -1, { import: fieldsets[0].Handle })}
            >
              <cms-icon name="Link2"></cms-icon>Link fieldset
            </button>`
          : nothing}
      </div>
    </section>`
  }

  private fieldTile(s: Section, f: FieldRow, i: number) {
    const width = (config(f)?.width || 100) + '%'
    return html`<div
      class="field-tile"
      style=${styleMap({ width })}
      @dragover=${(e: DragEvent) => e.preventDefault()}
      @drop=${(e: DragEvent) => {
        e.preventDefault()
        if (this.dragged?.section === s)
          this.move(s.fields, this.dragged.index, i)
        this.dragged = null
      }}
    >
      <div class="tile-body">
        <button
          type="button"
          class="grip"
          draggable="true"
          title="Drag to reorder or use the up and down arrow keys"
          @dragstart=${(e: DragEvent) => {
            this.dragged = { section: s, index: i }
            e.dataTransfer?.setData('text/plain', String(i))
          }}
          @dragend=${() => (this.dragged = null)}
          @keydown=${(e: KeyboardEvent) => this.moveByKey(e, s, i)}
        >
          <cms-icon name="GripVertical"></cms-icon>
        </button>
        <button
          type="button"
          class="field-title"
          title=${f.handle || f.import || ''}
          @click=${() => this.editField(s, i)}
        >
          <cms-icon name=${this.fieldIcon(f)}></cms-icon>
          <span>${f.import || config(f)?.display || f.handle}</span>
          ${f.import ? html`<small>Fieldset</small>` : nothing}
        </button>
        ${f.import
          ? nothing
          : html`<button
                type="button"
                class="width-pill"
                @click=${() => this.editField(s, i)}
              >
                ${width}</button
              ><button
                type="button"
                class="icon-action"
                title="Duplicate field"
                @click=${() => this.duplicate(s, i)}
              >
                <cms-icon name="Copy"></cms-icon>
              </button>`}
        <button
          type="button"
          class="icon-action destructive"
          title="Remove field"
          @click=${() => this.removeFrom(s.fields, i, 'field')}
        >
          <cms-icon name="Trash2"></cms-icon>
        </button>
      </div>
    </div>`
  }

  private sectionForm({ index, draft }: { index: number; draft: Section }) {
    return html`<form @submit=${this.applySection}>
      <header>
        <cms-icon name="PanelsTopLeft"></cms-icon>
        <h2>${index < 0 ? 'Add section' : 'Edit section'}</h2>
      </header>
      <div class="modal-body">
        <label
          >Section name<input
            autofocus
            class="control"
            .value=${draft.display ?? ''}
            @input=${(e: Event) => (draft.display = typed(e))}
        /></label>
        <label
          >Instructions<textarea
            class="control"
            .value=${draft.instructions ?? ''}
            @input=${(e: Event) => (draft.instructions = typed(e))}
          ></textarea>
        </label>
      </div>
      <footer>
        <button class="secondary" type="button" @click=${this.closeDialogs}>
          Cancel</button
        ><button class="primary">Apply</button>
      </footer>
    </form>`
  }

  private fieldForm({ index, draft }: { index: number; draft: FieldRow }) {
    const field = config(draft)
    const info = field && this.type(field.type)
    return html`<form @submit=${this.applyField}>
      <header>
        <cms-icon name=${this.fieldIcon(draft)}></cms-icon>
        <h2>
          ${draft.import
            ? 'Link fieldset'
            : index < 0
              ? 'New field'
              : 'Edit field'}
        </h2>
        ${field
          ? html`<button
              type="button"
              class="secondary change-type"
              title="Change the field type"
              @click=${() => this.changeType()}
            >
              ${info?.label ?? field.type}<cms-icon
                name="ChevronDown"
              ></cms-icon>
            </button>`
          : nothing}
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${this.closeDialogs}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="modal-body">
        ${draft.import
          ? this.importInputs(draft)
          : field
            ? this.fieldInputs(draft, field)
            : html`<p class="hint">Edit this field reference in JSON.</p>`}
        <p class="field-error" role="alert">${this.fieldError}</p>
      </div>
      <footer>
        <button type="button" class="secondary" @click=${this.closeDialogs}>
          Cancel</button
        >${index < 0 && !draft.import
          ? html`<button
              type="button"
              class="secondary"
              @click=${(e: Event) => {
                this.another = true
                ;(e.currentTarget as HTMLButtonElement).form!.requestSubmit()
              }}
            >
              Add and choose another
            </button>`
          : nothing}<button
          class="primary"
          @click=${() => (this.another = false)}
        >
          ${index < 0 && !draft.import ? 'Add field' : 'Apply'}
        </button>
      </footer>
    </form>`
  }

  private importInputs(draft: FieldRow) {
    return html`<div class="form-grid">
      <label
        >Fieldset<select
          class="control"
          @change=${(e: Event) => (draft.import = typed(e))}
        >
          ${this.fieldsets.map(
            (fs) =>
              html`<option
                value=${fs.Handle}
                .selected=${fs.Handle === draft.import}
              >
                ${fs.Title}
              </option>`,
          )}
        </select></label
      >
      <label
        >Handle prefix<input
          class="control"
          placeholder="hero_"
          .value=${draft.prefix ?? ''}
          @input=${(e: Event) => (draft.prefix = typed(e))}
      /></label>
    </div>`
  }

  // A setting of a field type from another package. A value that is left empty
  // isn't stored, so the default applies.
  private settingInput(
    setting: TypeSetting,
    stored: unknown,
    set: (key: string, value: unknown) => void,
  ) {
    const { handle, label, type } = setting
    const value = stored ?? setting.default
    const help = setting.help ? html`<small>${setting.help}</small>` : nothing
    if (type === 'toggle')
      return html`<label class="toggle-label"
        ><input
          type="checkbox"
          class="switch"
          role="switch"
          .checked=${value === true}
          @change=${(e: Event) =>
            set(handle, (e.target as HTMLInputElement).checked)}
        />${label}${help}</label
      >`
    if (type === 'select')
      return html`<label
        >${label}<select
          class="control"
          @change=${(e: Event) => set(handle, typed(e) || undefined)}
        >
          ${setting.default === undefined
            ? html`<option value="">Choose…</option>`
            : nothing}
          ${(setting.options || []).map(
            (o) =>
              html`<option value=${o.value} .selected=${o.value === value}>
                ${o.label}
              </option>`,
          )}</select
        >${help}</label
      >`
    const placeholder = String(setting.default ?? '')
    if (type === 'textarea')
      return html`<label class="full"
        >${label}<textarea
          class="control"
          placeholder=${placeholder}
          .value=${String(stored ?? '')}
          @change=${(e: Event) => set(handle, typed(e) || undefined)}
        ></textarea
        >${help}</label
      >`
    return html`<label
      >${label}<input
        class="control"
        type=${type === 'integer' ? 'number' : 'text'}
        placeholder=${placeholder}
        .value=${String(stored ?? '')}
        @change=${(e: Event) => {
          const text = typed(e)
          set(
            handle,
            text === '' ? undefined : type === 'integer' ? Number(text) : text,
          )
        }}
      />${help}</label
    >`
  }

  private fieldInputs(draft: FieldRow, field: FieldConfig) {
    const type = field.type ?? 'text'
    // Settings without a value are left out of the blueprint.
    const set = <K extends keyof FieldConfig>(key: K, value: FieldConfig[K]) => {
      if (value === undefined) delete field[key]
      else field[key] = value
      this.requestUpdate()
    }
    const number = (e: Event) => Number(typed(e)) || undefined
    const custom = this.types.find((t) => t.handle === type)
    const stored = this.field && this.field.index >= 0
      ? this.field.section.fields[this.field.index].handle
      : ''
    const renamed = stored !== draft.handle ? stored : ''
    const width = field.width || 100
    const widths = [25, 33, 50, 66, 75, 100]
    if (!widths.includes(width)) widths.push(width)
    return html`<div class="form-grid">
      <label
        >Name<input
          class="control"
          name="display"
          required
          .value=${field.display ?? ''}
          @input=${(e: Event) => {
            if (this.field?.follows) draft.handle = slug(typed(e))
            this.fieldError = ''
            set('display', typed(e))
          }}
      /></label>
      <label
        >Handle<input
          class="control font-mono"
          name="handle"
          .value=${draft.handle ?? ''}
          @input=${(e: Event) => {
            draft.handle = typed(e)
            this.fieldError = ''
            this.requestUpdate()
            // Emptying it makes it follow the name again.
            if (this.field) this.field.follows = !draft.handle
          }}
        />${renamed
          ? html`<small class="warn"
              >Values stored as “${renamed}” won’t show in this field.</small
            >`
          : nothing}</label
      >
      <div class="full width-picker" role="group" aria-label="Width">
        <span>Width</span>
        <div>
          ${widths.map(
            (w) =>
              html`<button
                type="button"
                aria-pressed=${w === width}
                style=${styleMap({ '--part': w + '%' })}
                @click=${() => set('width', w)}
              >
                ${w}%
              </button>`,
          )}
        </div>
      </div>
      <label class="full"
        >Instructions<textarea
          class="control"
          .value=${field.instructions ?? ''}
          @input=${(e: Event) => set('instructions', typed(e) || undefined)}
        ></textarea>
      </label>
      ${['checkboxes', 'select', 'radio', 'button_group'].includes(type)
        ? html`<label class="full"
            >Options, one key=label per line<textarea
              class="control"
              .value=${optionLines(field)}
              @change=${(e: Event) => set('options', parseOptions(typed(e)))}
            ></textarea>
          </label>`
        : nothing}
      ${type === 'assets'
        ? html`<label
            >Maximum files<input
              class="control"
              type="number"
              min="1"
              placeholder="No limit"
              .value=${String(field.max_items ?? '')}
              @change=${(e: Event) => set('max_items', number(e))}
          /></label>`
        : nothing}
      ${type === 'assets' || type === 'bard'
        ? html`<label
            ><span>${type === 'bard' ? 'Image container' : 'Container'}</span
            ><select
              class="control"
              @change=${(e: Event) => set('container', typed(e) || undefined)}
            >
              <option value="">Any container</option>
              ${this.containers.map(
                (c) =>
                  html`<option
                    value=${c.handle}
                    .selected=${c.handle === field.container}
                  >
                    ${c.title}
                  </option>`,
              )}
            </select></label
          >`
        : nothing}
      ${custom?.settings.map((s) => this.settingInput(s, field[s.handle], set))}
      ${field.placeholder || this.type(field.type)?.placeholder
        ? html`<label
        >Placeholder<input
          class="control"
          .value=${field.placeholder ?? ''}
          @input=${(e: Event) => set('placeholder', typed(e) || undefined)}
      /></label>`
        : nothing}
      <label
        >Validation rules<input
          class="control"
          placeholder="required|max:120"
          .value=${rules(field).join('|')}
          @change=${(e: Event) => set('validate', splitRules(typed(e)))}
      /></label>
      <label class="toggle-label"
        ><input
          type="checkbox"
          class="switch"
          role="switch"
          .checked=${rules(field).includes('required')}
          @change=${(e: Event) => {
            const others = rules(field).filter((r) => r !== 'required')
            set(
              'validate',
              (e.target as HTMLInputElement).checked
                ? ['required', ...others]
                : others,
            )
          }}
        />Required</label
      >
    </div>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-blueprint-builder': BlueprintBuilder
  }
}
