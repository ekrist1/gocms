import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { repeat } from 'lit/directives/repeat.js'
import { styleMap } from 'lit/directives/style-map.js'
import {
  configOf,
  control,
  flatSets,
  subfields,
  summary,
  within,
  type Change,
  type Problems,
  type Show,
} from './controls.ts'
import { newID } from './dom.ts'
import { setIcon } from './icons.ts'
import { PanelElement } from './element.ts'
import type { FieldConfig, SetConfig, SetField } from './fields.ts'

type Row = Record<string, unknown>

/** A field inside a grid, group or replicator. */
export class FieldControl extends HTMLElement {
  handle = ''
  field: FieldConfig = {}
  label = ''
  inputId = newID()
  problems: Problems = {}
  change: Change = () => {}
  private current: unknown
  private show?: Show

  get value() {
    return this.current
  }
  set value(v: unknown) {
    if (v === this.current) return
    this.current = v
    this.show?.(v)
  }
  // Moving a row takes its controls off the page and puts them back.
  connectedCallback() {
    this.show ??= control(this, {
      handle: this.handle,
      field: this.field,
      label: this.label,
      id: this.inputId,
      problems: this.problems,
      value: this.current,
      change: (v) => {
        this.current = v
        this.change(v)
      },
    })
  }
}
customElements.define('cms-field-control', FieldControl)

// Short enough to edit on one line.
const small = ['text', 'integer', 'float', 'range', 'toggle', 'date', 'time']
const short = [...small, 'color', 'select', 'radio', 'button_group']

/**
 * The fields of a group, or the rows of a grid or replicator. Values it doesn't
 * know, such as those of a set that was removed, are kept.
 */
@customElement('cms-nested-field')
export class NestedField extends PanelElement {
  @property({ attribute: false }) field: FieldConfig = {}
  @property({ attribute: false }) value: unknown = null
  @property({ attribute: false }) problems: Problems = {}
  @property({ attribute: false }) change: Change = () => {}
  @property() label = ''

  // Each row's key stays the same while it is edited and moved.
  private keys: string[] = []
  private messages = new Map<string, Problems>()
  @state() private open = new Set<string>()
  // Fields of folded rows are made when they are first opened.
  private made = new Set<string>()
  @state() private adding = false
  @state() private query = ''
  private dragged: string | null = null
  private started = false

  private get isGroup() {
    return this.field.type === 'group'
  }
  private get isReplicator() {
    return this.field.type === 'replicator'
  }
  private get rows(): Row[] {
    if (this.isGroup) return [(this.value as Row | null) ?? {}]
    return Array.isArray(this.value) ? (this.value as Row[]) : []
  }
  private get sets() {
    return flatSets(this.field.sets)
  }
  private get compact() {
    const fields = subfields(this.field)
    return (
      this.field.type === 'grid' &&
      fields.length <= 4 &&
      fields.every((f) => short.includes(configOf(f).type ?? 'text'))
    )
  }
  private limit(name: 'min' | 'max') {
    const { field } = this
    const n = Number(field[name + '_rows'] ?? field[name + '_sets'])
    return n > 0 ? n : 0
  }
  private fieldsOf(row: Row): SetField[] {
    return subfields(
      this.isReplicator ? this.sets[String(row.type)] : this.field,
    )
  }

  protected override willUpdate() {
    const { rows } = this
    // Undo in a surrounding editor can bring rows back or take them away.
    while (this.keys.length < rows.length) this.keys.push(newID())
    this.keys.length = rows.length
    if (this.started) return
    this.started = true
    rows.forEach((_, i) => {
      const problems = this.isGroup
        ? this.problems
        : within(this.problems, String(i))
      this.messages.set(this.keys[i], problems)
      if (rows.length <= 3 || Object.keys(problems).length)
        this.open.add(this.keys[i])
    })
  }

