import type { AlpineComponent } from 'alpinejs'

// The entry form: unsaved changes, tabs and the live preview.
export default function publish(): AlpineComponent<{
  snippet: Record<string, string>
  snippetError: string
  onX: boolean
  seoTimer: number
  seoVersion: number
  previewSEO(): Promise<void>
  dirty: boolean
  published: boolean
  live: boolean
  small: boolean
  status: string
  tab: number
  version: number
  timer: number
  changed(): void
  refresh(): Promise<void>
}> {
  return {
    snippet: {},
    snippetError: '',
    onX: false,
    seoVersion: 0,
    seoTimer: 0,
    dirty: false,
    published: false,
    live: false,
    small: false,
    status: '',
    tab: 0,
    version: 0,
    timer: 0,
    init() {
      this.$watch('tab', (tab: number) => {
        if (tab === -1) this.previewSEO()
      })
      this.tab = Number(this.$el.dataset.tab)
      this.$el.addEventListener('validation', (event) => {
        this.tab = (event as CustomEvent<number>).detail
        this.dirty = true
      })
      if (this.$el.dataset.resumePreview) {
        this.live = true
        this.small = this.$el.dataset.resumePreview === 'small'
        this.$nextTick(() => this.refresh())
      }
      this.published = this.$el.dataset.published === 'true'
      this.$el.addEventListener('cms-theme', () => {
        if (this.live) this.refresh()
      })
    },
    destroy() {
      clearTimeout(this.timer)
      clearTimeout(this.seoTimer)
      this.seoVersion++
      this.version++
    },
    changed() {
      this.dirty = true
      clearTimeout(this.seoTimer)
      if (this.tab === -1) this.seoTimer = window.setTimeout(() => this.previewSEO(), 350)
      clearTimeout(this.timer)
      if (this.live) this.timer = window.setTimeout(() => this.refresh(), 400)
    },
    async previewSEO() {
      const form = this.$root as HTMLFormElement
      const version = ++this.seoVersion
      const endpoint = new URL(form.dataset.preview!, location.href)
      endpoint.searchParams.set('seo', '1')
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
    async refresh() {
      const version = ++this.version
      const form = this.$root as HTMLFormElement
      this.status = 'Refreshing…'
      try {
        const response = await fetch(form.dataset.preview!, {
          method: 'POST',
          body: new URLSearchParams(
            [...new FormData(form)].map(([key, value]) => [key, String(value)]),
          ),
          headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'text/html' },
          redirect: 'error',
        })
        if (!response.ok)
          throw Error(
            response.status === 419
              ? 'Session expired. Sign in again.'
              : 'Preview failed (HTTP ' +
                  response.status +
                  '). Check the field values.',
          )
        const html = await response.text()
        if (version !== this.version) return
        const theme = document.documentElement.dataset.theme || ''
        const page = this.$refs.page as HTMLIFrameElement
        page.srcdoc = ['dark', 'light'].includes(theme)
          ? html.replace(/<html\b/i, '<html data-theme="' + theme + '"')
          : html
        this.status = 'Preview · unsaved'
      } catch (error) {
        if (version === this.version)
          this.status =
            (error as Error).message || 'Preview unavailable. Check field values and access.'
      }
    },
  }
}
