import { prefetchListings } from './prefetch.ts'
import {
  changePage,
  pageMemory,
  prepareView,
  restoreView,
} from './page-state.ts'
import { ask } from './dialog.ts'
import {
  listenForSaves,
  checkSave,
  prepareSavedPage,
  showProblem,
  toast,
} from './saves.ts'

// Folder changes in the asset browser share the panel's history stack.
let position = 0
let rendered = new URL(location.href)
let pending: AbortController | undefined

// Lit editors that already submit their own data can use the same page swap.
export let afterSave = (address: string, _message: string) =>
  location.assign(address)

export let pushAddress = push

function push(address: string) {
  history.pushState({ cmsPosition: position + 1 }, '', address)
  position++
  rendered = new URL(location.href)
}

function resources(page: Document) {
  return Array.from(page.head.children)
    .filter(
      (node) =>
        !node.matches(
          'title,style[data-tiptap-style],script[type=module][data-cp-field]',
        ),
    )
    .map((node) => node.outerHTML)
    .join('')
}

function dirty() {
  return document.querySelector('[data-dirty="true"]')
}

async function mayLeave(editor: Element) {
  const ok = await ask({
    title: 'Discard changes?',
    description: 'Your unsaved edits will be lost if you leave this page.',
    action: 'Discard and leave',
    destructive: true,
  })
  if (ok) editor.dispatchEvent(new Event('discard'))
  return !!ok
}

