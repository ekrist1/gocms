import { html, nothing, type TemplateResult } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { PanelElement } from './element.ts'

/** A setting of a field type from another package. */
export interface TypeSetting {
  handle: string
  label: string
  type: 'text' | 'textarea' | 'integer' | 'toggle' | 'select'
  help?: string
  options?: { value: string; label: string }[]
  default?: unknown
}
/** A field type from another package. */
export interface CustomType {
  handle: string
  label: string
  icon: string
  description?: string
  settings: TypeSetting[]
}
export interface TypeInfo {
  handle: string
  label: string
  icon: string
  group: string
  /** What it is for, in a few words. */
  about: string
  /** What is stored, for the developer who reads it in a template. */
  stored: string
  /** Other names that people search for. */
  also?: string
  /** Whether the form shows a placeholder for it. */
  placeholder?: boolean
  sample?: () => TemplateResult
}

const input = (
  value: string,
  type: 'text' | 'color' | 'number' | 'date' | 'time' = 'text',
) =>
  html`<input class="control" type=${type} .value=${value} />`
const chips = (icon: string, ...labels: string[]) =>
  html`<div class="sample-chips">
    ${labels.map(
      (label) => html`<span><cms-icon name=${icon}></cms-icon>${label}</span>`,
    )}
  </div>`

