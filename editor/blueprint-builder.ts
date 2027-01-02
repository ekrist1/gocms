import { afterSave } from './navigation.ts'
import { slug } from './text.ts'
import { html, nothing } from 'lit'
import { customElement, property, state } from 'lit/decorators.js'
import { styleMap } from 'lit/directives/style-map.js'
import { token } from './api.ts'
import { ask } from './dialog.ts'
import { EditorElement, message, openDialog } from './element.ts'
import {
  allTypes,
  pickFieldType,
  type CustomType,
  type TypeSetting,
} from './field-types.ts'
import {
  choices,
  inOrder,
  type FieldConfig,
  type SetConfig,
} from './fields.ts'
import { setIcon } from './icons.ts'
import { setIcons, starterTemplate } from './set-templates.ts'
import { builtinSets } from './sets.ts'

// A field, or the fields of a fieldset. field can also name a fieldset's field.
interface FieldRow {
  handle?: string
  field?: FieldConfig | string
  import?: string
  prefix?: string
}
interface Section {
  /** For a set of blocks or rich text, which is edited like a section. */
  set?: { handle: string; config: SetConfig; within: Record<string, unknown> }
  display?: string
  instructions?: string
  fields: FieldRow[]
}
interface Tab {
  display?: string
  sections: Section[]
  fields?: FieldRow[]
}
interface Data {
  title?: string
  tabs?: Record<string, Tab>
  sections?: Section[]
  fields?: FieldRow[]
  [key: string]: unknown
}
type Kind = 'Blueprint' | 'Fieldset' | 'Set'
const kinds: Record<Kind, { icon: string; query: string; empty: string }> = {
  Blueprint: {
    icon: 'Columns3',
    query: '',
    empty: 'Create a blueprint to define your first form.',
  },
  Fieldset: {
    icon: 'ListTree',
    query: '?kind=fieldset',
    empty: 'Create a fieldset to reuse fields across blueprints.',
  },
  Set: {
    icon: 'Blocks',
    query: '?kind=set',
    empty:
      'Create a set, such as a video or a product, to use in the rich text and blocks of any blueprint.',
  },
}
// The capitals come from the Go struct.
interface Definition {
  ID: number
  Kind: Kind
  Namespace: string
  Handle: string
  Title: string
  Data: Data
}

// Fields that hold other fields, or sets of them.
const hasFields = (type = '') => ['group', 'grid'].includes(type)
const hasSets = (type = '') => ['replicator', 'bard'].includes(type)
// What the rows of these fields store about themselves.
const reserved: Record<string, string[]> = {
  grid: ['id'],
  replicator: ['id', 'type', 'enabled'],
  bard: ['type'],
}
const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

const validHandle = /^[a-zA-Z0-9_-]+$/

const newSection = (): Section => ({ display: 'Content', fields: [] })
const newTab = (display: string): Tab => ({ display, sections: [newSection()] })
const config = (row: FieldRow) =>
  typeof row.field === 'object' ? row.field : undefined
const typed = (e: Event) => (e.target as HTMLInputElement).value

const rules = (field: FieldConfig) =>
  Array.isArray(field.validate) ? field.validate : splitRules(field.validate)
const splitRules = (text = '') => text.split('|').filter(Boolean)

const optionLines = (field: FieldConfig) =>
  choices(field)
    .map(([key, label]) => key + '=' + label)
    .join('\n')
const parseOptions = (text: string) =>
  Object.fromEntries(
    text
      .split('\n')
      .filter(Boolean)
      .map((line) => {
        const [key, ...label] = line.split('=')
        return [key.trim(), label.join('=').trim() || key.trim()]
      }),
  )

/** Every object of sets in a definition, however deep. */
function allSets(value: unknown): Record<string, SetConfig>[] {
  if (!value || typeof value !== 'object') return []
  const { sets } = value as { sets?: unknown }
  return [
    ...(sets && typeof sets === 'object' && !Array.isArray(sets)
      ? [sets as Record<string, SetConfig>]
      : []),
    ...Object.values(value).flatMap(allSets),
  ]
}

/** Lists blueprints, fieldsets or shared sets, and edits their tabs, sections and fields. */
@customElement('cms-blueprint-builder')
export class BlueprintBuilder extends EditorElement {
  @property() heading = ''
  @property() kind: Kind = 'Blueprint'
  @property({ type: Array }) catalog: Definition[] = []
  /** Asset containers that a field can be limited to, as handle and title. */
  @property({ type: Array }) containers: { handle: string; title: string }[] =
    []
  /** Field types from other packages. */
  @property({ type: Array }) types: CustomType[] = []
  /** The sets that a template or a function shows on the page. */
  @property({ type: Array, attribute: 'shown-sets' }) shownSets: string[] = []
  /** Where definitions are saved. */
  @property() action = ''

  @state() private query = ''
  // The definition being edited. Its data is changed in place, then drawn again.
  @state() private item: Definition | null = null
  @state() private tab = 'main'
  // The fields that were opened to edit what is inside them, outermost first.
  @state() private inside: FieldConfig[] = []
  @state() private raw: string | null = null
  @state() private error = ''
  @state() private section: {
    index: number
    draft: Section
    /** For sets only. */
    handle: string
    icon?: string
  } | null = null
  @state() private sectionError = ''
  @state() private field: {
    index: number
    section: Section
    draft: FieldRow
    /** The handle follows the name until it is typed. */
    follows: boolean
  } | null = null
  @state() private fieldError = ''
  // The shared sets being chosen for a field.
  @state() private picking: { query: string; chosen: string[] } | null = null
  // Whether to choose the next field's type after adding this one.
  private another = false
  // Whether to go on to what is inside the field after storing it.
  private goInside = false
  // Whether the handle of a new shared set was typed, instead of following its name.
  private ownHandle = false
  private dragged: { section: Section; index: number } | null = null

