import './icons.ts'
import { ask } from './dialog.ts'

// Dialogs written in the page: a button with data-dialog opens the one with that
// ID, data-close closes it, and data-open shows it when the page loads.
document.addEventListener('click', (event) => {
  const button = (event.target as Element).closest<HTMLElement>(
    '[data-dialog],[data-close]',
  )
  if (!button) return
  if (button.dataset.dialog === undefined) button.closest('dialog')?.close()
  else
    (
      document.getElementById(button.dataset.dialog) as HTMLDialogElement | null
    )?.showModal()
})
document
  .querySelectorAll<HTMLDialogElement>('dialog[data-open]')
  .forEach((dialog) => dialog.showModal())

document.addEventListener('submit', async (event) => {
  const form = event.target as HTMLFormElement
  if (!form.matches('form[data-confirm]')) return
  event.preventDefault()
  const ok = await ask({
    title: form.dataset.confirm || 'Delete this?',
    description: 'This action cannot be undone.',
    action: 'Delete',
    destructive: true,
  })
  if (ok && form.isConnected) HTMLFormElement.prototype.submit.call(form)
})

// Page refreshes and tab closure remain subject to the browser's beforeunload
// rules. Use the panel's own confirmation for navigation within the CMS.
document.addEventListener('click', async (event) => {
  const link = (event.target as Element).closest<HTMLAnchorElement>('a[href]')
  if (
    !link ||
    link.target ||
    link.hasAttribute('download') ||
    event.defaultPrevented ||
    event.button ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey ||
    event.altKey
  )
    return
  const editor = document.querySelector('[data-dirty="true"]')
  if (!editor || link.origin !== location.origin) return
  event.preventDefault()
  if (
    await ask({
      title: 'Discard changes?',
      description: 'Your unsaved edits will be lost if you leave this page.',
      action: 'Discard and leave',
      destructive: true,
    })
  ) {
    editor.dispatchEvent(new Event('discard'))
    location.assign(link.href)
  }
})
