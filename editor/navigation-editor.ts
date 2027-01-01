import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { styleMap } from 'lit/directives/style-map.js'
import { afterSave } from './navigation.ts'
import { request } from './api.ts'
import { ask, askForm, type FormField } from './dialog.ts'
import { EditorElement, message, openDialog } from './element.ts'

// A menu item as it is stored. Data can hold keys that other code put there.
interface Item {
  id?: string
  entry?: string
  title?: string
  url?: string
  data?: Record<string, unknown>
  children?: Item[]
}
interface LinkedEntry {
  id: string
  title: string
  collection: string
  url: string
  status: string
}
// The editor works on a flat list, where an item's children follow it one level
// deeper. Moving a row with its children is then moving a part of the list.
export interface Row {
  item: Item
  depth: number
}

export function flatten(items: Item[] = [], depth = 0): Row[] {
  return items.flatMap(({ children, ...item }) => [
    { item, depth },
    ...flatten(children ?? [], depth + 1),
  ])
}
export function nest(rows: Row[]): Item[] {
  const root: Item[] = []
  const open: Item[][] = [root]
  for (const { item, depth } of rows) {
    const copy: Item = { ...item, children: [] }
    open[depth].push(copy)
    open.length = depth + 1
    open.push(copy.children!)
  }
  return root
}
/** The index after a row's last descendant. */
export function end(rows: Row[], index: number) {
  let i = index + 1
  while (i < rows.length && rows[i].depth > rows[index].depth) i++
  return i
}

const indent = 28

/**
 * Edits a menu or reorders a collection's existing entries.
 *
 * @attr {boolean} collection - Reorder a collection instead of editing a menu
 * @attr {string} site - Site of the collection tree
 * @attr {boolean} expect-root - The first entry is the root page
 *
 * @attr {string} heading
 * @attr {string} handle
 * @attr {string} max-depth - How many levels the menu can have, or 0
 * @attr {string} items - The stored items, as JSON
 * @attr {string} entries - The entries that the items link to, as JSON
 * @attr {boolean} editable
 * @attr {boolean} configurable
 */
@customElement('cms-navigation-editor')
export class NavigationEditor extends EditorElement {
  @property({ type: Boolean }) collection = false
  @property() site = ''
  @property({ type: Boolean, attribute: 'expect-root' }) expectRoot = false
  @property() heading = ''
  @property() handle = ''
  @property({ type: Number, attribute: 'max-depth' }) maxDepth = 0
  @property({ type: Array }) items: Item[] = []
  @property({ type: Array }) entries: LinkedEntry[] = []
  @property({ type: Boolean }) editable = false
  @property({ type: Boolean }) configurable = false

  @state() private rows: Row[] = []
  @state() private error = ''
  @state() private notice = ''
  @state() private saving = false
  // Where a dragged row would land: before which row, and how deep.
  @state() private target: { index: number; depth: number } | null = null
  private dragged = -1

  // The entry picker. Found entries go below parent, or last if it is null.
  @state() private query = ''
  @state() private found: LinkedEntry[] | null = null
  @state() private added = new Set<string>()
  private parent: Item | null = null
  private search = 0
  private byID = new Map<string, LinkedEntry>()

  protected override willUpdate(changed: Map<string, unknown>) {
    if (changed.has('items')) this.rows = flatten(this.items)
    if (changed.has('entries'))
      this.byID = new Map(this.entries.map(entry => [entry.id, entry]))
  }
  protected override changed() {
    this.notice = ''
    super.changed()
  }

  private entry(item: Item) {
    return item.entry ? this.byID.get(item.entry) : undefined
  }
  private name(item: Item) {
    return (
      (!this.collection && item.title) ||
      this.entry(item)?.title ||
      'Missing entry'
    )
  }
  // How many levels the rows from start to stop take.
  private height(start: number) {
    const block = this.rows.slice(start, end(this.rows, start))
    return Math.max(...block.map((r) => r.depth)) - block[0].depth + 1
  }
  private fits(depth: number, height = 1) {
    return !this.maxDepth || depth + height <= this.maxDepth
  }