  private store(value: unknown) {
    this.value = value
    this.change(value)
  }
  private edit(key: string, changes: Row) {
    const i = this.keys.indexOf(key)
    if (i < 0) return
    const row = { ...this.rows[i], ...changes }
    this.store(
      this.isGroup ? row : this.rows.map((other, n) => (n === i ? row : other)),
    )
  }
  private set(key: string, handle: string, value: unknown) {
    // The message was about the old value.
    const problems = this.messages.get(key)
    if (problems) delete problems[handle]
    this.edit(key, { [handle]: value })
  }
  // Puts rows and their keys in step.
  private arrange(change: (rows: Row[], keys: string[]) => void) {
    const rows = [...this.rows]
    change(rows, this.keys)
    this.store(rows)
  }
  private move(from: number, to: number) {
    if (from < 0 || to < 0 || to >= this.rows.length || from === to) return
    this.arrange((rows, keys) => {
      rows.splice(to, 0, ...rows.splice(from, 1))
      keys.splice(to, 0, ...keys.splice(from, 1))
    })
  }
  // Keeps the focus on the row that moves, so the keys can be pressed again.
  private async moveByKey(event: KeyboardEvent, i: number) {
    const to = { ArrowUp: i - 1, ArrowDown: i + 1 }[event.key]
    if (to === undefined) return
    event.preventDefault()
    this.move(i, to)
    await this.updateComplete
    this.rowElements()[to]?.querySelector<HTMLElement>('.grip')?.focus()
  }
  private rowElements() {
    return [
      ...this.querySelectorAll<HTMLElement>(':scope > .nested > .nested-row'),
    ]
  }
  // Statamic gives rows an ID too. One that is a field of the row is left alone.
  private withID(row: Row, fields: SetField[]) {
    return fields.some((f) => f.handle === 'id') ? row : { ...row, id: newID() }
  }
  private async insert(row: Row, at: number) {
    const key = newID()
    this.open.add(key)
    this.arrange((rows, keys) => {
      rows.splice(at, 0, row)
      keys.splice(at, 0, key)
    })
    this.adding = false
    this.query = ''
    await this.updateComplete
    const el = this.rowElements()[at]
    el?.scrollIntoView?.({ block: 'nearest' })
    el?.querySelector<HTMLElement>(
      '.nested-fields :is(input:not([type=hidden]),textarea,select,[contenteditable=true])',
    )?.focus()
  }
  private add(type?: string) {
    const fields = subfields(type === undefined ? this.field : this.sets[type])
    const row: Row = type === undefined ? {} : { type, enabled: true }
    for (const f of fields) {
      const value = configOf(f).default
      if (value !== undefined && value !== null)
        row[f.handle] = structuredClone(value)
    }
    void this.insert(this.withID(row, fields), this.rows.length)
  }
  private duplicate(i: number) {
    const row = structuredClone(this.rows[i])
    void this.insert(this.withID(row, this.fieldsOf(row)), i + 1)
  }
  private fold(key: string) {
    if (!this.open.delete(key)) this.open.add(key)
    this.requestUpdate()
  }
  private foldAll() {
    const any = this.keys.some((key) => this.open.has(key))
    this.open = new Set(any ? [] : this.keys)
  }

  protected override render() {
    const { rows, compact } = this
    if (this.isGroup)
      return html`<div class="nested nested-group" role="group" aria-label=${this.label}>
        ${this.fields(this.keys[0], rows[0])}
      </div>`
    const max = this.limit('max')
    return html`<div
      class="nested ${compact ? 'compact' : ''}"
      role="group"
      aria-label=${this.label}
    >
      ${!compact && rows.length > 1
        ? html`<button
            type="button"
            class="fold-all"
            @click=${() => this.foldAll()}
          >
            ${this.keys.some((key) => this.open.has(key))
              ? 'Fold all'
              : 'Open all'}
          </button>`
        : nothing}
      ${repeat(
        rows,
        // Another type of row has other fields.
        (row, i) => this.keys[i] + ':' + String(row.type ?? ''),
        (row, i) => this.row(row, i),
      )}
      ${max && rows.length >= max
        ? html`<p class="hint">
            This field holds ${max} at most. Remove one to add another.
          </p>`
        : this.adder()}
    </div>`
  }