/** The field types that GoCMS has a form control for, in the order shown. */
export const coreTypes: TypeInfo[] = [
  {
    handle: 'text',
    placeholder: true,
    label: 'Text',
    icon: 'Type',
    group: 'Writing',
    about: 'One line, such as a name or a subtitle',
    stored: 'Text',
    also: 'string title',
    sample: () => input('Slow mornings in Lofoten'),
  },
  {
    handle: 'textarea',
    placeholder: true,
    label: 'Long text',
    icon: 'AlignLeft',
    group: 'Writing',
    about: 'A few lines without formatting',
    stored: 'Text',
    also: 'textarea paragraph multiline',
    sample: () =>
      html`<textarea
        class="control"
        rows="3"
        .value=${'Three days of fog, one of sun, and the best cinnamon buns in the north.'}
      ></textarea>`,
  },
  {
    handle: 'bard',
    placeholder: true,
    label: 'Rich text',
    icon: 'SquarePen',
    group: 'Writing',
    about: 'Formatted text with images and your own blocks',
    stored: 'A list of blocks. cmsBard turns it into HTML',
    also: 'bard editor wysiwyg article content sets',
    sample: () =>
      html`<div class="sample-rich">
        <p>
          ${['Bold', 'Italic', 'Link', 'List', 'Image'].map(
            (icon) => html`<cms-icon name=${icon}></cms-icon>`,
          )}
        </p>
        <strong>Getting there</strong><span
          >Take the <b>early</b> ferry and sit on the left.</span
        >
      </div>`,
  },
  {
    handle: 'markdown',
    placeholder: true,
    label: 'Markdown',
    icon: 'Hash',
    group: 'Writing',
    about: 'Formatting typed as plain text',
    stored: 'Text. cmsMarkdown turns it into HTML',
    also: 'md',
    sample: () =>
      html`<textarea
        class="control font-mono"
        rows="3"
        .value=${'## Getting there\nTake the **early** ferry.'}
      ></textarea>`,
  },
  {
    handle: 'code',
    placeholder: true,
    label: 'Code',
    icon: 'CodeXml',
    group: 'Writing',
    about: 'A snippet or an embed',
    stored: 'Text',
    also: 'html embed snippet',
    sample: () =>
      html`<textarea
        class="control font-mono"
        rows="3"
        .value=${'<iframe src="/map"></iframe>'}
      ></textarea>`,
  },
  {
    handle: 'toggle',
    label: 'Switch',
    icon: 'ToggleLeft',
    group: 'Choices',
    about: 'On or off',
    stored: 'True or false',
    also: 'toggle boolean bool checkbox',
    sample: () => html`<input type="checkbox" class="switch" checked />`,
  },
  {
    handle: 'select',
    label: 'Dropdown',
    icon: 'ChevronDown',
    group: 'Choices',
    about: 'One of many options',
    stored: 'The key of the option',
    also: 'select list options',
    sample: () =>
      html`<select class="control">
        <option>Norway</option>
      </select>`,
  },
  {
    handle: 'radio',
    label: 'Radio buttons',
    icon: 'CircleDot',
    group: 'Choices',
    about: 'One of a few options',
    stored: 'The key of the option',
    also: 'options single',
    sample: () =>
      html`<select class="control">
        <option>Easy</option>
      </select>`,
  },
  {
    handle: 'button_group',
    label: 'Button group',
    icon: 'Columns3',
    group: 'Choices',
    about: 'One of a few short options',
    stored: 'The key of the option',
    also: 'options single segmented',
    sample: () =>
      html`<select class="control">
        <option>Left</option>
      </select>`,
  },
  {
    handle: 'checkboxes',
    label: 'Checkboxes',
    icon: 'ListChecks',
    group: 'Choices',
    about: 'Any number of options',
    stored: 'A list of keys',
    also: 'options multiple multi',
    sample: () =>
      html`<select class="control" multiple size="3">
        <option selected>Breakfast</option>
        <option>Lunch</option>
        <option selected>Dinner</option>
      </select>`,
  },
  {
    handle: 'color',
    label: 'Color',
    icon: 'Palette',
    group: 'Choices',
    about: 'Picked from a color palette',
    stored: 'Text, such as #0b5c69',
    also: 'colour hex',
    sample: () => input('#0b5c69', 'color'),
  },
  {
    handle: 'integer',
    placeholder: true,
    label: 'Whole number',
    icon: 'Hash',
    group: 'Numbers and dates',
    about: 'A count or a position',
    stored: 'A number',
    also: 'integer int',
    sample: () => input('12', 'number'),
  },
  {
    handle: 'float',
    placeholder: true,
    label: 'Decimal number',
    icon: 'Percent',
    group: 'Numbers and dates',
    about: 'A price, weight or measure',
    stored: 'A number',
    also: 'float price money',
    sample: () => input('149.5', 'number'),
  },
  {
    handle: 'date',
    label: 'Date',
    icon: 'Calendar',
    group: 'Numbers and dates',
    about: 'A day, picked from a calendar',
    stored: 'Text. A date in .Fields',
    also: 'day calendar',
    sample: () => input('2027-06-21', 'date'),
  },
  {
    handle: 'time',
    label: 'Time',
    icon: 'Clock',
    group: 'Numbers and dates',
    about: 'A time of day',
    stored: 'Text, such as 18:30',
    also: 'hour clock',
    sample: () => input('18:30', 'time'),
  },
  {
    handle: 'assets',
    label: 'Files and images',
    icon: 'Images',
    group: 'Links and content',
    about: 'Picked from the asset library, or uploaded',
    stored: 'One file reference, or a list',
    also: 'assets photo picture upload media document',
    sample: () => chips('Image', 'harbour.webp', 'cabin.webp'),
  },
  {
    handle: 'entries',
    label: 'Entries',
    icon: 'FileText',
    group: 'Links and content',
    about: 'Related articles, products or people',
    stored: 'Entry IDs. Whole entries in .Fields',
    also: 'relationship related reference',
    sample: () =>
      chips('Check', 'Five cabins by the sea', 'What to pack'),
  },
  {
    handle: 'terms',
    label: 'Terms',
    icon: 'Tags',
    group: 'Links and content',
    about: 'Tags or categories from a taxonomy',
    stored: 'Term slugs. Whole terms in .Fields',
    also: 'taxonomy tags categories relationship',
    sample: () =>
      chips('Check', 'Travel', 'Winter'),
  },
  {
    handle: 'link',
    placeholder: true,
    label: 'Link',
    icon: 'Link2',
    group: 'Links and content',
    about: 'An address on this site or another',
    stored: 'Text',
    also: 'url href address',
    sample: () => input('https://example.com/ferries'),
  },
  {
    handle: 'list',
    label: 'List',
    icon: 'List',
    group: 'Links and content',
    about: 'Short texts, separated by commas',
    stored: 'A list of text',
    also: 'array keywords',
    sample: () => input('tent, stove, wool socks'),
  },
  {
    handle: 'group',
    label: 'Group',
    icon: 'Layers',
    group: 'Structure',
    about: 'A few fields that belong together, such as an address',
    stored: 'One set of values, by handle',
    also: 'object nested fields',
    sample: () => html`<div class="sample-rich">${chips('Type', 'Street', 'City')}</div>`,
  },
  {
    handle: 'grid',
    label: 'Rows',
    icon: 'Rows3',
    group: 'Structure',
    about: 'The same fields again and again, such as opening hours',
    stored: 'A list of rows',
    also: 'grid table repeater repeat nested',
    sample: () => chips('GripVertical', 'Monday · 09–17', 'Tuesday · 09–19'),
  },
  {
    handle: 'replicator',
    label: 'Blocks',
    icon: 'Blocks',
    group: 'Structure',
    about: 'Different blocks in any order, to build a page from',
    stored: 'A list of blocks, each with its type',
    also: 'replicator page builder sets flexible sections nested',
    sample: () => chips('GripVertical', 'Hero', 'Quote', 'Gallery'),
  },
]

/** All types to choose from, with those of other packages last. */
export const allTypes = (custom: CustomType[]): TypeInfo[] => [
  ...coreTypes,
  ...custom.map((t) => ({
    handle: t.handle,
    label: t.label,
    icon: t.icon || 'Puzzle',
    group: 'From packages',
    about: t.description || 'Added by a package',
    stored: 'Decided by the package',
    placeholder: true,
  })),
]

