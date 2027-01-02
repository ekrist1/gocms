import { request } from './api.ts'

type Destination = { name: string; href: string; detail: string }

export default function finder() {
  let timer: number | undefined
  let revision = 0
  return {
    q: '',
    notice: '',
    active: 0,
    links: [] as Destination[],
    hits: [] as Destination[],
    recent: [] as Destination[],
    remember(link: Destination) {
      this.recent = [link, ...this.recent.filter(item => item.href !== link.href)].slice(0, 5)
    },
    init() { this.refresh() },
    refresh() {
      this.reset()
      this.links = Array.from(document.querySelectorAll<HTMLAnchorElement>('#navigation a'), a => ({
        name: a.textContent?.trim() ?? '', href: a.href, detail: 'Navigation',
      }))
    },
    get results(): Destination[] {
      const q = this.q.trim().toLowerCase()
      if (!q) return [
        ...this.recent.map(link => ({ ...link, detail: 'Recent' })),
        ...this.links.filter(link => !this.recent.some(item => item.href === link.href)),
      ]
      return [...this.hits, ...this.links.filter(l => l.name.toLowerCase().includes(q))]
    },
    reset() {
      this.q = ''
      this.lookup('')
    },
    lookup(value: string) {
      const id = ++revision
      clearTimeout(timer)
      this.active = 0
      this.hits = []
      this.notice = ''
      if (!value.trim()) return
      this.notice = 'Searching…'
      timer = window.setTimeout(async () => {
        try {
          const site = document.querySelector<HTMLElement>('main .entry-form[data-site]')?.dataset.site ||
            new URLSearchParams(location.search).get('site')
          const query = new URLSearchParams({ q: value })
          if (site) query.set('site', site)
          const hits = await request<Destination[]>('/finder?' + query)
          if (id !== revision) return
          this.hits = Array.isArray(hits) ? hits : []
          this.active = 0
          this.notice = ''
        } catch {
          if (id === revision) this.notice = 'Could not search content. Try again.'
        }
      }, 180)
    },
    move(delta: number) {
      const n = this.results.length
      if (!n) return
      this.active = (this.active + delta + n) % n
      const target = document.querySelectorAll<HTMLAnchorElement>('#cp-search .results a')[this.active]
      if (document.activeElement?.matches('#cp-search .results a')) {
        target?.focus({ preventScroll: true })
      }
      target?.scrollIntoView({ block: 'nearest' })
    },
  }
}