  private place(index: number, to: number, depth: number) {
    const rows = [...this.rows]
    const block = rows.splice(index, end(this.rows, index) - index)
    const shift = depth - block[0].depth
    for (const row of block) row.depth += shift
    rows.splice(to > index ? to - block.length : to, 0, ...block)
    this.rows = rows
    this.changed()
  }
  /** Moves a row among its siblings, below the one before it, or out of its parent. */
  private step(index: number, direction: 'up' | 'down' | 'in' | 'out') {
    const { rows } = this
    const { depth } = rows[index]
    const stop = end(rows, index)
    let before = index - 1
    while (before >= 0 && rows[before].depth > depth) before--
    const sibling = before >= 0 && rows[before].depth === depth
    if (direction === 'up' && sibling) this.place(index, before, depth)
    else if (direction === 'down' && rows[stop]?.depth === depth)
      this.place(index, end(rows, stop), depth)
    else if (
      direction === 'in' &&
      sibling &&
      this.fits(depth + 1, this.height(index))
    )
      this.place(index, index, depth + 1)
    else if (direction === 'out' && depth > 0) {
      // After the parent and all its children, so that none of them move.
      let parent = index - 1
      while (rows[parent].depth >= depth) parent--
      this.place(index, end(rows, parent), depth - 1)
    }
  }
  // Keeps the focus on the row that moves, so the keys can be pressed again.
  private async stepByKey(event: KeyboardEvent, index: number) {
    const direction = (
      {
        ArrowUp: 'up',
        ArrowDown: 'down',
        ArrowRight: 'in',
        ArrowLeft: 'out',
      } as const
    )[event.key]
    if (!direction) return
    event.preventDefault()
    const { item } = this.rows[index]
    this.step(index, direction)
    await this.updateComplete
    const now = this.rows.findIndex((r) => r.item === item)
    this.renderRoot.querySelectorAll<HTMLElement>('.grip')[now]?.focus()
  }

  private dragOver(event: DragEvent, index: number) {
    if (this.dragged < 0) return
    event.preventDefault()
    const { rows, dragged } = this
    const row = event.currentTarget as HTMLElement
    const box = row.getBoundingClientRect()
    const to = event.clientY < box.top + box.height / 2 ? index : index + 1
    const stop = end(rows, dragged)
    // Within its own rows, it stays in place but can change its level.
    const at = to > dragged && to < stop ? stop : to
    const previous = at === stop ? rows[dragged - 1] : rows[at - 1]
    const next = at === dragged ? rows[stop] : rows[at]
    const highest = Math.min(
      previous ? previous.depth + 1 : 0,
      this.maxDepth ? this.maxDepth - this.height(dragged) : Infinity,
    )
    const lowest = next?.depth ?? 0
    if (lowest > highest) {
      this.target = null
      return
    }
    const left = row.parentElement!.getBoundingClientRect().left
    const step =
      parseFloat(getComputedStyle(row).getPropertyValue('--step')) || indent
    const wanted = Math.floor((event.clientX - left) / step)
    this.target = {
      index: at,
      depth: Math.max(lowest, Math.min(highest, wanted)),
    }
  }
  private drop(event: DragEvent) {
    event.preventDefault()
    if (this.target && this.dragged >= 0) {
      const { index, depth } = this.target
      this.place(this.dragged, index, depth)
    }
    this.dragEnd()
  }
  private dragEnd() {
    this.dragged = -1
    this.target = null
  }