  private fieldIcon(row: FieldRow) {
    if (row.import) return 'Link2'
    const type = config(row)?.type ?? ''
    return this.type(type)?.icon || 'FileText'
  }
  private type(handle = 'text') {
    return allTypes(this.types).find((t) => t.handle === handle)
  }
  // Fieldsets and shared sets are one list of fields, without tabs.
  private get flat() {
    return !!this.item && this.item.Kind !== 'Blueprint'
  }
  private get tabs() {
    return this.item?.Data.tabs || {}
  }
  private get sections(): Section[] {
    if (!this.item) return []
    const field = this.inside.at(-1)
    if (field) return hasSets(field.type) ? this.sets(field) : [this.own(field)]
    return this.flat
      ? [this.item.Data as Section]
      : this.tabs[this.tab]?.sections || []
  }
  // A section for the fields of a group or grid, or of a set.
  private own(config: FieldConfig | SetConfig): Section {
    config.fields ??= []
    return { fields: config.fields as FieldRow[] }
  }
  // The sets of a field. Statamic may put them in groups.
  private sets(field: FieldConfig): Section[] {
    const list = (sets: Record<string, unknown>): Section[] =>
      inOrder(sets).flatMap(([handle, config]) => {
        if (config.sets) return list(config.sets)
        if (config.shared) {
          const data = this.shared(handle)?.Data as SetConfig | undefined
          return [
            {
              fields: [],
              display: data?.display || handle,
              instructions: data?.instructions,
              set: { handle, config, within: sets },
            },
          ]
        }
        return [
          {
            ...this.own(config),
            display: config.display || handle,
            instructions: config.instructions,
            set: { handle, config, within: sets },
          },
        ]
      })
    return list((field.sets as Record<string, unknown>) ?? {})
  }
  /** A set in the library. */
  private shared(handle: string) {
    return this.catalog.find((i) => i.Kind === 'Set' && i.Handle === handle)
  }
  // The definitions that use a shared set, apart from the set itself.
  private uses(handle: string) {
    return this.catalog.filter(
      (i) =>
        !(i.Kind === 'Set' && i.Handle === handle) &&
        allSets(i.Data).some((sets) => sets[handle]?.shared),
    )
  }
  private link(item: Definition) {
    const { query } = kinds[item.Kind]
    const edit = encodeURIComponent(item.Namespace + '/' + item.Handle)
    return this.action + (query ? query + '&' : '?') + 'edit=' + edit
  }
  // The handles that the fields here can't have, since rows store them already.
  // A shared set can be in both blocks and rich text.
  private get reserved(): string[] {
    const type =
      this.inside.at(-1)?.type ??
      (this.item?.Kind === 'Set' ? 'replicator' : '')
    return reserved[type] ?? []
  }
  // The handles that a field of a section can't use.
  private taken(section: Section, except?: FieldRow) {
    const type = this.inside.at(-1)?.type
    const lists = type ? [section] : this.groups(this.item!.Data)
    return new Set([
      ...this.reserved,
      ...lists.flatMap((s) =>
        s.fields.filter((f) => f !== except).map((f) => f.handle),
      ),
    ])
  }
  // What the tile of a field says about what is inside it.
  private contents(field: FieldConfig | undefined) {
    if (hasFields(field?.type))
      return plural(
        Array.isArray(field?.fields) ? field.fields.length : 0,
        'field',
      )
    if (!field || !hasSets(field.type)) return ''
    const n = Object.keys((field.sets as object) ?? {}).length
    if (field.type === 'bard') return n ? plural(n, 'set') : 'Add sets'
    return plural(n, 'block')
  }
  override connectedCallback() {
    super.connectedCallback()
    // Other pages link to one blueprint, as namespace/handle.
    const wanted = new URLSearchParams(location.search).get('edit')
    const item = this.catalog.find(
      (i) => i.Kind === this.kind && i.Namespace + '/' + i.Handle === wanted,
    )
    if (item && !this.item) this.open(item)
  }

  private enter(field: FieldConfig) {
    this.inside = [...this.inside, field]
  }
  // Every list of fields in the definition.
  private groups(data: Data): Section[] {
    return this.flat
      ? [data as Section]
      : Object.values(data.tabs || {}).flatMap((t) => t.sections)
  }
  private get fieldsets() {
    return this.catalog.filter(
      (i) => i.Kind === 'Fieldset' && i.Handle !== this.item?.Handle,
    )
  }

  private open(item: Definition) {
    this.item = structuredClone(item)
    this.ownHandle = false
    const data = (this.item.Data ??= {})
    this.inside = []
    this.raw = null
    this.error = ''
    this.dirty = false
    if (this.flat) {
      data.fields ??= []
      return
    }
    if (!data.tabs || !Object.keys(data.tabs).length) {
      data.tabs = {
        main: {
          display: 'Main',
          sections: data.sections || [
            { display: 'Content', fields: data.fields || [] },
          ],
        },
      }
      delete data.sections
      delete data.fields
    }
    for (const t of Object.values(data.tabs)) {
      if (!t.sections) {
        t.sections = [{ fields: t.fields || [] }]
        delete t.fields
      }
      for (const s of t.sections) s.fields ??= []
    }
    this.tab = Object.keys(data.tabs).sort((a, b) =>
      a === 'main' ? -1 : b === 'main' ? 1 : a.localeCompare(b),
    )[0]
  }
  private create() {
    const main = newTab('Main')
    main.sections[0].fields.push(
      {
        handle: 'title',
        field: { display: 'Title', type: 'text', validate: ['required'] },
      },
      { handle: 'content', field: { display: 'Content', type: 'bard' } },
    )
    this.open({
      Kind: this.kind,
      ID: 0,
      Title: '',
      Handle: '',
      Namespace: '',
      Data: this.kind === 'Blueprint' ? { tabs: { main } } : { fields: [] },
    })
  }
  private async close() {
    if (
      this.dirty &&
      !(await ask({
        title: 'Discard changes?',
        description: 'Your edits to this form will be lost.',
        action: 'Discard',
        destructive: true,
      }))
    )
      return
    this.item = null
    this.dirty = false
  }
  private toggleJSON() {
    if (!this.item) return
    if (this.raw === null) {
      this.raw = JSON.stringify(this.item.Data, null, 2)
      return
    }
    try {
      this.open({ ...this.item, Data: JSON.parse(this.raw) })
      this.dirty = true
    } catch (e) {
      this.error = message(e)
    }
  }

  private async editTab(rename = false) {
    const { tabs } = this
    const name = await ask({
      title: rename ? 'Rename tab' : 'Add tab',
      label: 'Tab name',
      value: rename ? tabs[this.tab].display || this.tab : '',
      action: rename ? 'Rename' : 'Add tab',
      validate: (value) => {
        if (!value) return 'Enter a tab name.'
        const taken = Object.entries(tabs).some(
          ([key, t]) =>
            (!rename || key !== this.tab) &&
            (t.display || key).toLowerCase() === value.toLowerCase(),
        )
        return taken || (!rename && slug(value) in tabs)
          ? 'Choose a unique tab name.'
          : ''
      },
    })
    if (!name) return
    if (rename) tabs[this.tab].display = name
    else {
      this.tab = slug(name)
      tabs[this.tab] = newTab(name)
    }
    this.changed()
  }
  private async removeTab() {
    const ok = await ask({
      title: 'Remove this tab?',
      description:
        'All sections and fields on this tab will be removed from the form. Existing entry data will be kept.',
      action: 'Remove tab',
      destructive: true,
    })
    if (!ok) return
    const old = this.tab
    this.tab = Object.keys(this.tabs).find((k) => k !== old)!
    delete this.tabs[old]
    this.changed()
  }

  // What a part of the form is called: a section, or a set of this field.
  private get piece() {
    const type = this.inside.at(-1)?.type
    return type === 'bard' ? 'set' : type ? 'block' : 'section'
  }
  private async editSection(index = -1) {
    const old = this.sections[index] as Section | undefined
    const { set: _, ...shown } = old ?? newSection()
    const draft: Section = structuredClone(shown)
    if (!old && this.inside.length) draft.display = ''
    this.section = {
      index,
      draft,
      handle: old?.set?.handle ?? '',
      icon: old?.set?.config.icon,
    }
    this.sectionError = ''
    await openDialog(this, '.section-editor')
  }
  private applySection(event: Event) {
    event.preventDefault()
    if (!this.section) return
    const { index, draft } = this.section
    const field = this.inside.at(-1)
    if (field) {
      const error = this.applySet(field, this.section)
      if (error) {
        this.sectionError = error
        return
      }
    } else if (index < 0) this.sections.push(draft)
    else this.sections[index] = draft
    this.changed()
    this.closeDialogs()
    if (index < 0 && field) void this.showLast()
  }
  // A new set goes last, which can be far down the page.
  private async showLast() {
    await this.updateComplete
    const cards = this.renderRoot.querySelectorAll('.builder-section')
    cards[cards.length - 1]?.scrollIntoView?.({ block: 'center' })
  }

  // Stores a set under its handle. Returns what is wrong, if anything.
  private applySet(
    field: FieldConfig,
    { index, draft, handle: typedHandle, icon }: NonNullable<
      typeof this.section
    >,
  ) {
    const old = this.sections[index]?.set
    const handle = typedHandle.trim() || slug(draft.display ?? '')
    if (!validHandle.test(handle))
      return 'Use letters, digits, underscores or hyphens for the handle.'
    const taken = this.sections.some(
      (s, i) => i !== index && s.set?.handle === handle,
    )
    if (taken) return 'This handle is already in use.'
    const config: SetConfig = old?.config ?? { fields: [] }
    config.display = draft.display || handle
    if (draft.instructions) config.instructions = draft.instructions
    else delete config.instructions
    if (icon) config.icon = icon
    const sets = old?.within ?? ((field.sets ??= {}) as Record<string, unknown>)
    if (old && old.handle !== handle) delete sets[old.handle]
    if (!old) this.putLast(sets, config)
    sets[handle] = config
    return ''
  }

