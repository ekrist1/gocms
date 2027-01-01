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
