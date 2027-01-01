import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { ifDefined } from 'lit/directives/if-defined.js'
import { repeat } from 'lit/directives/repeat.js'
import { request } from './api.ts'
import { PanelElement, message } from './element.ts'

/** An entry or term, as the control panel's searches describe it. */
export interface Related {
  /** What the field stores: an entry's ID or a term's slug. */
  id: string
  title: string
  /** The handle of its collection or taxonomy. */
  collection: string
  url: string
  /** Empty for terms. */
  status: string
}

// As many as the server answers with.
const most = 30

const parse = (text: string | null): unknown => {
  try {
    return JSON.parse(text || 'null')
  } catch {
    return text
  }
}

/**
 * A form field for choosing entries or terms by searching. It submits JSON under
 * its name: a list with "multiple", otherwise one ID or slug.
 *
 * @fires input - When the value changes. It bubbles.
 */
@customElement('cms-relation-field')
export class RelationField extends PanelElement {
  @property() name = ''
  @property({ converter: parse }) value: unknown = null
  /** What to choose: "entries" or "terms". */
  @property() source: 'entries' | 'terms' = 'entries'
  /** Collections or taxonomies to choose from, separated by commas. */
  @property() from = ''
  @property() site = ''
  @property({ type: Boolean }) multiple = false
  /** The most items to hold when multiple. 0 means any number. */
  @property({ type: Number }) max = 0
  /** Details of the chosen items. */
  @property({ type: Array }) items: Related[] = []
  /** Asks the server for details of chosen items that "items" doesn't have. */
  @property({ type: Boolean }) lookup = false
  @property({ attribute: 'input-id' }) inputId = ''
  @property() label = ''

  @state() private query = ''
  @state() private open = false
  @state() private found: Related[] | null = null
  @state() private active = 0
  @state() private error = ''
  // What the server has been asked about, and whether it has answered.
  private asked = new Map<string, 'waiting' | 'done' | 'failed'>()
  private turn = 0
  private timer = 0
  private dragged: number | null = null

  override disconnectedCallback() {
    super.disconnectedCallback()
    clearTimeout(this.timer)
  }

  protected override updated() {
    if (this.lookup) void this.look()
  }
  private async look() {
    const ids = this.ids.filter(
      (id) => !this.asked.has(id) && !this.items.some((i) => i.id === id),
    )
    if (!ids.length) return
    const answer = (state: 'waiting' | 'done' | 'failed') =>
      ids.forEach((id) => this.asked.set(id, state))
    answer('waiting')
    const params = new URLSearchParams({ site: this.site })
    for (const handle of this.from.split(',').filter(Boolean))
      params.append('in', handle)
    for (const id of ids) params.append('id', id)
    try {
      const found = await request<Related[]>(this.path + params)
      this.items = [...this.items, ...found]
      answer('done')
    } catch {
      answer('failed')
    }
    this.requestUpdate()
  }
  private get path() {
    return this.source === 'terms' ? '/term-search?' : '/entry-search?'
  }

  private get ids(): string[] {
    const v = this.value
    const ids = (Array.isArray(v) ? v : [v]).filter(
      (id): id is string => typeof id === 'string' && id !== '',
    )
    return [...new Set(ids)]
  }
  private get limit() {
    return this.multiple ? this.max : 1
  }
  private get full() {
    return this.limit > 1 && this.ids.length >= this.limit
  }

  private async change(ids: string[]) {
    this.value = this.multiple ? ids : (ids[0] ?? '')
    await this.updateComplete
    this.dispatchEvent(new Event('input', { bubbles: true }))
  }
  private take(id: string) {
    void this.change(this.ids.filter((other) => other !== id))
  }
  private move(from: number | null, to: number) {
    const { ids } = this
    if (from === null || from === to || to < 0 || to >= ids.length) return
    ids.splice(to, 0, ...ids.splice(from, 1))
    void this.change(ids)
  }
  private choose(item: Related) {
    const { ids } = this
    if (ids.includes(item.id)) return this.take(item.id)
    if (this.full) return
    this.items = [...this.items.filter((i) => i.id !== item.id), item]
    void this.change(this.limit === 1 ? [item.id] : [...ids, item.id])
    if (this.limit === 1) this.close()
    // The next search starts afresh, but browsing keeps its place.
    else if (this.query) this.type('')
  }