  // A new set goes last, also when the others have an order.
  private putLast(sets: Record<string, unknown>, config: SetConfig) {
    const last = Math.max(0, ...inOrder(sets).map(([, set]) => set.order ?? 0))
    if (last) config.order = last + 1
  }

  private async pickShared() {
    this.picking = { query: '', chosen: [] }
    await openDialog(this, '.shared-picker')
  }
  private applyShared(event: Event) {
    event.preventDefault()
    const field = this.inside.at(-1)
    if (!field || !this.picking) return
    const sets = (field.sets ??= {}) as Record<string, unknown>
    for (const handle of this.picking.chosen) {
      const reference: SetConfig = { shared: true }
      this.putLast(sets, reference)
      sets[handle] = reference
    }
    if (this.picking.chosen.length) {
      this.changed()
      void this.showLast()
    }
    this.closeDialogs()
  }
  // Moves a field's own set to the library and uses it from there.
  private async share({ handle, config, within }: NonNullable<Section['set']>) {
    const name = config.display || handle
    const exists = !!this.shared(handle)
    const ok = await ask(
      exists
        ? {
            title: `Use the shared “${name}”?`,
            description:
              'The library has a set with this handle. This field will use that one, with its fields, instead of its own. Existing entry data will be kept.',
            action: 'Use shared set',
          }
        : {
            title: `Share “${name}”?`,
            description:
              'It moves to Sets, where any blueprint can use it. Later changes there apply everywhere.',
            action: 'Share set',
          },
    )
    if (!ok) return
    this.error = ''
    try {
      if (!exists) {
        const { order: _, ...data } = structuredClone(config)
        await this.store('Set', 0, handle, '', data)
        const set = { Kind: 'Set', ID: -1, Namespace: '', Handle: handle } as const
        this.catalog = [
          ...this.catalog,
          { ...set, Title: name, Data: data as Data },
        ]
      }
      const reference: SetConfig = { shared: true }
      if (config.order !== undefined) reference.order = config.order
      within[handle] = reference
      this.changed()
    } catch (e) {
      this.error = message(e)
      scrollTo?.({ top: 0 })
    }
  }
  private async store(
    kind: Kind,
    id: number,
    handle: string,
    namespace: string,
    data: object,
  ) {
    const response = await fetch(this.action, {
      method: 'POST',
      body: new URLSearchParams({
        _token: token(),
        kind,
        id: String(id),
        handle,
        namespace,
        data_json: JSON.stringify(data),
      }),
    })
    if (!response.ok || response.url.endsWith('/login'))
      throw Error(
        'Could not save. Check your access, handles and fieldset imports.',
      )
    if (response.redirected) {
      const page = new DOMParser().parseFromString(await response.text(), 'text/html')
      const error = page.querySelector('.cp-page > .notice.failure')
      if (error) throw Error(error.textContent?.trim())
    }
  }
  private async deleteShared(item: Definition) {
    const ok = await ask({
      title: `Delete “${item.Title}”?`,
      description: 'Existing entry data will be kept.',
      action: 'Delete set',
      destructive: true,
    })
    if (!ok) return
    this.dirty = false
    const form = document.createElement('form')
    form.method = 'post'
    form.action = `${this.action}/sets/${item.Handle}/delete`
    const field = document.createElement('input')
    field.type = 'hidden'
    field.name = '_token'
    field.value = token()
    form.append(field)
    document.body.append(form)
    form.submit()
  }

  private async editField(
    section: Section,
    index = -1,
    draft: FieldRow = structuredClone(section.fields[index]),
    follows = false,
  ) {
    this.field = { index, section, draft, follows }
    this.goInside = false
    this.fieldError = ''
    await openDialog(this, '.field-editor')
  }
  // A new field starts with a name and handle from its type, so that it can be
  // added as it is. The name is selected, so typing replaces it.
  private async addField(section: Section) {
    const type = await pickFieldType(allTypes(this.types))
    if (!type) return
    const name = this.freeName(section, this.type(type)?.label ?? type)
    await this.editField(
      section,
      -1,
      { handle: slug(name), field: { type, display: name, width: 100 } },
      true,
    )
    this.find<HTMLInputElement>('.field-editor [name=display]').select()
  }
  private freeName(section: Section, label: string, except?: FieldRow) {
    const taken = this.taken(section, except)
    let name = label
    for (let n = 2; taken.has(slug(name)); n++) name = label + ' ' + n
    return name
  }
  private async changeType() {
    const { draft, follows, section, index } = this.field!
    const field = config(draft)!
    const before = this.type(field.type)?.label
    const type = await pickFieldType(allTypes(this.types), field.type ?? 'text')
    if (!type) return
    field.type = type
    // A name that only says the old type follows too.
    if (follows && before && field.display?.replace(/ \d+$/, '') === before) {
      field.display = this.freeName(
        section,
        this.type(type)?.label ?? type,
        section.fields[index],
      )
      draft.handle = slug(field.display)
    }
    this.requestUpdate()
  }
  private applyField(event: Event) {
    event.preventDefault()
    if (!this.item || !this.field) return
    const { index, section, draft } = this.field
    if (!draft.import) {
      const handle =
        draft.handle?.trim() || slug(config(draft)?.display || '')
      if (!validHandle.test(handle)) {
        this.fieldError =
          'Use letters, digits, underscores or hyphens for the handle.'
        return
      }
      if (this.taken(section, section.fields[index]).has(handle)) {
        this.fieldError = this.reserved.includes(handle)
          ? `“${handle}” is used by the ${this.item.Kind === 'Set' && !this.inside.length ? 'set' : 'field'} itself. Choose another handle.`
          : 'This handle is already in use.'
        return
      }
      draft.handle = handle
    }
    const same =
      JSON.stringify(section.fields[index]) === JSON.stringify(draft)
    if (index < 0) section.fields.push(draft)
    else section.fields[index] = draft
    // Opening what is inside a field isn't a change.
    if (!same) this.changed()
    this.closeDialogs()
    const stored = config(draft)
    if (this.goInside && stored) this.enter(stored)
    else if (this.another) void this.addField(section)
    else if (index < 0) {
      // These do nothing until something is added inside them.
      const field = config(draft)
      if (field && (hasFields(field.type) || field.type === 'replicator'))
        if (!this.contents(field).match(/^[1-9]/)) this.enter(field)
    }
  }
  private duplicate(section: Section, index: number) {
    const copy = structuredClone(section.fields[index])
    const field = config(copy)
    if (field) field.display = (field.display || copy.handle) + ' copy'
    copy.handle += '_copy'
    void this.editField(section, -1, copy)
  }
  private closeDialogs = () =>
    this.renderRoot
      .querySelectorAll<HTMLDialogElement>('dialog[open]')
      .forEach((d) => d.close())

  private move(list: unknown[], from: number, to: number) {
    if (to < 0 || to >= list.length || from === to) return
    list.splice(to, 0, ...list.splice(from, 1))
    this.changed()
  }
  // Keeps the focus on the field that moves, so the keys can be pressed again.
  private async moveByKey(event: KeyboardEvent, section: Section, i: number) {
    const to = { ArrowUp: i - 1, ArrowDown: i + 1 }[event.key]
    if (to === undefined) return
    event.preventDefault()
    const grid = (event.currentTarget as Element).closest('.field-grid')
    this.move(section.fields, i, to)
    await this.updateComplete
    grid?.querySelectorAll<HTMLElement>('.grip')[to]?.focus()
  }
  private async removeFrom(list: unknown[], index: number, type: string) {
    const ok = await ask({
      title: 'Remove this ' + type + '?',
      description: 'Existing entry data will be kept.',
      action: 'Remove ' + type,
      destructive: true,
    })
    if (!ok) return
    list.splice(index, 1)
    this.changed()
  }

