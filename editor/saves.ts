// Native forms still own validation, serialization hooks and submitter choice.
export function listenForSaves(
  main: HTMLElement,
  inside: (url: URL) => boolean,
  save: (url: URL, form: HTMLFormElement, body: URLSearchParams) => void,
) {
  document.addEventListener('keydown', (event) => {
    if (
      event.defaultPrevented ||
      !(event.ctrlKey || event.metaKey) ||
      event.altKey ||
      event.shiftKey ||
      event.key.toLowerCase() !== 's'
    )
      return
    const button = main.querySelector<HTMLButtonElement>('button[data-cp-save]')
    if (!button) return
    event.preventDefault()
    if (!event.repeat && !main.inert && !document.querySelector('dialog[open]'))
      button.click()
  })

  main.addEventListener(
    'close',
    (event) => {
      if (event.target instanceof HTMLDialogElement)
        event.target
          .querySelectorAll('[data-save-error]')
          .forEach((note) => note.remove())
    },
    true,
  )

  main.addEventListener(
    'cancel',
    (event) => {
      if (main.inert) event.preventDefault()
    },
    true,
  )

  main.addEventListener('submit', (event) => {
    const form = event.target
    if (
      event.defaultPrevented ||
      !(form instanceof HTMLFormElement) ||
      !form.matches('form[data-cp-async]') ||
      form.method !== 'post' ||
      form.target ||
      form.enctype !== 'application/x-www-form-urlencoded'
    )
      return
    if (
      event.submitter?.matches(
        '[formaction],[formmethod],[formenctype],[formtarget]',
      )
    )
      return
    const url = new URL(form.action)
    if (!inside(url)) return
    event.preventDefault()
    if (main.inert) return
    const body = new URLSearchParams()
    for (const [key, value] of new FormData(form, event.submitter))
      body.append(key, typeof value === 'string' ? value : value.name)
    save(url, form, body)
  })
}

export function checkSave(
  form: HTMLFormElement,
  response: Response,
  target: URL,
  prefix: string,
) {
  if (
    response.status === 419 ||
    response.status === 401 ||
    target.pathname === prefix + '/login'
  )
    showProblem(
      form,
      'Session expired. Copy your edits before signing in again.',
    )
  else if (response.status === 409)
    showProblem(form, 'This entry has changed. Copy your edits and reload before saving.')
  else if (response.status === 403)
    showProblem(form, 'You do not have permission to save these changes.')
  else return true
  return false
}

export function prepareSavedPage(
  form: HTMLFormElement,
  page: Document,
  response: Response,
) {
  if (
    response.status === 422 ||
    page.querySelector('.cp-page > .notice.failure')
  ) {
    if (!showErrors(form, page))
      showProblem(form, 'Check the form values and try again.')
    return
  }
  if (!response.redirected) throw Error('Expected a redirect after saving')
  const flash = page.querySelector('.cp-page > .notice.success')
  flash?.remove()
  const next = page.querySelector<HTMLElement>('form.entry-form')
  if (next && form.matches('.entry-form')) {
    if (form.dataset.currentTab) next.dataset.tab = form.dataset.currentTab
    if (form.dataset.previewSize)
      next.dataset.resumePreview = form.dataset.previewSize
  }
  return flash?.textContent?.trim() || 'Changes saved.'
}

// Use the server's validation messages without replacing unsaved inputs, the
// editor's undo history or the contents of an open dialog.
function showErrors(form: HTMLFormElement, page: Document) {
  const summary = page.querySelector<HTMLElement>(
    'dialog[data-open] [role=alert], main .notice.failure',
  )
  if (!summary) return false
  const message = summary.textContent?.trim() || 'Check the highlighted fields.'
  showProblem(form, message)
  for (const issue of summary.querySelectorAll<HTMLElement>(
    '[data-error-for]',
  )) {
    const path = issue.dataset.errorFor!
    const [handle] = path.split('.')
    const field =
      document.getElementById('f-' + handle) || form.elements.namedItem(handle)
    if (!(field instanceof HTMLElement)) continue
    const note = document.createElement('p')
    note.dataset.saveError = ''
    note.className = 'field-error'
    note.textContent =
      (path.includes('.') ? path + ': ' : '') + issue.textContent
    const container = field.closest('.publish-field') || field.parentElement
    container?.append(note)
  }
  const tab = page.querySelector<HTMLElement>('.entry-form')?.dataset.tab
  if (tab)
    form.dispatchEvent(new CustomEvent('validation', { detail: Number(tab) }))
  return true
}

export function showProblem(form: HTMLFormElement, text: string) {
  for (const old of form.querySelectorAll('[data-save-error]')) old.remove()
  const alert = document.createElement('div')
  alert.setAttribute('role', 'alert')
  alert.dataset.saveError = ''
  alert.className = 'notice failure'
  alert.tabIndex = -1
  alert.textContent = text
  const body = form.querySelector(':scope > .modal-body') || form
  const heading = body.querySelector(':scope > .page-heading')
  if (heading) heading.after(alert)
  else body.prepend(alert)

  queueMicrotask(() => alert.focus())
}

let timeout = 0
export function toast(message: string) {
  clearTimeout(timeout)
  document.querySelector('.cp-toast')?.remove()
  const notice = document.createElement('div')
  notice.setAttribute('role', 'status')
  notice.className = 'cp-toast notice success'
  notice.textContent = message
  const close = document.createElement('button')
  close.type = 'button'
  close.className = 'icon-action'
  close.setAttribute('aria-label', 'Dismiss notification')
  close.textContent = '×'
  close.onclick = () => notice.remove()
  notice.append(close)
  document.body.append(notice)
  timeout = window.setTimeout(() => notice.remove(), 5000)
}
