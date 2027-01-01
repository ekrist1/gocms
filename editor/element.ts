import { LitElement } from 'lit'
import { state } from 'lit/decorators.js'
import './icons.ts'

// Base for the control panel's elements. They render into the page instead of a
// shadow root, so they share its styles and their inputs belong to its forms.
export class PanelElement extends LitElement {
  protected override createRenderRoot() {
    return this
  }
  protected find<T extends Element>(selector: string) {
    return this.renderRoot.querySelector<T>(selector)!
  }
}

/** An element with unsaved changes, which warns before they are lost. */
export class EditorElement extends PanelElement {
  @state() protected dirty = false

  override connectedCallback() {
    super.connectedCallback()
    addEventListener('beforeunload', this.warn)
    // The panel sends this when the user chooses to leave.
    this.addEventListener('discard', this.discard)
  }
  override disconnectedCallback() {
    super.disconnectedCallback()
    removeEventListener('beforeunload', this.warn)
    this.removeEventListener('discard', this.discard)
  }
  protected override updated() {
    this.dataset.dirty = String(this.dirty)
  }
  private warn = (e: BeforeUnloadEvent) => {
    if (this.dirty) e.preventDefault()
  }
  private discard = () => {
    this.dirty = false
  }
  /** Draws again after data was changed in place. */
  protected changed() {
    this.dirty = true
    this.requestUpdate()
  }
}

// Shows a dialog once its content has been rendered.
export async function openDialog(host: LitElement, selector: string) {
  await host.updateComplete
  const dialog = host.renderRoot.querySelector<HTMLDialogElement>(selector)!
  dialog.showModal()
  return dialog
}

export const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error)