  private async removeSet(set: NonNullable<Section['set']>) {
    const ok = await ask({
      title: `Remove this ${this.piece}?`,
      description: 'Existing entry data will be kept.',
      action: 'Remove ' + this.piece,
      destructive: true,
    })
    if (!ok) return
    delete set.within[set.handle]
    // The built-in set with this name would take its place.
    const field = this.inside.at(-1)
    if (field?.type === 'bard' && set.handle in builtinSets)
      this.offer(field, set.handle, false)
    this.changed()
  }
  // Moves a set among those in the same group.
  private moveSet(set: NonNullable<Section['set']>, by: number) {
    const list = inOrder(set.within)
    const from = list.findIndex(([handle]) => handle === set.handle)
    const to = from + by
    if (to < 0 || to >= list.length) return
    list.splice(to, 0, ...list.splice(from, 1))
    list.forEach(([, config], i) => (config.order = i + 1))
    this.changed()
  }
  // The built-in sets that a rich text field offers. Without a list, all of them.
  private offered(field: FieldConfig): string[] {
    return Array.isArray(field.builtin_sets)
      ? field.builtin_sets
      : Object.keys(builtinSets)
  }
  private offer(field: FieldConfig, handle: string, on: boolean) {
    const chosen = this.offered(field).filter((h) => h !== handle)
    if (on) chosen.push(handle)
    if (Object.keys(builtinSets).every((h) => chosen.includes(h)))
      delete field.builtin_sets
    else field.builtin_sets = chosen
    this.changed()
  }

  private async save(event: Event) {
    event.preventDefault()
    if (!this.item || this.inert) return
    this.inert = true
    this.error = ''
    try {
      const data: Data =
        this.raw === null ? this.item.Data : JSON.parse(this.raw)
      const groups = this.groups(data)
      if (!groups.length) throw Error('Add a section before saving.')
      const seen = new Set<string>()
      for (const group of groups)
        for (const { import: fieldset, handle = '' } of group.fields) {
          if (fieldset) continue
          if (!validHandle.test(handle) || seen.has(handle))
            throw Error(
              'Each field needs a unique handle using letters, digits, underscores or hyphens.',
            )
          seen.add(handle)
        }
      const { Kind, ID, Handle, Namespace } = this.item
      const taken = this.catalog.some(
        (i) =>
          i.ID &&
          i.Kind === Kind &&
          i.Namespace === Namespace.trim() &&
          i.Handle === Handle.trim(),
      )
      // Saving would leave this page, and lose the form.
      if (!ID && taken)
        throw Error(
          `A ${Kind.toLowerCase()} with the handle “${Handle}” already exists.`,
        )
      await this.store(Kind, ID, Handle, Namespace, data)
      this.dirty = false
      if (this.isConnected) afterSave(this.action + kinds[Kind].query, 'Changes saved.')
    } catch (e) {
      this.error = message(e)
    } finally {
      this.inert = false
    }
  }

  protected override render() {
    return this.item ? this.editor(this.item) : this.list()
  }

  private list() {
    const query = this.query.trim().toLowerCase()
    const groups = new Map<string, (Definition & { owner: string })[]>()
    for (const row of this.catalog) {
      const words = [row.Title, row.Namespace, row.Handle].join(' ')
      if (row.Kind !== this.kind || !words.toLowerCase().includes(query))
        continue
      const [type, ...rest] = row.Namespace.split('.')
      const name = type || (row.Kind === 'Set' ? 'Shared sets' : 'Fieldsets')
      if (!groups.has(name)) groups.set(name, [])
      groups.get(name)!.push({ ...row, owner: rest.join('.') || row.Handle })
    }
    const set = this.kind !== 'Blueprint'
    const owner = (group: string) =>
      set
        ? 'Handle'
        : ({
            collections: 'Collection',
            taxonomies: 'Taxonomy',
            globals: 'Global set',
          }[group] ??
          'Owner')
    return html`<div class="page-heading">
        <h1>
          <cms-icon name=${kinds[this.kind].icon}></cms-icon
          >${this.heading}
        </h1>
        <button type="button" class="primary" @click=${() => this.create()}>
          <cms-icon name="Plus"></cms-icon
          ><span>Create ${this.kind.toLowerCase()}</span>
        </button>
      </div>
      <div class="filter-bar">
        <label class="search-box"
          ><cms-icon name="Search"></cms-icon
          ><input
            type="search"
            placeholder="Search by name or handle"
            aria-label="Search by name or handle"
            .value=${this.query}
            @input=${(e: Event) => (this.query = typed(e))}
        /></label>
      </div>
      ${[...groups].map(
        ([name, rows]) =>
          html`<section class="catalog-group">
            <h2>${name}</h2>
            <div class="list-shell">
              <div class="catalog-head">
                <span>${this.kind}</span><span>${owner(name)}</span>
              </div>
              <div class="catalog-body">
                ${rows.map(
                  (row) =>
                    html`<button
                      type="button"
                      class="catalog-row"
                      @click=${() => this.open(row)}
                    >
                      <cms-icon
                        name=${row.Kind === 'Set'
                          ? setIcon(row.Data?.icon as string, builtinSets[row.Handle]?.icon)
                          : set
                            ? 'ListTree'
                            : 'PanelsTopLeft'}
                      ></cms-icon>
                      <span class="dot ${row.ID ? '' : 'built-in'}"></span>
                      <span>${row.Title}</span>
                      ${row.ID
                        ? nothing
                        : html`<small class="hint">Built-in</small>`}
                      ${row.Kind === 'Set'
                        ? html`<small class="hint"
                            >${this.usedIn(this.uses(row.Handle).length)}</small
                          >`
                        : nothing}
                      <code>${row.owner}</code
                      ><cms-icon name="ChevronRight"></cms-icon>
                    </button>`,
                )}
              </div>
            </div>
          </section>`,
      )}
      ${groups.size
        ? nothing
        : html`<div class="empty-list list-shell">
            <p>
              ${this.query
                ? 'No matches. Try a different search.'
                : kinds[this.kind].empty}
            </p>
          </div>`}`
  }

  private usedIn(n: number) {
    return n ? 'Used in ' + plural(n, 'place') : 'Not used yet'
  }

  private editor(item: Definition) {
    const raw = this.raw !== null
    return html`<div class="page-heading">
        <button
          type="button"
          class="icon-action"
          aria-label="Back to list"
          @click=${() => this.close()}
        >
          <cms-icon name="ArrowLeft"></cms-icon>
        </button>
        <h1>
          <cms-icon name=${kinds[item.Kind].icon}></cms-icon
          ><span
            >${item.Title ? 'Edit' : 'Create'} ${item.Kind.toLowerCase()}</span
          >
        </h1>
        <button
          type="button"
          class="secondary"
          @click=${() => this.toggleJSON()}
        >
          <cms-icon name="CodeXml"></cms-icon
          ><span>${raw ? 'Visual editor' : 'JSON'}</span>
        </button>
        ${item.Kind === 'Set' && item.ID && !this.uses(item.Handle).length
          ? html`<button
              type="button"
              class="secondary"
              @click=${() => this.deleteShared(item)}
            >
              <cms-icon name="Trash2"></cms-icon><span>Delete set</span>
            </button>`
          : nothing}
        <button class="primary" data-cp-save form="definition" type="submit">
          Save changes
        </button>
      </div>
      ${this.error
        ? html`<p class="notice failure" role="alert">${this.error}</p>`
        : nothing}
      ${this.settings(item, raw)}
      ${raw
        ? html`<textarea
            class="control font-mono"
            aria-label="Definition JSON"
            rows="24"
            .value=${this.raw ?? ''}
            @input=${(e: Event) => {
              this.raw = typed(e)
              this.dirty = true
            }}
          ></textarea>`
        : this.fields()}
      <dialog
        class="cp-modal section-editor"
        aria-label="Section settings"
        @close=${() => (this.section = null)}
      >
        ${this.section ? this.sectionForm(this.section) : nothing}
      </dialog>
      <dialog
        class="cp-modal shared-picker"
        aria-label="Use shared sets"
        @close=${() => (this.picking = null)}
      >
        ${this.picking ? this.sharedForm(this.picking) : nothing}
      </dialog>
      <dialog
        class="cp-modal field-modal field-editor"
        aria-label="Field settings"
        @close=${() => (this.field = null)}
      >
        ${this.field ? this.fieldForm(this.field) : nothing}
      </dialog>`
  }

