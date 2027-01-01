// Keep at most one speculative GET, only while the user is about to visit
// a built-in listing. Never store a parsed document or write to browser storage.
export function prefetchListings(prefix: string, idle: () => boolean) {
  let timer = 0
  let expires = 0
  let current:
    | {
        href: string
        controller: AbortController
        response: Promise<Response | undefined>
      }
    | undefined

  function clear() {
    clearTimeout(timer)
    clearTimeout(expires)
    current?.controller.abort()
    current = undefined
  }

  function eligible(link: HTMLAnchorElement) {
    const connection = (
      navigator as Navigator & { connection?: { saveData?: boolean } }
    ).connection
    if (
      connection?.saveData ||
      document.hidden ||
      !idle() ||
      link.target ||
      link.hasAttribute('download') ||
      link.hasAttribute('data-cp-reload') ||
      link.origin !== location.origin ||
      link.search ||
      link.hash ||
      link.pathname === location.pathname ||
      !link.pathname.startsWith(prefix + '/') ||
      link.closest('dialog, [contenteditable=true]') ||
      !link.closest('#navigation nav, .cp-page')
    )
      return false
    const path = link.pathname.slice(prefix.length)
    return /^\/(globals|navigation|(collections|taxonomies)(\/[\w-]+)?)$/.test(
      path,
    )
  }

  function schedule(event: Event) {
    const link = (event.target as Element).closest('a[href]')
    if (!(link instanceof HTMLAnchorElement) || !eligible(link)) return
    if (
      event instanceof MouseEvent &&
      (event.ctrlKey ||
        event.metaKey ||
        event.shiftKey ||
        event.altKey ||
        (event.relatedTarget instanceof Node &&
          link.contains(event.relatedTarget)))
    )
      return
    if (event instanceof PointerEvent && event.pointerType === 'touch') return
    clearTimeout(timer)
    timer = window.setTimeout(() => {
      if (!link.isConnected || !eligible(link) || current?.href === link.href)
        return
      clear()
      const controller = new AbortController()
      const response = fetch(link.href, {
        mode: 'same-origin',
        redirect: 'error',
        cache: 'no-store',
        headers: { Accept: 'text/html', Purpose: 'prefetch' },
        signal: controller.signal,
      })
        .then((r) =>
          r.status === 200 &&
          r.headers.get('content-type')?.startsWith('text/html') &&
          !r.headers.get('cache-control')?.includes('no-store')
            ? r
            : undefined,
        )
        .catch(() => undefined)
      current = { href: link.href, controller, response }
      expires = window.setTimeout(clear, 3000)
    }, 110)
  }

  document.addEventListener('pointerover', schedule)
  document.addEventListener('focusin', schedule)
  for (const type of ['pointerout', 'focusout'])
    document.addEventListener(type, () => clearTimeout(timer))
  for (const type of ['visibilitychange', 'submit', 'input'])
    document.addEventListener(type, clear, true)
  addEventListener('pagehide', clear)

  return {
    clear,
    take(url: URL, signal: AbortSignal) {
      const match = current?.href === url.href ? current : undefined
      if (match) {
        current = undefined
        signal.addEventListener('abort', () => match.controller.abort(), {
          once: true,
        })
      }
      clear()
      return match?.response
    },
  }
}
