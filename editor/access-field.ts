import { html, nothing, type PropertyValues } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { repeat } from 'lit/directives/repeat.js'
import { PanelElement } from './element.ts'

/** An access rule, or a group of the application's users. */
export interface AccessChoice {
  handle: string
  title: string
  /** It is stored with the content, but no longer exists. */
  missing?: boolean
}

// More choices than this get a search box.
const many = 8

// As the server reads it.
const split = (value: string) => [
  ...new Set(
    value
      .split(',')
      .map((handle) => handle.trim())
      .filter(Boolean),
  ),
]

/**
 * Chooses who can see something: everyone, or one or more rules and groups. It
 * submits their handles under its name, separated by commas.
 *
 * @fires access-change - With the new value as its detail.
 */
@customElement('cms-access-field')
export class AccessField extends PanelElement {
  @property() name = ''
  @property() value = ''
  @property({ type: Array }) choices: AccessChoice[] = []
  /** Who can see the collection, if an entry can follow it. */
  @property() inherits: string | null = null
  @property() everyone = 'Everyone'
  @property() label = ''
  @property({ type: Boolean }) disabled = false

  @state() private some = false
  @state() private query = ''
  // The order stays while someone is choosing, so that nothing jumps.
  private listed: AccessChoice[] = []
  private own: string | null = null

  protected override willUpdate(changed: PropertyValues<this>) {
    const outside = changed.has('value') && this.value !== this.own
    if (outside) this.some = !!this.value && this.value !== 'public'
    if (outside || changed.has('choices')) {
      const chosen = this.chosen
      const known = this.choices.map((c) => c.handle)
      this.listed = [
        ...chosen
          .filter((h) => !known.includes(h))
          .map((handle) => ({
            handle,
            title: handle.replace(/^group:/, ''),
            missing: true,
          })),
        ...this.choices,
      ]
      if (this.listed.length > many)
        this.listed.sort(
          (a, b) =>
            Number(chosen.includes(b.handle)) - Number(chosen.includes(a.handle)),
        )
    }
  }
  protected override updated() {
    this.find<HTMLSelectElement>('select').setCustomValidity(
      this.some && !this.chosen.length ? 'Choose at least one.' : '',
    )
  }

  private get chosen() {
    return this.value === 'public' ? [] : split(this.value)
  }
  private async set(value: string) {
    this.own = this.value = value
    await this.updateComplete
    this.querySelector('input[type=hidden]')?.dispatchEvent(
      new Event('input', { bubbles: true }),
    )
    this.dispatchEvent(new CustomEvent('access-change', { detail: value }))
  }
  private mode(value: string) {
    this.some = value === 'some'
    // A list with nothing in it is refused, so that it can't open anything.
    void this.set(this.some ? ',' : value)
  }
  private toggle(handle: string, on: boolean) {
    const chosen = this.chosen.filter((h) => h !== handle)
    if (on) chosen.push(handle)
    void this.set(chosen.join(',') || ',')
  }

  protected override render() {
    const { some, inherits, listed } = this
    const mode = some ? 'some' : this.value
    const option = (value: string, text: string) =>
      html`<option value=${value} .selected=${value === mode}>${text}</option>`
    return html`<select
        class="control"
        aria-label=${this.label}
        ?disabled=${this.disabled}
        @change=${(e: Event) => this.mode((e.target as HTMLSelectElement).value)}
      >
        ${inherits === null ? nothing : option('', 'Same as the collection')}
        ${option(inherits === null ? '' : 'public', this.everyone)}
        ${option('some', 'Only some people')}
      </select>
      ${!mode && inherits !== null
        ? html`<small class="hint">${inherits}</small>`
        : nothing}
      ${some ? this.list(listed) : nothing}
      ${this.name
        ? html`<input type="hidden" name=${this.name} .value=${this.value} />`
        : nothing}`
  }

  private list(listed: AccessChoice[]) {
    const words = this.query.trim().toLowerCase()
    const shown = listed.filter((c) => c.title.toLowerCase().includes(words))
    const { chosen } = this
    const gone = listed.some((c) => c.missing && chosen.includes(c.handle))
    return html`${listed.length > many
        ? html`<label class="search-box"
            ><cms-icon name="Search"></cms-icon
            ><input
              type="search"
              placeholder="Search"
              aria-label="Search who can see it"
              .value=${this.query}
              @input=${(e: Event) => {
                // Searching isn't a change to the form.
                e.stopPropagation()
                this.query = (e.target as HTMLInputElement).value
              }}
              @keydown=${(e: KeyboardEvent) => {
                if (e.key === 'Enter') e.preventDefault()
              }}
          /></label>`
        : nothing}
      <fieldset class="check-list" aria-label=${this.label}>
        ${repeat(
          shown,
          (c) => c.handle,
          (c) =>
            html`<label class=${c.missing ? 'missing' : ''}
              ><input
                type="checkbox"
                .checked=${chosen.includes(c.handle)}
                ?disabled=${this.disabled}
                @change=${(e: Event) =>
                  this.toggle(c.handle, (e.target as HTMLInputElement).checked)}
              /><span>${c.title}${c.missing ? ' (no longer exists)' : ''}</span></label
            >`,
        )}
        ${shown.length ? nothing : html`<p class="hint">Nothing matches.</p>`}
      </fieldset>
      <small class="hint"
        >${chosen.length
          ? gone
            ? 'What no longer exists lets nobody in.'
            : chosen.length > 1
              ? 'Being in one of them is enough.'
              : nothing
          : 'Choose at least one.'}</small
      >`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-access-field': AccessField
  }
}
