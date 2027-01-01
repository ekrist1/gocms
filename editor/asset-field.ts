import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { ifDefined } from 'lit/directives/if-defined.js'
import { repeat } from 'lit/directives/repeat.js'
import { styleMap } from 'lit/directives/style-map.js'
import { upload } from './api.ts'
import { pickAssets } from './asset-browser.ts'
import {
  details,
  fileIcon,
  lookup,
  position,
  remember,
  type Asset,
} from './asset-data.ts'
import { PanelElement, message } from './element.ts'

function parse(text: string | null): string | string[] | null {
  try {
    return JSON.parse(text || 'null')
  } catch {
    return text
  }
}

/**
 * A form field that holds assets. It submits JSON under its name: a list with
 * "multiple", otherwise one reference.
 *
 * Limited to one container, it stores bare paths like Statamic does. Otherwise
 * it stores "container::path".
 *
 * @fires input - When the value changes. It bubbles.
 */
@customElement('cms-asset-field')
export class AssetField extends PanelElement {
  @property() name = ''
  /** JSON in the attribute. A single reference can also be plain text. */
  @property({ converter: parse }) value: string | string[] | null = null
  @property({ type: Boolean }) multiple = false
  @property() container = ''
  /** The most assets to hold when multiple. 0 means any number. */
  @property({ type: Number }) max = 0
  /** ID for the button, so that a label can point to it. */
  @property({ attribute: 'input-id' }) inputId = ''

  @state() private uploading = 0
  @state() private error = ''
  @state() private over = false
  private from: number | null = null

  private get refs(): string[] {
    const v = this.value
    return Array.isArray(v) ? v : v ? [v] : []
  }
  private get limit() {
    return this.multiple ? this.max : 1
  }
  private item(ref: string) {
    return lookup(this.container ? this.container + '::' + ref : ref)
  }

  private async change(refs: string[]) {
    this.value = this.multiple ? refs : (refs[0] ?? '')
    await this.updateComplete
    this.dispatchEvent(new Event('input', { bubbles: true }))
  }
  /** Adds assets, up to the limit. A single field replaces its asset. */
  add(items: Asset[]) {
    remember(items)
    const refs = items.map((i) => (this.container ? i.path : i.ref))
    const all = this.limit === 1 ? refs : [...this.refs, ...refs]
    return this.change([...new Set(all)].slice(0, this.limit || undefined))
  }
  removeAt(index: number) {
    return this.change(this.refs.filter((_, i) => i !== index))
  }
  move(from: number | null, to: number) {
    if (from === null || from === to || to < 0 || to >= this.refs.length) return
    const refs = [...this.refs]
    refs.splice(to, 0, ...refs.splice(from, 1))
    return this.change(refs)
  }
  private async browse() {
    const max = this.limit > 1 ? this.limit - this.refs.length : this.limit
    const items = await pickAssets({ max, container: this.container })
    if (items) await this.add(items)
  }
  private async upload(files: Iterable<File>) {
    this.error = ''
    for (const file of files) {
      this.uploading++
      try {
        await this.add([await upload(file, { container: this.container })])
      } catch (e) {
        this.error = file.name + ': ' + message(e)
      } finally {
        this.uploading--
      }
    }
  }
  private drop(event: DragEvent, index?: number) {
    event.preventDefault()
    event.stopPropagation()
    this.over = false
    const files = event.dataTransfer?.files
    if (files?.length) void this.upload([...files])
    else if (index !== undefined) void this.move(this.from, index)
  }

  protected override render() {
    const { refs, limit } = this
    const full = limit > 0 && refs.length >= limit
    return html`<div
      class="asset-field ${this.over ? 'over' : ''}"
      @dragover=${(e: DragEvent) => {
        e.preventDefault()
        this.over = true
      }}
      @dragleave=${() => (this.over = false)}
      @drop=${(e: DragEvent) => this.drop(e)}
    >
      <input
        type="hidden"
        name=${this.name}
        .value=${JSON.stringify(this.multiple ? refs : (refs[0] ?? ''))}
      />
      ${repeat(
        refs,
        (ref) => ref,
        (ref, i) => this.row(ref, i),
      )}
      ${full && limit !== 1
        ? nothing
        : html`<div class="asset-actions">
            <button
              type="button"
              class="secondary"
              id=${ifDefined(this.inputId || undefined)}
              @click=${() => this.browse()}
            >
              <cms-icon name="Images"></cms-icon
              ><span>${full ? 'Replace' : 'Browse assets'}</span>
            </button>
            <button
              type="button"
              class="link"
              @click=${() => this.find<HTMLInputElement>('[type=file]').click()}
            >
              ${this.uploading ? 'Uploading…' : 'Upload a file'}</button
            ><span class="hint">or drop it here</span>
            <input
              type="file"
              hidden
              ?multiple=${this.multiple}
              @input=${(e: Event) => e.stopPropagation()}
              @change=${(e: Event) => {
                e.stopPropagation()
                const input = e.target as HTMLInputElement
                void this.upload([...(input.files || [])])
                input.value = ''
              }}
            />
          </div>`}
      ${this.error
        ? html`<p class="field-error" role="alert">${this.error}</p>`
        : nothing}
    </div>`
  }

  private row(ref: string, i: number) {
    const item = this.item(ref)
    const last = this.refs.length - 1
    return html`<div
      class="asset-row"
      draggable=${last > 0 ? 'true' : 'false'}
      @dragstart=${(e: DragEvent) => {
        this.from = i
        e.dataTransfer?.setData('text/plain', ref)
      }}
      @dragend=${() => (this.from = null)}
      @drop=${(e: DragEvent) => this.drop(e, i)}
    >
      ${last > 0
        ? html`<span class="grip" title="Drag to reorder"
            ><cms-icon name="GripVertical"></cms-icon
          ></span>`
        : nothing}
      <span class="asset-thumb"
        >${item?.image
          ? html`<img
              src=${item.thumb}
              alt=""
              draggable="false"
              style=${styleMap({ objectPosition: position(item.focus) })}
            />`
          : html`<cms-icon
              name=${item ? fileIcon(item) : 'TriangleAlert'}
            ></cms-icon>`}</span
      >
      <span class="asset-name"
        ><span>${item?.name || ref}</span
        ><small>${item ? details(item) : 'This asset is missing'}</small></span
      >
      ${item?.image && !item.alt
        ? html`<small class="hint warn">No alt text</small>`
        : nothing}
      ${i > 0
        ? html`<button
            type="button"
            class="icon-action"
            title="Move up"
            @click=${() => this.move(i, i - 1)}
          >
            <cms-icon name="ArrowUp"></cms-icon>
          </button>`
        : nothing}
      ${i < last
        ? html`<button
            type="button"
            class="icon-action"
            title="Move down"
            @click=${() => this.move(i, i + 1)}
          >
            <cms-icon name="ArrowDown"></cms-icon>
          </button>`
        : nothing}
      <button
        type="button"
        class="icon-action destructive"
        title="Remove"
        @click=${() => this.removeAt(i)}
      >
        <cms-icon name="X"></cms-icon>
      </button>
    </div>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-asset-field': AssetField
  }
}