/**
 * A dialog for choosing a field type, with a preview of what editors will see.
 * Use pickFieldType to open it.
 */
@customElement('cms-field-type-picker')
export class FieldTypePicker extends PanelElement {
  @property({ attribute: false }) types: TypeInfo[] = []
  /** The handle of the type in use, if any. */
  @property() current = ''
  /** Called once, with the handle of the chosen type, or null. */
  @property({ attribute: false }) done: (handle: string | null) => void =
    () => {}

  @state() private query = ''
  @state() private active = 0
  private chosen: string | null = null

  protected override firstUpdated() {
    this.active = Math.max(
      0,
      this.types.findIndex((t) => t.handle === this.current),
    )
    this.find<HTMLDialogElement>('dialog').showModal()
    this.find<HTMLInputElement>('input[type=search]').focus()
  }

  private get results() {
    const words = this.query.toLowerCase().split(/\s+/).filter(Boolean)
    return this.types.filter((t) => {
      const text = [t.label, t.handle, t.about, t.also, t.group]
        .join(' ')
        .toLowerCase()
      return words.every((w) => text.includes(w))
    })
  }
  private choose(handle: string) {
    this.chosen = handle
    this.find<HTMLDialogElement>('dialog').close()
  }
  private async onKey(event: KeyboardEvent) {
    const matches = this.results
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
    if (step && matches.length) {
      event.preventDefault()
      this.active = (this.active + step + matches.length) % matches.length
      await this.updateComplete
      this.renderRoot
        .querySelector('[aria-selected=true]')
        ?.scrollIntoView?.({ block: 'nearest' })
    } else if (event.key === 'Enter') {
      event.preventDefault()
      if (matches[this.active]) this.choose(matches[this.active].handle)
    }
  }

  protected override render() {
    const matches = this.results
    const active: TypeInfo | undefined = matches[this.active]
    const groups = [...new Set(matches.map((t) => t.group))]
    return html`<dialog
      class="cp-modal type-picker"
      aria-label="Choose a field type"
      @close=${() => this.done(this.chosen)}
    >
      <header>
        <cms-icon name="Search"></cms-icon>
        <input
          type="search"
          placeholder="What should editors fill in?"
          aria-label="Search field types"
          role="combobox"
          aria-expanded="true"
          aria-controls="field-types"
          aria-activedescendant=${active ? 'type-' + active.handle : nothing}
          .value=${this.query}
          @input=${(e: Event) => {
            this.query = (e.target as HTMLInputElement).value
            this.active = 0
          }}
          @keydown=${(e: KeyboardEvent) => this.onKey(e)}
        />
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${() => this.find<HTMLDialogElement>('dialog').close()}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="type-columns">
        <div class="type-list" id="field-types" role="listbox" aria-label="Field types">
          ${groups.map(
            (group) =>
              html`<div role="group" aria-label=${group}>
                <h3>${group}</h3>
                ${matches.map((t, i) =>
                  t.group === group
                    ? html`<div
                        role="option"
                        id="type-${t.handle}"
                        aria-selected=${i === this.active}
                        @mousemove=${() => (this.active = i)}
                        @click=${() => this.choose(t.handle)}
                      >
                        <cms-icon name=${t.icon}></cms-icon>
                        <span>${t.label}<small>${t.about}</small></span>
                        ${t.handle === this.current
                          ? html`<small class="pill">In use</small>`
                          : nothing}
                      </div>`
                    : nothing,
                )}
              </div>`,
          )}
          ${matches.length
            ? nothing
            : html`<p class="hint">
                No field type matches “${this.query}”. Try what it holds, such
                as “photo” or “price”.
              </p>`}
        </div>
        <aside aria-hidden="true">
          ${active
            ? html`<p class="hint">Editors see</p>
                <div class="type-sample" .inert=${true}>
                  <strong>${active.label}</strong>
                  ${active.sample?.() ??
                  html`<div class="sample-custom">
                    <cms-icon name=${active.icon}></cms-icon>
                  </div>`}
                </div>
                <dl>
                  <dt>Type</dt>
                  <dd><code>${active.handle}</code></dd>
                  <dt>Stored as</dt>
                  <dd>${active.stored}</dd>
                </dl>`
            : nothing}
        </aside>
      </div>
    </dialog>`
  }
}

/** Asks for a field type. Resolves to its handle, or null if cancelled. */
export function pickFieldType(types: TypeInfo[], current = '') {
  return new Promise<string | null>((resolve) => {
    const picker = document.createElement('cms-field-type-picker')
    picker.types = types
    picker.current = current
    picker.done = (handle) => {
      picker.remove()
      resolve(handle)
    }
    document.body.append(picker)
  })
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-field-type-picker': FieldTypePicker
  }
}
