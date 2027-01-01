import type { AlpineComponent } from 'alpinejs'
import type { Asset } from './asset-data.ts'
import { slug } from './text.ts'

/** A dialog that creates something: the handle and route follow the title until
 * they are typed. */
export function naming(): AlpineComponent<{
  title: string
  handle: string
  route: string
}> {
  return {
    title: '',
    handle: '',
    route: '',
    init() {
      const { title = '', handle = '', route = '' } = this.$el.dataset
      Object.assign(this, { title, handle, route })
      const routeOf = (h: string) => (h ? '/' + h + '/{slug}' : '')
      this.$watch('title', (now: string, before: string) => {
        if (!this.handle || this.handle === slug(before, '-'))
          this.handle = slug(now, '-')
      })
      this.$watch('handle', (now: string, before: string) => {
        if (!this.route || this.route === routeOf(before))
          this.route = routeOf(now)
      })
    },
  }
}

interface Redirect {
  id: string
  source: string
  destination: string
  type: string
  match_type: string
  description: string
  enabled: boolean
}
const examples: Record<string, [string, string]> = {
  exact: ['/old-page', '/new-page'],
  wildcard: ['/blog/*', '/articles/$1'],
  regex: ['^/p/(\\d+)$', '/products/$1'],
}
const advice: Record<string, string> = {
  301: 'Browsers and search engines remember it. Use a temporary one while you test.',
  302: 'For a page that will be back, or while you test.',
  307: 'Like 302, and forms that are sent there are sent again.',
  308: 'Like 301, and forms that are sent there are sent again.',
  410: 'Tells search engines to forget the page.',
}

/** The list of redirects and the dialog that edits one. */
export function redirects(): AlpineComponent<{
  q: string
  problem: boolean
  form: Redirect
  example: [string, string]
  advice: string
  read(text?: string): Redirect
  open(text?: string): void
  matches(row: HTMLElement): boolean
}> {
  return {
    q: '',
    // The message from the server is about the form as it was sent.
    problem: true,
    form: {} as Redirect,
    init() {
      this.form = this.read(this.$el.dataset.form)
    },
    get example() {
      return examples[this.form.match_type] ?? examples.exact
    },
    get advice() {
      return advice[this.form.type] ?? ''
    },
    read(text = '{}') {
      const data = JSON.parse(text)
      return {
        id: data.id || '',
        source: data.source || '',
        destination: data.destination || '',
        type: String(data.type || 301),
        match_type: data.match_type || 'exact',
        description: data.description || '',
        enabled: data.enabled !== false,
      }
    },
    open(text) {
      this.form = this.read(text)
      this.problem = false
      ;(this.$refs.dialog as HTMLDialogElement).showModal()
    },
    matches(row) {
      return (row.dataset.search || '')
        .toLowerCase()
        .includes(this.q.trim().toLowerCase())
    },
  }
}

/** The SEO defaults, with a preview of what they look like elsewhere. */
export function seo(
  lookup: (ref: string) => Asset | undefined,
): AlpineComponent<{
  dirty: boolean
  v: Record<string, string>
  title: string
  picture: string
  read(): void
}> {
  return {
    dirty: false,
    v: {},
    init() {
      this.read()
    },
    read() {
      this.v = Object.fromEntries(
        [...new FormData(this.$root as HTMLFormElement)].map(([k, value]) => [
          k,
          String(value).trim(),
        ]),
      )
    },
    get title() {
      const site = this.v.site_name || this.$root.dataset.site || ''
      const template =
        this.v['template[title]'] ||
        '%s ' + (this.v.title_separator || '·') + ' ' + site
      return template.replace('%s', () => 'A page')
    },
    get picture() {
      const image = this.v.og_image || ''
      if (/^(https?:\/)?\//.test(image)) return image
      const { image: stored, imageUrl = '' } = this.$root.dataset
      return lookup(image)?.url || (image && image === stored ? imageUrl : '')
    },
  }
}