  private settings(item: Definition, raw: boolean) {
    const set = item.Kind === 'Set'
    return html`<form
      id="definition"
      class="setting-group"
      @submit=${this.save}
      @input=${() => this.changed()}
    >
      <h2>Settings</h2>
      <label class="setting"
        ><span
          >${set ? 'Name' : 'Title'}<small
            >${set
              ? 'Editors see it in the / menu.'
              : 'Use a singular name like Article or Product.'}</small
          ></span
        ><input
          class="control"
          name="title"
          placeholder=${item.Title || (set ? 'Video' : 'Article')}
          ?readonly=${raw}
          ?required=${set}
          .value=${String(item.Data[set ? 'display' : 'title'] ?? '')}
          @input=${(e: Event) => {
            item.Data[set ? 'display' : 'title'] = typed(e)
            if (set && !item.ID && !this.ownHandle) item.Handle = slug(typed(e))
          }}
      /></label>
      <label class="setting"
        ><span>Handle<small>Used in templates and API requests.</small></span
        ><input
          class="control font-mono"
          required
          pattern="[a-zA-Z0-9_\\-]+"
          name="handle"
          placeholder="article"
          ?readonly=${!!item.ID}
          .value=${item.Handle}
          @input=${(e: Event) => {
            item.Handle = typed(e)
            this.ownHandle = !!item.Handle
          }}
      /></label>
      ${this.flat
        ? nothing
        : html`<label class="setting"
            ><span
              >Namespace<small
                >Choose the content this blueprint belongs to.</small
              ></span
            ><input
              class="control font-mono"
              required
              list="namespaces"
              name="namespace"
              placeholder="collections.blog"
              ?readonly=${!!item.ID}
              .value=${item.Namespace}
              @input=${(e: Event) => (item.Namespace = typed(e))}
          /></label>`}
      ${set && !raw ? this.setSettings(item) : nothing}
    </form>`
  }

  private setSettings(item: Definition) {
    const data = item.Data as SetConfig
    const uses = item.ID ? this.uses(item.Handle) : []
    return html`<label class="setting"
        ><span>Description<small>Shown below the name in the menu.</small></span
        ><input
          class="control"
          placeholder="A video with a caption"
          .value=${data.instructions ?? ''}
          @input=${(e: Event) => (data.instructions = typed(e) || undefined)}
      /></label>
      <div class="setting">
        <span>Icon</span>${this.icons(
          setIcon(data.icon, builtinSets[item.Handle]?.icon),
          (name) => {
            data.icon = name
            this.changed()
          },
        )}
      </div>
      ${item.ID
        ? html`<div class="setting">
            <span
              >Used in<small
                >${uses.length
                  ? 'Your changes apply in all of these.'
                  : 'Choose it on a rich text or blocks field in a blueprint.'}</small
              ></span
            >
            <div class="set-uses">
              ${uses.length
                ? uses.map((u) => html`<a href=${this.link(u)}>${u.Title}</a>`)
                : 'Nothing yet'}
            </div>
          </div>`
        : nothing}`
  }

  private icons(shown: string, choose: (name: string) => void) {
    return html`<div class="icon-choices" role="group" aria-label="Icon">
      ${setIcons.map(
        (name) =>
          html`<button
            type="button"
            title=${name.replace(/(?!^)([A-Z])/g, ' $1')}
            aria-pressed=${name === shown}
            @click=${() => choose(name)}
          >
            <cms-icon name=${name}></cms-icon>
          </button>`,
      )}
    </div>`
  }

  private sharedForm({ query, chosen }: NonNullable<typeof this.picking>) {
    const here = new Set(this.sections.map((s) => s.set?.handle))
    const words = query.trim().toLowerCase()
    const list = this.catalog.filter(
      (i) =>
        i.Kind === 'Set' &&
        !(this.item?.Kind === 'Set' && this.item.Handle === i.Handle) &&
        [i.Title, i.Handle, i.Data.instructions]
          .join(' ')
          .toLowerCase()
          .includes(words),
    )
    return html`<form @submit=${this.applyShared}>
      <header>
        <cms-icon name="Blocks"></cms-icon>
        <h2>Use shared sets</h2>
      </header>
      <div class="modal-body">
        <label class="search-box"
          ><cms-icon name="Search"></cms-icon
          ><input
            type="search"
            autofocus
            placeholder="Search sets"
            aria-label="Search sets"
            .value=${query}
            @input=${(e: Event) => (this.picking = { query: typed(e), chosen })}
        /></label>
        <div class="shared-list">
          ${list.map((i) => {
            const used = here.has(i.Handle)
            const help = used
              ? this.inside.at(-1)?.sets?.[i.Handle as never]
                ? 'Already in this field'
                : 'Already in a group of this field'
              : i.Data.instructions
            return html`<label
              ><input
                type="checkbox"
                value=${i.Handle}
                ?disabled=${used}
                .checked=${used || chosen.includes(i.Handle)}
                @change=${(e: Event) => {
                  const on = (e.target as HTMLInputElement).checked
                  const others = chosen.filter((h) => h !== i.Handle)
                  this.picking = {
                    query,
                    chosen: on ? [...others, i.Handle] : others,
                  }
                }}
              /><cms-icon
                name=${setIcon(i.Data.icon as string, builtinSets[i.Handle]?.icon)}
              ></cms-icon
              ><span
                >${i.Title}${help ? html`<small>${help}</small>` : nothing}</span
              ></label
            >`
          })}
          ${list.length ? nothing : html`<p class="hint">No set matches.</p>`}
        </div>
      </div>
      <footer>
        <button class="secondary" type="button" @click=${this.closeDialogs}>
          Cancel</button
        ><button class="primary" ?disabled=${!chosen.length}>
          ${chosen.length > 1 ? `Add ${chosen.length} sets` : 'Add set'}
        </button>
      </footer>
    </form>`
  }

  // Shows which field is open, with a way back to each level above it.
  private trail() {
    const { inside } = this
    const top = this.flat
      ? this.item!.Title || this.item!.Kind
      : this.tabs[this.tab]?.display || this.tab
    return html`<nav class="builder-trail" aria-label="Open field">
      ${[top, ...inside.map((f) => f.display || f.type || '')].map((name, i) =>
        i === inside.length
          ? html`<span aria-current="true">${name}</span>`
          : html`<button
                type="button"
                @click=${() => (this.inside = inside.slice(0, i))}
              >
                ${name}</button
              ><cms-icon name="ChevronRight"></cms-icon>`,
      )}
    </nav>`
  }

