import type { FieldConfig } from './fields.ts'

/** What an element for a field type from another package must have. */
export interface FieldElement extends HTMLElement {
  value: unknown
  config: FieldConfig
}
export interface FieldType {
  element: string
  /** Defaults for the field's settings. */
  config: FieldConfig
}

// Values cross as copies, so that an element can't change what is stored
// without reporting it.
const copy = (value: unknown) => JSON.parse(JSON.stringify(value ?? null))

let source: string | undefined
let types: Record<string, FieldType> | undefined
/** The field types from other packages that have an element. */
export function fieldType(type: string | undefined): FieldType | undefined {
  const form =
    document.querySelector<HTMLElement>('[data-field-types]')?.dataset
      .fieldTypes
  if (!types || form !== source) {
    source = form
    types = JSON.parse(form || '{}') as Record<string, FieldType>
  }
  return type && Object.hasOwn(types, type) ? types[type] : undefined
}

/**
 * Puts a field type's element in parent once its script has defined it, and
 * calls change with each new value. Returns a function that shows a value.
 */
export function mountField(
  parent: Element,
  options: {
    element: string
    config: FieldConfig
    value: unknown
    label: string
    id?: string
  },
  change: (value: unknown) => void,
) {
  let latest = JSON.stringify(options.value ?? null)
  let el: FieldElement | undefined
  const note = document.createElement('p')
  note.className = 'hint'
  parent.append(note)
  // Module scripts have run, or failed, when the page has loaded. The wait is
  // for scripts that load their element separately. If it comes even later, it
  // replaces the note.
  let late = 0
  const wait = () => {
    late = window.setTimeout(() => {
      note.textContent =
        'This field could not be loaded. Its value is kept when you save.'
    }, 1000)
  }
  if (document.readyState === 'complete') wait()
  else addEventListener('load', wait, { once: true })

  customElements.whenDefined(options.element).then(() => {
    clearTimeout(late)
    removeEventListener('load', wait)
    el = document.createElement(options.element) as FieldElement
    el.config = copy(options.config)
    el.value = JSON.parse(latest)
    if (options.id) el.id = options.id
    el.setAttribute('aria-label', options.label)
    el.addEventListener('cms-change', (e) => {
      // Ignore events from fields inside this one.
      if (e.target !== el) return
      const value = copy((e as CustomEvent).detail)
      latest = JSON.stringify(value)
      change(value)
    })
    note.replaceWith(el)
  })

  return (value: unknown) => {
    const next = JSON.stringify(value ?? null)
    if (next === latest) return
    latest = next
    if (el) el.value = JSON.parse(next)
  }
}

/**
 * A field in the entry form that is edited by another package's element. The
 * hidden input inside it comes from the server and holds the value as JSON, so
 * the value survives when the script doesn't load.
 *
 * @attr {string} element - The element that edits the value
 * @attr {string} config - The field's settings, as JSON
 * @attr {string} label
 * @attr {string} input-id
 */
export class CustomField extends HTMLElement {
  private mounted = false
  connectedCallback() {
    const input = this.querySelector<HTMLInputElement>('input[type=hidden]')
    if (this.mounted || !input) return
    this.mounted = true
    mountField(
      this,
      {
        element: this.getAttribute('element') || '',
        config: JSON.parse(this.getAttribute('config') || '{}'),
        value: JSON.parse(input.value || 'null'),
        label: this.getAttribute('label') || '',
        id: this.getAttribute('input-id') || '',
      },
      (value) => {
        input.value = JSON.stringify(value)
        input.dispatchEvent(new Event('input', { bubbles: true }))
      },
    )
  }
}
customElements.define('cms-field', CustomField)

declare global {
  interface HTMLElementTagNameMap {
    'cms-field': CustomField
  }
}
