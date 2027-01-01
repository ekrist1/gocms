import { control, within, type Problems } from './controls.ts'

/**
 * A field of the entry form that is edited here. The hidden input inside it comes
 * from the server and holds the value as JSON.
 *
 * @attr {string} handle
 * @attr {string} config - The field's settings, as JSON
 * @attr {string} problems - Messages by path, as JSON
 * @attr {string} label
 * @attr {string} input-id
 */
export class FormControl extends HTMLElement {
  private mounted = false
  connectedCallback() {
    const input = this.querySelector<HTMLInputElement>('input[type=hidden]')
    if (this.mounted || !input) return
    this.mounted = true
    const handle = this.getAttribute('handle') || ''
    const all = JSON.parse(this.getAttribute('problems') || '{}') as Problems
    control(this, {
      handle,
      field: JSON.parse(this.getAttribute('config') || '{}'),
      label: this.getAttribute('label') || '',
      id: this.getAttribute('input-id') || '',
      problems: within(all, handle),
      value: JSON.parse(input.value || 'null'),
      change: (value) => {
        input.value = JSON.stringify(value)
        input.dispatchEvent(new Event('input', { bubbles: true }))
      },
    })
  }
}
customElements.define('cms-form-control', FormControl)

declare global {
  interface HTMLElementTagNameMap {
    'cms-form-control': FormControl
  }
}