  private fields() {
    const keys = Object.keys(this.tabs)
    const field = this.inside.at(-1)
    const sets = hasSets(field?.type)
    return html`${field
      ? html`${this.trail()}${sets
          ? html`<p class="hint builder-note">
              ${field.type === 'bard'
                ? 'Sets are blocks with their own fields, which editors add to the text with /.'
                : 'Editors add these blocks in any order.'}
            </p>
            ${field.type === 'bard' ? this.builtins(field) : nothing}
            ${this.sections.length > 1 ? this.addButtons('add-first') : nothing}`
          : nothing}`
      : this.flat
      ? nothing
      : html`<div class="builder-tabs">
          ${keys.map(
            (key) =>
              html`<button
                type="button"
                class=${key === this.tab ? 'active' : ''}
                @click=${() => (this.tab = key)}
              >
                ${this.tabs[key].display || key}
              </button>`,
          )}
          <button
            type="button"
            class="icon-action"
            aria-label="Rename tab"
            title="Rename tab"
            @click=${() => this.editTab(true)}
          >
            <cms-icon name="Pencil"></cms-icon>
          </button>
          ${keys.length > 1
            ? html`<button
                type="button"
                class="icon-action destructive"
                aria-label="Remove tab"
                title="Remove tab"
                @click=${() => this.removeTab()}
              >
                <cms-icon name="Trash2"></cms-icon>
              </button>`
            : nothing}
          <button
            type="button"
            class="icon-action add-tab"
            aria-label="Add tab"
            title="Add tab"
            @click=${() => this.editTab()}
          >
            <cms-icon name="Plus"></cms-icon>
          </button>
        </div>`}
    ${this.sections.map((s, n) => this.sectionCard(s, n))}
    ${(field ? !sets : this.flat)
      ? nothing
      : this.addButtons()}
    ${this.item?.Kind === 'Set' && !field && this.item.ID
      ? this.starter(this.item.Handle, this.item.Data as SetConfig)
      : nothing}`
  }

  private addButtons(where = '') {
    const library = this.catalog.some(
      (i) => i.Kind === 'Set' && !(this.item?.Kind === 'Set' && i.Handle === this.item.Handle),
    )
    return html`<div class="add-buttons ${where}">
      <button
        type="button"
        class="secondary add-section"
        @click=${() => this.editSection()}
      >
        <cms-icon name="Plus"></cms-icon>Add ${this.piece}
      </button>
      ${this.inside.length && library
        ? html`<button
            type="button"
            class="secondary use-shared"
            @click=${() => this.pickShared()}
          >
            <cms-icon name="Blocks"></cms-icon>Use shared sets
          </button>`
        : nothing}
    </div>`
  }

  private builtins(field: FieldConfig) {
    const own = new Set(this.sections.map((s) => s.set?.handle))
    const rest = Object.entries(builtinSets).filter(([h]) => !own.has(h))
    if (!rest.length) return nothing
    const offered = this.offered(field)
    return html`<fieldset class="builtin-sets">
      <legend>Built-in sets</legend>
      <div>
        ${rest.map(
          ([handle, set]) =>
            html`<label title=${set.instructions ?? ''}
              ><input
                type="checkbox"
                value=${handle}
                .checked=${offered.includes(handle)}
                @change=${(e: Event) =>
                  this.offer(
                    field,
                    handle,
                    (e.target as HTMLInputElement).checked,
                  )}
              /><cms-icon name=${setIcon(set.icon)}></cms-icon>${set.display}</label
            >`,
        )}
      </div>
      <p class="hint">
        Sets you turn off leave the menu. Text that already has them keeps them.
      </p>
    </fieldset>`
  }

  // How to show a set on the page, for one that nothing shows yet.
  private starter(handle: string, config: SetConfig) {
    if (handle in builtinSets || this.shownSets.includes(handle)) return nothing
    const code = starterTemplate(handle, config)
    return html`<details class="set-starter">
      <summary>
        <cms-icon name="TriangleAlert"></cms-icon>No template yet. Show how to add
        one
      </summary>
      <p>
        Save this as <code>resources/views/sets/${handle}.html</code> and change
        it as you like. Until then, rich text lists the set’s names and values.
      </p>
      <textarea
        class="control font-mono"
        readonly
        rows=${Math.min(14, code.split('\n').length)}
        aria-label="Template for ${config.display || handle}"
        .value=${code}
        @focus=${(e: Event) => (e.target as HTMLTextAreaElement).select()}
      ></textarea>
    </details>`
  }

  private sharedFields(library?: Definition) {
    if (!library)
      return html`<p class="hint">
        This shared set no longer exists, so editors can’t add it. Remove it
        here, or create a set with this handle again.
      </p>`
    const names = ((library.Data.fields ?? []) as FieldRow[]).map(
      (f) => f.import || config(f)?.display || f.handle,
    )
    return html`<p class="hint shared-fields">
      ${names.join(', ') || 'No fields yet'}
    </p>`
  }

  private sectionCard(s: Section, n: number) {
    const { sections, fieldsets } = this
    const action = (
      title: string,
      icon: string,
      run: () => unknown,
      kind = '',
    ) =>
      html`<button
        type="button"
        class="icon-action ${kind}"
        title=${title}
        @click=${run}
      >
        <cms-icon name=${icon}></cms-icon>
      </button>`
    const { piece: part } = this
    const plain = !s.set && (this.flat || this.inside.length > 0)
    const shared = !!s.set?.config.shared
    const library = shared ? this.shared(s.set!.handle) : undefined
    const look = (library?.Data ?? s.set?.config) as SetConfig | undefined
    return html`<section class="builder-section">
      <header>
        <h2>
          ${s.set
            ? html`<cms-icon
                name=${setIcon(look?.icon, builtinSets[s.set.handle]?.icon)}
              ></cms-icon>`
            : nothing}${plain ? 'Fields' : s.display || 'Section'}${s.set
            ? html` <code>${s.set.handle}</code>${shared
                  ? html` <span class="shared-mark">Shared</span>`
                  : nothing}`
            : nothing}
        </h2>
        ${plain
          ? nothing
          : html`<div class="row-actions">
              ${n > 0 && sections[n - 1].set?.within === s.set?.within
                ? action(`Move ${part} up`, 'ArrowUp', () =>
                    s.set
                      ? this.moveSet(s.set, -1)
                      : this.move(sections, n, n - 1),
                  )
                : nothing}
              ${n + 1 < sections.length &&
              sections[n + 1].set?.within === s.set?.within
                ? action(`Move ${part} down`, 'ArrowDown', () =>
                    s.set
                      ? this.moveSet(s.set, 1)
                      : this.move(sections, n, n + 1),
                  )
                : nothing}
              ${shared
                ? library
                  ? html`<a
                      class="icon-action"
                      title="Edit shared set"
                      href=${this.link(library)}
                      ><cms-icon name="Pencil"></cms-icon
                    ></a>`
                  : nothing
                : action('Edit ' + part, 'Pencil', () => this.editSection(n))}
              ${sections.length > 1 || s.set
                ? action(
                    'Remove ' + part,
                    'Trash2',
                    () =>
                      s.set
                        ? this.removeSet(s.set)
                        : this.removeFrom(sections, n, 'section'),
                    'destructive',
                  )
                : nothing}
            </div>`}
      </header>
      ${s.instructions ? html`<p class="hint">${s.instructions}</p>` : nothing}
      ${shared ? this.sharedFields(library) : html`<div class="field-grid">
        ${s.fields.map((f, i) => this.fieldTile(s, f, i))}
      </div>
      <div class="builder-tools">
        <button type="button" @click=${() => this.addField(s)}>
          <cms-icon name="Plus"></cms-icon>Add field
        </button>
        ${fieldsets.length && this.item?.Kind !== 'Fieldset'
          ? html`<button
              type="button"
              @click=${() =>
                this.editField(s, -1, { import: fieldsets[0].Handle })}
            >
              <cms-icon name="Link2"></cms-icon>Link fieldset
            </button>`
          : nothing}
        ${s.set
          ? html`<button type="button" @click=${() => this.share(s.set!)}>
              <cms-icon name="Blocks"></cms-icon>Share ${part}
            </button>`
          : nothing}
      </div>`}
      ${s.set && this.inside.at(-1)?.type === 'bard' && (library || !shared)
        ? this.starter(s.set.handle, look!)
        : nothing}
    </section>`
  }

