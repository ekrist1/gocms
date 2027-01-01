import { LitElement } from 'lit'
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

// Shows a dialog once its content has been rendered.
export async function openDialog(host: LitElement, selector: string) {
  await host.updateComplete
  const dialog = host.renderRoot.querySelector<HTMLDialogElement>(selector)!
  dialog.showModal()
  return dialog
}

export const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error)
