// This belongs to a history entry, not a URL. Keep only view preferences in
// this tab's memory, never the document, form payloads or editor content.
type State = {
  href: string
  top: number
  filters: string[]
  tab?: string
  revisions?: boolean
  assets?: { page: number; query: string; sort: string }
}

type Filter = HTMLInputElement | HTMLSelectElement
const filters = (main: HTMLElement) =>
  Array.from(
    main.querySelectorAll<Filter>(
      '.filter-bar input[type=search], .filter-bar select[x-model=status]',
    ),
  )

const pages = new Map<number, State>()

// Asset folders use their own requests and popstate handler. Read their
// preferences before starting that request, then scroll once the rows exist.
export function assetView() {
  const state = pages.get(history.state?.cmsPosition)
  if (state?.href === location.href && state.assets)
    return { ...state.assets, top: state.top }
}

export function pageMemory(main: HTMLElement) {
  function capture(position: number, href: string) {
    const page = {
      href,
      top: main.scrollTop,
      assets: main
        .querySelector('cms-asset-manager')
        ?.querySelector('cms-asset-browser')?.viewState,
      filters: filters(main).map((field) => field.value),
      tab: main.querySelector<HTMLElement>('.entry-form')?.dataset.currentTab,
      revisions: main.querySelector<HTMLDetailsElement>(
        '.entry-form details.panel',
      )?.open,
    }
    pages.delete(position)
    pages.set(position, page)
    if (pages.size > 40) pages.delete(pages.keys().next().value!)
    return page
  }
  function find(position: number, href: string) {
    const page = pages.get(position)
    return page?.href === href ? page : undefined
  }
  function listing(href: string) {
    return Array.from(pages.values()).findLast(
      (page) => page.href === href && page.filters.length,
    )
  }
  function dropForward(position: number) {
    for (const key of pages.keys()) if (key > position) pages.delete(key)
  }
  return { capture, find, listing, dropForward }
}

export function prepareView(content: Element, state?: State) {
  if (!state) return
  const entry = content.querySelector<HTMLElement>('.entry-form')
  if (
    entry &&
    state.tab &&
    (state.tab === '-1' ||
      Number(state.tab) < entry.querySelectorAll('[role=tab]').length)
  )
    entry.dataset.tab = state.tab
  const revisions = entry?.querySelector<HTMLDetailsElement>('details.panel')
  if (revisions && state.revisions !== undefined)
    revisions.open = state.revisions
}

export function restoreView(main: HTMLElement, state?: State) {
  main.scrollTop = 0
  if (!state || state.assets) return
  const marker = main.firstElementChild
  // Let Alpine's mutation observer and Lit mount the new list first.
  queueMicrotask(() => {
    if (!marker?.isConnected) return
    filters(main).forEach((field, index) => {
      const value = state.filters[index]
      if (value === undefined || field.value === value) return
      field.value = value
      field.dispatchEvent(
        new Event(field instanceof HTMLSelectElement ? 'change' : 'input'),
      )
    })
    requestAnimationFrame(() => {
      if (marker.isConnected) main.scrollTop = state.top
    })
  })
}

// Snapshot only the content pane. Back/Forward and saves should feel immediate.
let active: ViewTransition | undefined
export async function changePage(main: HTMLElement, swap: () => void) {
  if (
    !document.startViewTransition ||
    document.hidden ||
    matchMedia('(prefers-reduced-motion: reduce)').matches
  )
    return swap()
  main.classList.add('cp-transition')
  const effect = document.startViewTransition(swap)
  active = effect
  effect.finished
    .finally(() => {
      if (active !== effect) return
      active = undefined
      main.classList.remove('cp-transition')
    })
    .catch(() => {})
  await effect.updateCallbackDone
}
