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

/** A searchable list with a dialog that adds to it or edits one of its rows.
 * `read` completes what the server sent, which is nothing for a new one. */
function editableList<T extends object>(read: (data: Partial<T>) => T) {
  return {
    q: '',
    // The message from the server is about the form as it was sent.
    problem: true,
    form: read({}),
    read: (text = '{}') => read(JSON.parse(text)),
    open(
      this: { form: T; problem: boolean; $refs: Record<string, HTMLElement> },
      text = '{}',
    ) {
      this.form = read(JSON.parse(text))
      this.problem = false
      ;(this.$refs.dialog as HTMLDialogElement).showModal()
    },
    matches(this: { q: string }, row: HTMLElement) {
      return (row.dataset.search || '')
        .toLowerCase()
        .includes(this.q.trim().toLowerCase())
    },
    /** Whether the search leaves nothing to show. */
    nothing(this: {
      $root: HTMLElement
      matches(row: HTMLElement): boolean
    }) {
      return ![
        ...this.$root.querySelectorAll<HTMLElement>('tr[data-search]'),
      ].some((row) => this.matches(row))
    },
  }
}
type EditableList<T extends object> = ReturnType<typeof editableList<T>>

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

/** The list of redirects. */
export function redirects(): AlpineComponent<
  EditableList<Redirect> & { example: [string, string]; advice: string }
> {
  return {
    ...editableList<Redirect>((data) => ({
      id: data.id || '',
      source: data.source || '',
      destination: data.destination || '',
      type: String(data.type || 301),
      match_type: data.match_type || 'exact',
      description: data.description || '',
      enabled: data.enabled !== false,
    })),
    init() {
      this.form = this.read(this.$el.dataset.form)
    },
    get example() {
      return examples[this.form.match_type] ?? examples.exact
    },
    get advice() {
      return advice[this.form.type] ?? ''
    },
  }
}

interface Term {
  seo: Record<string, string>
  id: string
  title: string
  slug: string
  description: string
}
/** The terms of a taxonomy. The slug of a new one follows its title. */
export function terms(): AlpineComponent<EditableList<Term>> {
  return {
    ...editableList<Term>((data) => ({
      seo: data.seo || {},
      id: data.id || '',
      title: data.title || '',
      slug: data.slug || '',
      description: data.description || '',
    })),
    init() {
      this.form = this.read(this.$el.dataset.form)
      this.$watch('form.title', (now: string, before: string) => {
        const { form } = this
        if (!form.id && (!form.slug || form.slug === slug(before, '-')))
          form.slug = slug(now, '-')
      })
    },
  }
}

interface User {
  id: string
  name: string
  email: string
  super: boolean
  roles: string[]
}
export function users(): AlpineComponent<EditableList<User>> {
  return {
    ...editableList<User>((data) => ({
      id: data.id || '',
      name: data.name || '',
      email: data.email || '',
      super: !!data.super,
      roles: data.roles || [],
    })),
    init() {
      this.form = this.read(this.$el.dataset.form)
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
  onX: boolean
  picture: string
  read(): void
}> {
  return {
    dirty: false,
    v: {},
    onX: false,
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
      return template.replace('%s', () => this.v['extra[title]'] || 'A page')
    },
    get picture() {
      const xImage = this.onX && this.v['extra[twitter_image]']
      const image = xImage || this.v.og_image || ''
      if (/^(https?:\/)?\//.test(image)) return image
      const data = this.$root.dataset
      const stored = xImage ? data.xImage : data.image
      const imageUrl = (xImage ? data.xImageUrl : data.imageUrl) || ''
      return lookup(image)?.preview || (image && image === stored ? imageUrl : '')
    },
  }
}