  private show() {
    if (this.open) return
    this.open = true
    void this.search()
  }
  private close() {
    this.open = false
    this.query = ''
    this.found = null
    this.turn++
    clearTimeout(this.timer)
  }
  private type(text: string) {
    this.query = text
    this.open = true
    clearTimeout(this.timer)
    this.timer = window.setTimeout(() => this.search(), text ? 150 : 0)
  }
  // Only the latest search is shown, in case an earlier one answers late.
  private async search() {
    const turn = ++this.turn
    const params = new URLSearchParams({ q: this.query, site: this.site })
    for (const handle of this.from.split(',').filter(Boolean))
      params.append('in', handle)
    try {
      const found = await request<Related[]>(this.path + params)
      if (turn !== this.turn) return
      this.found = found
      this.active = 0
      this.error = ''
    } catch (e) {
      if (turn !== this.turn) return
      this.found = []
      this.error = message(e)
    }
  }
  private async onKey(event: KeyboardEvent) {
    const found = this.found ?? []
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
    if (step) {
      event.preventDefault()
      if (!this.open) return this.show()
      if (!found.length) return
      this.active = (this.active + step + found.length) % found.length
      await this.updateComplete
      this.renderRoot
        .querySelector('[aria-selected=true]')
        ?.scrollIntoView?.({ block: 'nearest' })
    } else if (event.key === 'Enter') {
      // Never submit the form from here.
      event.preventDefault()
      if (this.open && found[this.active]) this.choose(found[this.active])
    } else if (event.key === 'Escape' && this.open) {
      event.preventDefault()
      event.stopPropagation()
      this.close()
    } else if (event.key === 'Backspace' && !this.query && this.multiple) {
      const last = this.ids.at(-1)
      if (last && this.source === 'terms') this.take(last)
    }
  }

  protected override render() {
    const { ids } = this
    const kind = this.source === 'terms' ? 'terms' : 'entries'
    const listId = (this.inputId || this.name) + '-options'
    return html`<div class="relation ${this.source}">
      <input
        type="hidden"
        name=${this.name}
        .value=${JSON.stringify(this.value ?? null)}
      />
      ${ids.length
        ? html`<div class="relation-chosen">
            ${repeat(
              ids,
              (id) => id,
              (id, i) => this.row(id, i),
            )}
          </div>`
        : nothing}
      ${this.full
        ? html`<p class="hint">
            This field holds ${this.limit} at most. Remove one to choose another.
          </p>`
        : html`<div
            class="relation-search"
            @focusout=${(e: FocusEvent) => {
              if (!(e.currentTarget as Element).contains(e.relatedTarget as Node))
                this.close()
            }}
          >
            <label class="search-box"
              ><cms-icon name="Search"></cms-icon
              ><input
                type="text"
                role="combobox"
                autocomplete="off"
                id=${ifDefined(this.inputId || undefined)}
                aria-label=${this.label || 'Search ' + kind}
                aria-expanded=${this.open}
                aria-controls=${listId}
                aria-activedescendant=${this.open && this.found?.length
                  ? listId + this.active
                  : nothing}
                placeholder=${this.limit === 1 && ids.length
                  ? 'Search to replace'
                  : 'Search ' + kind}
                .value=${this.query}
                @click=${() => this.show()}
                @change=${(e: Event) => e.stopPropagation()}
                @input=${(e: Event) => {
                  // Searching doesn't change the entry.
                  e.stopPropagation()
                  this.type((e.target as HTMLInputElement).value)
                }}
                @keydown=${(e: KeyboardEvent) => this.onKey(e)}
            /></label>
            ${this.open ? this.options(listId, kind) : nothing}
          </div>`}
    </div>`
  }

