import type { AlpineComponent } from 'alpinejs'

export default function seoPreview(): AlpineComponent<{
  snippet: Record<string, string>
  snippetError: string
  onX: boolean
  seoTimer: number
  seoVersion: number
  previewSEO(): Promise<void>
  active: boolean
  controller: AbortController
}> {
  return {
    snippet: {},
    snippetError: '',
    onX: false,
    seoVersion: 0,
    seoTimer: 0,
    active: false,
    controller: new AbortController(),
    init() {
      const form = this.$el.closest('form')!
      const index = Number(form.querySelector<HTMLElement>('[data-component="seo"]')?.dataset.index)
      this.$watch('tab', (tab: number) => {
        this.active = tab === index
        if (this.active) this.previewSEO()
      })
      const changed = () => {
        clearTimeout(this.seoTimer)
        if (this.active) this.seoTimer = window.setTimeout(() => this.previewSEO(), 350)
      }
      for (const event of ['input', 'change']) {
        form.addEventListener(event, changed, { signal: this.controller.signal })
      }
    },
    destroy() {
      this.controller.abort()
      clearTimeout(this.seoTimer)
      this.seoVersion++
    },
    async previewSEO() {
      const form = this.$el.closest('form')!
      const version = ++this.seoVersion
      const endpoint = new URL(form.dataset.preview!, location.href)
      endpoint.searchParams.set('component', 'seo')
      try {
        const response = await fetch(endpoint, {
          method: 'POST',
          body: new URLSearchParams(
            [...new FormData(form)].map(([key, value]) => [key, String(value)]),
          ),
          headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'application/json' },
          redirect: 'error',
        })
        if (!response.ok) throw Error()
        const data = await response.json()
        if (version !== this.seoVersion) return
        this.snippet = data
        this.snippetError = ''
      } catch {
        if (version === this.seoVersion)
          this.snippetError = 'Preview unavailable. Check the form and try again.'
      }
    },
  }
}