  private row(row: Row, i: number) {
    const key = this.keys[i]
    const { compact } = this
    const last = this.rows.length - 1
    const open = compact || this.open.has(key)
    const fields = this.fieldsOf(row)
    const set = this.isReplicator ? this.sets[String(row.type)] : undefined
    const name = this.isReplicator
      ? set?.display || String(row.type ?? 'Unknown')
      : String(i + 1)
    const off = row.enabled === false && this.isReplicator
    const action = (
      title: string,
      icon: string,
      run: () => unknown,
      disabled = false,
      cls = '',
    ) =>
      html`<button
        type="button"
        class="icon-action ${cls}"
        title=${title}
        aria-label="${title}: ${name}"
        ?disabled=${disabled}
        @click=${run}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    return html`<section
      class="nested-row ${off ? 'off' : ''}"
      @dragover=${(e: DragEvent) => this.dragged && e.preventDefault()}
      @drop=${(e: DragEvent) => {
        if (!this.dragged) return
        e.preventDefault()
        this.move(this.keys.indexOf(this.dragged), i)
        this.dragged = null
      }}
    >
      <header>
        <button
          type="button"
          class="grip"
          draggable="true"
          title="Drag to reorder or use the up and down arrow keys"
          aria-label="Move ${name}"
          @dragstart=${(e: DragEvent) => {
            this.dragged = key
            e.dataTransfer?.setData('text/plain', name)
            const el = (e.currentTarget as Element).closest('.nested-row')
            if (el) e.dataTransfer?.setDragImage?.(el, 12, 12)
          }}
          @dragend=${() => (this.dragged = null)}
          @keydown=${(e: KeyboardEvent) => this.moveByKey(e, i)}
        >
          <cms-icon name="GripVertical"></cms-icon>
        </button>
        ${compact
          ? nothing
          : html`<button
              type="button"
              class="nested-title"
              aria-expanded=${open}
              @click=${() => this.fold(key)}
            >
              <cms-icon name="ChevronDown"></cms-icon>
              <strong>${name}</strong>
              <span>${open ? '' : summary(fields, row)}</span>
            </button>`}
        <div class="row-actions">
          ${compact
            ? nothing
            : html`${action('Move up', 'ArrowUp', () => this.move(i, i - 1), !i, 'step')}
              ${action('Move down', 'ArrowDown', () => this.move(i, i + 1), i === last, 'step')}`}
          ${this.isReplicator
            ? action(
                off ? 'Show on the page' : 'Hide from the page',
                off ? 'EyeOff' : 'Eye',
                () => this.edit(key, { enabled: off }),
              )
            : nothing}
          ${action(
            'Duplicate',
            'Copy',
            () => this.duplicate(i),
            !!this.limit('max') && last + 1 >= this.limit('max'),
          )}
          ${action(
            'Remove',
            'Trash2',
            () =>
              this.arrange((rows, keys) => {
                rows.splice(i, 1)
                keys.splice(i, 1)
              }),
            last < this.limit('min'),
            'destructive',
          )}
        </div>
      </header>
      ${this.isReplicator && !set
        ? open
          ? html`<p class="hint nested-note">
              The blueprint no longer has this block. Its content is kept when
              you save.
            </p>`
          : nothing
        : open || this.made.has(key)
          ? html`<div ?hidden=${!open}>${this.fields(key, row)}</div>`
          : nothing}
    </section>`
  }

  private fields(key: string, row: Row) {
    this.made.add(key)
    const problems = this.messages.get(key) ?? {}
    const fields = this.isGroup ? subfields(this.field) : this.fieldsOf(row)
    return html`<div class="nested-fields">
      ${fields.map((f) => {
        const field = configOf(f)
        const name = field.display || f.handle
        const id = key + '-' + f.handle
        const required = (
          Array.isArray(field.validate)
            ? field.validate
            : String(field.validate ?? '').split('|')
        ).includes('required')
        return html`<div
          class="nested-field ${small.includes(field.type ?? '') ? 'small' : ''}"
          style=${styleMap({ '--w': (field.width || 100) + '%' })}
        >
          <label for=${id}
            >${name}${required
              ? html`<span class="required" aria-hidden="true"> *</span>`
              : nothing}</label
          >
          <cms-field-control
            .handle=${f.handle}
            .field=${field}
            .label=${name}
            .inputId=${id}
            .problems=${within(problems, f.handle)}
            .value=${row[f.handle]}
            .change=${(v: unknown) => this.set(key, f.handle, v)}
          ></cms-field-control>
          ${field.instructions
            ? html`<small class="hint">${field.instructions}</small>`
            : nothing}
          ${(problems[f.handle] ?? []).map(
            (text) => html`<p class="field-error" role="alert">${text}</p>`,
          )}
        </div>`
      })}
    </div>`
  }

  private adder() {
    const sets = Object.entries(this.sets)
    if (!this.isReplicator || sets.length === 1) {
      const name = sets[0]?.[1].display || sets[0]?.[0]
      return html`<button
        type="button"
        class="secondary nested-add"
        @click=${() => this.add(sets[0]?.[0])}
      >
        <cms-icon name="Plus"></cms-icon>${this.isReplicator
          ? 'Add ' + name
          : String(this.field.add_row || 'Add row')}
      </button>`
    }
    const words = this.query.toLowerCase()
    const found = sets.filter(([key, set]) =>
      [key, set.display, set.instructions].join(' ').toLowerCase().includes(words),
    )
    return html`<div
      class="nested-adder"
      @focusout=${(e: FocusEvent) => {
        if (!(e.currentTarget as Element).contains(e.relatedTarget as Node))
          this.adding = false
      }}
      @keydown=${(e: KeyboardEvent) => {
        if (e.key !== 'Escape' || !this.adding) return
        e.stopPropagation()
        e.preventDefault()
        this.adding = false
        this.find<HTMLElement>(
          ':scope > .nested > .nested-adder > .nested-add',
        ).focus()
      }}
    >
      <button
        type="button"
        class="secondary nested-add"
        aria-expanded=${this.adding}
        @click=${() => this.toggleAdder()}
      >
        <cms-icon name="Plus"></cms-icon>Add block
      </button>
      ${this.adding
        ? html`<div class="nested-menu">
            ${sets.length > 8
              ? html`<label class="search-box"
                  ><cms-icon name="Search"></cms-icon
                  ><input
                    type="text"
                    placeholder="Search blocks"
                    aria-label="Search blocks"
                    .value=${this.query}
                    @input=${(e: Event) => {
                      // Searching doesn't change the entry.
                      e.stopPropagation()
                      this.query = (e.target as HTMLInputElement).value
                    }}
                    @change=${(e: Event) => e.stopPropagation()}
                    @keydown=${(e: KeyboardEvent) => {
                      if (e.key !== 'Enter') return
                      e.preventDefault()
                      if (found.length) this.add(found[0][0])
                    }}
                /></label>`
              : nothing}
            ${found.map(
              ([key, set]: [string, SetConfig]) =>
                html`<button type="button" @click=${() => this.add(key)}>
                  <cms-icon name=${setIcon(set.icon)}></cms-icon
                  ><span
                    >${set.display || key}${set.instructions
                      ? html`<small>${set.instructions}</small>`
                      : nothing}</span
                  >
                </button>`,
            )}
            ${found.length ? nothing : html`<p class="hint">No block matches.</p>`}
          </div>`
        : nothing}
    </div>`
  }
  private async toggleAdder() {
    this.adding = !this.adding
    this.query = ''
    await this.updateComplete
    if (this.adding)
      this.find<HTMLElement>(
        ':scope > .nested > .nested-adder > .nested-menu :is(input,button)',
      )?.focus()
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-field-control': FieldControl
    'cms-nested-field': NestedField
  }
}