  private fieldTile(s: Section, f: FieldRow, i: number) {
    const field = config(f)
    const width = (field?.width || 100) + '%'
    const contents = this.contents(field)
    return html`<div
      class="field-tile"
      style=${styleMap({ width })}
      @dragover=${(e: DragEvent) => e.preventDefault()}
      @drop=${(e: DragEvent) => {
        e.preventDefault()
        if (this.dragged?.section.fields === s.fields)
          this.move(s.fields, this.dragged.index, i)
        this.dragged = null
      }}
    >
      <div class="tile-body">
        <button
          type="button"
          class="grip"
          draggable="true"
          title="Drag to reorder or use the up and down arrow keys"
          @dragstart=${(e: DragEvent) => {
            this.dragged = { section: s, index: i }
            e.dataTransfer?.setData('text/plain', String(i))
          }}
          @dragend=${() => (this.dragged = null)}
          @keydown=${(e: KeyboardEvent) => this.moveByKey(e, s, i)}
        >
          <cms-icon name="GripVertical"></cms-icon>
        </button>
        <button
          type="button"
          class="field-title"
          title=${f.handle || f.import || ''}
          @click=${() => this.editField(s, i)}
        >
          <cms-icon name=${this.fieldIcon(f)}></cms-icon>
          <span>${f.import || config(f)?.display || f.handle}</span>
          ${f.import ? html`<small>Fieldset</small>` : nothing}
        </button>
        ${contents && field
          ? html`<button
              type="button"
              class="inside-pill"
              title=${hasSets(field.type) ? 'Edit its sets' : 'Edit its fields'}
              @click=${() => this.enter(field)}
            >
              ${contents}<cms-icon name="ChevronRight"></cms-icon>
            </button>`
          : nothing}
        ${f.import
          ? nothing
          : html`<button
                type="button"
                class="width-pill"
                @click=${() => this.editField(s, i)}
              >
                ${width}</button
              ><button
                type="button"
                class="icon-action"
                title="Duplicate field"
                @click=${() => this.duplicate(s, i)}
              >
                <cms-icon name="Copy"></cms-icon>
              </button>`}
        <button
          type="button"
          class="icon-action destructive"
          title="Remove field"
          @click=${() => this.removeFrom(s.fields, i, 'field')}
        >
          <cms-icon name="Trash2"></cms-icon>
        </button>
      </div>
    </div>`
  }

  private sectionForm({
    index,
    draft,
    handle,
    icon,
  }: NonNullable<typeof this.section>) {
    const { piece: part } = this
    const shown = setIcon(icon, builtinSets[handle]?.icon)
    const isSet = part !== 'section'
    const old = this.sections[index]?.set?.handle
    return html`<form @submit=${this.applySection}>
      <header>
        <cms-icon name="PanelsTopLeft"></cms-icon>
        <h2>${index < 0 ? 'Add' : 'Edit'} ${part}</h2>
      </header>
      <div class="modal-body">
        <label
          >${isSet ? 'Name' : 'Section name'}<input
            autofocus
            name="display"
            class="control"
            ?required=${isSet}
            .value=${draft.display ?? ''}
            @input=${(e: Event) => {
              draft.display = typed(e)
              this.requestUpdate()
            }}
        /></label>
        ${isSet
          ? html`<label
              >Handle<input
                name="handle"
                class="control font-mono"
                placeholder=${slug(draft.display ?? '')}
                .value=${handle}
                @input=${(e: Event) => {
                  this.section!.handle = typed(e)
                  this.requestUpdate()
                }}
              />${old && handle.trim() !== old
                ? html`<small class="warn"
                    >Content stored as “${old}” won’t show in the form.</small
                  >`
                : nothing}</label
            >
            <div class="icon-picker">
              <span>Icon</span>
              ${this.icons(shown, (name) => {
                this.section!.icon = name
                this.requestUpdate()
              })}
            </div>`
          : nothing}
        <label
          >${isSet ? 'Description' : 'Instructions'}<textarea
            class="control"
            placeholder=${isSet ? 'Shown in the menu, such as: A video with a caption' : ''}
            .value=${draft.instructions ?? ''}
            @input=${(e: Event) => (draft.instructions = typed(e))}
          ></textarea>
        </label>
        <p class="field-error" role="alert">${this.sectionError}</p>
      </div>
      <footer>
        <button class="secondary" type="button" @click=${this.closeDialogs}>
          Cancel</button
        ><button class="primary">Apply</button>
      </footer>
    </form>`
  }

  private fieldForm({ index, draft }: { index: number; draft: FieldRow }) {
    const field = config(draft)
    const info = field && this.type(field.type)
    return html`<form @submit=${this.applyField}>
      <header>
        <cms-icon name=${this.fieldIcon(draft)}></cms-icon>
        <h2>
          ${draft.import
            ? 'Link fieldset'
            : index < 0
              ? 'New field'
              : 'Edit field'}
        </h2>
        ${field
          ? html`<button
              type="button"
              class="secondary change-type"
              title="Change the field type"
              @click=${() => this.changeType()}
            >
              ${info?.label ?? field.type}<cms-icon
                name="ChevronDown"
              ></cms-icon>
            </button>`
          : nothing}
        <button
          type="button"
          class="icon-action"
          aria-label="Close"
          @click=${this.closeDialogs}
        >
          <cms-icon name="X"></cms-icon>
        </button>
      </header>
      <div class="modal-body">
        ${draft.import
          ? this.importInputs(draft)
          : field
            ? this.fieldInputs(draft, field)
            : html`<p class="hint">Edit this field reference in JSON.</p>`}
        <p class="field-error" role="alert">${this.fieldError}</p>
      </div>
      <footer>
        <button type="button" class="secondary" @click=${this.closeDialogs}>
          Cancel</button
        >${index < 0 && !draft.import
          ? html`<button
              type="button"
              class="secondary"
              @click=${(e: Event) => {
                this.another = true
                this.goInside = false
                ;(e.currentTarget as HTMLButtonElement).form!.requestSubmit()
              }}
            >
              Add and choose another
            </button>`
          : nothing}<button
          class="primary"
          @click=${() => (this.another = this.goInside = false)}
        >
          ${index < 0 && !draft.import ? 'Add field' : 'Apply'}
        </button>
      </footer>
    </form>`
  }

  private importInputs(draft: FieldRow) {
    return html`<div class="form-grid">
      <label
        >Fieldset<select
          class="control"
          @change=${(e: Event) => (draft.import = typed(e))}
        >
          ${this.fieldsets.map(
            (fs) =>
              html`<option
                value=${fs.Handle}
                .selected=${fs.Handle === draft.import}
              >
                ${fs.Title}
              </option>`,
          )}
        </select></label
      >
      <label
        >Handle prefix<input
          class="control"
          placeholder="hero_"
          .value=${draft.prefix ?? ''}
          @input=${(e: Event) => (draft.prefix = typed(e))}
      /></label>
    </div>`
  }