export function startNavigation(
  mount: () => void,
  unmount: (page: Document) => void,
) {
  const main = document.querySelector<HTMLElement>('.cp-frame > main')
  const menu = document.querySelector<HTMLElement>('#navigation nav')
  const prefix = document.body.dataset.cp
  if (!main || !menu || prefix === undefined) return

  const inside = (url: URL) =>
    url.origin === location.origin &&
    (url.pathname === prefix || url.pathname.startsWith(prefix + '/'))
  const head = resources(document)
  const memory = pageMemory(main)
  pushAddress = (address) => {
    pending?.abort()
    memory.capture(position, rendered.href)
    memory.dropForward(position)
    push(address)
  }
  const prefetch = prefetchListings(
    prefix,
    () => !pending && !dirty() && !document.querySelector('dialog[open]'),
  )
  position = history.state?.cmsPosition ?? 0
  history.replaceState({ ...history.state, cmsPosition: position }, '')

  afterSave = (address, message) => {
    const url = new URL(address, location.href)
    if (inside(url)) void visit(url, { message })
    else location.assign(url.href)
  }
  let saving = false
  const visit = async (
    url: URL,
    {
      backTo,
      form,
      body,
      message,
    }: {
      message?: string
      backTo?: number
      form?: HTMLFormElement
      body?: URLSearchParams
    } = {},
  ) => {
    saving = !!form
    const focus = document.activeElement?.id
    const dialog = form?.closest('dialog')
    if (form) {
      form.inert = true
      form.setAttribute('aria-busy', 'true')
    }
    document.querySelector('.cp-toast')?.remove()
    pending?.abort()
    const controller = new AbortController()
    pending = controller
    const { signal } = controller
    main.setAttribute('aria-busy', 'true')
    main.inert = true
    try {
      if (form || message || backTo !== undefined) prefetch.clear()
      const early = prefetch.take(url, signal)
      const ready = early && (await early)
      if (signal.aborted) return
      const response =
        ready ??
        (await fetch(url.href, {
          signal,
          method: form ? 'POST' : 'GET',
          body,
          headers: { Accept: 'text/html' },
          mode: 'same-origin',
        }))
      const target = new URL(response.url || url.href)
      if (signal.aborted) return
      if (form && !checkSave(form, response, target, prefix)) return
      if (
        (!response.ok && !(form && response.status === 422)) ||
        !inside(target) ||
        !response.headers.get('content-type')?.startsWith('text/html') ||
        response.headers.has('content-disposition')
      )
        throw Error('Expected a panel page')
      const page = new DOMParser().parseFromString(
        await response.text(),
        'text/html',
      )
      if (signal.aborted) return
      const content = page.querySelector('.cp-frame > main')
      const nav = page.querySelector('#navigation nav')
      // Let the browser load login pages, extensions with their own scripts,
      // and changes to the signed-in account or the panel's assets.
      if (
        !content ||
        !nav ||
        page.body.dataset.cp !== prefix ||
        page.body.dataset.user !== document.body.dataset.user ||
        resources(page) !== head ||
        page.body.querySelector('script')
      )
        throw Error('Full navigation required')

      if (form) {
        message = prepareSavedPage(form, page, response)
        if (!message) return
      }

      // Field modules register custom elements once per document. Do not run
      // arbitrary scripts from the fetched body.
      for (const script of page.head.querySelectorAll<HTMLScriptElement>(
        'script[type=module][data-cp-field][src]',
      )) {
        await import(script.src)
        if (signal.aborted) return
      }
      const swap = () => {
        if (signal.aborted) return
        const leaving = memory.capture(position, rendered.href)
        if (backTo === undefined && target.href !== location.href)
          memory.dropForward(position)
        let state
        if (backTo !== undefined) state = memory.find(backTo, target.href)
        else if (
          form &&
          (target.href === rendered.href ||
            (form.matches('.entry-form') &&
              content.querySelector('.entry-form')))
        )
          state = leaving
        else state = memory.listing(target.href)
        if (!form) prepareView(content, state)
        if (backTo === undefined) {
          if (target.href !== location.href) push(target.href)
        } else {
          position = backTo
          rendered = target
          if (target.href !== location.href)
            history.replaceState(history.state, '', target.href)
        }
        document
          .querySelectorAll<HTMLDialogElement>('dialog[open]')
          .forEach((d) => d.close())
        unmount(page)
        const scroll = menu.scrollTop
        menu.replaceChildren(...nav.childNodes)
        menu.scrollTop = scroll
        main.replaceChildren(...content.childNodes)
        document.title = page.title
        restoreView(main, state)
        main.inert = false
        main.focus({ preventScroll: true })
        mount()
        document.dispatchEvent(new Event('cms-navigated'))
        if (message) toast(message)
        if (form && !dialog && focus)
          document.getElementById(focus)?.focus({ preventScroll: true })
      }
      if (form || message || backTo !== undefined) swap()
      else await changePage(main, swap)
    } catch {
      if (signal.aborted) return
      // A failed POST may already have committed. Never replay it or replace
      // the user's edits with a GET of the form's action.
      if (form?.isConnected) {
        showProblem(
          form,
          'Could not confirm the save. Your edits are still here. Check the saved version before retrying.',
        )
        return
      }
      if (form || backTo !== undefined || location.href === url.href)
        location.reload()
      else location.assign(url.href)
    } finally {
      if (form) {
        form.inert = false
        form.removeAttribute('aria-busy')
      }
      if (pending === controller) {
        saving = false
        main.inert = false
        main.removeAttribute('aria-busy')
        pending = undefined
      }
    }
  }

  listenForSaves(
    main,
    inside,
    (url, form, body) => void visit(url, { form, body }),
  )

  document.addEventListener('click', async (event) => {
    const link = (event.target as Element).closest('a[href]')
    if (
      !(link instanceof HTMLAnchorElement) ||
      link.target ||
      link.hasAttribute('download') ||
      event.defaultPrevented ||
      event.button ||
      event.ctrlKey ||
      event.metaKey ||
      event.shiftKey ||
      event.altKey ||
      link.origin !== location.origin ||
      (link.href.includes('#') &&
        link.pathname === location.pathname &&
        link.search === location.search) ||
      link.closest('[contenteditable=true]')
    )
      return
    const url = new URL(link.href)
    const soft =
      inside(url) && !url.hash && !link.hasAttribute('data-cp-reload')
    const editor = dirty()
    if (!soft && !editor) return
    event.preventDefault()
    if (saving || (editor && !(await mayLeave(editor)))) return
    if (soft) void visit(url)
    else location.assign(url.href)
  })

  addEventListener(
    'popstate',
    (event) => {
      if (saving) {
        const next = event.state?.cmsPosition
        if (typeof next === 'number' && next !== position)
          history.go(position - next)
        return
      }
      pending?.abort()
      const url = new URL(location.href)
      if (
        url.pathname === rendered.pathname &&
        (url.search === rendered.search ||
          main.querySelector('cms-asset-manager'))
      ) {
        if (main.querySelector('cms-asset-manager'))
          memory.capture(position, rendered.href)
        position = event.state?.cmsPosition ?? position
        rendered = url
        return
      }
      event.stopImmediatePropagation()
      const next = event.state?.cmsPosition
      if (typeof next !== 'number') return location.reload()
      const editor = dirty()
      if (editor) {
        // popstate fires after the URL changes. Keep the editor intact on cancel.
        if (!confirm('Discard changes? Your unsaved edits will be lost.')) {
          history.go(position - next)
          return
        }
        editor.dispatchEvent(new Event('discard'))
      }
      void visit(url, { backTo: next })
    },
    true,
  )
}