  private add(item: Item, parent: Item | null) {
    const at = this.rows.findIndex((r) => r.item === parent)
    const row = { item, depth: at < 0 ? 0 : this.rows[at].depth + 1 }
    const rows = [...this.rows]
    rows.splice(at < 0 ? rows.length : end(rows, at), 0, row)
    this.rows = rows
    this.changed()
  }
  private async editLink(index = -1, parent: Item | null = null) {
    const item = this.rows[index]?.item
    const entry = item?.entry
    const fields: FormField[] = [
      {
        name: 'title',
        label: 'Title',
        value: item?.title,
        required: !entry,
        placeholder: item && entry ? this.entry(item)?.title : '',
        help: entry ? 'Leave empty to use the entry’s title.' : undefined,
      },
    ]
    if (!entry)
      fields.push({
        name: 'url',
        label: 'Address',
        value: item?.url,
        placeholder: '/about or https://example.com',
        help: 'Leave empty for a heading without a link.',
        validate: (url) =>
          !url || /^(\/|#|\?|https?:\/\/.|mailto:.|tel:.)/i.test(url)
            ? ''
            : 'Start with /, https://, mailto: or tel:.',
      })
    fields.push({
      name: 'new_tab',
      label: 'Open in a new tab',
      toggle: true,
      value: item?.data?.new_tab === true,
    })
    const values = await askForm<{
      title: string
      url?: string
      new_tab: boolean
    }>({
      title: item ? 'Edit item' : 'Add link',
      icon: 'Link2',
      fields,
      action: item ? 'Apply' : 'Add',
    })
    if (!values) return
    const { new_tab: _, ...data } = item?.data ?? {}
    const next: Item = {
      ...item,
      title: values.title,
      data: values.new_tab ? { ...data, new_tab: true } : data,
    }
    if (!entry) next.url = values.url
    if (!item) this.add(next, parent)
    else {
      // The rows can't have moved, since the dialog covers the page.
      this.rows = this.rows.with(index, { ...this.rows[index], item: next })
      this.changed()
    }
  }
  private async removeRow(index: number) {
    const count = end(this.rows, index) - index - 1
    if (
      count &&
      !(await ask({
        title: 'Remove this item?',
        description:
          count === 1
            ? 'The item below it is removed too.'
            : `The ${count} items below it are removed too.`,
        action: 'Remove',
        destructive: true,
      }))
    )
      return
    this.rows = this.rows.toSpliced(index, count + 1)
    this.changed()
  }

  private async pickEntries(parent: Item | null = null) {
    this.parent = parent
    this.added = new Set()
    this.query = ''
    this.found = null
    await openDialog(this, '.entry-picker')
    await this.findEntries()
  }
  // Only the latest search is shown, in case an earlier one answers late.
  private async findEntries() {
    const turn = ++this.search
    try {
      const found = await request<LinkedEntry[]>(
        '/entry-search?q=' + encodeURIComponent(this.query),
      )
      if (turn === this.search) this.found = found
    } catch (e) {
      if (turn !== this.search) return
      this.closePicker()
      this.error = message(e)
    }
  }
  private closePicker() {
    this.renderRoot.querySelector<HTMLDialogElement>('.entry-picker')?.close()
  }
  private addEntry(entry: LinkedEntry) {
    if (!this.entries.some((e) => e.id === entry.id))
      this.entries = [...this.entries, entry]
    this.added = new Set(this.added).add(entry.id)
    this.add({ entry: entry.id }, this.parent)
  }

  private get listURL() {
    return (
      (document.body.dataset.cp ?? '') +
      '/collections/' +
      encodeURIComponent(this.handle) +
      '?site=' +
      encodeURIComponent(this.site)
    )
  }

  private async save() {
    this.error = ''
    this.saving = true
    const sent = this.rows
    try {
      const { items } = await request<{ items: Item[] }>(
        this.collection
          ? '/collections/' + encodeURIComponent(this.handle) + '/order'
          : '/navigation/' + this.handle,
        this.collection
          ? { site: this.site, items: nest(sent) }
          : { items: nest(sent) },
      )
      // Keep any moves made while the request was in flight.
      if (this.rows === sent) {
        this.items = items
        this.dirty = false
      }
      if (this.collection) {
        if (this.rows === sent && this.isConnected)
          afterSave(this.listURL, 'Entry order saved.')
        else this.notice = 'Order saved. You have newer changes.'
      } else this.notice = 'Menu saved.'
    } catch (e) {
      this.error = message(e)
    } finally {
      this.saving = false
    }
  }
  private async configure() {
    const values = await askForm<{ title: string; max_depth: string }>({
      title: 'Menu settings',
      icon: 'Settings',
      action: 'Save',
      fields: [
        { name: 'title', label: 'Title', value: this.heading, required: true },
        {
          name: 'max_depth',
          label: 'Levels',
          value: this.maxDepth ? String(this.maxDepth) : '',
          placeholder: 'No limit',
          help: 'How many levels the menu can have. 1 means no submenus.',
          validate: (n) =>
            /^\d{0,2}$/.test(n) ? '' : 'Enter a whole number below 100.',
        },
      ],
    })
    if (!values) return
    this.error = ''
    try {
      const saved = await request<{ title: string; max_depth: number }>(
        '/navigation/' + this.handle + '/settings',
        { title: values.title, max_depth: Number(values.max_depth) },
      )
      this.heading = saved.title
      this.maxDepth = saved.max_depth
      this.notice = 'Settings saved.'
    } catch (e) {
      this.error = message(e)
    }
  }
  private async delete() {
    const ok = await ask({
      title: 'Delete “' + this.heading + '”?',
      description:
        'Templates that print this menu will show nothing in its place. This can’t be undone.',
      action: 'Delete menu',
      destructive: true,
    })
    if (!ok) return
    try {
      await request('/navigation/' + this.handle + '/delete', {})
      this.dirty = false
      await this.updateComplete
      location.assign((document.body.dataset.cp ?? '') + '/navigation')
    } catch (e) {
      this.error = message(e)
    }
  }

  protected override render() {
    return html`<div class="page-heading">
        ${this.collection ? html`<a class="icon-action" href=${this.listURL} aria-label="Back to entries"><cms-icon name="ArrowLeft"></cms-icon></a>` : nothing}
        <h1>
          <cms-icon name=${this.collection ? 'Layers' : 'Link2'}></cms-icon
          >${this.heading}
        </h1>
        ${
          this.configurable
            ? html`<button
                  type="button"
                  class="icon-action destructive"
                  title="Delete menu"
                  @click=${() => this.delete()}
                >
                  <cms-icon name="Trash2"></cms-icon></button
                ><button
                  type="button"
                  class="secondary"
                  @click=${() => this.configure()}
                >
                  <cms-icon name="Settings"></cms-icon><span>Settings</span>
                </button>`
            : nothing
        }
        ${
          this.editable
            ? html`<button
                type="button"
                class="primary save-menu"
                data-cp-save
                ?disabled=${this.saving}
                @click=${() => this.save()}
              >
                ${this.collection ? 'Save order' : 'Save menu'}
              </button>`
            : nothing
        }
      </div>
      ${
        this.error
          ? html`<p class="notice failure" role="alert">${this.error}</p>`
          : nothing
      }
      ${
        this.notice
          ? html`<p class="notice success" role="status">${this.notice}</p>`
          : nothing
      }
      <section class="builder-section">
        <header>
          <h2>${this.collection ? 'Entry order' : 'Items'}</h2>
          ${this.collection ? html`<span class="hint">${this.maxDepth === 1 ? 'Flat list' : this.maxDepth ? 'Up to ' + this.maxDepth + ' levels' : 'Unlimited depth'}</span>` : html`<code class="hint">cmsNav "${this.handle}"</code>`}
        </header>
        ${this.collection ? html`<p class="hint order-help">Drag a handle or focus it and use the arrow keys.${this.maxDepth === 1 ? '' : ' Move right to nest under the entry above, left to move out. Children move with their parent.'}</p>` : nothing}
        <div
          class="menu-rows"
          @drop=${(e: DragEvent) => this.drop(e)}
          @dragenter=${(e: DragEvent) => this.dragged >= 0 && e.preventDefault()}
          @dragover=${(e: DragEvent) => this.target && e.preventDefault()}
        >
          ${this.rows.map((row, i) => this.row(row, i))}
          ${
            this.rows.length
              ? nothing
              : html`<p class="empty-list">This menu is empty.</p>`
          }
        </div>
        ${
          this.editable && !this.collection
            ? html`<div class="builder-tools">
                <button type="button" @click=${() => this.pickEntries()}>
                  <cms-icon name="FileText"></cms-icon>Add entries
                </button>
                <button type="button" @click=${() => this.editLink()}>
                  <cms-icon name="Link"></cms-icon>Add link or heading
                </button>
              </div>`
            : nothing
        }
      </section>
      ${this.collection ? nothing : this.picker()}`
  }

  private row({ item, depth }: Row, i: number) {
    const entry = this.entry(item)
    const { target } = this
    const last = i === this.rows.length - 1
    const line = target?.index === i ? 'before' : ''
    const lineAfter = last && target?.index === i + 1 ? 'after' : ''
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
        aria-label="${title}: ${this.name(item)}"
        @click=${run}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    return html`<div
      class="menu-row ${line} ${lineAfter}"
      style=${styleMap({
        '--depth': String(depth),
        '--target': String(target?.depth ?? 0),
      })}
      @dragover=${(e: DragEvent) => this.dragOver(e, i)}
    >
      <div class="tile-body">
        ${
          this.editable
            ? html`<button
                type="button"
                class="grip"
                draggable="true"
                title="Drag to move, or use the arrow keys"
                aria-label="Move ${this.name(item)}, level ${depth + 1}"
                @dragstart=${(e: DragEvent) => {
                  this.dragged = i
                  e.dataTransfer?.setData('text/plain', this.name(item))
                }}
                @dragend=${() => this.dragEnd()}
                @keydown=${(e: KeyboardEvent) => this.stepByKey(e, i)}
              >
                <cms-icon name="GripVertical"></cms-icon>
              </button>`
            : nothing
        }
        ${
          this.collection
            ? html`<span class="field-title"
                  ><cms-icon name="FileText"></cms-icon
                  ><span>${this.name(item)}</span
                  ><small>${entry?.url}</small></span
                >
                ${this.expectRoot && i === 0 ? html`<span class="pill">Root</span>` : nothing}`
            : html`<button
                type="button"
                class="field-title"
                ?disabled=${!this.editable}
                @click=${() => this.editLink(i)}
              >
                <cms-icon
                  name=${item.entry ? 'FileText' : item.url ? 'Link' : 'Type'}
                ></cms-icon>
                <span>${this.name(item)}</span>
                <small
                  >${item.entry ? entry?.url : item.url || 'Heading'}</small
                >
              </button>`
        }
        ${
          !this.collection && item.data?.new_tab === true
            ? html`<cms-icon
                name="ExternalLink"
                title="Opens in a new tab"
              ></cms-icon>`
            : nothing
        }
        ${
          item.entry && entry?.status !== 'published'
            ? html`<span
                class="width-pill"
                title="Visitors don’t see this item or what is below it"
                >${entry ? 'Hidden: ' + entry.status : 'Entry deleted'}</span
              >`
            : nothing
        }
        ${
          this.editable
            ? html`<span class="menu-moves"
                  >${action('Move up', 'ArrowUp', () => this.step(i, 'up'))}
                  ${action('Move down', 'ArrowDown', () => this.step(i, 'down'))}
                  ${
                    this.maxDepth === 1
                      ? nothing
                      : html`${action('Move out', 'ChevronLeft', () => this.step(i, 'out'))}
                        ${action('Move in', 'ChevronRight', () =>
                          this.step(i, 'in'),
                        )}`
                  }</span
                >
                ${
                  !this.collection && this.fits(depth + 1)
                    ? action('Add entries below', 'Plus', () =>
                        this.pickEntries(item),
                      )
                    : nothing
                }
                ${
                  this.collection
                    ? nothing
                    : action(
                        'Remove',
                        'Trash2',
                        () => this.removeRow(i),
                        'destructive',
                      )
                }`
            : nothing
        }
      </div>
    </div>`
  }

  private picker() {
    return html`<dialog class="cp-modal entry-picker" aria-label="Add entries">
      <header>
        <cms-icon name="FileText"></cms-icon>
        <h2>Add entries</h2>
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${() => this.closePicker()}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="modal-body">
        <label class="search-box"
          ><cms-icon name="Search"></cms-icon
          ><input
            type="search"
            placeholder="Search by title or address"
            aria-label="Search by title or address"
            .value=${this.query}
            @input=${(e: Event) => {
              this.query = (e.target as HTMLInputElement).value
              void this.findEntries()
            }}
        /></label>
        <div class="picker-list">
          ${this.found?.map(
            (e) =>
              html`<button type="button" @click=${() => this.addEntry(e)}>
                <span>${e.title}</span><small>${e.url || e.collection}</small>
                ${
                  e.status === 'published'
                    ? nothing
                    : html`<small>${e.status}</small>`
                }
                <cms-icon
                  name=${this.added.has(e.id) ? 'Check' : 'Plus'}
                ></cms-icon>
              </button>`,
          )}
          ${
            this.found?.length === 0
              ? html`<p class="hint">No entries found.</p>`
              : nothing
          }
        </div>
      </div>
      <footer>
        <button
          type="button"
          class="primary"
          @click=${() => this.closePicker()}
        >
          Done
        </button>
      </footer>
    </dialog>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-navigation-editor': NavigationEditor
  }
}