  // A setting of a field type from another package. A value that is left empty
  // isn't stored, so the default applies.
  private settingInput(
    setting: TypeSetting,
    stored: unknown,
    set: (key: string, value: unknown) => void,
  ) {
    const { handle, label, type } = setting
    const value = stored ?? setting.default
    const help = setting.help ? html`<small>${setting.help}</small>` : nothing
    if (type === 'toggle')
      return html`<label class="toggle-label"
        ><input
          type="checkbox"
          class="switch"
          role="switch"
          .checked=${value === true}
          @change=${(e: Event) =>
            set(handle, (e.target as HTMLInputElement).checked)}
        />${label}${help}</label
      >`
    if (type === 'select')
      return html`<label
        >${label}<select
          class="control"
          @change=${(e: Event) => set(handle, typed(e) || undefined)}
        >
          ${setting.default === undefined
            ? html`<option value="">Choose…</option>`
            : nothing}
          ${(setting.options || []).map(
            (o) =>
              html`<option value=${o.value} .selected=${o.value === value}>
                ${o.label}
              </option>`,
          )}</select
        >${help}</label
      >`
    const placeholder = String(setting.default ?? '')
    if (type === 'textarea')
      return html`<label class="full"
        >${label}<textarea
          class="control"
          placeholder=${placeholder}
          .value=${String(stored ?? '')}
          @change=${(e: Event) => set(handle, typed(e) || undefined)}
        ></textarea
        >${help}</label
      >`
    return html`<label
      >${label}<input
        class="control"
        type=${type === 'integer' ? 'number' : 'text'}
        placeholder=${placeholder}
        .value=${String(stored ?? '')}
        @change=${(e: Event) => {
          const text = typed(e)
          set(
            handle,
            text === '' ? undefined : type === 'integer' ? Number(text) : text,
          )
        }}
      />${help}</label
    >`
  }

  private fieldInputs(draft: FieldRow, field: FieldConfig) {
    const type = field.type ?? 'text'
    // Settings without a value are left out of the blueprint.
    const set = <K extends keyof FieldConfig>(key: K, value: FieldConfig[K]) => {
      if (value === undefined) delete field[key]
      else field[key] = value
      this.requestUpdate()
    }
    const number = (e: Event) => Number(typed(e)) || undefined
    const custom = this.types.find((t) => t.handle === type)
    const stored = this.field && this.field.index >= 0
      ? this.field.section.fields[this.field.index].handle
      : ''
    const renamed = stored !== draft.handle ? stored : ''
    const width = field.width || 100
    const widths = [25, 33, 50, 66, 75, 100]
    if (!widths.includes(width)) widths.push(width)
    return html`<div class="form-grid">
      <label
        >Name<input
          class="control"
          name="display"
          required
          .value=${field.display ?? ''}
          @input=${(e: Event) => {
            if (this.field?.follows) draft.handle = slug(typed(e))
            this.fieldError = ''
            set('display', typed(e))
          }}
      /></label>
      <label
        >Handle<input
          class="control font-mono"
          name="handle"
          .value=${draft.handle ?? ''}
          @input=${(e: Event) => {
            draft.handle = typed(e)
            this.fieldError = ''
            this.requestUpdate()
            // Emptying it makes it follow the name again.
            if (this.field) this.field.follows = !draft.handle
          }}
        />${renamed
          ? html`<small class="warn"
              >Values stored as “${renamed}” won’t show in this field.</small
            >`
          : nothing}</label
      >
      <div class="full width-picker" role="group" aria-label="Width">
        <span>Width</span>
        <div>
          ${widths.map(
            (w) =>
              html`<button
                type="button"
                aria-pressed=${w === width}
                style=${styleMap({ '--part': w + '%' })}
                @click=${() => set('width', w)}
              >
                ${w}%
              </button>`,
          )}
        </div>
      </div>
      <label class="full"
        >Instructions<textarea
          class="control"
          .value=${field.instructions ?? ''}
          @input=${(e: Event) => set('instructions', typed(e) || undefined)}
        ></textarea>
      </label>
      ${['checkboxes', 'select', 'radio', 'button_group'].includes(type)
        ? html`<label class="full"
            >Options, one key=label per line<textarea
              class="control"
              .value=${optionLines(field)}
              @change=${(e: Event) => set('options', parseOptions(typed(e)))}
            ></textarea>
          </label>`
        : nothing}
      ${['assets', 'entries', 'terms'].includes(type)
        ? html`<label
            >${type === 'assets' ? 'Maximum files' : 'Maximum items'}<input
              class="control"
              type="number"
              min="1"
              placeholder="No limit"
              .value=${String(field.max_items ?? '')}
              @change=${(e: Event) => set('max_items', number(e))}
          /></label>`
        : nothing}
      ${type === 'grid' || type === 'replicator'
        ? html`<label
            >Maximum ${type === 'grid' ? 'rows' : 'blocks'}<input
              class="control"
              type="number"
              min="1"
              placeholder="No limit"
              .value=${String(field[type === 'grid' ? 'max_rows' : 'max_sets'] ?? '')}
              @change=${(e: Event) =>
                set(type === 'grid' ? 'max_rows' : 'max_sets', number(e))}
          /></label>`
        : nothing}
      ${type === 'assets' || type === 'bard'
        ? html`<label
            ><span>${type === 'bard' ? 'Image container' : 'Container'}</span
            ><select
              class="control"
              @change=${(e: Event) => set('container', typed(e) || undefined)}
            >
              <option value="">Any container</option>
              ${this.containers.map(
                (c) =>
                  html`<option
                    value=${c.handle}
                    .selected=${c.handle === field.container}
                  >
                    ${c.title}
                  </option>`,
              )}
            </select></label
          >`
        : nothing}
      ${hasSets(type) || hasFields(type)
        ? html`<div class="full inside-link">
            <span
              >${type === 'bard'
                ? 'Sets are your own blocks, such as a video or a gallery.'
                : 'This field holds other fields.'}</span
            ><button
              type="button"
              class="secondary"
              @click=${(e: Event) => {
                this.goInside = true
                ;(e.currentTarget as HTMLButtonElement).form!.requestSubmit()
              }}
            >
              ${type === 'bard'
                ? 'Edit sets'
                : type === 'replicator'
                  ? 'Edit blocks'
                  : 'Edit fields'}<cms-icon name="ChevronRight"></cms-icon>
            </button>
          </div>`
        : nothing}
      ${custom?.settings.map((s) => this.settingInput(s, field[s.handle], set))}
      ${field.placeholder || this.type(field.type)?.placeholder
        ? html`<label
        >Placeholder<input
          class="control"
          .value=${field.placeholder ?? ''}
          @input=${(e: Event) => set('placeholder', typed(e) || undefined)}
      /></label>`
        : nothing}
      <label
        >Validation rules<input
          class="control"
          placeholder="required|max:120"
          .value=${rules(field).join('|')}
          @change=${(e: Event) => set('validate', splitRules(typed(e)))}
      /></label>
      <label class="toggle-label"
        ><input
          type="checkbox"
          class="switch"
          role="switch"
          .checked=${rules(field).includes('required')}
          @change=${(e: Event) => {
            const others = rules(field).filter((r) => r !== 'required')
            set(
              'validate',
              (e.target as HTMLInputElement).checked
                ? ['required', ...others]
                : others,
            )
          }}
        />Required</label
      >
      <label class="toggle-label">
        <input class="switch" role="switch" type="checkbox"
          .checked=${Boolean(field.api_visible ?? (draft.handle === 'title' && !this.inside.length))}
          @change=${(e: Event) => set('api_visible', (e.target as HTMLInputElement).checked)}
        />Include in delivery API
      </label>
      <label class="toggle-label">
        <input class="switch" role="switch" type="checkbox"
          .checked=${Boolean(field.cp_searchable)}
          @change=${(e: Event) => set('cp_searchable', (e.target as HTMLInputElement).checked)}
        />Index text in control panel search
      </label>
    </div>`
  }
}

declare global {
  interface HTMLElementTagNameMap {
    'cms-blueprint-builder': BlueprintBuilder
  }
}