  private options(listId: string, kind: string) {
    const { found, ids } = this
    const note =
      this.error ||
      (!found
        ? 'Searching…'
        : !found.length
          ? this.query
            ? `Nothing matches “${this.query}”.`
            : `There are no ${kind} to choose yet.`
          : found.length >= most
            ? `The first ${most} are shown. Type to find others.`
            : '')
    const several = this.from.split(',').filter(Boolean).length !== 1
    return html`<div
      class="relation-menu"
      @mousedown=${(e: Event) => e.preventDefault()}
    >
      <div
        role="listbox"
        id=${listId}
        aria-label=${this.label || kind}
        aria-multiselectable=${this.multiple}
      >
        ${found?.map(
          (item, i) =>
            html`<div
              role="option"
              id=${listId + i}
              aria-selected=${i === this.active}
              aria-checked=${ids.includes(item.id)}
              @mousemove=${() => (this.active = i)}
              @click=${() => this.choose(item)}
            >
              <span>${item.title}</span>
              ${item.status && item.status !== 'published'
                ? html`<span class="status" data-state=${item.status}
                    >${item.status}</span
                  >`
                : nothing}
              ${several || !item.url
                ? html`<small>${item.collection}</small>`
                : html`<small>${item.url}</small>`}
              <cms-icon
                name="Check"
                style=${ids.includes(item.id) ? '' : 'visibility:hidden'}
              ></cms-icon>
            </div>`,
        )}
      </div>
      <p class="hint" role="status" ?hidden=${!note}>${note}</p>
    </div>`
  }

  private row(id: string, i: number) {
    const item = this.items.find((other) => other.id === id)
    const title = item?.title ?? id
    const state = this.asked.get(id)
    const unknown =
      state === 'waiting'
        ? 'Loading…'
        : state === 'failed'
          ? 'Its details could not be loaded'
          : this.source === 'terms'
            ? 'This term doesn’t exist'
            : 'This entry doesn’t exist'
    const missing = !item && state !== 'waiting' && state !== 'failed'
    const last = this.ids.length - 1
    const remove = html`<button
      type="button"
      class="icon-action"
      title="Remove"
      aria-label="Remove ${title}"
      @click=${() => this.take(id)}
    >
      <cms-icon name="X"></cms-icon>
    </button>`
    if (this.source === 'terms')
      return html`<span
        class="relation-term ${missing ? 'missing' : ''}"
        title=${item ? item.collection : unknown}
        >${title}${remove}</span
      >`
    const step = (name: string, icon: string, to: number) =>
      html`<button
        type="button"
        class="icon-action"
        title=${name}
        aria-label="${name}: ${title}"
        ?disabled=${to < 0 || to > last}
        @click=${() => this.move(i, to)}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    return html`<div
      class="relation-entry"
      draggable=${last > 0 ? 'true' : 'false'}
      @dragstart=${(e: DragEvent) => {
        this.dragged = i
        e.dataTransfer?.setData('text/plain', title)
      }}
      @dragend=${() => (this.dragged = null)}
      @dragenter=${(e: Event) => this.dragged !== null && e.preventDefault()}
      @dragover=${(e: Event) => this.dragged !== null && e.preventDefault()}
      @drop=${(e: Event) => {
        if (this.dragged === null) return
        e.preventDefault()
        this.move(this.dragged, i)
      }}
    >
      ${last > 0
        ? html`<span class="grip" title="Drag to reorder"
            ><cms-icon name="GripVertical"></cms-icon
          ></span>`
        : nothing}
      <span class="relation-title"
        >${title}<small
          >${item ? item.url || item.collection : unknown}</small
        ></span
      >
      ${item?.status && item.status !== 'published'
        ? html`<span class="status" data-state=${item.status}
            >${item.status}</span
          >`
        : nothing}
      ${last > 0
        ? html`${step('Move up', 'ArrowUp', i - 1)}${step(
            'Move down',
            'ArrowDown',
            i + 1,
          )}`
        : nothing}
      ${remove}
    </div>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-relation-field': RelationField
  }
}
